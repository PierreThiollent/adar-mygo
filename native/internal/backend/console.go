package backend

import (
	gitrun "github.com/PierreThiollent/adar-mygo/native/internal/git"
	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
	"time"
)

// RunGit runs an explicit console command without interpreting shell syntax.
func (b *Backend) RunGit(repo string, args []string) (shared.GitCommandResult, error) {
	var result shared.GitCommandResult
	if _, e := b.assertRepo(repo); e != nil {
		return result, e
	}
	if len(args) > 0 && args[0] == "git" {
		args = args[1:]
	}
	if len(args) == 0 {
		return result, invalidArgument("Enter a git command")
	}
	err := exclusive(repo, func() error {
		r, e := b.gitNetwork(repo, args, "", gitrun.RunOptions{AllowFailure: true, Timeout: 2 * time.Minute, MaxBuffer: 10 << 20})
		result = shared.GitCommandResult{Stdout: r.Stdout, Stderr: r.Stderr, Code: r.Code}
		if r.Truncated {
			result.Stderr += "\n[output truncated after 10 MB]"
		}
		if codeOf(e) == shared.CodeCancelled && r.Code != 0 {
			return nil
		}
		return e
	})
	return result, err
}
