package main

import (
	"cmp"
	"maps"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// editorNodeKind distinguishes files and folders in the repository listing.
type editorNodeKind string

const (
	editorFile   editorNodeKind = "file"
	editorFolder editorNodeKind = "folder"
)

// editorNode uses path as the ui.Tree key. Files have nil children, listed
// empty folders have a non-nil empty slice. The UI adapter must also expose
// an empty slice for an unread lazy folder so it keeps its expansion arrow.
type editorNode struct {
	name, path             string
	kind                   editorNodeKind
	ignored, lazy, special bool
	children               []*editorNode
}

// editorTreeRow adds the current expansion and indentation to a node.
type editorTreeRow struct {
	node  *editorNode
	depth int
	open  bool
}

// editorChangeMarks preserves file order alongside status and ancestor lookups.
type editorChangeMarks struct {
	files   map[string]shared.FileStatusCode
	order   []string
	folders map[string]bool
}

// editorFoundFile records match positions relative to the full path.
type editorFoundFile struct {
	path    string
	ignored bool
	indexes []int
	score   int
}

// editorIndent describes the detected indentation unit.
type editorIndent struct {
	tabs bool
	size int
}

// editorMatchCount records the current result and a possibly capped total.
type editorMatchCount struct {
	total, current int
	more           bool
}

// editorNaming describes the position and validation of the new-name field.
type editorNaming struct{ dir, problem string }

// editorTreeInput combines the repository tree with the current UI choices.
type editorTreeInput struct {
	listing *shared.FileListing
	root    *editorNode
	open    map[string]bool
	query   string
	drafts  []shared.DraftInfo
	naming  *editorNaming
}

// editorRowKind identifies a selectable item or a supporting row.
type editorRowKind string

const (
	editorRowNode    editorRowKind = "node"
	editorRowFound   editorRowKind = "found"
	editorRowDrafts  editorRowKind = "drafts"
	editorRowDraft   editorRowKind = "draft"
	editorRowRule    editorRowKind = "rule"
	editorRowNaming  editorRowKind = "naming"
	editorRowProblem editorRowKind = "problem"
)

// editorShownRow holds the data for one row of the complete Files view.
type editorShownRow struct {
	kind    editorRowKind
	row     editorTreeRow
	file    editorFoundFile
	count   int
	draft   shared.DraftInfo
	indexes []int
	depth   int
	message string
}

// readCompare orders names as people read them: a2 before a10, case apart only on a tie.
func readCompare(a, b string) int {
	la, lb := []rune(strings.ToLower(a)), []rune(strings.ToLower(b))
	i, j := 0, 0
	for i < len(la) && j < len(lb) {
		ca, cb := la[i], lb[j]
		if unicode.IsDigit(ca) && unicode.IsDigit(cb) {
			si, sj := i, j
			for i < len(la) && unicode.IsDigit(la[i]) {
				i++
			}
			for j < len(lb) && unicode.IsDigit(lb[j]) {
				j++
			}
			na := strings.TrimLeft(string(la[si:i]), "0")
			nb := strings.TrimLeft(string(lb[sj:j]), "0")
			if len(na) != len(nb) {
				return cmp.Compare(len(na), len(nb))
			}
			if c := strings.Compare(na, nb); c != 0 {
				return c
			}
			continue
		}
		if ca != cb {
			return cmp.Compare(ca, cb)
		}
		i++
		j++
	}
	if c := cmp.Compare(len(la)-i, len(lb)-j); c != 0 {
		return c
	}
	return strings.Compare(a, b)
}

// orderNodes puts folders first, then files, each by name as people read it.
func orderNodes(a, b *editorNode) int {
	if a.kind != b.kind {
		if a.kind == editorFolder {
			return -1
		}
		return 1
	}
	return readCompare(a.name, b.name)
}

// buildEditorTree builds a repository tree with lazily loaded folders: loaded holds what was read of the folders the
// listing only names (by path); one not read yet is a lazy folder with no children.
func buildEditorTree(listing shared.FileListing, loaded map[string][]shared.FolderEntry) *editorNode {
	root := &editorNode{kind: editorFolder, children: []*editorNode{}}
	folders := map[string]*editorNode{"": root}
	split := func(p string) (string, string) {
		cut := strings.LastIndexByte(p, '/')
		if cut < 0 {
			return "", p
		}
		return p[:cut], p[cut+1:]
	}
	// The folder at a path, made with the ones above it; nil inside a folder the listing only names.
	var folder func(p string, ignored bool) *editorNode
	folder = func(p string, ignored bool) *editorNode {
		if known, ok := folders[p]; ok {
			if known.lazy {
				return nil
			}
			return known
		}
		dir, name := split(p)
		parent := folder(dir, ignored)
		if parent == nil {
			return nil
		}
		node := &editorNode{name: name, path: p, kind: editorFolder, children: []*editorNode{}, ignored: ignored}
		parent.children = append(parent.children, node)
		folders[p] = node
		return node
	}
	file := func(p string, ignored bool) {
		dir, name := split(p)
		// A folder that only holds ignored files is not ignored itself.
		if parent := folder(dir, false); parent != nil {
			parent.children = append(parent.children, &editorNode{name: name, path: p, kind: editorFile, ignored: ignored})
		}
	}
	for _, p := range listing.Files {
		file(p, false)
	}
	for _, p := range listing.Ignored {
		file(p, true)
	}
	// What a folder not listed holds, as far as it was read: every folder inside it is one more to read.
	var fill func(node *editorNode)
	fill = func(node *editorNode) {
		entries, ok := loaded[node.path]
		if !ok {
			return
		}
		node.children = []*editorNode{}
		for _, e := range entries {
			p := node.path + "/" + e.Name
			if e.Kind == "folder" {
				child := &editorNode{name: e.Name, path: p, kind: editorFolder, lazy: true, ignored: node.ignored}
				fill(child)
				node.children = append(node.children, child)
				continue
			}
			node.children = append(node.children, &editorNode{name: e.Name, path: p, kind: editorFile, ignored: node.ignored, special: e.Kind != "file"})
		}
	}
	unlisted := func(p string, ignored bool) {
		if _, ok := folders[p]; ok {
			return
		}
		dir, name := split(p)
		parent := folder(dir, false)
		if parent == nil {
			return
		}
		node := &editorNode{name: name, path: p, kind: editorFolder, lazy: true, ignored: ignored}
		fill(node)
		parent.children = append(parent.children, node)
		folders[p] = node
	}
	for _, p := range listing.Folders {
		unlisted(p, true)
	}
	for _, p := range listing.Repositories {
		unlisted(p, false)
	}
	// Folders with nothing in them (git lists none): there, and empty.
	for _, p := range listing.Empty {
		folder(p, false)
	}
	var sortTree func(n *editorNode)
	sortTree = func(n *editorNode) {
		slices.SortStableFunc(n.children, orderNodes)
		for _, c := range n.children {
			sortTree(c)
		}
	}
	sortTree(root)
	return root
}

// nodeAt finds a node by repository-relative path.
func nodeAt(root *editorNode, path string) *editorNode {
	if path == "" {
		return root
	}
	node := root
	for from := 0; ; {
		cut := strings.IndexByte(path[from:], '/')
		upTo := path
		if cut >= 0 {
			upTo = path[:from+cut]
		}
		var next *editorNode
		if node != nil {
			for _, c := range node.children {
				if c.path == upTo {
					next = c
					break
				}
			}
		}
		node = next
		if node == nil || cut < 0 {
			return node
		}
		from += cut + 1
	}
}

// visibleRows walks the expanded portion of the tree.
func visibleRows(root *editorNode, open map[string]bool) []editorTreeRow {
	var rows []editorTreeRow
	var walk func(n *editorNode, depth int)
	walk = func(n *editorNode, depth int) {
		for _, c := range n.children {
			isOpen := c.kind == editorFolder && open[c.path]
			rows = append(rows, editorTreeRow{node: c, depth: depth, open: isOpen})
			if isOpen {
				walk(c, depth+1)
			}
		}
	}
	if root != nil {
		walk(root, 0)
	}
	return rows
}

// foldersAbove lists the folders needed to reveal a file.
func foldersAbove(path string) []string {
	var out []string
	for i := range len(path) {
		if path[i] == '/' {
			out = append(out, path[:i])
		}
	}
	return out
}

// changeMarks marks changed files and their ancestors.
func changeMarks(status *shared.WorkingStatus) editorChangeMarks {
	m := editorChangeMarks{files: map[string]shared.FileStatusCode{}, folders: map[string]bool{}}
	if status == nil {
		return m
	}
	mark := func(path string, as shared.FileStatusCode) {
		// A file that is gone is not in the tree.
		if as == shared.FileStatusDeleted || m.files[path] == shared.FileStatusConflicted {
			return
		}
		if _, ok := m.files[path]; !ok {
			m.order = append(m.order, path)
		}
		m.files[path] = as
		for _, f := range foldersAbove(path) {
			m.folders[f] = true
		}
	}
	for _, f := range status.Staged {
		mark(f.Path, f.Status)
	}
	for _, f := range status.Unstaged {
		mark(f.Path, f.Status)
	}
	for _, f := range status.Conflicted {
		mark(f.Path, shared.FileStatusConflicted)
	}
	return m
}

// findFiles ranks file names and paths for a query.
// A query with a slash is read against the whole path; a match in the name counts for more than one in the folders, a
// tracked file for more than an ignored one, and a shorter path wins a tie.
func findFiles(listing shared.FileListing, query string, limit int) []editorFoundFile {
	q := strings.TrimSpace(query)
	if q == "" {
		return nil
	}
	whole := strings.Contains(q, "/")
	var found []editorFoundFile
	see := func(path string, ignored bool) {
		penalty := 0
		if ignored {
			penalty = 20_000
		}
		cut := strings.LastIndexByte(path, '/') + 1
		if !whole {
			if hit := fuzzyMatch(q, path[cut:]); hit != nil {
				shift := utf8.RuneCountInString(path[:cut])
				indexes := make([]int, len(hit.indexes))
				for i, x := range hit.indexes {
					indexes[i] = x + shift
				}
				found = append(found, editorFoundFile{path: path, ignored: ignored, indexes: indexes, score: hit.score + 100_000 - penalty})
				return
			}
		}
		if hit := fuzzyMatch(q, path); hit != nil {
			found = append(found, editorFoundFile{path: path, ignored: ignored, indexes: hit.indexes, score: hit.score - penalty})
		}
	}
	for _, p := range listing.Files {
		see(p, false)
	}
	for _, p := range listing.Ignored {
		see(p, true)
	}
	slices.SortStableFunc(found, func(a, b editorFoundFile) int {
		if c := cmp.Compare(b.score, a.score); c != 0 {
			return c
		}
		if c := cmp.Compare(len(a.path), len(b.path)); c != 0 {
			return c
		}
		return strings.Compare(a.path, b.path)
	})
	if len(found) > limit {
		found = found[:limit]
	}
	return found
}

// detectIndent infers indentation from the file's lines.
// With tabs when more lines start with one than with spaces, else with the step most often found between a line and
// the next deeper one; two spaces when the file does not say.
func detectIndent(text string) editorIndent {
	tabs, spaces, previous := 0, 0, 0
	steps := map[int]int{}
	for at, line := 0, 0; at < len(text) && line < 2000; line++ {
		end := strings.IndexByte(text[at:], '\n')
		if end < 0 {
			end = len(text)
		} else {
			end += at
		}
		i := at
		for i < end && text[i] == ' ' {
			i++
		}
		width := i - at
		var first byte
		if i < end {
			first = text[i]
		}
		switch {
		case width == 0 && first == '\t':
			tabs++
			previous = 0
		case first != 0 && first != '\r':
			// A line of text. " * " of a comment block is no indent of its own.
			if width > 0 && first != '*' {
				spaces++
				if step := width - previous; step > 1 && step <= 8 {
					steps[step]++
				}
			}
			if first != '*' {
				previous = width
			}
		}
		at = end + 1
	}
	if tabs > spaces {
		return editorIndent{tabs: true, size: 4}
	}
	size, best := 2, 0
	for _, step := range slices.Sorted(maps.Keys(steps)) {
		if count := steps[step]; count > best {
			size, best = step, count
		}
	}
	if best == 0 {
		size = 2
	}
	return editorIndent{size: size}
}

// lineOfChange returns a one-based editor line or zero for no change.
// The line of the file (its new side) where change number index starts, counting the runs of added and removed lines
// from 0; the first one when index is before it. A change that only removes lines is told by the line after it.
func lineOfChange(hunks []shared.DiffHunk, index int) int {
	seen, first := -1, 0
	for _, h := range hunks {
		inChange := false
		before := max(1, h.NewStart)
		for i, line := range h.Lines {
			if line.Type == shared.DiffLineContext {
				inChange = false
				if line.NewLine != nil {
					before = *line.NewLine + 1
				}
				continue
			}
			if inChange {
				continue
			}
			inChange = true
			seen++
			at := 0
			for j := i; j < len(h.Lines) && h.Lines[j].Type != shared.DiffLineContext; j++ {
				if h.Lines[j].Type == shared.DiffLineAdd && h.Lines[j].NewLine != nil {
					at = *h.Lines[j].NewLine
					break
				}
			}
			if at == 0 {
				at = before
			}
			if first == 0 {
				first = at
			}
			if seen == index {
				return at
			}
		}
	}
	return first
}

// countLabel formats the search result count.
func countLabel(count *editorMatchCount, text string) string {
	if text == "" || count == nil {
		return ""
	}
	if count.total == 0 {
		return "No results"
	}
	total := strconv.Itoa(count.total)
	if count.more {
		total += "+"
	}
	if count.current > 0 {
		return strconv.Itoa(count.current) + " of " + total
	}
	return total
}

// positionLabel formats the cursor and selection.
func positionLabel(line, column, selected, lines int) string {
	at := "Ln " + strconv.Itoa(line) + ", Col " + strconv.Itoa(column)
	if selected > 0 {
		more := ""
		if lines > 1 {
			more = ", " + strconv.Itoa(lines) + " lines"
		}
		return at + " (" + strconv.Itoa(selected) + " selected" + more + ")"
	}
	return at
}

// shownRows combines drafts, files, search hits and naming rows.
// The drafts first (under their heading, with a line after them), then the files; with a query, the drafts whose name
// has those words and the files found by name; while a name is typed for something new, its row is the first of the
// folder it goes in, with what is wrong under it.
func shownRows(input editorTreeInput) []editorShownRow {
	var out []editorShownRow
	q := strings.TrimSpace(input.query)
	words := strings.ToLower(q)
	var drafts []editorShownRow
	for _, d := range input.drafts {
		at := 0
		if q != "" {
			at = strings.Index(strings.ToLower(d.Title), words)
		}
		if at < 0 {
			continue
		}
		var indexes []int
		if q != "" {
			start := utf8.RuneCountInString(strings.ToLower(d.Title)[:at])
			for i := range utf8.RuneCountInString(words) {
				indexes = append(indexes, start+i)
			}
		}
		drafts = append(drafts, editorShownRow{kind: editorRowDraft, draft: d, indexes: indexes})
	}
	if len(drafts) > 0 {
		out = append(out, editorShownRow{kind: editorRowDrafts, count: len(drafts)})
		out = append(out, drafts...)
		out = append(out, editorShownRow{kind: editorRowRule})
	}
	if input.listing == nil || input.root == nil {
		return out
	}
	if q != "" {
		for _, f := range findFiles(*input.listing, q, 200) {
			out = append(out, editorShownRow{kind: editorRowFound, file: f})
		}
		return out
	}
	named := func(depth int) {
		if input.naming == nil {
			return
		}
		out = append(out, editorShownRow{kind: editorRowNaming, depth: depth})
		if input.naming.problem != "" {
			out = append(out, editorShownRow{kind: editorRowProblem, depth: depth, message: input.naming.problem})
		}
	}
	if input.naming != nil && input.naming.dir == "" {
		named(0)
	}
	for _, row := range visibleRows(input.root, input.open) {
		out = append(out, editorShownRow{kind: editorRowNode, row: row})
		if input.naming != nil && input.naming.dir != "" && row.node.kind == editorFolder && row.node.path == input.naming.dir {
			named(row.depth + 1)
		}
	}
	return out
}

// rowID identifies a displayed row.
func rowID(row editorShownRow) string {
	switch row.kind {
	case editorRowNode:
		return row.row.node.path
	case editorRowFound:
		return row.file.path
	case editorRowDraft:
		return draftRowID(row.draft.Path)
	}
	return "//" + string(row.kind)
}

// draftRowID distinguishes a draft from a repository path.
func draftRowID(path string) string { return "//draft:" + path }

// isChosen reports whether a row can be selected.
func isChosen(row *editorShownRow) bool {
	return row != nil && (row.kind == editorRowNode || row.kind == editorRowFound || row.kind == editorRowDraft)
}

// folderFor returns the destination folder and whether creation is allowed.
// Nothing is made in a folder that was not listed (an ignored one, another repository), nor in what was read of it.
func folderFor(row *editorShownRow, root *editorNode) (string, bool) {
	above := func(p string) string { return p[:max(0, strings.LastIndexByte(p, '/'))] }
	if row == nil || row.kind != editorRowNode && row.kind != editorRowFound {
		return "", true
	}
	if row.kind == editorRowFound {
		return above(row.file.path), true
	}
	node := row.row.node
	if node.kind == editorFolder {
		return node.path, !node.lazy
	}
	dir := above(node.path)
	if dir != "" && root != nil {
		if n := nodeAt(root, dir); n != nil && n.lazy {
			return "", false
		}
	}
	return dir, true
}
