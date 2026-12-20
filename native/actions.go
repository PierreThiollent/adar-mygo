package main

// The user-level actions the menus run (src/renderer/src/actions): those of later features say so until they
// are ported.

import (
	"maps"
	"path/filepath"
	"slices"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// The app runs the graph's and the left panel's menus.
var (
	_ graphActions   = (*app)(nil)
	_ sidebarActions = (*app)(nil)
)

// sidebarMenus are the left panel's menus over the app's tabs.
func (a *app) sidebarMenus() sidebarMenus { return sidebarMenus{Tab: a.repoTab, Actions: a} }

// menuContext is what the left panel's menus read of a repository.
func (a *app) menuContext(repo string) sidebarMenuContext {
	c := sidebarMenuContext{repo: repo, refs: a.refs.Peek()[repo], hidden: a.hidden.Peek()[repo], soloRef: a.solo.Peek()[repo]}
	if tab := a.repoTab(repo); tab != nil && tab.Info != nil {
		c.remotes = tab.Info.Remotes
	}
	return c
}

// ShowInFolder shows a file in the file manager.
func (a *app) ShowInFolder(path string) { a.showInFolder(path) }

// OpenSubmodule opens a submodule in a tab of its own.
func (a *app) OpenSubmodule(repo, path string) {
	a.openRepo(filepath.Join(repo, filepath.FromSlash(path)))
}

// graphMenus are the graph's menus over the app's tabs.
func (a *app) graphMenus() graphMenus {
	return graphMenus{
		Tab:      a.repoTab,
		Actions:  a,
		Settings: a.settings.Peek,
		Update:   a.update,
		Refresh:  a.loadRefs,
	}
}

// repoTab is what the menus read of an open repository, nil when it is not open.
func (a *app) repoTab(repo string) *repoTab {
	i := slices.IndexFunc(a.tabs.Peek(), func(t openTab) bool { return t.Path == repo })
	if i < 0 {
		return nil
	}
	t := a.tabs.Peek()[i]
	info := t.Info
	tab := &repoTab{Path: repo, Name: info.Name, Info: &info, Commits: a.logs.Peek()[repo], SoloRef: a.solo.Peek()[repo]}
	if refs, ok := a.refs.Peek()[repo]; ok {
		tab.Refs = &refs
	}
	return tab
}

// later tells that an action comes with a feature not ported yet.
func (a *app) later(what string) { a.toast(what + " is not available in this version yet") }

// Checkout checks out a commit, detaching HEAD.
func (a *app) Checkout(repo, ref string) { a.checkout(repo, ref) }

// CheckoutRef checks out a local branch; a remote one comes with the branches (feature 4).
func (a *app) CheckoutRef(repo string, ref shared.Ref) {
	if ref.Type != shared.RefTypeBranch {
		a.later("Checking out a remote branch")
		return
	}
	a.checkout(repo, ref.Name)
}

// CopyText copies text to the clipboard, saying message.
func (a *app) CopyText(text, message string) {
	if a.window != nil {
		a.window.Clipboard().SetText(text)
	}
	a.toast(message)
}

// SetRefsHidden hides refs from the graph, or shows them again.
func (a *app) SetRefsHidden(repo string, refs []string, hidden bool) {
	m := maps.Clone(a.hidden.Peek())
	set := maps.Clone(m[repo])
	if set == nil {
		set = map[string]bool{}
	}
	for _, r := range refs {
		if hidden {
			set[r] = true
		} else {
			delete(set, r)
		}
	}
	m[repo] = set
	a.hidden.Set(m)
	// A hidden ref is not shown alone.
	if hidden && slices.Contains(refs, a.solo.Peek()[repo]) {
		a.SetSoloRef(repo, "")
		return
	}
	a.loadRefs(repo)
}

// SetSoloRef shows only one ref's history in the graph, every ref when "".
func (a *app) SetSoloRef(repo, ref string) {
	m := maps.Clone(a.solo.Peek())
	m[repo] = ref
	a.solo.Set(m)
	a.loadRefs(repo)
}

// The actions of later features.

func (a *app) CreateBranch(repo, at string)                   { a.later("Creating a branch") }
func (a *app) CreateTag(repo, at string)                      { a.later("Creating a tag") }
func (a *app) CherryPick(repo string, shas []string)          { a.later("Cherry-pick") }
func (a *app) Revert(repo string, shas []string)              { a.later("Revert") }
func (a *app) Reset(repo, to, mode string)                    { a.later("Reset") }
func (a *app) StartInteractiveRebase(repo, base string)       { a.later("Interactive rebase") }
func (a *app) EditMessage(repo, sha string)                   { a.later("Editing a commit message") }
func (a *app) Merge(repo, name string)                        { a.later("Merge") }
func (a *app) Rebase(repo, onto string)                       { a.later("Rebase") }
func (a *app) FastForward(repo, branch, upstream string)      { a.later("Fast-forward") }
func (a *app) Pull(repo string)                               { a.later("Pull") }
func (a *app) Push(repo, branch string)                       { a.later("Push") }
func (a *app) SetUpstream(repo string, ref shared.Ref)        { a.later("Setting an upstream") }
func (a *app) RenameBranch(repo string, ref shared.Ref)       { a.later("Renaming a branch") }
func (a *app) DeleteBranch(repo string, ref shared.Ref)       { a.later("Deleting a branch") }
func (a *app) DeleteRemoteBranch(repo string, ref shared.Ref) { a.later("Deleting a remote branch") }
func (a *app) PushTag(repo, name string)                      { a.later("Pushing a tag") }
func (a *app) DeleteTag(repo string, ref shared.Ref)          { a.later("Deleting a tag") }
func (a *app) ApplyStash(repo string, index int)              { a.later("Applying a stash") }
func (a *app) PopStash(repo string, index int)                { a.later("Popping a stash") }
func (a *app) DropStash(repo string, index int)               { a.later("Deleting a stash") }
func (a *app) StageAll(repo string)                           { a.later("Staging") }
func (a *app) UnstageAll(repo string)                         { a.later("Unstaging") }
func (a *app) Stash(repo string, ask bool)                    { a.later("Stashing") }
func (a *app) DiscardAll(repo string)                         { a.later("Discarding changes") }
func (a *app) OpenWorktree(repo, path string)                 { a.later("Worktrees") }
func (a *app) RemoveWorktreeAt(repo, path string)             { a.later("Worktrees") }
func (a *app) ForgetMissingWorktrees(repo string)             { a.later("Worktrees") }
func (a *app) CheckoutRemote(repo string, ref shared.Ref)     { a.later("Checking out a remote branch") }
func (a *app) NewWorktree(repo, branch string)                { a.later("Worktrees") }
func (a *app) CleanUpBranches(repo string)                    { a.later("Cleaning up branches") }
func (a *app) KeptBranches(repo string)                       { a.later("Cleaning up branches") }
func (a *app) RecoverLostCommits(repo string)                 { a.later("Recovering lost commits") }
func (a *app) FetchRemote(repo, name string)                  { a.later("Fetch") }
func (a *app) FetchAll(repo string)                           { a.later("Fetch") }
func (a *app) EditRemoteURL(repo, name, url string)           { a.later("Editing a remote") }
func (a *app) RenameRemote(repo, name string)                 { a.later("Renaming a remote") }
func (a *app) RemoveRemote(repo, name string)                 { a.later("Removing a remote") }
func (a *app) ManageRemotes(repo string)                      { a.later("Managing remotes") }
func (a *app) OpenURL(url string)                             { a.later("Opening links") }
func (a *app) UpdateSubmodules(repo string)                   { a.later("Updating submodules") }

// stageFiles stages files of the working tree, with the sources of their renames.
func (a *app) stageFiles(repo string, paths []string) {
	a.changeIndex(repo, func() error { return a.b.StageFiles(repo, paths) })
}

// unstageFiles takes files out of the index.
func (a *app) unstageFiles(repo string, paths []string) {
	a.changeIndex(repo, func() error { return a.b.UnstageFiles(repo, paths) })
}

// followDiff moves the diff shown to the file's other side once it was staged or unstaged entirely.
func (a *app) followDiff(repo string) {
	t := a.center.Peek()[repo]
	st, ok := a.status.Peek()[repo]
	if t == nil || !ok || (t.Kind != shared.DiffUnstaged && t.Kind != shared.DiffStaged) || stillChanged(&st, *t) {
		return
	}
	other := shared.DiffTarget{Kind: shared.DiffStaged, Path: t.Path}
	if t.Kind == shared.DiffStaged {
		other.Kind = shared.DiffUnstaged
	}
	if stillChanged(&st, other) {
		a.openDiff(repo, other)
		return
	}
	a.closeDiff(repo)
}

// discardFiles puts files back as the index has them, removing the untracked ones.
func (a *app) discardFiles(repo string, paths []string) {
	a.changeIndex(repo, func() error { return a.b.DiscardFiles(repo, paths) })
}

// changeIndex runs a change of the index or the working tree, then reads the status again.
func (a *app) changeIndex(repo string, change func() error) {
	var err error
	a.run(func() { err = change() }, func() {
		if err != nil {
			a.toast(shared.DescribeError(err))
		}
		a.loadStatus(repo, func() { a.followDiff(repo) })
	})
}

// SetKept adds a branch to the repository's branches never cleaned up, or takes it out.
func (a *app) SetKept(repo, name string, kept bool) {
	var err error
	a.run(func() { err = a.b.KeepBranch(repo, name, kept) }, func() {
		if err != nil {
			a.toast(shared.DescribeError(err))
			return
		}
		a.refresh(repo)
	})
}
