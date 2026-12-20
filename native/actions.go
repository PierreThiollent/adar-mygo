package main

// The user-level actions the menus run (src/renderer/src/actions): those of later features say so until they
// are ported.

import (
	"errors"
	"maps"
	"path/filepath"
	"slices"
	"strings"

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

// CheckoutRef checks out a branch or a tag; a remote branch through its local branch.
func (a *app) CheckoutRef(repo string, ref shared.Ref) {
	if ref.Type == shared.RefTypeRemote {
		a.CheckoutRemote(repo, ref)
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

func (a *app) CherryPick(repo string, shas []string)    { a.later("Cherry-pick") }
func (a *app) Revert(repo string, shas []string)        { a.later("Revert") }
func (a *app) StartInteractiveRebase(repo, base string) { a.later("Interactive rebase") }
func (a *app) EditMessage(repo, sha string)             { a.later("Editing a commit message") }
func (a *app) Merge(repo, name string)                  { a.later("Merge") }
func (a *app) Rebase(repo, onto string)                 { a.later("Rebase") }
func (a *app) Pull(repo string)                         { a.later("Pull") }
func (a *app) Push(repo, branch string)                 { a.later("Push") }
func (a *app) ApplyStash(repo string, index int)        { a.later("Applying a stash") }
func (a *app) PopStash(repo string, index int)          { a.later("Popping a stash") }
func (a *app) DropStash(repo string, index int)         { a.later("Deleting a stash") }
func (a *app) StageAll(repo string)                     { a.later("Staging") }
func (a *app) UnstageAll(repo string)                   { a.later("Unstaging") }
func (a *app) Stash(repo string, ask bool)              { a.later("Stashing") }
func (a *app) DiscardAll(repo string)                   { a.later("Discarding changes") }
func (a *app) OpenWorktree(repo, path string)           { a.later("Worktrees") }
func (a *app) RemoveWorktreeAt(repo, path string)       { a.later("Worktrees") }
func (a *app) ForgetMissingWorktrees(repo string)       { a.later("Worktrees") }
func (a *app) NewWorktree(repo, branch string)          { a.later("Worktrees") }
func (a *app) CleanUpBranches(repo string)              { a.later("Cleaning up branches") }
func (a *app) KeptBranches(repo string)                 { a.later("Cleaning up branches") }
func (a *app) RecoverLostCommits(repo string)           { a.later("Recovering lost commits") }
func (a *app) FetchRemote(repo, name string)            { a.later("Fetch") }
func (a *app) FetchAll(repo string)                     { a.later("Fetch") }
func (a *app) OpenURL(url string)                       { a.later("Opening links") }
func (a *app) UpdateSubmodules(repo string)             { a.later("Updating submodules") }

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

// act runs a change of a repository off the window's thread, then says so (or what went wrong) and reads the
// repository again.
func (a *app) act(repo, success string, change func() error) {
	var err error
	a.run(func() { err = change() }, func() {
		if err != nil {
			a.toast(shared.DescribeError(err))
		} else if success != "" {
			a.toast(success)
		}
		a.refresh(repo)
		a.loadRefs(repo)
	})
}

// headLabel is the checked-out branch, or HEAD's short hash.
func (a *app) headLabel(repo string) string {
	refs := a.refs.Peek()[repo]
	if b := currentBranch(&refs); b != nil {
		return b.Name
	}
	if refs.Head.SHA != nil {
		return short(*refs.Head.SHA)
	}
	return "HEAD"
}

// hasBranch says whether a repository has a local branch of that name.
func (a *app) hasBranch(repo, name string) bool {
	refs := a.refs.Peek()[repo]
	return slices.ContainsFunc(refs.Branches, func(b shared.Ref) bool { return b.Name == name })
}

// CreateBranch asks a new branch's name, then makes it at at (HEAD when "") and checks it out.
func (a *app) CreateBranch(repo, at string) {
	where := shortRev(at)
	if at == "" {
		where = a.headLabel(repo)
	}
	q := &question{title: "Create branch", message: "New branch at " + where, confirm: "Create and checkout"}
	q.field.label, q.field.placeholder, q.field.mono = "Branch name", "feature/my-change", true
	q.field.validate = func(v string) string {
		if p := validateRefName(v); p != "" {
			return p
		}
		if a.hasBranch(repo, strings.TrimSpace(v)) {
			return "A branch with this name already exists"
		}
		return ""
	}
	q.onConfirm = func(name string) {
		name = strings.TrimSpace(name)
		a.act(repo, "Created branch "+name, func() error {
			return a.b.CreateBranch(repo, name, at, shared.CreateBranchOptions{Checkout: true})
		})
	}
	a.ask(q)
}

// RenameBranch asks a branch's new name.
func (a *app) RenameBranch(repo string, ref shared.Ref) {
	q := &question{title: "Rename " + ref.Name, confirm: "Rename"}
	q.field.label, q.field.value, q.field.mono = "New name", ref.Name, true
	q.field.validate = func(v string) string {
		if p := validateRefName(v); p != "" {
			return p
		}
		if n := strings.TrimSpace(v); n != ref.Name && a.hasBranch(repo, n) {
			return "Name already in use"
		}
		return ""
	}
	q.onConfirm = func(name string) {
		if name = strings.TrimSpace(name); name == ref.Name {
			return
		}
		a.act(repo, "Renamed to "+name, func() error { return a.b.RenameBranch(repo, ref.Name, name) })
	}
	a.ask(q)
}

// DeleteBranch deletes a local branch once confirmed; a branch with commits in no other branch is deleted
// only once that is confirmed too. The checked-out branch is deleted after checking out another one.
func (a *app) DeleteBranch(repo string, ref shared.Ref) {
	note := ""
	if ref.Upstream != "" && !ref.UpstreamGone {
		note = "The remote branch " + ref.Upstream + " is not deleted."
	}
	remove := func() {
		var err error
		a.run(func() { err = a.b.DeleteBranch(repo, ref.Name, shared.ForceOptions{}) }, func() {
			if err == nil {
				a.toast("Deleted branch " + ref.Name)
				a.loadRefs(repo)
				return
			}
			if !strings.Contains(strings.ToLower(shared.DescribeError(err)+errorDetail(err)), "not fully merged") {
				a.toast(shared.DescribeError(err))
				return
			}
			a.confirmAction(ref.Name+" is not fully merged", "Deleting it may lose commits that are not on any other branch. Delete anyway?", "Force delete", true, func() {
				a.act(repo, "Deleted branch "+ref.Name, func() error { return a.b.DeleteBranch(repo, ref.Name, shared.ForceOptions{Force: true}) })
			})
		})
	}
	if !ref.IsHead {
		a.confirmAction("Delete branch "+ref.Name+"?", note, "Delete", true, remove)
		return
	}
	refs := a.refs.Peek()[repo]
	var others []string
	for _, b := range refs.Branches {
		if b.Name != ref.Name {
			others = append(others, b.Name)
		}
	}
	if len(others) == 0 {
		a.toast(ref.Name + " is the only local branch. Create another branch to delete it.")
		return
	}
	q := &question{title: "Delete branch " + ref.Name + "?", message: strings.TrimSpace(ref.Name + " is checked out, so Adar checks out another branch before deleting it. " + note), choices: others, choiceLabel: "Check out", confirm: "Check out and delete", danger: true}
	if main := mainBranch(&refs, ref.Name); main != nil {
		q.choice = slices.Index(others, main.Name)
	}
	q.onConfirm = func(target string) {
		var err error
		a.run(func() { err = a.b.Checkout(repo, target, shared.ForceOptions{}) }, func() {
			if err != nil {
				a.toast(shared.DescribeError(err))
				return
			}
			remove()
		})
	}
	a.ask(q)
}

// errorDetail is git's own words in an error, "" for other errors.
func errorDetail(err error) string {
	var e *shared.AdarError
	if errors.As(err, &e) {
		return e.Stderr
	}
	return ""
}

// DeleteRemoteBranch deletes a branch on its remote once confirmed.
func (a *app) DeleteRemoteBranch(repo string, ref shared.Ref) {
	remote, branch := sidebarRemoteOf(ref), remoteBranchName(ref)
	a.confirmAction("Delete "+ref.Name+" from "+remote+"?", "This deletes the branch on the remote server for everyone.", "Delete remote branch", true, func() {
		a.act(repo, "Deleted "+ref.Name, func() error { return a.b.DeleteRemoteBranch(repo, remote, branch) })
	})
}

// SetUpstream asks which remote branch a branch tracks, or none.
func (a *app) SetUpstream(repo string, ref shared.Ref) {
	const none = "— none (unset upstream) —"
	choices := []string{none}
	for _, r := range a.refs.Peek()[repo].Remotes {
		if !r.IsSymbolic {
			choices = append(choices, r.Name)
		}
	}
	q := &question{title: "Set upstream for " + ref.Name, choices: choices, choiceLabel: "Upstream branch", choice: max(0, slices.Index(choices, ref.Upstream)), confirm: "Save"}
	q.onConfirm = func(up string) {
		if up == none {
			up = ""
		}
		success := "Upstream unset"
		if up != "" {
			success = ref.Name + " now tracks " + up
		}
		a.act(repo, success, func() error { return a.b.SetUpstream(repo, ref.Name, up) })
	}
	a.ask(q)
}

// FastForward moves a branch forward to to.
func (a *app) FastForward(repo, branch, to string) {
	a.act(repo, "Fast-forwarded "+branch+" to "+to, func() error { return a.b.FastForwardBranch(repo, branch, to) })
}

// CheckoutRemote checks out a remote branch's local branch, made to track it when there is none.
func (a *app) CheckoutRemote(repo string, ref shared.Ref) {
	for _, b := range a.refs.Peek()[repo].Branches {
		if b.Upstream == ref.Name {
			a.checkout(repo, b.Name)
			return
		}
	}
	a.act(repo, "Created "+remoteBranchName(ref)+" tracking "+ref.Name, func() error {
		return a.b.Checkout(repo, ref.Name, shared.ForceOptions{})
	})
}

// Reset moves the current branch to a commit; a hard reset, which loses the changes, once confirmed.
func (a *app) Reset(repo, to, mode string) {
	label := a.headLabel(repo)
	run := func() {
		a.act(repo, "Reset "+label+" to "+short(to), func() error { return a.b.Reset(repo, to, shared.ResetMode(mode)) })
	}
	if mode != string(shared.ResetHard) {
		run()
		return
	}
	a.confirmAction("Reset "+label+" to "+short(to)+"?", "A hard reset discards every change of the working tree and the index.", "Reset", true, run)
}

// CreateTag asks a tag's name and its message (an annotated tag when there is one).
func (a *app) CreateTag(repo, at string) {
	q := &question{title: "Create tag", message: "New tag at " + shortRev(at), confirm: "Create tag"}
	q.field.label, q.field.placeholder, q.field.mono = "Tag name", "v1.0.0", true
	q.field.validate = func(v string) string {
		if p := validateRefName(v); p != "" {
			return p
		}
		refs := a.refs.Peek()[repo]
		if slices.ContainsFunc(refs.Tags, func(t shared.Ref) bool { return t.Name == strings.TrimSpace(v) }) {
			return "A tag with this name already exists"
		}
		return ""
	}
	q.onConfirm = func(name string) {
		name = strings.TrimSpace(name)
		a.act(repo, "Created tag "+name, func() error { return a.b.CreateTag(repo, name, at, shared.CreateTagOptions{}) })
	}
	a.ask(q)
}

// DeleteTag deletes a local tag once confirmed.
func (a *app) DeleteTag(repo string, ref shared.Ref) {
	a.confirmAction("Delete tag "+ref.Name+"?", "The tag is deleted here; a copy pushed to a remote stays there.", "Delete", true, func() {
		a.act(repo, "Deleted tag "+ref.Name, func() error { return a.b.DeleteTag(repo, ref.Name) })
	})
}

// PushTag pushes a tag to the repository's default remote.
func (a *app) PushTag(repo, name string) {
	remote := a.defaultRemote(repo)
	if remote == "" {
		a.toast("This repository has no remote")
		return
	}
	a.act(repo, "Pushed tag "+name+" to "+remote, func() error { return a.b.PushTag(repo, remote, name) })
}

// defaultRemote is the remote of the checked-out branch's upstream, else origin, else the first one.
func (a *app) defaultRemote(repo string) string {
	refs := a.refs.Peek()[repo]
	tab := a.repoTab(repo)
	var names []string
	if tab != nil && tab.Info != nil {
		for _, r := range tab.Info.Remotes {
			names = append(names, r.Name)
		}
	}
	if b := currentBranch(&refs); b != nil && b.Upstream != "" {
		if remote, _, ok := strings.Cut(b.Upstream, "/"); ok && slices.Contains(names, remote) {
			return remote
		}
	}
	switch {
	case slices.Contains(names, "origin"):
		return "origin"
	case len(names) > 0:
		return names[0]
	}
	return ""
}

// EditRemoteURL asks a remote's new URL.
func (a *app) EditRemoteURL(repo, name, url string) {
	q := &question{title: "Edit " + name + "'s URL", confirm: "Save"}
	q.field.label, q.field.value, q.field.mono = "URL", url, true
	q.field.validate = func(v string) string {
		if strings.TrimSpace(v) == "" {
			return "URL is required"
		}
		return ""
	}
	q.onConfirm = func(u string) {
		a.act(repo, name+" now points at "+strings.TrimSpace(u), func() error { return a.b.SetRemoteURL(repo, name, u) })
	}
	a.ask(q)
}

// RenameRemote asks a remote's new name.
func (a *app) RenameRemote(repo, name string) {
	q := &question{title: "Rename remote " + name, confirm: "Rename"}
	q.field.label, q.field.value, q.field.mono = "New name", name, true
	q.field.validate = validateRefName
	q.onConfirm = func(to string) {
		if to = strings.TrimSpace(to); to == name {
			return
		}
		a.act(repo, "Renamed "+name+" to "+to, func() error { return a.b.RenameRemote(repo, name, to) })
	}
	a.ask(q)
}

// RemoveRemote removes a remote, and its remote-tracking branches, once confirmed.
func (a *app) RemoveRemote(repo, name string) {
	a.confirmAction("Remove remote "+name+"?", "Its remote-tracking branches go too. Nothing changes on the server.", "Remove", true, func() {
		a.act(repo, "Removed remote "+name, func() error { return a.b.RemoveRemote(repo, name) })
	})
}

// ManageRemotes asks the name and URL of a remote to add (Electron's dialog lists them too).
func (a *app) ManageRemotes(repo string) {
	q := &question{title: "Add remote", confirm: "Next"}
	q.field.label, q.field.placeholder, q.field.mono = "Name", "upstream", true
	q.field.validate = validateRefName
	q.onConfirm = func(name string) {
		name = strings.TrimSpace(name)
		q2 := &question{title: "Add remote " + name, confirm: "Add remote"}
		q2.field.label, q2.field.placeholder, q2.field.mono = "URL", "git@github.com:owner/repo.git", true
		q2.field.validate = func(v string) string {
			if strings.TrimSpace(v) == "" {
				return "URL is required"
			}
			return ""
		}
		q2.onConfirm = func(url string) {
			a.act(repo, "Added remote "+name, func() error { return a.b.AddRemote(repo, name, url) })
		}
		a.ask(q2)
	}
	a.ask(q)
}
