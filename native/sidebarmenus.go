package main

import "github.com/PierreThiollent/adar-mygo/native/internal/shared"

// sidebarActions are the user-level operations invoked by sidebar menu callbacks.
type sidebarActions interface {
	CheckoutRef(repo string, ref shared.Ref)
	CheckoutRemote(repo string, ref shared.Ref)
	DeleteRemoteBranch(repo string, ref shared.Ref)
	FastForward(repo, branch, upstream string)
	Merge(repo, branch string)
	Rebase(repo, branch string)
	Push(repo, branch string)
	CopyText(text, message string)
	PushTag(repo, tag string)
	ApplyStash(repo string, index int)
	PopStash(repo string, index int)
	DropStash(repo string, index int)
	CreateTag(repo, sha string)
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
	// not ported
	return false
}

// currentLabel names the current branch or detached HEAD.
func currentLabel(refs shared.RefsResult) string {
	// not ported
	return ""
}

// localBranchMenu builds the local branch menu.
func (g sidebarMenus) localBranchMenu(c sidebarMenuContext, b shared.Ref) []menuItem {
	// not ported
	return nil
}

// remoteBranchMenu builds the tracking branch menu.
func (g sidebarMenus) remoteBranchMenu(c sidebarMenuContext, r shared.Ref) []menuItem {
	// not ported
	return nil
}

// remoteMenu builds the remote menu.
func (g sidebarMenus) remoteMenu(c sidebarMenuContext, r sidebarRemote, fetching bool) []menuItem {
	// not ported
	return nil
}

// tagMenu builds the tag menu.
func (g sidebarMenus) tagMenu(c sidebarMenuContext, tag shared.Ref) []menuItem {
	// not ported
	return nil
}

// stashMenu builds the stash menu.
func (g sidebarMenus) stashMenu(c sidebarMenuContext, s shared.Stash) []menuItem {
	// not ported
	return nil
}

// submoduleMenu builds the submodule menu.
func (g sidebarMenus) submoduleMenu(c sidebarMenuContext, sm shared.Submodule) []menuItem {
	// not ported
	return nil
}

// sectionMenu builds the section menu.
func (g sidebarMenus) sectionMenu(c sidebarMenuContext, id sectionID, state sidebarContainerMenu) []menuItem {
	// not ported
	return nil
}

// headMenu builds the HEAD menu.
func (g sidebarMenus) headMenu(c sidebarMenuContext, sha string) []menuItem {
	// not ported
	return nil
}
