package backend

// InteractiveRebaseMarker is the file, in the worktree's git dir, that marks a rebase started by Adar's
// interactive rebase; removed once no rebase is in progress any more.
const InteractiveRebaseMarker = "adar-interactive-rebase"

// RepoKey is a short, stable key of a repository's path, for the names of its scratch files.
func RepoKey(dir string) string {
	// not ported
	return ""
}

// TmpDir is the backend's private scratch folder (todo lists, messages…).
func (b *Backend) TmpDir() string {
	// not ported
	return ""
}
