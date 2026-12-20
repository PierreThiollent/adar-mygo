package main

// The commit graph's view model, pure: display rows (WIP and stash rows laid over the lane layout), ref pills, WIP
// counters, selection keys, keyboard navigation, ancestry and the commits in no branch.

import (
	"slices"
	"strconv"
	"strings"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// neutralColor is the colour index of stash connectors, drawn neutral.
const neutralColor = -1

// wipKey is the key of the WIP row.
const wipKey = "wip"

// stashKey is the key of a stash's row.
func stashKey(sha string) string {
	return "stash:" + sha
}

// rowKind tells the rows of the graph apart.
type rowKind uint8

// The kinds of rows.
const (
	rowCommit rowKind = iota
	rowWip
	rowStash
)

// displayRow is a row the graph draws.
type displayRow struct {
	Kind rowKind
	// Key is the row's stable identity: wipKey, stashKey(sha) or the commit's sha.
	Key   string
	Lane  int
	Color int
	Edges []graphEdge
	// Stash is a stash row's.
	Stash *shared.Stash
	// Commit is a commit row's, in the commits the rows were built from.
	Commit  *shared.Commit
	IsMerge bool
}

// displayModel is the rows of the graph.
type displayModel struct {
	Rows     []*displayRow
	MaxLanes int
	// Index is each row's position by key.
	Index map[string]int
}

// rowCache keeps the commit rows no connector changed, so they stay the same rows across rebuilds.
type rowCache map[*layoutRow]*displayRow

// displayInput is what the rows are built from.
type displayInput struct {
	Commits []shared.Commit
	Layout  graphLayout
	// HeadSHA is the commit HEAD points at, "" when unborn.
	HeadSHA string
	// ShowWip shows the WIP row on top.
	ShowWip bool
	// Stashes are the stashes to draw (the settings already applied).
	Stashes []shared.Stash
	// Cache, when set, keeps untouched commit rows between builds.
	Cache rowCache
}

// buildDisplayRows builds the rows the graph draws: a WIP row on top when asked, stash rows right above their base
// commit, and every commit row. WIP and stash connectors are dashed and go through lanes free in the rows they
// cross, so they never move the commits' layout; the WIP lane comes first (HEAD's when possible), and stash rows
// between the WIP row and HEAD branch off to the side.
func buildDisplayRows(in displayInput) displayModel {
	layout := in.Layout
	var rows []*displayRow
	maxLanes := layout.MaxLanes
	n := min(len(in.Commits), len(layout.Rows))
	stashByBase := map[string][]shared.Stash{}
	for _, st := range in.Stashes {
		stashByBase[st.BaseSHA] = append(stashByBase[st.BaseSHA], st)
	}
	for _, list := range stashByBase {
		slices.SortFunc(list, func(a, b shared.Stash) int { return a.Index - b.Index })
	}
	// HEAD's place among the commits and the WIP connector's lane.
	headCommit := -1
	if in.ShowWip && in.HeadSHA != "" {
		for i := range n {
			if in.Commits[i].SHA == in.HeadSHA {
				headCommit = i
				break
			}
		}
	}
	wipLane := 0
	if headCommit >= 0 {
		wipLane = wipLaneFor(layout, headCommit)
	}
	if in.ShowWip {
		rows = append(rows, &displayRow{Kind: rowWip, Key: wipKey, Lane: wipLane})
	}
	headIndex := -1
	for i := range n {
		c := &in.Commits[i]
		lr := &layout.Rows[i]
		if group := stashByBase[c.SHA]; len(group) > 0 {
			// Lines crossing the gap above the base commit pass through the stash rows.
			var gap []graphEdge
			used := map[int]bool{}
			for _, e := range lr.Edges {
				if e.Kind == edgePass || e.Kind == edgeIn {
					gap = append(gap, graphEdge{Kind: edgePass, From: e.From, To: e.From, Color: e.Color, Dashed: e.Dashed})
					used[e.From] = true
				}
			}
			// Stash rows above (or on) HEAD sit under the WIP connector.
			if headCommit >= 0 && i <= headCommit {
				used[wipLane] = true
			}
			// Stashes always branch off to the side: the first free lanes right of the base commit.
			used[lr.Lane] = true
			var stashLanes []int
			cand := lr.Lane + 1
			for range group {
				for used[cand] {
					cand++
				}
				stashLanes = append(stashLanes, cand)
				used[cand] = true
			}
			for j := range group {
				lane := stashLanes[j]
				edges := slices.Clone(gap)
				for k := range j {
					edges = append(edges, graphEdge{Kind: edgePass, From: stashLanes[k], To: stashLanes[k], Color: neutralColor, Dashed: true})
				}
				edges = append(edges, graphEdge{Kind: edgeOut, From: lane, To: lane, Color: neutralColor, Dashed: true})
				st := group[j]
				rows = append(rows, &displayRow{Kind: rowStash, Key: stashKey(st.SHA), Lane: lane, Color: neutralColor, Edges: edges, Stash: &st})
				maxLanes = max(maxLanes, lane+1)
			}
			edges := slices.Clone(lr.Edges)
			for _, lane := range stashLanes {
				edges = append(edges, graphEdge{Kind: edgeIn, From: lane, To: lr.Lane, Color: neutralColor, Dashed: true})
			}
			rows = append(rows, commitRow(lr, c, edges))
		} else {
			row := in.Cache[lr]
			if row == nil || row.Commit != c {
				row = commitRow(lr, c, lr.Edges)
				if in.Cache != nil {
					in.Cache[lr] = row
				}
			}
			rows = append(rows, row)
		}
		if i == headCommit {
			headIndex = len(rows) - 1
		}
	}
	if in.ShowWip && headIndex > 0 {
		head := rows[headIndex]
		dash := func(kind edgeKind, from, to int) graphEdge {
			return graphEdge{Kind: kind, From: from, To: to, Color: head.Color, Dashed: true}
		}
		rows[0] = &displayRow{Kind: rowWip, Key: wipKey, Lane: wipLane, Color: head.Color, Edges: []graphEdge{dash(edgeOut, wipLane, wipLane)}}
		for r := 1; r < headIndex; r++ {
			copyRow := *rows[r]
			copyRow.Edges = append(slices.Clone(copyRow.Edges), dash(edgePass, wipLane, wipLane))
			rows[r] = &copyRow
		}
		copyHead := *head
		copyHead.Edges = append(slices.Clone(head.Edges), dash(edgeIn, wipLane, head.Lane))
		rows[headIndex] = &copyHead
		maxLanes = max(maxLanes, wipLane+1)
	}
	index := make(map[string]int, len(rows))
	for i, r := range rows {
		index[r.Key] = i
	}
	if len(rows) > 0 {
		maxLanes = max(maxLanes, 1)
	}
	return displayModel{Rows: rows, MaxLanes: maxLanes, Index: index}
}

// commitRow is the row of a commit over its layout row.
func commitRow(lr *layoutRow, c *shared.Commit, edges []graphEdge) *displayRow {
	return &displayRow{Kind: rowCommit, Key: c.SHA, Lane: lr.Lane, Color: lr.Color, Edges: edges, Commit: c, IsMerge: len(c.Parents) > 1}
}

// wipLaneFor is the WIP connector's lane: HEAD's own (the WIP node right above HEAD) unless a row between the top
// and HEAD uses it, else the first lane free all the way down to HEAD.
func wipLaneFor(layout graphLayout, headIdx int) int {
	busy := map[int]bool{}
	for r := range headIdx {
		row := layout.Rows[r]
		busy[row.Lane] = true
		for _, e := range row.Edges {
			busy[e.From], busy[e.To] = true, true
		}
	}
	for _, e := range layout.Rows[headIdx].Edges {
		if e.Kind == edgePass || e.Kind == edgeIn {
			busy[e.From] = true
		}
	}
	if lane := layout.Rows[headIdx].Lane; !busy[lane] {
		return lane
	}
	lane := 0
	for busy[lane] {
		lane++
	}
	return lane
}

// branchTipColors is the colour of the commit each branch (local or remote) points at, for the tips in the graph:
// the left panel draws its branch dots in these colours.
func branchTipColors(rows []*displayRow, refs *shared.RefsResult) map[string]int {
	out := map[string]int{}
	if refs == nil {
		return out
	}
	tips := map[string]bool{}
	for _, r := range refs.Branches {
		tips[r.SHA] = true
	}
	for _, r := range refs.Remotes {
		tips[r.SHA] = true
	}
	for _, row := range rows {
		if row.Kind == rowCommit && tips[row.Commit.SHA] {
			out[row.Commit.SHA] = row.Color
		}
	}
	return out
}

// lanesInRange is how many lanes drawing rows from..to (inclusive, clamped) needs: the highest lane any of them
// touches, plus one; 0 for an empty range.
func lanesInRange(rows []*displayRow, from, to int) int {
	most := -1
	for i := max(0, from); i <= min(to, len(rows)-1); i++ {
		r := rows[i]
		most = max(most, r.Lane)
		for _, e := range r.Edges {
			most = max(most, e.From, e.To)
		}
	}
	return most + 1
}

// selectionKey is the key of the row a selection is on, "" for none.
func selectionKey(sel selection) string {
	switch sel.Kind {
	case selectWip:
		return wipKey
	case selectCommit:
		return sel.SHA
	case selectStash:
		return stashKey(sel.SHA)
	}
	return ""
}

// rowSelection is the selection of a row.
func rowSelection(row *displayRow) selection {
	switch row.Kind {
	case rowWip:
		return selection{Kind: selectWip}
	case rowStash:
		return selection{Kind: selectStash, Index: row.Stash.Index, SHA: row.Stash.SHA}
	}
	return selection{Kind: selectCommit, SHA: row.Commit.SHA}
}

// findSelectionIndex is the row of a selection, looking abbreviated shas up by prefix; -1 when not shown.
func findSelectionIndex(m displayModel, sel selection) int {
	key := selectionKey(sel)
	if key == "" {
		return -1
	}
	if i, ok := m.Index[key]; ok {
		return i
	}
	if sel.Kind == selectCommit && len(sel.SHA) >= 4 && len(sel.SHA) < 40 {
		for i, r := range m.Rows {
			if r.Kind == rowCommit && strings.HasPrefix(r.Commit.SHA, sel.SHA) {
				return i
			}
		}
	}
	return -1
}

// navigate is the row a navigation key moves to; ok is false for another key or nothing to move through.
func navigate(current int, key string, count, pageRows int) (row int, ok bool) {
	if count <= 0 {
		return 0, false
	}
	last, page := count-1, max(1, pageRows)
	step := func(d int) int {
		if current < 0 {
			return 0
		}
		return current + d
	}
	var next int
	switch key {
	case "ArrowDown":
		next = step(1)
	case "ArrowUp":
		next = step(-1)
	case "Home":
		next = 0
	case "End":
		next = last
	case "PageDown":
		next = step(page)
	case "PageUp":
		next = step(-page)
	default:
		return 0, false
	}
	return max(0, min(last, next)), true
}

// nearestCommitRow is the first commit row from from on, stepping by dir (1 or -1), for Shift+Arrow ranges; -1
// when none.
func nearestCommitRow(rows []*displayRow, from, dir int) int {
	for i := from; i >= 0 && i < len(rows); i += dir {
		if rows[i].Kind == rowCommit {
			return i
		}
	}
	return -1
}

// isAncestor reports whether ancestor is descendant or one of its ancestors, through the loaded commits.
func isAncestor(commits []shared.Commit, ancestor, descendant string) bool {
	if ancestor == descendant {
		return true
	}
	bySHA := make(map[string]*shared.Commit, len(commits))
	for i := range commits {
		bySHA[commits[i].SHA] = &commits[i]
	}
	if bySHA[ancestor] == nil {
		return false
	}
	seen := map[string]bool{descendant: true}
	stack := []string{descendant}
	for len(stack) > 0 {
		sha := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		c := bySHA[sha]
		if c == nil {
			continue
		}
		for _, p := range c.Parents {
			if p == ancestor {
				return true
			}
			if !seen[p] {
				seen[p] = true
				stack = append(stack, p)
			}
		}
	}
	return false
}

// oldestFirst is the commits of shas, oldest first.
func oldestFirst(commits []shared.Commit, shas []string) []shared.Commit {
	var out []shared.Commit
	for i := len(commits) - 1; i >= 0; i-- {
		if slices.Contains(shas, commits[i].SHA) {
			out = append(out, commits[i])
		}
	}
	return out
}

// wipTally counts the files of the WIP row.
type wipTally struct {
	Modified  int `json:"modified"`
	Added     int `json:"added"`
	Deleted   int `json:"deleted"`
	Conflicts int `json:"conflicts"`
}

// hasWorkingChanges reports whether the working tree has changes.
func hasWorkingChanges(status *shared.WorkingStatus) bool {
	return status != nil && (len(status.Staged) > 0 || len(status.Unstaged) > 0 || len(status.Conflicted) > 0)
}

// wipCounts counts the WIP row's files by kind: a file staged and changed again counts once.
func wipCounts(status *shared.WorkingStatus) wipTally {
	var out wipTally
	if status == nil {
		return out
	}
	conflicted := map[string]bool{}
	for _, c := range status.Conflicted {
		conflicted[c.Path] = true
	}
	kinds := map[string]string{}
	var order []string
	visit := func(path string, st shared.FileStatusCode) {
		if conflicted[path] || st == shared.FileStatusConflicted {
			return
		}
		kind := "modified"
		switch st {
		case shared.FileStatusAdded, shared.FileStatusUntracked:
			kind = "added"
		case shared.FileStatusDeleted:
			kind = "deleted"
		}
		prev, seen := kinds[path]
		if !seen {
			order = append(order, path)
		}
		if !seen || prev == "modified" {
			kinds[path] = kind
		}
	}
	for _, f := range status.Staged {
		visit(f.Path, f.Status)
	}
	for _, f := range status.Unstaged {
		visit(f.Path, f.Status)
	}
	for _, p := range order {
		switch kinds[p] {
		case "added":
			out.Added++
		case "deleted":
			out.Deleted++
		default:
			out.Modified++
		}
	}
	out.Conflicts = len(conflicted)
	return out
}

// pillKind tells the ref pills apart.
type pillKind string

// The kinds of pills.
const (
	pillBranch   pillKind = "branch"
	pillRemote   pillKind = "remote"
	pillTag      pillKind = "tag"
	pillDetached pillKind = "detached"
	// pillWorktree is another worktree's detached HEAD.
	pillWorktree pillKind = "worktree"
)

// pill is a ref's label on a commit row.
type pill struct {
	Key  string
	Kind pillKind
	// Ref is the pill's ref (the local branch of a branch merged with its remotes); made up for detached and
	// worktree pills.
	Ref shared.Ref
	// Remotes are the remote branches of the same name at the same commit, merged into a local pill.
	Remotes []shared.Ref
	Label   string
	// Sub is quieter words after the label: the worktree a worktree pill's HEAD is in.
	Sub string
	// Worktree is a worktree pill's.
	Worktree *shared.WorktreeHead
	IsHead   bool
}

// pillOptions says which refs get pills.
type pillOptions struct {
	// Hidden holds the full names of hidden refs.
	Hidden      map[string]bool
	ShowRemotes bool
	ShowTags    bool
}

// buildPillMap is the pills of each commit: the checked-out branch first, then local branches (merged with
// same-named remote branches at the same commit), other worktrees' detached HEADs, remote-only branches, then tags.
func buildPillMap(refs *shared.RefsResult, opts pillOptions) map[string][]pill {
	m := map[string][]pill{}
	if refs == nil {
		return m
	}
	var visibleRemotes []shared.Ref
	if opts.ShowRemotes {
		for _, r := range refs.Remotes {
			if !r.IsSymbolic && !opts.Hidden[r.FullName] {
				visibleRemotes = append(visibleRemotes, r)
			}
		}
	}
	remotesBySHA := map[string][]shared.Ref{}
	for _, r := range visibleRemotes {
		remotesBySHA[r.SHA] = append(remotesBySHA[r.SHA], r)
	}
	consumed := map[string]bool{}
	var locals []shared.Ref
	for _, b := range refs.Branches {
		if !opts.Hidden[b.FullName] {
			locals = append(locals, b)
		}
	}
	slices.SortStableFunc(locals, func(a, b shared.Ref) int {
		switch {
		case a.IsHead == b.IsHead:
			return 0
		case a.IsHead:
			return -1
		}
		return 1
	})
	if refs.Head.Detached && refs.Head.SHA != nil {
		sha := *refs.Head.SHA
		m[sha] = append(m[sha], pill{Key: "HEAD", Kind: pillDetached, Ref: shared.Ref{Name: "HEAD", FullName: "HEAD", Type: shared.RefTypeBranch, SHA: sha, IsHead: true}, Remotes: []shared.Ref{}, Label: "HEAD", IsHead: true})
	}
	for _, b := range locals {
		remotes := []shared.Ref{}
		for _, r := range remotesBySHA[b.SHA] {
			if !consumed[r.FullName] && remoteBranchName(r) == b.Name {
				remotes = append(remotes, r)
			}
		}
		// The configured upstream first among the merged remotes.
		slices.SortStableFunc(remotes, func(x, y shared.Ref) int {
			switch {
			case x.Name == b.Upstream:
				return -1
			case y.Name == b.Upstream:
				return 1
			}
			return 0
		})
		for _, r := range remotes {
			consumed[r.FullName] = true
		}
		m[b.SHA] = append(m[b.SHA], pill{Key: b.FullName, Kind: pillBranch, Ref: b, Remotes: remotes, Label: b.Name, IsHead: b.IsHead})
	}
	for _, w := range refs.WorktreeHeads {
		key := "worktree:" + w.Path
		wt := w
		m[w.SHA] = append(m[w.SHA], pill{Key: key, Kind: pillWorktree, Ref: shared.Ref{Name: "HEAD", FullName: key, Type: shared.RefTypeBranch, SHA: w.SHA}, Remotes: []shared.Ref{}, Label: "HEAD", Sub: w.Name, Worktree: &wt})
	}
	for _, r := range visibleRemotes {
		if !consumed[r.FullName] {
			m[r.SHA] = append(m[r.SHA], pill{Key: r.FullName, Kind: pillRemote, Ref: r, Remotes: []shared.Ref{}, Label: r.Name})
		}
	}
	if opts.ShowTags {
		for _, t := range refs.Tags {
			if !opts.Hidden[t.FullName] {
				m[t.SHA] = append(m[t.SHA], pill{Key: t.FullName, Kind: pillTag, Ref: t, Remotes: []shared.Ref{}, Label: t.Name})
			}
		}
	}
	return m
}

// remoteBranchName is a remote branch's name without its remote ("origin/feature/x" → "feature/x").
func remoteBranchName(r shared.Ref) string {
	if r.Remote != "" && strings.HasPrefix(r.Name, r.Remote+"/") {
		return r.Name[len(r.Remote)+1:]
	}
	if _, rest, ok := strings.Cut(r.Name, "/"); ok {
		return rest
	}
	return r.Name
}

// localBranchesIn is the local branches of a commit's pills.
func localBranchesIn(pills []pill) []shared.Ref {
	var out []shared.Ref
	for _, p := range pills {
		if p.Kind == pillBranch {
			out = append(out, p.Ref)
		}
	}
	return out
}

// pillTitle is a pill's tooltip.
func pillTitle(p pill) string {
	short := p.Ref.SHA[:min(7, len(p.Ref.SHA))]
	switch p.Kind {
	case pillDetached:
		return "HEAD (detached) at " + short
	case pillWorktree:
		where := ""
		if w := p.Worktree; w != nil {
			where = w.Path
			if w.Missing {
				where += " (its folder is gone)"
			}
		}
		return strings.TrimRight("HEAD of the worktree "+p.Sub+", detached at "+short+" (no branch)\n"+where, " \t\n")
	case pillTag:
		if p.Ref.TagMessage != "" {
			return "Tag " + p.Ref.Name + " — " + p.Ref.TagMessage
		}
		return "Tag " + p.Ref.Name
	case pillRemote:
		return "Remote branch " + p.Ref.Name
	}
	first := "Local branch " + p.Ref.Name
	if p.IsHead {
		first = "Checked out: " + p.Ref.Name
	}
	parts := []string{first}
	if p.Ref.Worktree != "" {
		parts = append(parts, "checked out in the worktree "+p.Ref.Worktree)
	}
	if len(p.Remotes) > 0 {
		var names []string
		for _, r := range p.Remotes {
			names = append(names, r.Name)
		}
		parts = append(parts, "also "+strings.Join(names, ", "))
	}
	if up := p.Ref.Upstream; up != "" && !slices.ContainsFunc(p.Remotes, func(r shared.Ref) bool { return r.Name == up }) {
		var ab []string
		if p.Ref.Ahead != nil && *p.Ref.Ahead > 0 {
			ab = append(ab, strconv.Itoa(*p.Ref.Ahead)+" ahead")
		}
		if p.Ref.Behind != nil && *p.Ref.Behind > 0 {
			ab = append(ab, strconv.Itoa(*p.Ref.Behind)+" behind")
		}
		switch {
		case p.Ref.UpstreamGone:
			up += " (gone)"
		case len(ab) > 0:
			up += " (" + strings.Join(ab, ", ") + ")"
		}
		parts = append(parts, "tracking "+up)
	}
	return strings.Join(parts, " · ")
}

// pillText is a pill's words on one line (the labels of the "+N" badge).
func pillText(p pill) string {
	if p.Sub != "" {
		return p.Label + " · " + p.Sub
	}
	return p.Label
}

// looseCommits is the commits of the graph no branch, remote branch or tag holds: only a detached HEAD keeps them,
// this repository's or another worktree's. Their lines are dashed and their rows faded. One pass: the log lists
// every child before its parents, so a commit is held when a ref points at it or a held commit has it as a parent.
func looseCommits(commits []shared.Commit, refs *shared.RefsResult) map[string]bool {
	out := map[string]bool{}
	if refs == nil {
		return out
	}
	var heads []string
	if refs.Head.Detached && refs.Head.SHA != nil {
		heads = append(heads, *refs.Head.SHA)
	}
	for _, w := range refs.WorktreeHeads {
		heads = append(heads, w.SHA)
	}
	if len(heads) == 0 {
		return out
	}
	held := map[string]bool{}
	for _, list := range [][]shared.Ref{refs.Branches, refs.Remotes, refs.Tags} {
		for _, r := range list {
			held[r.SHA] = true
		}
	}
	// Reached from a detached HEAD: commits only other refs keep (refs/pull/…) are not counted.
	reached := map[string]bool{}
	for _, h := range heads {
		reached[h] = true
	}
	for _, c := range commits {
		switch {
		case held[c.SHA]:
			for _, p := range c.Parents {
				held[p] = true
			}
		case reached[c.SHA]:
			out[c.SHA] = true
			for _, p := range c.Parents {
				reached[p] = true
			}
		}
	}
	return out
}

// looseFrom counts the loose commits head alone keeps: those it reaches that the other heads do not.
func looseFrom(commits []shared.Commit, loose map[string]bool, head string, otherHeads ...string) int {
	if !loose[head] {
		return 0
	}
	bySHA := make(map[string]*shared.Commit, len(commits))
	for i := range commits {
		bySHA[commits[i].SHA] = &commits[i]
	}
	walk := func(from []string, skip map[string]bool) map[string]bool {
		seen := map[string]bool{}
		todo := slices.Clone(from)
		for len(todo) > 0 {
			at := todo[len(todo)-1]
			todo = todo[:len(todo)-1]
			if seen[at] || skip[at] || !loose[at] {
				continue
			}
			seen[at] = true
			if c := bySHA[at]; c != nil {
				todo = append(todo, c.Parents...)
			}
		}
		return seen
	}
	return len(walk([]string{head}, walk(otherHeads, map[string]bool{})))
}

// highlightRanges is where query appears in text, case-insensitively, as [start, end) byte ranges.
func highlightRanges(text, query string) [][2]int {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return nil
	}
	t := strings.ToLower(text)
	var out [][2]int
	for from := 0; from <= len(t)-len(q); {
		i := strings.Index(t[from:], q)
		if i < 0 {
			break
		}
		out = append(out, [2]int{from + i, from + i + len(q)})
		from += i + len(q)
	}
	return out
}
