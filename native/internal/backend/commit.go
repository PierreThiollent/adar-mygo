package backend

import (
	"io"
	"os"
	"strings"

	gitrun "github.com/PierreThiollent/adar-mygo/native/internal/git"
	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// Commit records the index and reads the new HEAD under the same repository lock.
func (b *Backend) Commit(repo string, opts shared.CommitOptions) (string, error) {
	if strings.TrimSpace(opts.Message) == "" {
		return "", invalidArgument("Commit message is required")
	}
	// Keep #issue lines: Git's comment stripping is for editor templates.
	args := []string{"commit", "-F", "-", "--cleanup=whitespace"}
	if opts.Amend {
		args = append(args, "--amend")
	}
	if opts.AllowEmpty {
		args = append(args, "--allow-empty")
	}
	if opts.NoVerify {
		args = append(args, "--no-verify")
	}
	if opts.Signoff {
		args = append(args, "--signoff")
	}
	var sha string
	err := b.changeWorktree(repo, func() error {
		r, err := b.git(repo, args, gitrun.RunOptions{Input: []byte(opts.Message), AllowFailure: true})
		if err != nil {
			return err
		}
		if r.Code != 0 {
			out := strings.ToLower(r.Stdout + "\n" + r.Stderr)
			switch {
			case strings.Contains(out, "nothing to commit"), strings.Contains(out, "nothing added to commit"), strings.Contains(out, "no changes added to commit"):
				return invalidArgument("Nothing staged to commit")
			case strings.Contains(out, "you have nothing to amend"):
				return invalidArgument("Nothing to amend: this branch has no commits yet")
			}
			failure := gitrun.GitError(gitrun.CommandDisplay(args), r)
			if strings.Contains(out, "unmerged files") {
				failure.Code = shared.CodeConflict
			}
			return failure
		}
		head, err := b.git(repo, []string{"rev-parse", "HEAD"}, gitrun.RunOptions{})
		if err == nil {
			sha = strings.TrimSpace(head.Stdout)
		}
		return err
	})
	return sha, err
}

// HeadMessage returns the full message for amend, or an empty string on an unborn branch.
func (b *Backend) HeadMessage(repo string) (string, error) {
	if _, err := b.assertRepo(repo); err != nil {
		return "", err
	}
	r, err := b.git(repo, []string{"log", "-1", "--no-show-signature", "--no-color", "--format=%B", "HEAD", "--"}, gitrun.RunOptions{AllowFailure: true})
	if err != nil || r.Code != 0 {
		return "", err
	}
	return strings.TrimRight(r.Stdout, "\r\n"), nil
}

// MergeMessage reads Git's prepared message from this worktree's own Git directory.
func (b *Backend) MergeMessage(repo string) (string, error) {
	dir, err := b.assertRepo(repo)
	if err != nil {
		return "", err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return "", nil
	}
	defer root.Close()
	const name = "MERGE_MSG"
	info, err := root.Lstat(name)
	if err != nil {
		return "", nil
	}
	f, err := openRegular(root, name, info, os.O_RDONLY)
	if err != nil {
		return "", nil
	}
	defer f.Close()
	raw, err := io.ReadAll(f)
	if err != nil {
		return "", nil
	}
	var lines []string
	for line := range strings.SplitSeq(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n") {
		if !strings.HasPrefix(line, "#") {
			lines = append(lines, line)
		}
	}
	return strings.TrimSpace(strings.Join(lines, "\n")), nil
}
