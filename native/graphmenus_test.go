package main

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// fakeActions keeps the actions the menus ran, as "Name arg…".
type fakeActions struct{ calls []string }

func (f *fakeActions) did(name string, args ...any) {
	words := []string{name}
	for _, a := range args {
		words = append(words, fmt.Sprint(a))
	}
	f.calls = append(f.calls, strings.Join(words, " "))
}
func (f *fakeActions) Checkout(repo, ref string)             { f.did("Checkout", repo, ref) }
func (f *fakeActions) CreateBranch(repo, at string)          { f.did("CreateBranch", repo, at) }
func (f *fakeActions) CreateTag(repo, at string)             { f.did("CreateTag", repo, at) }
func (f *fakeActions) CherryPick(repo string, shas []string) { f.did("CherryPick", repo, shas) }
func (f *fakeActions) Revert(repo string, shas []string)     { f.did("Revert", repo, shas) }
func (f *fakeActions) Reset(repo, to, mode string)           { f.did("Reset", repo, to, mode) }
func (f *fakeActions) StartInteractiveRebase(repo, base string) {
	f.did("StartInteractiveRebase", repo, base)
}
func (f *fakeActions) CopyText(text string)               { f.did("CopyText", text) }
func (f *fakeActions) OpenWorktree(repo, path string)     { f.did("OpenWorktree", repo, path) }
func (f *fakeActions) RemoveWorktreeAt(repo, path string) { f.did("RemoveWorktreeAt", repo, path) }
func (f *fakeActions) ForgetMissingWorktrees(repo string) { f.did("ForgetMissingWorktrees", repo) }

func (f *fakeActions) CheckoutRef(repo string, ref shared.Ref) { f.did("CheckoutRef", repo, ref.Name) }
func (f *fakeActions) EditMessage(repo, sha string)            { f.did("EditMessage", repo, sha) }
func (f *fakeActions) Merge(repo, name string)                 { f.did("Merge", repo, name) }
func (f *fakeActions) Rebase(repo, onto string)                { f.did("Rebase", repo, onto) }
func (f *fakeActions) FastForward(repo, branch, upstream string) {
	f.did("FastForward", repo, branch, upstream)
}
func (f *fakeActions) Pull(repo string)                        { f.did("Pull", repo) }
func (f *fakeActions) Push(repo, branch string)                { f.did("Push", repo, branch) }
func (f *fakeActions) SetUpstream(repo string, ref shared.Ref) { f.did("SetUpstream", repo, ref.Name) }
func (f *fakeActions) RenameBranch(repo string, ref shared.Ref) {
	f.did("RenameBranch", repo, ref.Name)
}
func (f *fakeActions) DeleteBranch(repo string, ref shared.Ref) {
	f.did("DeleteBranch", repo, ref.Name)
}
func (f *fakeActions) DeleteRemoteBranch(repo string, ref shared.Ref) {
	f.did("DeleteRemoteBranch", repo, ref.Name)
}
func (f *fakeActions) PushTag(repo, name string)             { f.did("PushTag", repo, name) }
func (f *fakeActions) DeleteTag(repo string, ref shared.Ref) { f.did("DeleteTag", repo, ref.Name) }
func (f *fakeActions) ApplyStash(repo string, index int)     { f.did("ApplyStash", repo, index) }
func (f *fakeActions) PopStash(repo string, index int)       { f.did("PopStash", repo, index) }
func (f *fakeActions) DropStash(repo string, index int)      { f.did("DropStash", repo, index) }
func (f *fakeActions) StageAll(repo string)                  { f.did("StageAll", repo) }
func (f *fakeActions) UnstageAll(repo string)                { f.did("UnstageAll", repo) }
func (f *fakeActions) Stash(repo string, ask bool)           { f.did("Stash", repo, ask) }
func (f *fakeActions) DiscardAll(repo string)                { f.did("DiscardAll", repo) }
func (f *fakeActions) SetRefsHidden(repo string, refs []string, h bool) {
	f.did("SetRefsHidden", repo, refs, h)
}
func (f *fakeActions) SetSoloRef(repo, ref string) { f.did("SetSoloRef", repo, ref) }

func (f *fakeActions) last() string {
	if len(f.calls) == 0 {
		return ""
	}
	return f.calls[len(f.calls)-1]
}

// menuHarness is the graph's menus over one tab at /repo.
type menuHarness struct {
	menus   graphMenus
	actions *fakeActions
	tab     *repoTab
	locked  map[string]bool
}

func menuRefs(head string) *shared.RefsResult {
	return &shared.RefsResult{
		Head:     shared.HeadInfo{SHA: strp(head), Branch: strp("main")},
		Branches: []shared.Ref{{Name: "main", FullName: "refs/heads/main", Type: shared.RefTypeBranch, SHA: head, IsHead: true}},
	}
}

func newMenuHarness(commits []shared.Commit, head string) *menuHarness {
	h := &menuHarness{actions: &fakeActions{}, tab: &repoTab{Path: "/repo", Commits: commits, Refs: menuRefs(head)}, locked: map[string]bool{}}
	h.menus = graphMenus{
		Tab: func(repo string) *repoTab {
			if repo == h.tab.Path {
				return h.tab
			}
			return nil
		},
		Actions:        h.actions,
		WorktreeLocked: func(_, path string) bool { return h.locked[path] },
	}
	return h
}

// click runs the action labelled label, failing the test when there is none.
func click(t *testing.T, items []menuItem, label string) {
	t.Helper()
	it, ok := findMenuItem(items, label)
	if !ok || it.OnClick == nil {
		t.Errorf("no action %q in %q", label, menuLabels(items))
		return
	}
	it.OnClick()
}

func TestCommitMenuInteractiveRebase(t *testing.T) {
	// orphan ── x          (unrelated root on another branch, not in HEAD's history)
	// root ── a ── b (HEAD, main)
	root := testCommit(strings.Repeat("r", 40))
	a := testCommit(strings.Repeat("a", 40), root.SHA)
	b := testCommit(strings.Repeat("b", 40), a.SHA)
	orphan := testCommit(strings.Repeat("0", 40))
	x := testCommit(strings.Repeat("c", 40), orphan.SHA)
	const fromRoot, fromHere = "Interactive rebase main from root…", "Interactive rebase main from here…"

	t.Run("offers rebasing from the root on the root commit of HEAD", func(t *testing.T) {
		h := newMenuHarness([]shared.Commit{b, a, x, root, orphan}, b.SHA)
		m := h.menus.commitMenu("/repo", root, nil)
		// "From here" (the commits after it) stays available.
		for _, label := range []string{fromRoot, fromHere} {
			if !slices.Contains(menuLabels(m), label) {
				t.Errorf("no %q in %q", label, menuLabels(m))
			}
		}
		click(t, m, fromRoot)
		eq(t, "from root", h.actions.last(), "StartInteractiveRebase /repo ROOT")
		click(t, m, fromHere)
		eq(t, "from here", h.actions.last(), "StartInteractiveRebase /repo "+root.SHA)
	})

	t.Run("offers it when the root commit is HEAD itself (single-commit history)", func(t *testing.T) {
		h := newMenuHarness([]shared.Commit{root}, root.SHA)
		labels := menuLabels(h.menus.commitMenu("/repo", root, nil))
		if !slices.Contains(labels, fromRoot) || slices.Contains(labels, fromHere) {
			t.Errorf("labels %q", labels)
		}
	})

	t.Run("does not offer it for commits with parents", func(t *testing.T) {
		h := newMenuHarness([]shared.Commit{b, a, root}, b.SHA)
		labels := menuLabels(h.menus.commitMenu("/repo", a, nil))
		if !slices.Contains(labels, fromHere) || slices.Contains(labels, fromRoot) {
			t.Errorf("labels %q", labels)
		}
	})

	t.Run("does not offer it for a root commit outside HEAD's history", func(t *testing.T) {
		h := newMenuHarness([]shared.Commit{b, a, x, root, orphan}, b.SHA)
		for _, l := range menuLabels(h.menus.commitMenu("/repo", orphan, nil)) {
			if strings.HasPrefix(l, "Interactive rebase") {
				t.Errorf("offers %q", l)
			}
		}
	})
}

func TestRefMenuWorktreeHead(t *testing.T) {
	root := testCommit(strings.Repeat("r", 40))
	a := testCommit(strings.Repeat("a", 40), root.SHA)
	b := testCommit(strings.Repeat("b", 40), a.SHA)
	head := shared.WorktreeHead{Path: "/tmp/repo-pre", Name: "repo-pre", SHA: b.SHA}
	pillOf := func(t *testing.T, w shared.WorktreeHead) pill {
		t.Helper()
		refs := menuRefs(a.SHA)
		refs.WorktreeHeads = []shared.WorktreeHead{w}
		pills := buildPillMap(refs, pillOptions{Hidden: map[string]bool{}, ShowRemotes: true, ShowTags: true})[b.SHA]
		if len(pills) == 0 {
			t.Fatal("no pill")
		}
		return pills[0]
	}

	t.Run("opens the worktree, makes a branch there or removes it", func(t *testing.T) {
		h := newMenuHarness([]shared.Commit{b, a, root}, a.SHA)
		m := h.menus.refMenu("/repo", pillOf(t, head))
		if len(m) == 0 {
			t.Fatal("no menu")
		}
		if m[0].Kind != menuHeader || m[0].Label != "HEAD of repo-pre (detached at "+b.SHA[:7]+")" {
			t.Errorf("header %+v", m[0])
		}
		eq(t, "labels", menuLabels(m), []string{"Open in a new tab", "Create branch here…", "Copy commit SHA", "Remove worktree…"})
		click(t, m, "Open in a new tab")
		eq(t, "open", h.actions.last(), "OpenWorktree /repo /tmp/repo-pre")
		click(t, m, "Create branch here…")
		eq(t, "branch", h.actions.last(), "CreateBranch /repo "+b.SHA)
		click(t, m, "Remove worktree…")
		eq(t, "remove", h.actions.last(), "RemoveWorktreeAt /repo /tmp/repo-pre")
	})

	t.Run("is not removed while locked, and is forgotten once its folder is gone", func(t *testing.T) {
		h := newMenuHarness([]shared.Commit{b, a, root}, a.SHA)
		h.locked["/tmp/repo-pre"] = true
		if it, ok := findMenuItem(h.menus.refMenu("/repo", pillOf(t, head)), "Remove worktree…"); !ok || !it.Disabled {
			t.Errorf("remove %+v, %v", it, ok)
		}
		h.locked = map[string]bool{}
		missing := head
		missing.Missing = true
		gone := h.menus.refMenu("/repo", pillOf(t, missing))
		if it, ok := findMenuItem(gone, "Open in a new tab"); !ok || !it.Disabled {
			t.Errorf("open %+v, %v", it, ok)
		}
		labels := menuLabels(gone)
		if !slices.Contains(labels, "Forget missing worktrees") || slices.Contains(labels, "Remove worktree…") {
			t.Errorf("labels %q", labels)
		}
	})

	t.Run("is listed in the commit's menu as HEAD · its folder", func(t *testing.T) {
		h := newMenuHarness([]shared.Commit{b, a, root}, a.SHA)
		labels := menuLabels(h.menus.commitMenu("/repo", b, []pill{pillOf(t, head)}))
		if len(labels) == 0 || labels[0] != "HEAD · repo-pre" {
			t.Errorf("labels %q", labels)
		}
	})
}
