package main

// The user-level actions the menus run (src/renderer/src/actions): those of later features say so until they
// are ported.

import (
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"github.com/PierreThiollent/adar-mygo/internal/shared"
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
	a.toastSuccess(message)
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

func (a *app) RecoverLostCommits(repo string) { a.openReflog(repo, reflogLost) }
func (a *app) OpenURL(url string) {
	if err := a.b.OpenExternal(url); err != nil {
		a.toastError(err)
	}
}
func (a *app) UpdateSubmodules(repo string) {
	var err error
	a.runBusy("submodules", repo, "Updating submodules…", func() {
		err = a.b.UpdateSubmodules(repo, shared.SubmoduleOptions{Init: true, Recursive: true})
	}, func() {
		a.refresh(repo)
		if err != nil {
			a.toastError(err)
			return
		}
		a.toastSuccess("Submodules updated")
	})
}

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
			a.toastError(err)
		}
		a.loadStatus(repo, func() { a.followDiff(repo) })
	})
}

// SetKept adds a branch to the repository's branches never cleaned up, or takes it out.
func (a *app) SetKept(repo, name string, kept bool) {
	var err error
	a.run(func() { err = a.b.KeepBranch(repo, name, kept) }, func() {
		if err != nil {
			a.toastError(err)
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
			a.toastError(err)
		} else if success != "" {
			a.toastSuccess(success)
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
		previous := a.headLabel(repo)
		create := func() error { return a.b.CreateBranch(repo, name, at, shared.CreateBranchOptions{Checkout: true}) }
		a.actRecorded(repo, "Created branch "+name, create, "Create branch "+name, func() error {
			if err := a.b.Checkout(repo, previous, shared.ForceOptions{}); err != nil {
				return err
			}
			return a.b.DeleteBranch(repo, name, shared.ForceOptions{Force: true})
		}, create)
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
		a.actRecorded(repo, "Renamed to "+name, func() error { return a.b.RenameBranch(repo, ref.Name, name) },
			"Rename "+ref.Name, func() error { return a.b.RenameBranch(repo, name, ref.Name) },
			func() error { return a.b.RenameBranch(repo, ref.Name, name) })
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
		var own int
		var countErr error
		a.run(func() {
			err = a.b.DeleteBranch(repo, ref.Name, shared.ForceOptions{})
			if err != nil && strings.Contains(strings.ToLower(shared.DescribeError(err)+errorDetail(err)), "not fully merged") {
				own, countErr = a.b.BranchOwnCommits(repo, ref.Name)
			} else if err != nil {
				countErr = err
			}
		}, func() {
			if err == nil {
				a.toastSuccess("Deleted branch " + ref.Name)
				a.loadRefs(repo)
				a.recordDelete(repo, ref)
				return
			}
			if !strings.Contains(strings.ToLower(shared.DescribeError(err)+errorDetail(err)), "not fully merged") {
				a.toastError(err)
				return
			}
			b := shared.LocalCleanupBranch{}
			b.Name, b.SHA = ref.Name, ref.SHA
			if ref.Upstream != "" {
				b.Upstream = &ref.Upstream
			}
			pr := mergedPullOf(a.pulls.Peek()[repo].Data, b)
			force := func() {
				a.run(func() { err = a.b.DeleteBranch(repo, ref.Name, shared.ForceOptions{Force: true}) }, func() {
					if err != nil {
						a.toastError(err)
						return
					}
					detail := ""
					if pr != nil {
						detail = "Its " + pullNoun(pr.Provider, false) + " " + pullRef(*pr) + " was merged"
					}
					a.notify(toastSuccess, "Deleted branch "+ref.Name, toastOpts{detail: detail})
					a.loadRefs(repo)
					a.recordDelete(repo, ref)
				})
			}
			if pr != nil || countErr == nil && own == 0 {
				force()
				return
			}
			msg := branchLossMessage(own, countErr != nil)
			a.confirmAction(ref.Name+" is not fully merged", msg, "Force delete", true, force)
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
		a.toastWarning(ref.Name + " is the only local branch. Create another branch to delete it.")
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
				a.toastError(err)
				return
			}
			a.refresh(repo)
			remove()
		})
	}
	a.ask(q)
}

func branchLossMessage(own int, unknown bool) string {
	msg := "Deleting it may lose commits that are not on any other branch. Delete anyway?"
	if !unknown {
		verb, obj := "are", "them"
		if own == 1 {
			verb, obj = "is", "it"
		}
		msg = fmt.Sprintf("It has %d commit%s that %s in no other branch, here or on a remote. After deleting, only Undo brings %s back. Delete anyway?", own, plural(own), verb, obj)
	}
	return msg
}

// actRecorded runs a change as act does, and records label's undo and redo once it went through.
func (a *app) actRecorded(repo, success string, change func() error, label string, undo, redo func() error) {
	var err error
	a.run(func() { err = change() }, func() {
		a.refresh(repo)
		if err != nil {
			a.toastError(err)
			return
		}
		a.toastSuccess(success)
		a.pushHistory(repo, label, undo, redo)
	})
}

// restoreBranch makes a deleted branch again at its commit, tracking what it tracked.
func (a *app) restoreBranch(repo string, ref shared.Ref) func() error {
	return func() error {
		if err := a.b.CreateBranch(repo, ref.Name, ref.SHA, shared.CreateBranchOptions{}); err != nil {
			return err
		}
		if ref.Upstream != "" && !ref.UpstreamGone {
			a.b.SetUpstream(repo, ref.Name, ref.Upstream) // best effort: the branch is back either way
		}
		return nil
	}
}

// recordDelete lets Undo bring a deleted branch back.
func (a *app) recordDelete(repo string, ref shared.Ref) {
	a.pushHistory(repo, "Delete branch "+ref.Name, a.restoreBranch(repo, ref), func() error {
		return a.b.DeleteBranch(repo, ref.Name, shared.ForceOptions{Force: true})
	})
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
		a.toastWarning("This repository has no remote")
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

// StageAll stages every change of the working tree.
func (a *app) StageAll(repo string) {
	a.changeIndex(repo, func() error { return a.b.StageAll(repo) })
}

// UnstageAll takes every change out of the index.
func (a *app) UnstageAll(repo string) {
	a.changeIndex(repo, func() error { return a.b.UnstageAll(repo) })
}

// DiscardAll reverts every unstaged change and deletes the untracked files, once confirmed.
func (a *app) DiscardAll(repo string) {
	a.confirmAction("Discard all unstaged changes?", "All unstaged modifications are reverted and untracked files are deleted. This cannot be undone.", "Discard all", true, func() {
		var err error
		a.run(func() { err = a.b.DiscardAll(repo) }, func() {
			a.loadStatus(repo, func() { a.followDiff(repo) })
			if err != nil {
				a.toastError(err)
				return
			}
			a.toastSuccess("All changes discarded")
		})
	})
}
