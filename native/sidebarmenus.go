package main

import (
	"path/filepath"
	"slices"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// sidebarActions are the user-level operations invoked by sidebar menu callbacks.
type sidebarActions interface {
	CheckoutRef(repo string, ref shared.Ref)
	CheckoutRemote(repo string, ref shared.Ref)
	DeleteRemoteBranch(repo string, ref shared.Ref)
	FastForward(repo, branch, upstream string)
	Merge(repo, branch string)
	Rebase(repo, branch string)
	Push(repo, branch string)
	Pull(repo string)
	CopyText(text, message string)
	PushTag(repo, tag string)
	DeleteTag(repo string, ref shared.Ref)
	ApplyStash(repo string, index int)
	PopStash(repo string, index int)
	DropStash(repo string, index int)
	// Stash stashes every change, asking a message first when ask.
	Stash(repo string, ask bool)
	CreateTag(repo, sha string)
	// CreateBranch asks a new branch's name, at at ("" for HEAD).
	CreateBranch(repo, at string)
	RenameBranch(repo string, ref shared.Ref)
	DeleteBranch(repo string, ref shared.Ref)
	SetUpstream(repo string, ref shared.Ref)
	// SetKept adds a branch to the repository's branches never cleaned up, or takes it out.
	SetKept(repo, name string, kept bool)
	SetRefsHidden(repo string, refs []string, hidden bool)
	SetSoloRef(repo, ref string)
	// NewWorktree makes a worktree, with branch checked out ("" for a new one).
	NewWorktree(repo, branch string)
	OpenWorktree(repo, path string)
	CleanUpBranches(repo string)
	KeptBranches(repo string)
	RecoverLostCommits(repo string)
	FetchRemote(repo, name string)
	FetchAll(repo string)
	EditRemoteURL(repo, name, url string)
	RenameRemote(repo, name string)
	RemoveRemote(repo, name string)
	ManageRemotes(repo string)
	OpenURL(url string)
	OpenSubmodule(repo, path string)
	UpdateSubmodules(repo string)
	ShowInFolder(path string)
}

// sidebarMenus obtains the latest tab when a menu needs repository settings.
type sidebarMenus struct {
	Tab     func(repo string) *repoTab
	Actions sidebarActions
}

// sidebarMenuContext holds the refs and visibility state at the time of a click.
type sidebarMenuContext struct {
	repo    string
	refs    shared.RefsResult
	remotes []shared.RemoteInfo
	hidden  map[string]bool
	soloRef string
}

// sidebarRemote describes a remote and its tracking refs.
type sidebarRemote struct {
	name, url string
	refs      []shared.Ref
}

// sidebarContainerMenu supplies the actions available on a group of rows.
type sidebarContainerMenu struct {
	refs                   []shared.Ref
	canExpandAll           bool
	expandAll, collapseAll func()
}

// canFastForward checks for a live upstream strictly ahead of the branch.
func canFastForward(b shared.Ref) bool {
	return b.Upstream != "" && !b.UpstreamGone && deref(b.Behind) > 0 && deref(b.Ahead) == 0
}

// currentLabel names the current branch or detached HEAD.
func currentLabel(refs shared.RefsResult) string {
	if refs.Head.Unborn {
		return ""
	}
	if cur := currentBranch(&refs); cur != nil {
		return cur.Name
	}
	if refs.Head.Detached && refs.Head.SHA != nil {
		return "HEAD"
	}
	return ""
}

// visibilityItems hide or show a ref in the graph, and show it alone.
func (g sidebarMenus) visibilityItems(c sidebarMenuContext, ref shared.Ref) []menuItem {
	hidden, solo := c.hidden[ref.FullName], c.soloRef == ref.FullName
	hide := menuItem{Label: "Hide in graph", Icon: "eye-off"}
	if hidden {
		hide = menuItem{Label: "Show in graph", Icon: "eye"}
	}
	hide.OnClick = func() { g.Actions.SetRefsHidden(c.repo, []string{ref.FullName}, !hidden) }
	soloItem := menuItem{Label: "Solo", Icon: "crosshair", OnClick: func() { g.Actions.SetSoloRef(c.repo, ref.FullName) }}
	if solo {
		soloItem = menuItem{Label: "Un-solo", Icon: "crosshair", Checked: true, OnClick: func() { g.Actions.SetSoloRef(c.repo, "") }}
	}
	return []menuItem{hide, soloItem}
}

// shaItem copies a commit's hash.
func (g sidebarMenus) shaItem(sha string) menuItem {
	return menuItem{Label: "Copy commit SHA", Icon: "copy", OnClick: func() { g.Actions.CopyText(sha, "Copied commit SHA") }}
}

// mergeRebaseItems merge name into the current branch, or rebase it onto name.
func (g sidebarMenus) mergeRebaseItems(c sidebarMenuContext, name string) []menuItem {
	cur := currentLabel(c.refs)
	if cur == "" || cur == name {
		return nil
	}
	return []menuItem{
		{Label: "Merge " + name + " into " + cur, Icon: "git-merge", OnClick: func() { g.Actions.Merge(c.repo, name) }},
		{Label: "Rebase " + cur + " onto " + name, Icon: "git-pull-request-arrow", OnClick: func() { g.Actions.Rebase(c.repo, name) }},
	}
}

// keepItem keeps a branch from Clean up branches: ticked when the repository keeps it, and fixed, with the
// reason, when something else does (a pattern, the default branch…).
func (g sidebarMenus) keepItem(c sidebarMenuContext, name string) menuItem {
	var tab *repoTab
	if g.Tab != nil {
		tab = g.Tab(c.repo)
	}
	var rules keepRules
	if tab != nil && tab.Info != nil {
		rules.mine = tab.Info.KeptBranches
	}
	// The pull requests' default branch and the service's protected branches come with feature 10.
	why := keptBy(name, cleanupBase(&c.refs, nil, mainBranch(&c.refs, "")), rules)
	switch {
	case why == nil:
		return menuItem{Label: "Never clean up", Icon: "pin", OnClick: func() { g.Actions.SetKept(c.repo, name, true) }}
	case why.kind == keepMine && why.rule == name:
		return menuItem{Label: "Never clean up", Icon: "pin", Checked: true, OnClick: func() { g.Actions.SetKept(c.repo, name, false) }}
	}
	reason := "kept by " + why.rule
	switch why.kind {
	case keepBase:
		reason = "default branch"
	case keepEverywhere:
		reason = "kept everywhere"
	case keepProtected:
		reason = "protected on the service"
	}
	return menuItem{Label: "Never clean up (" + reason + ")", Icon: "pin", Checked: true, Disabled: true}
}

// sep is a menu's separator.
var sep = menuItem{Kind: menuSeparator}

// localBranchMenu builds the local branch menu.
func (g sidebarMenus) localBranchMenu(c sidebarMenuContext, b shared.Ref) []menuItem {
	act, repo := g.Actions, c.repo
	isCur := b.IsHead
	items := []menuItem{{Kind: menuHeader, Label: b.Name}}
	if b.Worktree != "" {
		items = append(items, menuItem{Label: "Open worktree " + folderName(b.Worktree), Icon: "folder-git-2", OnClick: func() { act.OpenWorktree(repo, b.Worktree) }})
	} else {
		items = append(items, menuItem{Label: "Checkout", Icon: "check", Disabled: isCur, OnClick: func() { act.CheckoutRef(repo, b) }})
		if !isCur {
			items = append(items, menuItem{Label: "Check out in a new worktree…", Icon: "folder-git-2", OnClick: func() { act.NewWorktree(repo, b.Name) }})
		}
	}
	switch {
	case isCur:
		items = append(items, menuItem{Label: "Pull", Icon: "download", OnClick: func() { act.Pull(repo) }})
	case canFastForward(b):
		items = append(items, menuItem{Label: "Fast-forward to " + b.Upstream, Icon: "fast-forward", OnClick: func() { act.FastForward(repo, b.Name, b.Upstream) }})
	}
	items = append(items, menuItem{Label: "Push " + b.Name, Icon: "upload", OnClick: func() { act.Push(repo, b.Name) }}, sep)
	items = append(items, g.mergeRebaseItems(c, b.Name)...)
	upstream := "Set upstream…"
	if b.Upstream != "" {
		upstream = "Set upstream… (" + b.Upstream + ")"
	}
	// Clean up merged branches comes with feature 4, and the branch's pull requests with feature 10.
	items = append(items, sep,
		menuItem{Label: "Create branch here…", Icon: "git-branch-plus", OnClick: func() { act.CreateBranch(repo, b.Name) }},
		menuItem{Label: "Create tag here…", Icon: "tag", OnClick: func() { act.CreateTag(repo, b.SHA) }},
		menuItem{Label: "Rename…", Icon: "pencil", OnClick: func() { act.RenameBranch(repo, b) }},
		g.keepItem(c, b.Name),
		menuItem{Label: "Delete…", Icon: "trash", Danger: true, OnClick: func() { act.DeleteBranch(repo, b) }},
		menuItem{Label: upstream, Icon: "link", OnClick: func() { act.SetUpstream(repo, b) }},
		sep,
		menuItem{Label: "Copy branch name", Icon: "copy", OnClick: func() { act.CopyText(b.Name, "Copied branch name") }},
		g.shaItem(b.SHA),
		sep)
	return append(items, g.visibilityItems(c, b)...)
}

// remoteBranchMenu builds the tracking branch menu.
func (g sidebarMenus) remoteBranchMenu(c sidebarMenuContext, r shared.Ref) []menuItem {
	act, repo := g.Actions, c.repo
	var local *shared.Ref
	for i, b := range c.refs.Branches {
		if b.Upstream == r.Name {
			local = &c.refs.Branches[i]
			break
		}
	}
	checkout := menuItem{Label: "Checkout (create tracking branch)", Icon: "check", OnClick: func() { act.CheckoutRemote(repo, r) }}
	if local != nil {
		checkout.Label, checkout.Disabled = "Checkout "+local.Name, local.IsHead
	}
	items := []menuItem{{Kind: menuHeader, Label: r.Name}, checkout}
	if local != nil && !local.IsHead && canFastForward(*local) {
		name := local.Name
		items = append(items, menuItem{Label: "Fast-forward " + name + " to " + r.Name, Icon: "fast-forward", OnClick: func() { act.FastForward(repo, name, r.Name) }})
	}
	items = append(items, sep)
	items = append(items, g.mergeRebaseItems(c, r.Name)...)
	items = append(items, sep,
		menuItem{Label: "Create branch here…", Icon: "git-branch-plus", OnClick: func() { act.CreateBranch(repo, r.Name) }},
		g.keepItem(c, remoteBranchName(r)),
		menuItem{Label: "Delete from remote…", Icon: "trash", Danger: true, OnClick: func() { act.DeleteRemoteBranch(repo, r) }},
		sep,
		menuItem{Label: "Copy branch name", Icon: "copy", OnClick: func() { act.CopyText(r.Name, "Copied branch name") }},
		g.shaItem(r.SHA),
		sep)
	return append(items, g.visibilityItems(c, r)...)
}

// remoteMenu builds the remote menu.
func (g sidebarMenus) remoteMenu(c sidebarMenuContext, r sidebarRemote, fetching bool) []menuItem {
	act, repo := g.Actions, c.repo
	var web, provider string
	if r.url != "" {
		web, provider = shared.RemoteWebURL(r.url), shared.RemoteProvider(r.url)
	}
	names := make([]string, len(r.refs))
	allHidden := len(r.refs) > 0
	for i, ref := range r.refs {
		names[i] = ref.FullName
		allHidden = allHidden && c.hidden[ref.FullName]
	}
	configured := slices.ContainsFunc(c.remotes, func(x shared.RemoteInfo) bool { return x.Name == r.name })
	open := "Open in browser"
	if provider != "" {
		open = "Open on " + provider
	}
	visibility := menuItem{Label: "Hide all branches in graph", Icon: "eye-off", Disabled: len(names) == 0, OnClick: func() { act.SetRefsHidden(repo, names, true) }}
	if allHidden {
		visibility = menuItem{Label: "Show all branches in graph", Icon: "eye", OnClick: func() { act.SetRefsHidden(repo, names, false) }}
	}
	return []menuItem{
		{Kind: menuHeader, Label: r.name},
		{Label: "Fetch " + r.name, Icon: "refresh-cw", Disabled: fetching, OnClick: func() { act.FetchRemote(repo, r.name) }},
		sep,
		{Label: "Edit URL…", Icon: "pencil", Disabled: !configured, OnClick: func() { act.EditRemoteURL(repo, r.name, r.url) }},
		{Label: "Rename…", Icon: "pencil", Disabled: !configured, OnClick: func() { act.RenameRemote(repo, r.name) }},
		{Label: "Remove…", Icon: "trash", Danger: true, Disabled: !configured, OnClick: func() { act.RemoveRemote(repo, r.name) }},
		sep,
		{Label: "Copy URL", Icon: "copy", Disabled: r.url == "", OnClick: func() { act.CopyText(r.url, "Copied remote URL") }},
		{Label: open, Icon: "external-link", Disabled: web == "", OnClick: func() { act.OpenURL(web) }},
		sep,
		visibility,
		{Label: "Manage remotes…", Icon: "settings", OnClick: func() { act.ManageRemotes(repo) }},
	}
}

// tagMenu builds the tag menu.
func (g sidebarMenus) tagMenu(c sidebarMenuContext, tag shared.Ref) []menuItem {
	act, repo := g.Actions, c.repo
	items := []menuItem{
		{Kind: menuHeader, Label: tag.Name},
		{Label: "Checkout (detached HEAD)", Icon: "check", OnClick: func() { act.CheckoutRef(repo, tag) }},
		{Label: "Create branch here…", Icon: "git-branch-plus", OnClick: func() { act.CreateBranch(repo, tag.Name) }},
		sep,
	}
	// Merging a tag, not rebasing onto it.
	if merge := g.mergeRebaseItems(c, tag.Name); len(merge) > 0 {
		items = append(items, merge[0])
	}
	items = append(items, sep,
		menuItem{Label: "Push tag", Icon: "upload", Disabled: len(c.remotes) == 0, OnClick: func() { act.PushTag(repo, tag.Name) }},
		menuItem{Label: "Delete…", Icon: "trash", Danger: true, OnClick: func() { act.DeleteTag(repo, tag) }},
		sep,
		menuItem{Label: "Copy tag name", Icon: "copy", OnClick: func() { act.CopyText(tag.Name, "Copied tag name") }},
		g.shaItem(tag.SHA),
		sep)
	return append(items, g.visibilityItems(c, tag)...)
}

// stashMenu builds the stash menu.
func (g sidebarMenus) stashMenu(c sidebarMenuContext, s shared.Stash) []menuItem {
	act, repo := g.Actions, c.repo
	return []menuItem{
		{Kind: menuHeader, Label: s.Ref},
		{Label: "Apply stash", Icon: "archive-restore", OnClick: func() { act.ApplyStash(repo, s.Index) }},
		{Label: "Pop stash", Icon: "archive", OnClick: func() { act.PopStash(repo, s.Index) }},
		{Label: "Delete stash…", Icon: "trash", Danger: true, OnClick: func() { act.DropStash(repo, s.Index) }},
		sep,
		{Label: "Copy stash message", Icon: "copy", OnClick: func() { act.CopyText(s.Message, "Copied stash message") }},
	}
}

// submoduleMenu builds the submodule menu.
func (g sidebarMenus) submoduleMenu(c sidebarMenuContext, sm shared.Submodule) []menuItem {
	act, repo := g.Actions, c.repo
	initialized := sm.Status != "uninitialized"
	update := "Initialize & update submodules"
	if initialized {
		update = "Update submodules"
	}
	items := []menuItem{
		{Kind: menuHeader, Label: sm.Path},
		{Label: "Open submodule", Icon: "box", Disabled: !initialized, OnClick: func() { act.OpenSubmodule(repo, sm.Path) }},
		{Label: update, Icon: "refresh-cw", OnClick: func() { act.UpdateSubmodules(repo) }},
		sep,
		{Label: "Copy path", Icon: "copy", OnClick: func() { act.CopyText(sm.Path, "Copied submodule path") }},
		{Label: "Copy URL", Icon: "copy", Disabled: sm.URL == "", OnClick: func() { act.CopyText(sm.URL, "Copied submodule URL") }},
		{Label: revealLabel(), Icon: "folder-open", Disabled: !initialized, OnClick: func() { act.ShowInFolder(filepath.Join(repo, filepath.FromSlash(sm.Path))) }},
	}
	if sm.SHA != nil {
		items = append(items, g.shaItem(*sm.SHA))
	}
	return items
}

// sectionMenu builds the section menu.
func (g sidebarMenus) sectionMenu(c sidebarMenuContext, id sectionID, state sidebarContainerMenu) []menuItem {
	act, repo := g.Actions, c.repo
	noHead := c.refs.Head.SHA == nil
	var expand []menuItem
	if state.canExpandAll {
		expand = []menuItem{{Label: "Expand all folders", OnClick: state.expandAll}, {Label: "Collapse all folders", OnClick: state.collapseAll}}
	}
	switch id {
	case sectionWorktrees:
		// The left panel adds "Forget missing worktrees" when one is missing.
		return []menuItem{{Label: "New worktree…", Icon: "folder-git-2", Disabled: noHead, OnClick: func() { act.NewWorktree(repo, "") }}}
	case sectionLocal:
		items := []menuItem{
			{Label: "Create branch…", Icon: "plus", Disabled: noHead, OnClick: func() { act.CreateBranch(repo, "") }},
			{Label: "New worktree…", Icon: "folder-git-2", Disabled: noHead, OnClick: func() { act.NewWorktree(repo, "") }},
			{Label: "Clean up branches…", Icon: "brush-cleaning", Disabled: noHead, OnClick: func() { act.CleanUpBranches(repo) }},
			{Label: "Branches never cleaned up…", Icon: "pin", OnClick: func() { act.KeptBranches(repo) }},
			{Label: "Recover lost commits…", Icon: "history", OnClick: func() { act.RecoverLostCommits(repo) }},
			sep,
		}
		items = append(items, expand...)
		return append(append(items, sep), g.bulkVisibility(c, state.refs, "local branches")...)
	case sectionRemote:
		items := []menuItem{
			{Label: "Add remote…", Icon: "plus", OnClick: func() { act.ManageRemotes(repo) }},
			{Label: "Fetch all", Icon: "refresh-cw", Disabled: len(c.remotes) == 0, OnClick: func() { act.FetchAll(repo) }},
			sep,
		}
		items = append(items, expand...)
		return append(append(items, sep), g.bulkVisibility(c, state.refs, "remote branches")...)
	case sectionTags:
		items := []menuItem{{Label: "Create tag at HEAD…", Icon: "tag", Disabled: noHead, OnClick: func() {
			if !noHead {
				act.CreateTag(repo, *c.refs.Head.SHA)
			}
		}}, sep}
		return append(items, g.bulkVisibility(c, state.refs, "tags")...)
	case sectionStashes:
		return []menuItem{{Label: "Stash changes…", Icon: "archive", OnClick: func() { act.Stash(repo, true) }}}
	case sectionSubmodules:
		return []menuItem{{Label: "Update submodules", Icon: "refresh-cw", OnClick: func() { act.UpdateSubmodules(repo) }}}
	}
	// The pull requests' section comes with feature 10.
	return nil
}

// bulkVisibility hides all of refs from the graph, or shows them all again.
func (g sidebarMenus) bulkVisibility(c sidebarMenuContext, refs []shared.Ref, what string) []menuItem {
	if len(refs) == 0 {
		return nil
	}
	names := make([]string, len(refs))
	allHidden := true
	for i, r := range refs {
		names[i] = r.FullName
		allHidden = allHidden && c.hidden[r.FullName]
	}
	if allHidden {
		return []menuItem{{Label: "Show all " + what + " in graph", Icon: "eye", OnClick: func() { g.Actions.SetRefsHidden(c.repo, names, false) }}}
	}
	return []menuItem{{Label: "Hide all " + what + " in graph", Icon: "eye-off", OnClick: func() { g.Actions.SetRefsHidden(c.repo, names, true) }}}
}

// folderMenu is the menu of a folder of branches: open or close it, its subfolders, hide its branches.
func (g sidebarMenus) folderMenu(c sidebarMenuContext, label string, expanded bool, toggle func(), state sidebarContainerMenu) []menuItem {
	toggleLabel := "Expand"
	if expanded {
		toggleLabel = "Collapse"
	}
	items := []menuItem{{Kind: menuHeader, Label: label}, {Label: toggleLabel, OnClick: toggle}}
	if state.canExpandAll {
		items = append(items, menuItem{Label: "Expand all subfolders", OnClick: state.expandAll}, menuItem{Label: "Collapse all subfolders", OnClick: state.collapseAll})
	}
	return append(append(items, sep), g.bulkVisibility(c, state.refs, "branches")...)
}

// headMenu builds the HEAD menu.
func (g sidebarMenus) headMenu(c sidebarMenuContext, sha string) []menuItem {
	if sha == "" {
		return []menuItem{{Label: "Make a first commit to create this branch", Disabled: true}}
	}
	return []menuItem{
		{Kind: menuHeader, Label: "Detached HEAD · " + short(sha)},
		{Label: "Create branch here…", Icon: "git-branch-plus", OnClick: func() { g.Actions.CreateBranch(c.repo, sha) }},
		{Label: "Create tag here…", Icon: "tag", OnClick: func() { g.Actions.CreateTag(c.repo, sha) }},
		sep,
		g.shaItem(sha),
	}
}
