package main

import "github.com/PierreThiollent/adar-mygo/native/internal/shared"

// sidebarOperations exposes only the Git actions, dialogs and tab changes needed here.
type sidebarOperations interface {
	FetchRemote(repo, remote string) bool
	RenameRemote(repo, remote, name string) bool
	SetRemoteURL(repo, remote, url string) bool
	UpdateSubmodules(repo string) bool
	SetRefsHidden(repo string, refs []string, hidden bool)
	Select(repo string, s selection)
	ShowGraph(repo string)
	EnsureCommitLoaded(repo, sha string)
	Prompt(title, current string) *string
	Info(message string)
}

// sidebarOps tracks busy fetches separately for each remote. MyGo signals
// will expose the busy maps and receive completion updates through c.Post.
type sidebarOps struct {
	Tab      func(repo string) *repoTab
	Actions  sidebarOperations
	busy     map[string]string
	fetching map[string]bool
}

// validateRemoteName reports invalid or duplicate names.
func validateRemoteName(value, current string, existing map[string]bool) string {
	// not ported
	return ""
}

// remoteFetchKey identifies one remote of one repository.
func remoteFetchKey(repo, remote string) string {
	// not ported
	return ""
}

// fetchRemote marks one remote busy during a fetch.
func (o *sidebarOps) fetchRemote(repo, remote string) bool {
	// not ported
	return false
}

// renameRemote prompts for a different remote name.
func (o *sidebarOps) renameRemote(repo, name string) bool {
	// not ported
	return false
}

// editRemoteURL prompts for a changed remote URL.
func (o *sidebarOps) editRemoteURL(repo, name, current string) bool {
	// not ported
	return false
}

// updateSubmodules starts an update when idle.
func (o *sidebarOps) updateSubmodules(repo string) bool {
	// not ported
	return false
}

// setRefsHidden updates visibility in a single action.
func (o *sidebarOps) setRefsHidden(repo string, fullNames []string, hidden bool) {
	// not ported

}

// selectRef selects the ref's commit and shows the graph.
func (o *sidebarOps) selectRef(repo string, ref shared.Ref) {
	// not ported

}
