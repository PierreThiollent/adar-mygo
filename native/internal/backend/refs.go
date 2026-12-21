package backend

import (
	"regexp"
	"strconv"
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
	b.linkedRefs(repo, &result)
	if stashes.Code == 0 {
		result.Stashes = gitrun.ParseStashList(stashes.Stdout)
	}
	return result, nil
}

// cleanupFormat is one line per ref: refname, sha, upstream, committer date, subject.
const cleanupFormat = "%(refname)%00%(objectname)%00%(upstream)%00%(committerdate:unix)%00%(subject)"

var remoteNameRe = regexp.MustCompile(`^[^\s\\:~^?*[]{1,100}$`)

// isRemoteName tells a remote's name git cannot take for an option or a range.
func isRemoteName(name string) bool {
	return remoteNameRe.MatchString(name) && !strings.HasPrefix(name, "-") && !strings.Contains(name, "..")
}

// ownCommits counts the commits only the local branch name has: reachable from it and from no other local
// branch and no remote branch, so that deleting it loses them; ok is false when git could not say.
func (b *Backend) ownCommits(repo, name string) (n int, ok bool) {
	if !shared.IsSafeBranchName(name) {
		return 0, false
	}
	// --exclude only applies to the --branches after it: every remote branch counts, the branch's upstream too.
	r, err := b.git(repo, []string{"rev-list", "--count", "refs/heads/" + name, "--not", "--exclude=" + name, "--branches", "--remotes"}, gitrun.RunOptions{AllowFailure: true})
	if err != nil || r.Code != 0 {
		return 0, false
	}
	n, err = strconv.Atoi(strings.TrimSpace(r.Stdout))
	return n, err == nil && n >= 0
}

// BranchOwnCommits counts the commits only the local branch name has, here and on the remotes.
func (b *Backend) BranchOwnCommits(repo, name string) (int, error) {
	if _, err := b.assertRepo(repo); err != nil {
		return 0, err
	}
	if !shared.IsSafeBranchName(name) {
		return 0, invalidArgument("Invalid branch name")
	}
	n, ok := b.ownCommits(repo, name)
	if !ok {
		return 0, notFound("Could not count the commits of "+name, "")
	}
	return n, nil
}

// BranchCleanup returns what "Clean up branches" compares: every local branch and every branch of the remote,
// each said merged when its commits are in the base branch (here or on the remote).
func (b *Backend) BranchCleanup(repo string, opts shared.BranchCleanupOptions) (shared.BranchCleanupInfo, error) {
	if _, err := b.assertRepo(repo); err != nil {
		return shared.BranchCleanupInfo{}, err
	}
	base := opts.Base
	if !shared.IsSafeBranchName(base) {
		return shared.BranchCleanupInfo{}, invalidArgument("Invalid base branch")
	}
	remote := ""
	if opts.Remote != nil {
		remote = *opts.Remote
		if !isRemoteName(remote) {
			return shared.BranchCleanupInfo{}, invalidArgument("Invalid remote")
		}
	}
	args := []string{"for-each-ref", "--format=" + cleanupFormat, "refs/heads", "refs/remotes"}
	list, err := b.git(repo, args, gitrun.RunOptions{AllowFailure: true})
	if err != nil {
		return shared.BranchCleanupInfo{}, err
	}
	if list.Code != 0 {
		return shared.BranchCleanupInfo{}, gitrun.GitError("for-each-ref", list)
	}
	type row struct {
		ref, sha, upstream, subject string
		date                        int64
	}
	var rows []row
	known := map[string]bool{}
	for line := range strings.SplitSeq(list.Stdout, "\n") {
		if line == "" {
			continue
		}
		f := strings.SplitN(line, "\x00", 5)
		for len(f) < 5 {
			f = append(f, "")
		}
		date, _ := strconv.ParseInt(f[3], 10, 64) // a ref without a date sorts as the oldest
		rows = append(rows, row{ref: f[0], sha: f[1], upstream: f[2], date: date, subject: f[4]})
		known[f[0]] = true
	}
	baseRefs := []string{}
	for _, ref := range []string{"refs/heads/" + base, "refs/remotes/" + remote + "/" + base} {
		if (remote != "" || strings.HasPrefix(ref, "refs/heads/")) && known[ref] {
			baseRefs = append(baseRefs, ref)
		}
	}
	// Everything already in the base branch, here or on the remote.
	merged := map[string]bool{}
	for _, ref := range baseRefs {
		args := []string{"for-each-ref", "--format=%(refname)", "--merged=" + ref, "refs/heads"}
		if remote != "" {
			args = append(args, "refs/remotes/"+remote)
		}
		if r, err := b.git(repo, args, gitrun.RunOptions{AllowFailure: true}); err == nil && r.Code == 0 {
			for name := range strings.SplitSeq(r.Stdout, "\n") {
				if name != "" {
					merged[name] = true
				}
			}
		}
	}
	headRef := ""
	if r, err := b.git(repo, []string{"symbolic-ref", "--quiet", "HEAD"}, gitrun.RunOptions{AllowFailure: true}); err == nil && r.Code == 0 {
		headRef = strings.TrimSpace(r.Stdout)
	}
	elsewhere := b.otherWorktreeBranches(repo)
	short := func(ref string) string {
		return strings.TrimPrefix(strings.TrimPrefix(ref, "refs/heads/"), "refs/remotes/")
	}

	info := shared.BranchCleanupInfo{Base: base, BaseRefs: baseRefs, Local: []shared.LocalCleanupBranch{}, Remote: []shared.CleanupBranch{}}
	if remote != "" {
		info.RemoteName = &remote
	}
	for _, r := range rows {
		name, ok := strings.CutPrefix(r.ref, "refs/heads/")
		if !ok {
			continue
		}
		gone := r.upstream != "" && (strings.HasPrefix(r.upstream, "refs/heads/") || strings.HasPrefix(r.upstream, "refs/remotes/")) && !known[r.upstream]
		l := shared.LocalCleanupBranch{
			CleanupBranch: shared.CleanupBranch{Name: name, SHA: r.sha, Merged: merged[r.ref], Subject: r.subject, Date: shared.UnixSeconds(r.date)},
			UpstreamGone:  gone,
			IsHead:        r.ref == headRef,
		}
		// Commits only this branch has: everything else (other branches, remote branches) excluded.
		if gone && !l.Merged {
			l.Unique, _ = b.ownCommits(repo, name) // 0 when git cannot say
		}
		if r.upstream != "" {
			up := short(r.upstream)
			l.Upstream = &up
		}
		if p, ok := elsewhere[name]; ok {
			l.Worktree = &p
		}
		info.Local = append(info.Local, l)
	}
	if remote != "" {
		prefix := "refs/remotes/" + remote + "/"
		for _, r := range rows {
			name, ok := strings.CutPrefix(r.ref, prefix)
			if !ok || name == "HEAD" {
				continue
			}
			info.Remote = append(info.Remote, shared.CleanupBranch{Name: name, SHA: r.sha, Merged: merged[r.ref], Subject: r.subject, Date: shared.UnixSeconds(r.date)})
		}
	}
	return info, nil
}
