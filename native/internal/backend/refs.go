package backend

import (
	"strings"
	"sync"

	gitrun "github.com/PierreThiollent/adar-mygo/native/internal/git"
	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// Refs lists a repository's branches (with their upstream's ahead and behind), remote branches, tags, stashes and
// HEAD (src/main/git/read/refs.ts). Ahead and behind come from %(upstream:track), one walk per branch; the batched
// walk of git 2.41, submodules and other worktrees' HEADs come with their features.
func (b *Backend) Refs(repo string) (shared.RefsResult, error) {
	if _, err := b.assertRepo(repo); err != nil {
		return shared.RefsResult{}, err
	}
	refArgs := []string{"for-each-ref", "--format=" + gitrun.ForEachRefFormat, "refs/heads", "refs/remotes", "refs/tags"}
	var (
		refs, remotes, stashes gitrun.Result
		refsErr                error
		head                   shared.HeadInfo
		wg                     sync.WaitGroup
	)
	wg.Add(4)
	go func() {
		defer wg.Done()
		refs, refsErr = b.git(repo, refArgs, gitrun.RunOptions{AllowFailure: true})
	}()
	go func() {
		defer wg.Done()
		remotes, _ = b.git(repo, []string{"remote"}, gitrun.RunOptions{AllowFailure: true})
	}()
	go func() {
		defer wg.Done()
		stashes, _ = b.git(repo, []string{"stash", "list", "--format=" + gitrun.StashFormat}, gitrun.RunOptions{AllowFailure: true})
	}()
	go func() { defer wg.Done(); head = b.readHead(repo) }()
	wg.Wait()
	if refsErr != nil {
		return shared.RefsResult{}, refsErr
	}
	if refs.Code != 0 {
		return shared.RefsResult{}, gitrun.GitError(gitrun.CommandDisplay(refArgs), refs)
	}
	var remoteNames []string
	if remotes.Code == 0 {
		for _, l := range strings.Split(remotes.Stdout, "\n") {
			if l = strings.TrimSpace(l); l != "" {
				remoteNames = append(remoteNames, l)
			}
		}
	}
	parsed := gitrun.ParseForEachRef(refs.Stdout, remoteNames)
	result := shared.RefsResult{
		Head:       head,
		Branches:   gitrun.SortBranches(parsed.Branches),
		Remotes:    gitrun.SortByName(parsed.Remotes),
		Tags:       gitrun.SortByName(parsed.Tags),
		Stashes:    []shared.Stash{},
		Submodules: []shared.Submodule{},
	}
	if stashes.Code == 0 {
		result.Stashes = gitrun.ParseStashList(stashes.Stdout)
	}
	return result, nil
}
