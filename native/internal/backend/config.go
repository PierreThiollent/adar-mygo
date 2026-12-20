package backend

// The repository's and the user's git configuration (src/main/git/write/config.ts): the author's identity, and
// the branches Clean up branches never offers.

import (
	"os"
	"regexp"
	"slices"
	"strings"

	gitrun "github.com/PierreThiollent/adar-mygo/native/internal/git"
	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// lineArg checks a one-line value and trims it (what names it in the error).
func lineArg(v, what string) (string, error) {
	if strings.TrimSpace(v) == "" {
		return "", invalidArgument("Missing " + what)
	}
	if strings.ContainsFunc(v, func(r rune) bool { return r < 0x20 || r == 0x7f }) {
		return "", invalidArgument("Invalid " + what + ": must be a single line")
	}
	return strings.TrimSpace(v), nil
}

// SetIdentity sets the name and email of the commits made in repo (local), or of every repository (global);
// repo "" sets the global identity of the git Adar runs.
func (b *Backend) SetIdentity(repo, name, email string, scope shared.IdentityScope) error {
	n, err := lineArg(name, "name")
	if err != nil {
		return err
	}
	e, err := lineArg(email, "email")
	if err != nil {
		return err
	}
	switch {
	case strings.ContainsAny(n, "<>"):
		return invalidArgument(`The name must not contain "<" or ">"`)
	case strings.ContainsFunc(e, func(r rune) bool { return r == '<' || r == '>' || r == ' ' || r == '\t' }):
		return invalidArgument(`The email must not contain spaces, "<" or ">"`)
	case scope != shared.ScopeLocal && scope != shared.ScopeGlobal:
		return invalidArgument("Invalid scope")
	}
	set := func(dir, where string) error {
		for _, kv := range [][2]string{{"user.name", n}, {"user.email", e}} {
			if _, err := b.git(dir, []string{"config", where, "--", kv[0], kv[1]}, gitrun.RunOptions{}); err != nil {
				return err
			}
		}
		return nil
	}
	if repo == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		return set(home, "--global")
	}
	if _, err := b.assertRepo(repo); err != nil {
		return err
	}
	if scope == shared.ScopeGlobal {
		// Run in the repository: one inside WSL has the distribution's global config.
		return set(repo, "--global")
	}
	return exclusive(repo, func() error { return set(repo, "--local") })
}

// KeepBranch adds a branch name or pattern to the repository's branches never cleaned up, or takes it out. The
// list is in the repository's own config, which its worktrees share.
func (b *Backend) KeepBranch(repo, name string, keep bool) error {
	if !shared.IsKeepPattern(name) {
		return invalidArgument("Use a branch name, or a pattern such as env/*")
	}
	if _, err := b.assertRepo(repo); err != nil {
		return err
	}
	return exclusive(repo, func() error {
		kept := b.keptBranches(repo)
		switch {
		case keep && !slices.Contains(kept, name):
			_, err := b.git(repo, []string{"config", "--local", "--add", "--", keepBranchKey, name}, gitrun.RunOptions{})
			return err
		case !keep && slices.Contains(kept, name):
			// The value is a regular expression to git: match this one exactly.
			_, err := b.git(repo, []string{"config", "--local", "--unset-all", "--", keepBranchKey, "^" + regexp.QuoteMeta(name) + "$"}, gitrun.RunOptions{})
			return err
		}
		return nil
	})
}
