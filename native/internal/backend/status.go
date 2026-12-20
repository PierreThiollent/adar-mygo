package backend

import (
	"strings"

	gitrun "github.com/PierreThiollent/adar-mygo/native/internal/git"
	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// Status reads the index and worktree without refreshing the index on disk.
// A refresh would trigger another read through the file watcher.
func (b *Backend) Status(repo string) (shared.WorkingStatus, error) {
	if _, err := b.assertRepo(repo); err != nil {
		return shared.WorkingStatus{}, err
	}
	args := []string{"status", "--porcelain=v2", "--branch", "-z", "--untracked-files=all"}
	r, err := b.git(repo, args, gitrun.RunOptions{Env: map[string]string{"GIT_OPTIONAL_LOCKS": "0"}})
	if err != nil {
		if strings.Contains(strings.ToLower(r.Stderr), "must be run in a work tree") {
			return gitrun.ParseStatusV2(""), nil
		}
		return shared.WorkingStatus{}, err
	}
	return gitrun.ParseStatusV2(r.Stdout), nil
}
