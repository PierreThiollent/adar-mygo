package backend

// The stash: saving, applying or popping, dropping, and what a stash holds (src/main/git/write/stash.ts and
// getStashDetails of read/history.ts).

import (
	"fmt"
	"regexp"
	"strings"

	gitrun "github.com/PierreThiollent/adar-mygo/native/internal/git"
	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

var (
	// indexFallbackRe are the failures of git stash apply --index after which the stash is applied without
	// restoring its index.
	indexFallbackRe = regexp.MustCompile(`(?i)Index was not unstashed|would be overwritten by merge|conflicts in index|try without --index`)
	noChangesRe     = regexp.MustCompile(`(?i)no local changes to save`)
	noInitialRe     = regexp.MustCompile(`(?i)do not have the initial commit`)
	treeRe          = regexp.MustCompile(`^[0-9a-f]{40,64}$`)
)

const (
	keptStagingNote = "You have staged changes, so the stash was applied as unstaged changes and your staging was kept."
	noIndexNote     = "The staged part of the stash could not be restored separately, so it was applied as unstaged changes."
)

// stashRef names stash@{index}.
func stashRef(index int) (string, error) {
	if index < 0 {
		return "", invalidArgument(fmt.Sprintf("Invalid stash index: %d", index))
	}
	return fmt.Sprintf("stash@{%d}", index), nil
}

// writeTree is the tree of the index, "" when it cannot be written (unmerged entries).
func (b *Backend) writeTree(repo string) string {
	r, err := b.git(repo, []string{"write-tree"}, gitrun.RunOptions{AllowFailure: true})
	if tree := strings.TrimSpace(r.Stdout); err == nil && r.Code == 0 && treeRe.MatchString(tree) {
		return tree
	}
	return ""
}

// restoreIndex puts the index back to tree when a failed command changed it, leaving the working tree alone.
func (b *Backend) restoreIndex(repo, tree string) error {
	if b.writeTree(repo) == tree {
		return nil
	}
	if _, err := b.git(repo, []string{"read-tree", tree}, gitrun.RunOptions{}); err != nil {
		return err
	}
	// read-tree drops the cached stat data: refreshed so that unchanged files do not look modified.
	_, err := b.git(repo, []string{"update-index", "-q", "--refresh"}, gitrun.RunOptions{AllowFailure: true})
	return err
}

// assertStash refuses a stash that is not there.
func (b *Backend) assertStash(repo, ref string) error {
	r, err := b.git(repo, []string{"rev-parse", "--verify", "--quiet", ref}, gitrun.RunOptions{AllowFailure: true})
	if err != nil {
		return err
	}
	if r.Code != 0 {
		return notFound(ref+" does not exist", "")
	}
	return nil
}

// StashSave stashes the local changes (only opts.Paths when given).
func (b *Backend) StashSave(repo string, opts shared.StashSaveOptions) error {
	var paths []string
	if len(opts.Paths) > 0 {
		var err error
		if paths, err = RepoPaths(repo, opts.Paths); err != nil {
			return err
		}
	}
	message := strings.TrimSpace(opts.Message)
	return exclusive(repo, func() error {
		args := []string{"stash", "push"}
		if opts.IncludeUntracked {
			args = append(args, "--include-untracked")
		}
		if opts.KeepIndex {
			args = append(args, "--keep-index")
		}
		if message != "" {
			args = append(args, "--message="+message)
		}
		var input []byte
		if len(paths) > 0 {
			// git stash uses magic pathspecs itself (":/"), which GIT_LITERAL_PATHSPECS breaks: each path is
			// marked literal with the :(literal) magic instead.
			args = append(args, "--pathspec-from-file=-", "--pathspec-file-nul")
			marked := make([]string, len(paths))
			for i, p := range paths {
				marked[i] = ":(literal)" + p
			}
			input = []byte(strings.Join(marked, "\x00"))
		}
		r, err := b.git(repo, args, gitrun.RunOptions{AllowFailure: true, Input: input})
		if err != nil {
			return err
		}
		out := combinedOutput(r)
		switch {
		case noChangesRe.MatchString(out):
			return invalidArgument("No local changes to stash")
		case noInitialRe.MatchString(out):
			return invalidArgument("Cannot stash before the first commit")
		case r.Code != 0:
			return gitrun.GitError(gitrun.CommandDisplay(args), r)
		}
		return nil
	})
}

// StashApply applies stash@{index}, or pops it. With RestoreIndex it puts back what was staged as it was, unless
// that cannot be done: then the stash is applied as unstaged changes, and the result says so.
func (b *Backend) StashApply(repo string, index int, opts shared.StashApplyOptions) (shared.OperationResult, error) {
	ref, err := stashRef(index)
	if err != nil {
		return shared.OperationResult{}, err
	}
	var out shared.OperationResult
	err = exclusive(repo, func() error {
		if err := b.assertStash(repo, ref); err != nil {
			return err
		}
		verb := "apply"
		if opts.Pop {
			verb = "pop"
		}
		plain := []string{"stash", verb, ref}
		applyPlain := func(note ...string) error {
			r, err := b.git(repo, plain, gitrun.RunOptions{AllowFailure: true})
			if err == nil {
				out, err = b.finishOperation(repo, plain, r, nil, note...)
			}
			return err
		}
		if !opts.RestoreIndex {
			return applyPlain()
		}
		// git stash apply --index resets the index to HEAD before merging the stash and does not put it back
		// when that merge fails ("Index was not unstashed"): the user's staging would be lost and the stash not
		// applied. Their staging is kept and the stash applied as unstaged changes instead.
		if b.hasStagedChanges(repo) {
			return applyPlain(keptStagingNote)
		}
		// For the other failures of --index: the index is kept aside, and put back before applying without it.
		saved := b.writeTree(repo)
		args := []string{"stash", verb, "--index", ref}
		r, err := b.git(repo, args, gitrun.RunOptions{AllowFailure: true})
		if err != nil {
			return err
		}
		if r.Code != 0 && indexFallbackRe.MatchString(combinedOutput(r)) && len(b.conflictedPaths(repo)) == 0 {
			if saved != "" {
				if err := b.restoreIndex(repo, saved); err != nil {
					return err
				}
			}
			return applyPlain(noIndexNote)
		}
		out, err = b.finishOperation(repo, args, r, nil)
		return err
	})
	return out, err
}

// StashDrop deletes stash@{index}.
func (b *Backend) StashDrop(repo string, index int) error {
	ref, err := stashRef(index)
	if err != nil {
		return err
	}
	return exclusive(repo, func() error {
		if err := b.assertStash(repo, ref); err != nil {
			return err
		}
		_, err := b.git(repo, []string{"stash", "drop", "-q", ref}, gitrun.RunOptions{})
		return err
	})
}

// StashDetails reads a stash as a commit: the files it changed against its base, and the untracked files a stash
// made with -u keeps in its third parent.
func (b *Backend) StashDetails(repo string, index int) (shared.CommitDetails, error) {
	if _, err := b.assertRepo(repo); err != nil {
		return shared.CommitDetails{}, err
	}
	ref, err := stashRef(index)
	if err != nil {
		return shared.CommitDetails{}, err
	}
	commit, ok := b.showCommit(repo, ref)
	if !ok {
		return shared.CommitDetails{}, notFound(ref+" does not exist", "")
	}
	files := []shared.FileChange{}
	if len(commit.Parents) > 0 {
		r, err := b.git(repo, []string{"diff", "--no-ext-diff", "--no-textconv", "-M", "--raw", "--numstat", "-z", commit.Parents[0], commit.SHA, "--"}, gitrun.RunOptions{})
		if err != nil {
			return shared.CommitDetails{}, err
		}
		files = append(files, gitrun.ParseRawNumstatZ(r.Stdout)...)
	}
	if len(commit.Parents) > 2 {
		r, err := b.git(repo, []string{"diff-tree", "-r", "--root", "--no-commit-id", "-z", "--numstat", commit.Parents[2], "--"}, gitrun.RunOptions{})
		if err != nil {
			return shared.CommitDetails{}, err
		}
		tracked := map[string]bool{}
		for _, f := range files {
			tracked[f.Path] = true
		}
		for _, n := range gitrun.ParseNumstatZ(r.Stdout) {
			if tracked[n.Path] {
				continue
			}
			fc := shared.FileChange{Path: n.Path, Status: shared.FileStatusUntracked, Binary: n.Binary}
			if !n.Binary {
				a, d := n.Additions, n.Deletions
				fc.Additions, fc.Deletions = &a, &d
			}
			files = append(files, fc)
		}
	}
	adds, dels := gitrun.Totals(files)
	return shared.CommitDetails{Commit: commit, Files: files, Additions: adds, Deletions: dels}, nil
}
