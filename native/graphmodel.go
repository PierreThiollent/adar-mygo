package main

// The commit graph's view model, pure: display rows (WIP and stash rows laid over the lane layout), ref pills, WIP
// counters, selection keys, keyboard navigation, ancestry and the commits in no branch.

import "github.com/PierreThiollent/adar-mygo/native/internal/shared"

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
	// not ported
	return displayModel{}
}

// branchTipColors is the colour of the commit each branch (local or remote) points at, for the tips in the graph:
// the left panel draws its branch dots in these colours.
func branchTipColors(rows []*displayRow, refs *shared.RefsResult) map[string]int {
	// not ported
	return nil
}

// lanesInRange is how many lanes drawing rows from..to (inclusive, clamped) needs: the highest lane any of them
// touches, plus one; 0 for an empty range.
func lanesInRange(rows []*displayRow, from, to int) int {
	// not ported
	return 0
}

// selectionKey is the key of the row a selection is on, "" for none.
func selectionKey(sel selection) string {
	// not ported
	return ""
}

// rowSelection is the selection of a row.
func rowSelection(row *displayRow) selection {
	// not ported
	return selection{}
}

// findSelectionIndex is the row of a selection, looking abbreviated shas up by prefix; -1 when not shown.
func findSelectionIndex(m displayModel, sel selection) int {
	// not ported
	return -1
}

// navigate is the row a navigation key moves to; ok is false for another key or nothing to move through.
func navigate(current int, key string, count, pageRows int) (row int, ok bool) {
	// not ported
	return 0, false
}

// nearestCommitRow is the first commit row from from on, stepping by dir (1 or -1), for Shift+Arrow ranges; -1
// when none.
func nearestCommitRow(rows []*displayRow, from, dir int) int {
	// not ported
	return -1
}

// isAncestor reports whether ancestor is descendant or one of its ancestors, through the loaded commits.
func isAncestor(commits []shared.Commit, ancestor, descendant string) bool {
	// not ported
	return false
}

// oldestFirst is the commits of shas, oldest first.
func oldestFirst(commits []shared.Commit, shas []string) []shared.Commit {
	// not ported
	return nil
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
	// not ported
	return false
}

// wipCounts counts the WIP row's files by kind: a file staged and changed again counts once.
func wipCounts(status *shared.WorkingStatus) wipTally {
	// not ported
	return wipTally{}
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
	// not ported
	return nil
}

// localBranchesIn is the local branches of a commit's pills.
func localBranchesIn(pills []pill) []shared.Ref {
	// not ported
	return nil
}

// pillTitle is a pill's tooltip.
func pillTitle(p pill) string {
	// not ported
	return ""
}

// pillText is a pill's words on one line (the labels of the "+N" badge).
func pillText(p pill) string {
	// not ported
	return ""
}

// looseCommits is the commits of the graph no branch, remote branch or tag holds: only a detached HEAD keeps them,
// this repository's or another worktree's. Their lines are dashed and their rows faded. One pass: the log lists
// every child before its parents, so a commit is held when a ref points at it or a held commit has it as a parent.
func looseCommits(commits []shared.Commit, refs *shared.RefsResult) map[string]bool {
	// not ported
	return nil
}

// looseFrom counts the loose commits head alone keeps: those it reaches that the other heads do not.
func looseFrom(commits []shared.Commit, loose map[string]bool, head string, otherHeads ...string) int {
	// not ported
	return 0
}

// highlightRanges is where query appears in text, case-insensitively, as [start, end) byte ranges.
func highlightRanges(text, query string) [][2]int {
	// not ported
	return nil
}
