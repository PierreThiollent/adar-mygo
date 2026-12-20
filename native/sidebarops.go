package main

import (
	"strings"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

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
	v := strings.TrimSpace(value)
	if strings.Contains(v, "/") {
		return "Remote names cannot contain “/”"
	}
	if p := validateRefName(v); p != "" {
		return p
	}
	if v != current && existing[v] {
		return "A remote with this name already exists"
	}
	return ""
}

// remoteFetchKey identifies one remote of one repository.
func remoteFetchKey(repo, remote string) string { return repo + "\x00" + remote }

// fetchRemote marks one remote busy during a fetch.
func (o *sidebarOps) fetchRemote(repo, remote string) bool {
	if o.busy["fetch:"+repo] != "" {
		o.Actions.Info("A fetch is already in progress")
		return false
	}
	key := remoteFetchKey(repo, remote)
	o.fetching[key] = true
	defer delete(o.fetching, key)
	return o.Actions.FetchRemote(repo, remote)
}

// renameRemote prompts for a different remote name.
func (o *sidebarOps) renameRemote(repo, name string) bool {
	next := o.Actions.Prompt("Rename remote "+name, name)
	if next == nil || strings.TrimSpace(*next) == name {
		return false
	}
	return o.Actions.RenameRemote(repo, name, strings.TrimSpace(*next))
}

// editRemoteURL prompts for a changed remote URL.
func (o *sidebarOps) editRemoteURL(repo, name, current string) bool {
	next := o.Actions.Prompt("Edit URL of "+name, current)
	if next == nil {
		return false
	}
	url := strings.TrimSpace(*next)
	if url == "" || url == current {
		return false
	}
	return o.Actions.SetRemoteURL(repo, name, url)
}

// updateSubmodules starts an update when idle.
func (o *sidebarOps) updateSubmodules(repo string) bool {
	if o.busy["submodules:"+repo] != "" {
		return false
	}
	return o.Actions.UpdateSubmodules(repo)
}

// setRefsHidden updates visibility in a single action.
func (o *sidebarOps) setRefsHidden(repo string, fullNames []string, hidden bool) {
	if len(fullNames) > 0 {
		o.Actions.SetRefsHidden(repo, fullNames, hidden)
	}
}

// selectRef selects the ref's commit and shows the graph.
// The graph pages the log in until the commit is loaded itself, so this does not.
func (o *sidebarOps) selectRef(repo string, ref shared.Ref) {
	o.Actions.Select(repo, selection{Kind: selectCommit, SHA: ref.SHA})
	o.Actions.ShowGraph(repo)
}
