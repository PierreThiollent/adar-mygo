package backend

import (
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	gitrun "github.com/PierreThiollent/adar-mygo/native/internal/git"
)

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
	var list []ListedWorktree
	out = strings.ReplaceAll(strings.ReplaceAll(out, "\r\n", "\n"), "\r", "\n")
	for _, block := range blankLines.Split(out, -1) {
		lines := slices.DeleteFunc(strings.Split(block, "\n"), func(l string) bool { return l == "" })
		if len(lines) == 0 || !strings.HasPrefix(lines[0], "worktree ") {
			continue
		}
		w := ListedWorktree{Path: strings.TrimPrefix(lines[0], "worktree ")}
		for _, line := range lines[1:] {
			switch {
			case strings.HasPrefix(line, "HEAD "):
				w.SHA = strings.TrimSpace(line[len("HEAD "):])
			case strings.HasPrefix(line, "branch refs/heads/"):
				w.Branch = strings.TrimPrefix(line, "branch refs/heads/")
			case line == "bare":
				w.Bare = true
			case line == "locked" || strings.HasPrefix(line, "locked "):
				w.Locked = true
			case line == "prunable" || strings.HasPrefix(line, "prunable "):
				w.Prunable = true
			}
		}
		list = append(list, w)
	}
	return list
}

var blankLines = regexp.MustCompile(`\n\n+`)

// listWorktrees are the repository's worktrees, with paths as this system names them.
func (b *Backend) listWorktrees(repo string) []ListedWorktree {
	r, err := b.git(repo, []string{"worktree", "list", "--porcelain"}, gitrun.RunOptions{AllowFailure: true})
	if err != nil || r.Code != 0 {
		return nil
	}
	list := ParseWorktreeList(r.Stdout)
	for i := range list {
		list[i].Path = nativePath(repo, list[i].Path)
	}
	return list
}

// otherWorktreeBranches are the branches checked out in a worktree other than repo's, by name → that worktree's
// path.
func (b *Backend) otherWorktreeBranches(repo string) map[string]string {
	out := map[string]string{}
	list := b.listWorktrees(repo)
	if len(list) < 2 {
		return out
	}
	real := func(p string) string {
		if r, err := filepath.EvalSymlinks(p); err == nil {
			return r
		}
		abs, _ := filepath.Abs(p) // Abs fails only without a working directory
		return abs
	}
	here := real(repo)
	for _, w := range list {
		if !w.Bare && w.Branch != "" && real(w.Path) != here {
			out[w.Branch] = w.Path
		}
	}
	return out
}
