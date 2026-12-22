package main

// What a tab shows has to exist: a commit empties the working tree, a rebase replaces the commit selected, a stash is
// popped, in Adar or elsewhere. Each reading of a repository then moves the panels off what is gone, to the last commit.

import (
	"slices"

	"github.com/PierreThiollent/adar-mygo/internal/shared"
)

// shown is what a tab knew of its repository before it was read again.
type shown struct {
	status  shared.WorkingStatus
	commits []shared.Commit
	// scope is which branches the graph showed: a commit hidden with its branch is not gone.
	scope string
}

// shownIn is what a repository's tab knows now.
func (a *app) shownIn(repo string) shown {
	return shown{status: a.status.Peek()[repo], commits: a.logs.Peek()[repo], scope: a.graphScope[repo]}
}

// settle moves a repository's tab off what is gone since before.
func (a *app) settle(repo string, before shown) {
	a.followDiff(repo)
	if a.conflictOpen.Peek()[repo] != "" && a.repoStateOf(repo) == shared.RepoOperationStateNone && len(a.status.Peek()[repo].Conflicted) == 0 {
		a.closeConflict(repo)
	}
	switch sel := a.selected.Peek()[repo]; sel.Kind {
	case selectWip:
		// With nothing to commit before either, the user came to the panel on purpose, to amend a commit.
		now := a.status.Peek()[repo]
		if hasWorkingChanges(&before.status) && !hasWorkingChanges(&now) && a.repoStateOf(repo) != shared.RepoOperationStateMerge {
			a.selectHead(repo)
		}
	case selectCommit:
		if before.scope == a.graphScope[repo] && commitGone(before.commits, a.logs.Peek()[repo], sel.SHA, a.more[repo]) {
			a.closeDiffOf(repo, func(t shared.DiffTarget) bool { return t.Kind == shared.DiffCommit && t.SHA == sel.SHA })
			a.selectHead(repo)
		}
	case selectStash:
		refs, ok := a.refs.Peek()[repo]
		if !ok {
			return
		}
		i := slices.IndexFunc(refs.Stashes, func(st shared.Stash) bool { return st.SHA == sel.SHA })
		if i < 0 {
			a.closeDiffOf(repo, func(t shared.DiffTarget) bool { return t.Kind == shared.DiffStash })
			a.selectHead(repo)
		} else if at := refs.Stashes[i].Index; at != sel.Index {
			// Another stash came or went before it.
			a.selectRow(repo, selection{Kind: selectStash, Index: at, SHA: sel.SHA})
		}
	}
}

// selectHead selects the commit checked out.
func (a *app) selectHead(repo string) {
	if head := a.refs.Peek()[repo].Head.SHA; head != nil {
		a.selectRow(repo, selection{Kind: selectCommit, SHA: *head})
		return
	}
	a.selectRow(repo, selection{})
}

// closeDiffOf closes the diff in the centre when it is one of those meant.
func (a *app) closeDiffOf(repo string, meant func(shared.DiffTarget) bool) {
	if t := a.center.Peek()[repo]; t != nil && meant(*t) {
		a.closeDiff(repo)
	}
}

// commitGone tells whether sha was among the commits loaded and is no more. While there are more to load, new commits
// push the oldest loaded ones off the end: those still exist.
func commitGone(before, now []shared.Commit, sha string, more bool) bool {
	at := func(list []shared.Commit, sha string) int {
		return slices.IndexFunc(list, func(c shared.Commit) bool { return c.SHA == sha })
	}
	was := at(before, sha)
	if was < 0 || len(now) == 0 || at(now, sha) >= 0 {
		return false
	}
	return !more || was+max(at(now, before[0].SHA), 1) < len(now)
}
