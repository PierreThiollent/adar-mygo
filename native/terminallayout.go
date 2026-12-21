package main

// The panes of one terminal tab, pure (src/renderer/src/components/terminal/layout.ts): a tree of splits (a row puts
// its two sides next to each other, a column one above the other), what splitting, closing, resizing, moving
// between panes and moving a pane do to it; and the order of an owner's terminal tabs.

import (
	"encoding/json"
	"math"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
)

// paneKind distinguishes a leaf from a split.
type paneKind string

const (
	paneKindPane  paneKind = "pane"
	paneKindSplit paneKind = "split"
)

// paneTree represents either a terminal leaf or a pair separated by a divider.
type paneTree struct {
	Kind  paneKind  `json:"kind"`
	ID    string    `json:"id,omitempty"`
	Dir   paneAxis  `json:"dir,omitempty"`
	Ratio float64   `json:"ratio,omitempty"`
	A     *paneTree `json:"a,omitempty"`
	B     *paneTree `json:"b,omitempty"`
}

// paneAxis describes a divider's layout.
type paneAxis string

const (
	paneAxisRow    paneAxis = "row"
	paneAxisColumn paneAxis = "column"
)

// terminalTab tracks a terminal strip entry and its focused leaf.
type terminalTab struct {
	id      string
	tree    *paneTree
	focused string
	name    string
	zoomed  bool
}

// renameTerminalTab updates a single tab's label. An empty name restores its automatic label.
func renameTerminalTab(tabs []terminalTab, id, name string) bool {
	i := slices.IndexFunc(tabs, func(tab terminalTab) bool { return tab.id == id })
	if i < 0 {
		return false
	}
	chars := []rune(strings.TrimSpace(name))
	name = string(chars[:min(len(chars), 40)])
	if tabs[i].name == name {
		return false
	}
	tabs[i].name = name
	return true
}

// The ratio a split may take.
const (
	minRatio = 0.1
	maxRatio = 0.9
)

// pane creates a leaf.
func pane(id string) *paneTree { return &paneTree{Kind: paneKindPane, ID: id} }

// choicePrefix marks a pane a split just made, where nothing runs until the user says what to start there.
const choicePrefix = "choice:"

var choiceSeq atomic.Int64

// newChoiceID allocates a transient launcher choice.
func newChoiceID() string { return choicePrefix + strconv.FormatInt(choiceSeq.Add(1), 10) }

// isChoice identifies a transient choice.
func isChoice(id string) bool { return strings.HasPrefix(id, choicePrefix) }

// panesOf lists leaves in reading order (left to right, top to bottom within each split).
func panesOf(tree *paneTree) []string {
	if tree == nil {
		return nil
	}
	if tree.Kind == paneKindPane {
		return []string{tree.ID}
	}
	return append(panesOf(tree.A), panesOf(tree.B)...)
}

// terminalsOf lists live panes without choices.
func terminalsOf(tree *paneTree) []string {
	return slices.DeleteFunc(panesOf(tree), isChoice)
}

// hasPane reports whether the tree has the pane.
func hasPane(tree *paneTree, id string) bool {
	if tree == nil {
		return false
	}
	if tree.Kind == paneKindPane {
		return tree.ID == id
	}
	return hasPane(tree.A, id) || hasPane(tree.B, id)
}

// namingPane selects the pane supplying the tab label: the focused one, or while it is a choice the terminal it was
// split from (through the choices split from choices), else the tab's first terminal.
func namingPane(tab terminalTab, fromOf func(string) string) string {
	id := tab.focused
	for hops := 0; isChoice(id) && hops < 32; hops++ {
		from := ""
		if fromOf != nil {
			from = fromOf(id)
		}
		if from == "" || !hasPane(tab.tree, from) {
			break
		}
		id = from
	}
	if isChoice(id) {
		if t := terminalsOf(tab.tree); len(t) > 0 {
			return t[0]
		}
		return tab.focused
	}
	return id
}

// replacePane substitutes a started terminal for a choice; the same tree when id is not in it.
func replacePane(tree *paneTree, id, by string) *paneTree {
	if tree.Kind == paneKindPane {
		if tree.ID == id {
			return pane(by)
		}
		return tree
	}
	a, b := replacePane(tree.A, id, by), replacePane(tree.B, id, by)
	if a == tree.A && b == tree.B {
		return tree
	}
	next := *tree
	next.A, next.B = a, b
	return &next
}

// splitPane splits the target in two: the new pane to its right (row) or below it (column).
func splitPane(tree *paneTree, target, added string, dir paneAxis) *paneTree {
	if tree.Kind == paneKindPane {
		if tree.ID == target {
			return &paneTree{Kind: paneKindSplit, Dir: dir, Ratio: 0.5, A: tree, B: pane(added)}
		}
		return tree
	}
	next := *tree
	next.A, next.B = splitPane(tree.A, target, added, dir), splitPane(tree.B, target, added, dir)
	return &next
}

// removePane removes a leaf and promotes its sibling; nil when it was the only one.
func removePane(tree *paneTree, id string) *paneTree {
	if tree == nil {
		return nil
	}
	if tree.Kind == paneKindPane {
		if tree.ID == id {
			return nil
		}
		return tree
	}
	a, b := removePane(tree.A, id), removePane(tree.B, id)
	switch {
	case a == nil:
		return b
	case b == nil:
		return a
	case a == tree.A && b == tree.B:
		return tree
	}
	next := *tree
	next.A, next.B = a, b
	return &next
}

// splitOf is the split whose two sides are exactly these two panes, nil when there is none.
func splitOf(tree *paneTree, x, y string) *paneTree {
	if tree == nil || tree.Kind == paneKindPane {
		return nil
	}
	if tree.A.Kind == paneKindPane && tree.B.Kind == paneKindPane {
		ids := []string{tree.A.ID, tree.B.ID}
		if slices.Contains(ids, x) && slices.Contains(ids, y) {
			return tree
		}
		return nil
	}
	if s := splitOf(tree.A, x, y); s != nil {
		return s
	}
	return splitOf(tree.B, x, y)
}

// movePane moves a pane beside another: id leaves its place and takes the side half of target's. Two panes that
// share a split and change places along it keep their sizes. The same tree when nothing moves.
func movePane(tree *paneTree, id, target, side string) *paneTree {
	if id == target || !hasPane(tree, id) || !hasPane(tree, target) {
		return tree
	}
	dir := paneAxisColumn
	if side == "left" || side == "right" {
		dir = paneAxisRow
	}
	first := side == "left" || side == "up"
	ratio := 0.5
	if s := splitOf(tree, id, target); s != nil && s.Dir == dir {
		wasFirst := s.A.Kind == paneKindPane && s.A.ID == id
		if wasFirst == first {
			return tree
		}
		share := 1 - s.Ratio
		if wasFirst {
			share = s.Ratio
		}
		ratio = 1 - share
		if first {
			ratio = share
		}
	}
	rest := removePane(tree, id)
	if rest == nil {
		return tree
	}
	moved := pane(id)
	var place func(t *paneTree) *paneTree
	place = func(t *paneTree) *paneTree {
		if t.Kind == paneKindPane {
			if t.ID != target {
				return t
			}
			if first {
				return &paneTree{Kind: paneKindSplit, Dir: dir, Ratio: ratio, A: moved, B: t}
			}
			return &paneTree{Kind: paneKindSplit, Dir: dir, Ratio: ratio, A: t, B: moved}
		}
		next := *t
		next.A, next.B = place(t.A), place(t.B)
		return &next
	}
	return place(rest)
}

// sideAt finds the nearest edge of a box to a point given as shares of its width and height.
func sideAt(x, y float64) string {
	best, side := x, "left"
	for _, d := range []struct {
		name string
		v    float64
	}{{"right", 1 - x}, {"up", y}, {"down", 1 - y}} {
		if d.v < best {
			best, side = d.v, d.name
		}
	}
	return side
}

// moveBefore moves a tab before another or to the end ("" for the end); the same list when it is already there.
func moveBefore(tabs []terminalTab, id, before string) []terminalTab {
	from := slices.IndexFunc(tabs, func(t terminalTab) bool { return t.id == id })
	if from < 0 || before == id {
		return tabs
	}
	rest := slices.DeleteFunc(slices.Clone(tabs), func(t terminalTab) bool { return t.id == id })
	at := len(rest)
	if before != "" {
		at = slices.IndexFunc(rest, func(t terminalTab) bool { return t.id == before })
	}
	if at < 0 || at == from {
		return tabs
	}
	return slices.Insert(rest, at, tabs[from])
}

// dropTerminalTab moves from to the indicated side of over.
func dropTerminalTab(tabs []terminalTab, from, over string, after bool) []terminalTab {
	at := slices.IndexFunc(tabs, func(tab terminalTab) bool { return tab.id == over })
	if at < 0 || from == over {
		return tabs
	}
	if !after {
		return moveBefore(tabs, from, over)
	}
	if at+1 == len(tabs) {
		return moveBefore(tabs, from, "")
	}
	return moveBefore(tabs, from, tabs[at+1].id)
}

// stepTerminalTabPlace moves a tab one place without changing its sessions.
func stepTerminalTabPlace(tabs []terminalTab, id string, step int) []terminalTab {
	i := slices.IndexFunc(tabs, func(tab terminalTab) bool { return tab.id == id })
	to := i + step
	if i < 0 || to < 0 || to >= len(tabs) || (step != -1 && step != 1) {
		return tabs
	}
	if step < 0 {
		return moveBefore(tabs, id, tabs[to].id)
	}
	before := ""
	if to+1 < len(tabs) {
		before = tabs[to+1].id
	}
	return moveBefore(tabs, id, before)
}

// clampRatio keeps a split's share between its bounds.
func clampRatio(r float64) float64 { return min(maxRatio, max(minRatio, r)) }

// setRatio resizes the divider at path (the turns from the root: 0 the first side, 1 the second).
func setRatio(tree *paneTree, path []int, ratio float64) *paneTree {
	if tree.Kind == paneKindPane {
		return tree
	}
	next := *tree
	switch {
	case len(path) == 0:
		next.Ratio = clampRatio(ratio)
	case path[0] == 0:
		next.A = setRatio(tree.A, path[1:], ratio)
	default:
		next.B = setRatio(tree.B, path[1:], ratio)
	}
	return &next
}

// equalize gives every pane of a run of splits in the same direction the same room.
func equalize(tree *paneTree) *paneTree {
	if tree.Kind == paneKindPane {
		return tree
	}
	var weight func(t *paneTree) float64
	weight = func(t *paneTree) float64 {
		if t.Kind == paneKindSplit && t.Dir == tree.Dir {
			return weight(t.A) + weight(t.B)
		}
		return 1
	}
	wa := weight(tree.A)
	next := *tree
	next.Ratio = wa / (wa + weight(tree.B))
	next.A, next.B = equalize(tree.A), equalize(tree.B)
	return &next
}

// paneRect is where a pane is, in a unit square.
type paneRect struct{ x, y, w, h float64 }

// rectsOf places each pane in a unit square.
func rectsOf(tree *paneTree) map[string]paneRect {
	out := map[string]paneRect{}
	var walk func(t *paneTree, r paneRect)
	walk = func(t *paneTree, r paneRect) {
		if t.Kind == paneKindPane {
			out[t.ID] = r
			return
		}
		if t.Dir == paneAxisRow {
			walk(t.A, paneRect{r.x, r.y, r.w * t.Ratio, r.h})
			walk(t.B, paneRect{r.x + r.w*t.Ratio, r.y, r.w * (1 - t.Ratio), r.h})
			return
		}
		walk(t.A, paneRect{r.x, r.y, r.w, r.h * t.Ratio})
		walk(t.B, paneRect{r.x, r.y + r.h*t.Ratio, r.w, r.h * (1 - t.Ratio)})
	}
	walk(tree, paneRect{0, 0, 1, 1})
	return out
}

// neighbour finds the adjacent pane with the longest shared edge; "" for none.
func neighbour(tree *paneTree, id, dir string) string {
	const eps = 1e-6
	rects := rectsOf(tree)
	from, ok := rects[id]
	if !ok {
		return ""
	}
	best, bestOverlap := "", 0.0
	for _, other := range panesOf(tree) {
		if other == id {
			continue
		}
		r := rects[other]
		var touches bool
		switch dir {
		case "left":
			touches = math.Abs(r.x+r.w-from.x) < eps
		case "right":
			touches = math.Abs(r.x-(from.x+from.w)) < eps
		case "up":
			touches = math.Abs(r.y+r.h-from.y) < eps
		default:
			touches = math.Abs(r.y-(from.y+from.h)) < eps
		}
		if !touches {
			continue
		}
		overlap := min(from.x+from.w, r.x+r.w) - max(from.x, r.x)
		if dir == "left" || dir == "right" {
			overlap = min(from.y+from.h, r.y+r.h) - max(from.y, r.y)
		}
		if overlap > bestOverlap+eps {
			best, bestOverlap = other, overlap
		}
	}
	return best
}

// stepPane cycles through leaves: the pane after (1) or before (-1) id in reading order, going round.
func stepPane(tree *paneTree, id string, step int) string {
	all := panesOf(tree)
	i := slices.Index(all, id)
	if i < 0 {
		if len(all) > 0 {
			return all[0]
		}
		return id
	}
	return all[((i+step)%len(all)+len(all))%len(all)]
}

// nudge moves the divider nearest to id in a direction by amount of its split; the same tree when there is none.
func nudge(tree *paneTree, id, dir string, amount float64) *paneTree {
	axis := paneAxisColumn
	if dir == "left" || dir == "right" {
		axis = paneAxisRow
	}
	delta := -amount
	if dir == "right" || dir == "down" {
		delta = amount
	}
	done := false
	var walk func(t *paneTree) *paneTree
	walk = func(t *paneTree) *paneTree {
		if t.Kind == paneKindPane {
			return t
		}
		inA := hasPane(t.A, id)
		if !inA && !hasPane(t.B, id) {
			return t
		}
		next := *t
		if inA {
			next.A = walk(t.A)
		} else {
			next.B = walk(t.B)
		}
		if !done && t.Dir == axis {
			done = true
			next.Ratio = clampRatio(t.Ratio + delta)
		}
		return &next
	}
	next := walk(tree)
	if !done {
		return tree
	}
	return next
}

// parseTree restores a stored tree retaining only known terminals; nil when it is none. A pane that is gone leaves
// its room to the other side.
func parseTree(raw []byte, known []string) *paneTree {
	var v any
	if json.Unmarshal(raw, &v) != nil {
		return nil
	}
	return parseTreeValue(v, known, 0)
}

func parseTreeValue(raw any, known []string, depth int) *paneTree {
	t, ok := raw.(map[string]any)
	if !ok || depth > 12 {
		return nil
	}
	if t["kind"] == "pane" {
		if id, ok := t["id"].(string); ok && slices.Contains(known, id) {
			return pane(id)
		}
		return nil
	}
	dir, _ := t["dir"].(string)
	if t["kind"] != "split" || dir != "row" && dir != "column" {
		return nil
	}
	a, b := parseTreeValue(t["a"], known, depth+1), parseTreeValue(t["b"], known, depth+1)
	if a == nil || b == nil {
		if a != nil {
			return a
		}
		return b
	}
	ratio := 0.5
	if r, ok := t["ratio"].(float64); ok && !math.IsInf(r, 0) && !math.IsNaN(r) {
		ratio = clampRatio(r)
	}
	return &paneTree{Kind: paneKindSplit, Dir: paneAxis(dir), Ratio: ratio, A: a, B: b}
}
