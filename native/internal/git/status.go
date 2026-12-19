package git

// ParseGitVersion reads git --version's output.
func ParseGitVersion(out string) string {
	// not ported
	return ""
}

// WorktreeSignature sums up a worktree's status, changing on every edit, also of files already modified, and not
// for ignored ones; ok is false when dir is not a repository.
func WorktreeSignature(dir string) (string, bool) {
	// not ported
	return "", false
}

// IgnoredPaths says which of paths git ignores in repo.
func IgnoredPaths(repo string, paths []string) map[string]bool {
	// not ported
	return nil
}
