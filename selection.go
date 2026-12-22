package main

// selectionKind tells what is selected in a repository tab.
type selectionKind uint8

// The kinds of selection; the zero value selects nothing.
const (
	_ selectionKind = iota
	// selectWip is the WIP node: the working tree's changes.
	selectWip
	selectCommit
	selectStash
	// selectPull is a pull request (left panel, branch chip or toolbar).
	selectPull
)

// selection is what is selected in a repository tab.
type selection struct {
	Kind selectionKind
	// SHA is the commit's or the stash's.
	SHA string
	// Index is the stash's (0 for stash@{0}).
	Index int
	// Number is the pull request's.
	Number int
}
