package backend

// ListedWorktree is a worktree as git worktree list --porcelain lists it.
type ListedWorktree struct {
	Path string
	// SHA is "" when unknown.
	SHA string
	// Branch is the short branch name, "" when detached (or bare).
	Branch   string
	Bare     bool
	Locked   bool
	Prunable bool
}

// ParseWorktreeList reads git worktree list --porcelain: blocks of "key value" lines separated by blank lines.
func ParseWorktreeList(out string) []ListedWorktree {
	// not ported
	return nil
}
