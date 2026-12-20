package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

const sidebarURL = "git@github.com:me/repo.git"

// fakeSidebarActions records each callback and its arguments.
type fakeSidebarActions struct{ calls [][]any }

// CheckoutRef records the menu request.
func (f *fakeSidebarActions) CheckoutRef(repo string, ref shared.Ref) {
	f.calls = append(f.calls, []any{"CheckoutRef", repo, ref})
}

// CheckoutRemote records the menu request.
func (f *fakeSidebarActions) CheckoutRemote(repo string, ref shared.Ref) {
	f.calls = append(f.calls, []any{"CheckoutRemote", repo, ref})
}

// DeleteRemoteBranch records the menu request.
func (f *fakeSidebarActions) DeleteRemoteBranch(repo string, ref shared.Ref) {
	f.calls = append(f.calls, []any{"DeleteRemoteBranch", repo, ref})
}

// FastForward records the menu request.
func (f *fakeSidebarActions) FastForward(repo, branch, upstream string) {
	f.calls = append(f.calls, []any{"FastForward", repo, branch, upstream})
}

// Merge records the menu request.
func (f *fakeSidebarActions) Merge(repo, branch string) {
	f.calls = append(f.calls, []any{"Merge", repo, branch})
}

// Rebase records the menu request.
func (f *fakeSidebarActions) Rebase(repo, branch string) {
	f.calls = append(f.calls, []any{"Rebase", repo, branch})
}

// Push records the menu request.
func (f *fakeSidebarActions) Push(repo, branch string) {
	f.calls = append(f.calls, []any{"Push", repo, branch})
}

// CopyText records the menu request.
func (f *fakeSidebarActions) CopyText(text, message string) {
	f.calls = append(f.calls, []any{"CopyText", text, message})
}

// PushTag records the menu request.
func (f *fakeSidebarActions) PushTag(repo, tag string) {
	f.calls = append(f.calls, []any{"PushTag", repo, tag})
}

// ApplyStash records the menu request.
func (f *fakeSidebarActions) ApplyStash(repo string, index int) {
	f.calls = append(f.calls, []any{"ApplyStash", repo, index})
}

// PopStash records the menu request.
func (f *fakeSidebarActions) PopStash(repo string, index int) {
	f.calls = append(f.calls, []any{"PopStash", repo, index})
}

// DropStash records the menu request.
func (f *fakeSidebarActions) DropStash(repo string, index int) {
	f.calls = append(f.calls, []any{"DropStash", repo, index})
}

// CreateTag records the menu request.
func (f *fakeSidebarActions) CreateTag(repo, sha string) {
	f.calls = append(f.calls, []any{"CreateTag", repo, sha})
}

// The other operations are recorded the same way.

func (f *fakeSidebarActions) Pull(repo string) { f.calls = append(f.calls, []any{"Pull", repo}) }
func (f *fakeSidebarActions) DeleteTag(repo string, ref shared.Ref) {
	f.calls = append(f.calls, []any{"DeleteTag", repo, ref})
}
func (f *fakeSidebarActions) Stash(repo string, ask bool) {
	f.calls = append(f.calls, []any{"Stash", repo, ask})
}
func (f *fakeSidebarActions) CreateBranch(repo, at string) {
	f.calls = append(f.calls, []any{"CreateBranch", repo, at})
}
func (f *fakeSidebarActions) RenameBranch(repo string, ref shared.Ref) {
	f.calls = append(f.calls, []any{"RenameBranch", repo, ref})
}
func (f *fakeSidebarActions) DeleteBranch(repo string, ref shared.Ref) {
	f.calls = append(f.calls, []any{"DeleteBranch", repo, ref})
}
func (f *fakeSidebarActions) SetUpstream(repo string, ref shared.Ref) {
	f.calls = append(f.calls, []any{"SetUpstream", repo, ref})
}
func (f *fakeSidebarActions) SetKept(repo, name string, kept bool) {
	f.calls = append(f.calls, []any{"SetKept", repo, name, kept})
}
func (f *fakeSidebarActions) SetRefsHidden(repo string, refs []string, hidden bool) {
	f.calls = append(f.calls, []any{"SetRefsHidden", repo, refs, hidden})
}
func (f *fakeSidebarActions) SetSoloRef(repo, ref string) {
	f.calls = append(f.calls, []any{"SetSoloRef", repo, ref})
}
func (f *fakeSidebarActions) NewWorktree(repo, branch string) {
	f.calls = append(f.calls, []any{"NewWorktree", repo, branch})
}
func (f *fakeSidebarActions) OpenWorktree(repo, path string) {
	f.calls = append(f.calls, []any{"OpenWorktree", repo, path})
}
func (f *fakeSidebarActions) CleanUpBranches(repo string) {
	f.calls = append(f.calls, []any{"CleanUpBranches", repo})
}
func (f *fakeSidebarActions) KeptBranches(repo string) {
	f.calls = append(f.calls, []any{"KeptBranches", repo})
}
func (f *fakeSidebarActions) RecoverLostCommits(repo string) {
	f.calls = append(f.calls, []any{"RecoverLostCommits", repo})
}
func (f *fakeSidebarActions) FetchRemote(repo, name string) {
	f.calls = append(f.calls, []any{"FetchRemote", repo, name})
}
func (f *fakeSidebarActions) FetchAll(repo string) {
	f.calls = append(f.calls, []any{"FetchAll", repo})
}
func (f *fakeSidebarActions) EditRemoteURL(repo, name, url string) {
	f.calls = append(f.calls, []any{"EditRemoteURL", repo, name, url})
}
func (f *fakeSidebarActions) RenameRemote(repo, name string) {
	f.calls = append(f.calls, []any{"RenameRemote", repo, name})
}
func (f *fakeSidebarActions) RemoveRemote(repo, name string) {
	f.calls = append(f.calls, []any{"RemoveRemote", repo, name})
}
func (f *fakeSidebarActions) ManageRemotes(repo string) {
	f.calls = append(f.calls, []any{"ManageRemotes", repo})
}
func (f *fakeSidebarActions) OpenURL(url string) { f.calls = append(f.calls, []any{"OpenURL", url}) }
func (f *fakeSidebarActions) OpenSubmodule(repo, path string) {
	f.calls = append(f.calls, []any{"OpenSubmodule", repo, path})
}
func (f *fakeSidebarActions) UpdateSubmodules(repo string) {
	f.calls = append(f.calls, []any{"UpdateSubmodules", repo})
}
func (f *fakeSidebarActions) ShowInFolder(path string) {
	f.calls = append(f.calls, []any{"ShowInFolder", path})
}

// sidebarMenuFixture supplies tracking, diverged, gone and remote-only branches.
func sidebarMenuFixture() (sidebarMenus, sidebarMenuContext, *fakeSidebarActions) {
	branches := []shared.Ref{pullBranch("main", "a", "origin/main"), pullBranch("feature/behind", "a", "origin/feature/behind"), pullBranch("feature/diverged", "a", "origin/feature/diverged"), pullBranch("old", "a", "origin/old")}
	for i, n := range []int{0, 3, 2, 1} {
		branches[i].Behind = new(n)
		branches[i].Ahead = new(0)
	}
	branches[0].IsHead = true
	branches[2].Ahead = new(1)
	branches[3].UpstreamGone = true
	refs := shared.RefsResult{Head: shared.HeadInfo{SHA: strp(followSHA("a")), Branch: strp("main")}, Branches: branches, Remotes: []shared.Ref{pullRemote("origin/main", "b"), pullRemote("origin/feature/behind", "b"), pullRemote("origin/lonely", "b")}, Tags: []shared.Ref{{Name: "v1.0", FullName: "refs/tags/v1.0", Type: "tag", SHA: followSHA("c")}}}
	f := &fakeSidebarActions{}
	return sidebarMenus{Tab: func(string) *repoTab { return nil }, Actions: f}, sidebarMenuContext{repo: "/repo", refs: refs, remotes: []shared.RemoteInfo{{Name: "origin", FetchURL: sidebarURL, PushURL: sidebarURL}}, hidden: map[string]bool{}}, f
}

// sidebarItem reports a missing menu action.
func sidebarItem(t *testing.T, m []menuItem, label string) menuItem {
	t.Helper()
	item, ok := findMenuItem(m, label)
	if !ok {
		t.Errorf("missing %q", label)
	}
	return item
}

// sidebarIncludes checks labels without imposing order.
func sidebarIncludes(t *testing.T, m []menuItem, labels ...string) {
	t.Helper()
	for _, l := range labels {
		sidebarItem(t, m, l)
	}
}

// sidebarHeader checks the first row without indexing an empty menu.
func sidebarHeader(t *testing.T, m []menuItem, label string) {
	t.Helper()
	if len(m) == 0 {
		t.Errorf("missing header %q", label)
		return
	}
	eq(t, "header", m[0], menuItem{Kind: menuHeader, Label: label})
}

// sidebarNoPrefix checks that no action starts with a forbidden prefix.
func sidebarNoPrefix(t *testing.T, m []menuItem, prefixes ...string) {
	t.Helper()
	for _, l := range menuLabels(m) {
		for _, p := range prefixes {
			if strings.HasPrefix(l, p) {
				t.Errorf("unexpected %q", l)
			}
		}
	}
}

// clickSidebar verifies that a menu action delegates to the expected operation.
func clickSidebar(t *testing.T, m []menuItem, f *fakeSidebarActions, label, method string, args ...any) {
	t.Helper()
	item := sidebarItem(t, m, label)
	if item.OnClick == nil {
		t.Errorf("missing callback for %q", label)
		return
	}
	f.calls = nil
	item.OnClick()
	eq(t, label, f.calls, [][]any{append([]any{method}, args...)})
}

// TestSidebarMenuHelpers covers helpers.
func TestSidebarMenuHelpers(t *testing.T) {
	t.Run("canFastForward requires behind > 0, ahead == 0 and a live upstream", func(t *testing.T) {
		_, c, _ := sidebarMenuFixture()
		for i, want := range []bool{false, true, false, false} {
			b := c.refs.Branches[i]
			eq(t, b.Name, canFastForward(b), want)
		}
		eq(t, "x", canFastForward(pullBranch("x", "a", "")), false)
	})
	t.Run("currentLabel handles branch, detached and unborn HEAD", func(t *testing.T) {
		_, c, _ := sidebarMenuFixture()
		eq(t, "branch", currentLabel(c.refs), "main")
		c.refs.Head = shared.HeadInfo{SHA: strp(followSHA("d")), Detached: true}
		c.refs.Branches = c.refs.Branches[1:2]
		eq(t, "detached", currentLabel(c.refs), "HEAD")
		c.refs.Head = shared.HeadInfo{Branch: strp("main"), Unborn: true}
		c.refs.Branches = nil
		eq(t, "unborn", currentLabel(c.refs), "")
	})
}

// TestLocalBranchMenu covers localBranchMenu.
func TestLocalBranchMenu(t *testing.T) {
	t.Run("current branch: Pull, disabled Checkout, Delete enabled, no merge/rebase", func(t *testing.T) {
		g, c, _ := sidebarMenuFixture()
		m := g.localBranchMenu(c, c.refs.Branches[0])
		eq(t, "checkout", sidebarItem(t, m, "Checkout").Disabled, true)
		sidebarIncludes(t, m, "Pull", "Push main")
		eq(t, "delete", sidebarItem(t, m, "Delete…").Disabled, false)
		sidebarNoPrefix(t, m, "Merge", "Rebase", "Fast-forward")
	})
	t.Run("behind branch offers fast-forward, merge and rebase", func(t *testing.T) {
		g, c, f := sidebarMenuFixture()
		m := g.localBranchMenu(c, c.refs.Branches[1])
		eq(t, "pull", slices.Contains(menuLabels(m), "Pull"), false)
		sidebarIncludes(t, m, []string{"Checkout", "Fast-forward to origin/feature/behind", "Push feature/behind", "Merge feature/behind into main", "Rebase main onto feature/behind", "Create branch here…", "Rename…", "Delete…", "Set upstream… (origin/feature/behind)", "Copy branch name", "Hide in graph", "Solo"}...)
		clickSidebar(t, m, f, "Fast-forward to origin/feature/behind", "FastForward", "/repo", "feature/behind", "origin/feature/behind")
		clickSidebar(t, m, f, "Merge feature/behind into main", "Merge", "/repo", "feature/behind")
		clickSidebar(t, m, f, "Rebase main onto feature/behind", "Rebase", "/repo", "feature/behind")
		clickSidebar(t, m, f, "Push feature/behind", "Push", "/repo", "feature/behind")
	})
	t.Run("no fast-forward for diverged or gone upstreams", func(t *testing.T) {
		g, c, _ := sidebarMenuFixture()
		for _, b := range c.refs.Branches[2:] {
			sidebarNoPrefix(t, g.localBranchMenu(c, b), "Fast-forward")
		}
	})
	t.Run("reflects hidden and solo state", func(t *testing.T) {
		g, c, _ := sidebarMenuFixture()
		b := c.refs.Branches[1]
		c.hidden[b.FullName] = true
		c.soloRef = b.FullName
		sidebarIncludes(t, g.localBranchMenu(c, b), "Show in graph", "Un-solo")
	})
	t.Run("uses HEAD as the merge target when detached and hides merge when unborn", func(t *testing.T) {
		g, c, _ := sidebarMenuFixture()
		b := c.refs.Branches[1]
		c.refs.Head = shared.HeadInfo{SHA: strp(followSHA("d")), Detached: true}
		c.refs.Branches = []shared.Ref{b}
		sidebarIncludes(t, g.localBranchMenu(c, b), "Merge feature/behind into HEAD")
		_, c, _ = sidebarMenuFixture()
		c.refs.Head = shared.HeadInfo{Branch: strp("main"), Unborn: true}
		sidebarNoPrefix(t, g.localBranchMenu(c, b), "Merge")
	})
	t.Run("Checkout calls checkoutRef", func(t *testing.T) {
		g, c, f := sidebarMenuFixture()
		m := g.localBranchMenu(c, c.refs.Branches[1])
		clickSidebar(t, m, f, "Checkout", "CheckoutRef", "/repo", c.refs.Branches[1])
	})
}

// TestNeverCleanUp covers Never clean up.
func TestNeverCleanUp(t *testing.T) {
	t.Run("is ticked for the repository’s kept branches, here and on the remote, and fixed when something else keeps them", func(t *testing.T) {
		g, c, _ := sidebarMenuFixture()
		pre, integration, eu := pullBranch("pre", "a", ""), pullBranch("int", "a", ""), pullBranch("env/eu", "a", "")
		c.refs.Branches = []shared.Ref{c.refs.Branches[0], pre, integration, eu}
		c.refs.Remotes = []shared.Ref{pullRemote("origin/main", "b"), pullRemote("origin/int", "b")}
		tab := &repoTab{Path: c.repo, Refs: &c.refs, Info: &shared.RepoInfo{KeptBranches: []string{"int", "env/*"}}}
		g.Tab = func(repo string) *repoTab {
			if repo == tab.Path {
				return tab
			}
			return nil
		}
		const keep = "Never clean up"
		m := g.localBranchMenu(c, pre)
		eq(t, "pre", sidebarItem(t, m, keep).Checked, false)
		item := sidebarItem(t, g.localBranchMenu(c, integration), keep)
		eq(t, "int", item.Checked, true)
		eq(t, "enabled", item.Disabled, false)
		eq(t, "remote", sidebarItem(t, g.remoteBranchMenu(c, c.refs.Remotes[1]), keep).Checked, true)
		item = sidebarItem(t, g.localBranchMenu(c, eu), "Never clean up (kept by env/*)")
		eq(t, "pattern", item.Checked && item.Disabled, true)
		eq(t, "default", sidebarItem(t, g.localBranchMenu(c, c.refs.Branches[0]), "Never clean up (default branch)").Disabled, true)
		order := menuLabels(m)
		i := slices.Index(order, keep)
		if i < 0 || i+1 >= len(order) || order[i+1] != "Delete…" {
			t.Errorf("order: %q", order)
		}
	})
}

// TestRemoteBranchMenu covers remoteBranchMenu.
func TestRemoteBranchMenu(t *testing.T) {
	t.Run("offers creating a tracking branch when none exists", func(t *testing.T) {
		g, c, f := sidebarMenuFixture()
		lonely := c.refs.Remotes[2]
		m := g.remoteBranchMenu(c, lonely)
		sidebarIncludes(t, m, "Checkout (create tracking branch)", "Merge origin/lonely into main", "Rebase main onto origin/lonely", "Delete from remote…")
		clickSidebar(t, m, f, "Checkout (create tracking branch)", "CheckoutRemote", "/repo", lonely)
		clickSidebar(t, m, f, "Delete from remote…", "DeleteRemoteBranch", "/repo", lonely)
	})
	t.Run("uses the existing tracking branch and offers fast-forwarding it", func(t *testing.T) {
		g, c, _ := sidebarMenuFixture()
		sidebarIncludes(t, g.remoteBranchMenu(c, c.refs.Remotes[1]), "Checkout feature/behind", "Fast-forward feature/behind to origin/feature/behind")
	})
	t.Run("disables checkout when the tracking branch is already checked out", func(t *testing.T) {
		g, c, _ := sidebarMenuFixture()
		eq(t, "checkout", sidebarItem(t, g.remoteBranchMenu(c, c.refs.Remotes[0]), "Checkout main").Disabled, true)
	})
}

// TestRemoteMenu covers remoteMenu.
func TestRemoteMenu(t *testing.T) {
	t.Run("names the provider and enables URL actions", func(t *testing.T) {
		g, c, f := sidebarMenuFixture()
		m := g.remoteMenu(c, sidebarRemote{name: "origin", url: sidebarURL, refs: c.refs.Remotes[:1]}, false)
		sidebarIncludes(t, m, []string{"Fetch origin", "Edit URL…", "Rename…", "Remove…", "Copy URL", "Open on GitHub", "Hide all branches in graph", "Manage remotes…"}...)
		eq(t, "provider", sidebarItem(t, m, "Open on GitHub").Disabled, false)
		sidebarHeader(t, m, "origin")
		clickSidebar(t, m, f, "Copy URL", "CopyText", sidebarURL, "Copied remote URL")
	})
	t.Run("disables actions that need a URL or configuration", func(t *testing.T) {
		g, c, _ := sidebarMenuFixture()
		c.remotes = nil
		m := g.remoteMenu(c, sidebarRemote{name: "ghost"}, true)
		for _, label := range []string{"Fetch ghost", "Edit URL…", "Copy URL", "Open in browser"} {
			eq(t, label, sidebarItem(t, m, label).Disabled, true)
		}
		eq(t, "branches", slices.ContainsFunc(m, func(i menuItem) bool {
			return i.Kind == menuAction && strings.Contains(i.Label, "branches in graph") && i.Disabled
		}), true)
	})
	t.Run("offers showing branches when all are hidden", func(t *testing.T) {
		g, c, _ := sidebarMenuFixture()
		r := c.refs.Remotes[0]
		c.hidden[r.FullName] = true
		sidebarIncludes(t, g.remoteMenu(c, sidebarRemote{name: "origin", refs: []shared.Ref{r}}, false), "Show all branches in graph")
	})
}

// TestTagStashSubmoduleAndSectionMenus covers tag, stash, submodule and section menus.
func TestTagStashSubmoduleAndSectionMenus(t *testing.T) {
	t.Run("tag menu", func(t *testing.T) {
		g, c, f := sidebarMenuFixture()
		tag := c.refs.Tags[0]
		m := g.tagMenu(c, tag)
		sidebarIncludes(t, m, []string{"Checkout (detached HEAD)", "Push tag", "Delete…", "Copy tag name", "Hide in graph"}...)
		eq(t, "push", sidebarItem(t, m, "Push tag").Disabled, false)
		clickSidebar(t, m, f, "Push tag", "PushTag", "/repo", "v1.0")
		c.remotes = nil
		eq(t, "no remote", sidebarItem(t, g.tagMenu(c, tag), "Push tag").Disabled, true)
	})
	t.Run("stash menu passes the stash index", func(t *testing.T) {
		g, c, f := sidebarMenuFixture()
		s := shared.Stash{Index: 2, Ref: "stash@{2}", SHA: followSHA("e"), BaseSHA: followSHA("a"), Message: "WIP on main: x"}
		m := g.stashMenu(c, s)
		eq(t, "labels", menuLabels(m), []string{"Apply stash", "Pop stash", "Delete stash…", "Copy stash message"})
		clickSidebar(t, m, f, "Apply stash", "ApplyStash", "/repo", 2)
		clickSidebar(t, m, f, "Pop stash", "PopStash", "/repo", 2)
		clickSidebar(t, m, f, "Delete stash…", "DropStash", "/repo", 2)
		clickSidebar(t, m, f, "Copy stash message", "CopyText", "WIP on main: x", "Copied stash message")
	})
	t.Run("submodule menu disables opening uninitialized submodules", func(t *testing.T) {
		g, c, _ := sidebarMenuFixture()
		m := g.submoduleMenu(c, shared.Submodule{Path: "libs/a", URL: "git@x:a.git", Status: "uninitialized"})
		eq(t, "open", sidebarItem(t, m, "Open submodule").Disabled, true)
		sidebarIncludes(t, m, "Initialize & update submodules")
	})
	t.Run("section menus", func(t *testing.T) {
		g, c, f := sidebarMenuFixture()
		state := sidebarContainerMenu{canExpandAll: true, expandAll: func() {}, collapseAll: func() {}}
		eq(t, "local", menuLabels(g.sectionMenu(c, "local", state)), []string{"Create branch…", "New worktree…", "Clean up branches…", "Branches never cleaned up…", "Recover lost commits…", "Expand all folders", "Collapse all folders"})
		sidebarIncludes(t, g.sectionMenu(c, "remote", state), "Add remote…")
		unborn := c
		unborn.refs.Head = shared.HeadInfo{Branch: strp("main"), Unborn: true}
		eq(t, "unborn", sidebarItem(t, g.sectionMenu(unborn, "tags", state), "Create tag at HEAD…").Disabled, true)
		clickSidebar(t, g.sectionMenu(c, "tags", state), f, "Create tag at HEAD…", "CreateTag", "/repo", followSHA("a"))
	})
}

// TestHeadMenu covers headMenu.
func TestHeadMenu(t *testing.T) {
	t.Run("detached HEAD: header with the short sha, create branch/tag, copy sha", func(t *testing.T) {
		g, c, _ := sidebarMenuFixture()
		m := g.headMenu(c, followSHA("d"))
		sidebarHeader(t, m, "Detached HEAD · ddddddd")
		eq(t, "labels", menuLabels(m), []string{"Create branch here…", "Create tag here…", "Copy commit SHA"})
	})
	t.Run("unborn branch: a single disabled hint", func(t *testing.T) {
		g, c, _ := sidebarMenuFixture()
		eq(t, "hint", g.headMenu(c, ""), []menuItem{{Label: "Make a first commit to create this branch", Disabled: true}})
	})
}
