package main

import (
	"maps"
	"strings"
	"testing"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// fakeSidebarOps records user actions, prompt answers and graph navigation.
type fakeSidebarOps struct {
	calls                   [][]any
	answers                 []*string
	onFetch                 func()
	informed, paged         bool
	selected                selection
	selectedRepo, graphRepo string
}

// sidebarOpsFixture starts with no busy operations.
func sidebarOpsFixture() (*sidebarOps, *fakeSidebarOps) {
	f := &fakeSidebarOps{}
	return &sidebarOps{Tab: func(string) *repoTab { return nil }, Actions: f, busy: map[string]string{}, fetching: map[string]bool{}}, f
}

// FetchRemote samples busy state during the operation.
func (f *fakeSidebarOps) FetchRemote(repo, name string) bool {
	f.calls = append(f.calls, []any{"fetch", repo, name})
	if f.onFetch != nil {
		f.onFetch()
	}
	return true
}

// RenameRemote records the requested name.
func (f *fakeSidebarOps) RenameRemote(repo, name, next string) bool {
	f.calls = append(f.calls, []any{"rename", repo, name, next})
	return true
}

// SetRemoteURL records the new URL.
func (f *fakeSidebarOps) SetRemoteURL(repo, name, url string) bool {
	f.calls = append(f.calls, []any{"url", repo, name, url})
	return true
}

// UpdateSubmodules records an update.
func (f *fakeSidebarOps) UpdateSubmodules(repo string) bool {
	f.calls = append(f.calls, []any{"update", repo})
	return true
}

// SetRefsHidden records the complete visibility change.
func (f *fakeSidebarOps) SetRefsHidden(repo string, refs []string, hidden bool) {
	f.calls = append(f.calls, []any{"hide", repo, refs, hidden})
}

// Select records the tab selection.
func (f *fakeSidebarOps) Select(repo string, s selection) { f.selectedRepo = repo; f.selected = s }

// ShowGraph records which tab should show the graph.
func (f *fakeSidebarOps) ShowGraph(repo string) { f.graphRepo = repo }

// EnsureCommitLoaded detects unexpected log paging.
func (f *fakeSidebarOps) EnsureCommitLoaded(repo, sha string) { f.paged = true }

// Info records a toast.
func (f *fakeSidebarOps) Info(message string) { f.informed = true }

// Prompt consumes one scripted answer.
func (f *fakeSidebarOps) Prompt(title, current string) *string {
	if len(f.answers) == 0 {
		return nil
	}
	a := f.answers[0]
	f.answers = f.answers[1:]
	return a
}

// TestValidateRemoteName covers validateRemoteName.
func TestValidateRemoteName(t *testing.T) {
	t.Run("accepts a new valid name and the unchanged name", func(t *testing.T) {
		existing := map[string]bool{"origin": true, "upstream": true}
		for _, name := range []string{"fork", "origin"} {
			eq(t, name, validateRemoteName(name, "origin", existing), "")
		}
	})
	t.Run("rejects duplicates, slashes and invalid ref names", func(t *testing.T) {
		existing := map[string]bool{"origin": true, "upstream": true}
		for name, part := range map[string]string{"upstream": "already exists", "a/b": "/", "bad name": "Spaces", "  ": "required"} {
			eq(t, name, strings.Contains(validateRemoteName(name, "origin", existing), part), true)
		}
	})
}

// TestRemoteActionsDelegateToActionsGit covers remote actions delegate to actions/git.
func TestRemoteActionsDelegateToActionsGit(t *testing.T) {
	t.Run("fetchRemote marks only that remote busy while git.fetchRemote runs", func(t *testing.T) {
		ops, f := sidebarOpsFixture()
		var seen map[string]bool
		f.onFetch = func() { seen = maps.Clone(ops.fetching) }
		eq(t, "fetch", ops.fetchRemote("/r", "origin"), true)
		eq(t, "calls", f.calls, [][]any{{"fetch", "/r", "origin"}})
		eq(t, "during", seen, map[string]bool{remoteFetchKey("/r", "origin"): true})
		eq(t, "after", len(ops.fetching), 0)
	})
	t.Run("fetchRemote refuses while another fetch runs", func(t *testing.T) {
		ops, f := sidebarOpsFixture()
		ops.busy["fetch:/r"] = "Fetching…"
		eq(t, "busy", ops.fetchRemote("/r", "origin"), false)
		eq(t, "calls", len(f.calls), 0)
		eq(t, "toast", f.informed, true)
	})
	t.Run("renameRemote prompts then calls git.renameRemote with the trimmed name", func(t *testing.T) {
		ops, f := sidebarOpsFixture()
		f.answers = []*string{strp(" fork ")}
		ops.renameRemote("/r", "origin")
		eq(t, "rename", f.calls, [][]any{{"rename", "/r", "origin", "fork"}})
	})
	t.Run("renameRemote does nothing when cancelled or unchanged", func(t *testing.T) {
		ops, f := sidebarOpsFixture()
		f.answers = []*string{nil, strp("origin")}
		ops.renameRemote("/r", "origin")
		ops.renameRemote("/r", "origin")
		eq(t, "calls", len(f.calls), 0)
	})
	t.Run("editRemoteUrl only saves a changed, non-empty URL", func(t *testing.T) {
		ops, f := sidebarOpsFixture()
		f.answers = []*string{strp("git@x:a.git"), strp(" git@x:b.git ")}
		ops.editRemoteURL("/r", "origin", "git@x:a.git")
		eq(t, "unchanged", len(f.calls), 0)
		ops.editRemoteURL("/r", "origin", "git@x:a.git")
		eq(t, "changed", f.calls, [][]any{{"url", "/r", "origin", "git@x:b.git"}})
	})
	t.Run("updateSubmodules skips while already running", func(t *testing.T) {
		ops, f := sidebarOpsFixture()
		ops.busy["submodules:/r"] = "Updating…"
		eq(t, "busy", ops.updateSubmodules("/r"), false)
		clear(ops.busy)
		eq(t, "idle", ops.updateSubmodules("/r"), true)
		eq(t, "calls", f.calls, [][]any{{"update", "/r"}})
	})
	t.Run("setRefsHidden uses the store bulk action once", func(t *testing.T) {
		ops, f := sidebarOpsFixture()
		ops.setRefsHidden("/r", nil, true)
		eq(t, "empty", len(f.calls), 0)
		names := []string{"refs/heads/a", "refs/heads/b"}
		ops.setRefsHidden("/r", names, true)
		eq(t, "bulk", f.calls, [][]any{{"hide", "/r", names, true}})
	})
}

// TestSidebarOpsSelection covers selection.
func TestSidebarOpsSelection(t *testing.T) {
	t.Run("selects the commit and shows the graph without paging the log itself", func(t *testing.T) {
		ops, f := sidebarOpsFixture()
		ops.selectRef("/r", shared.Ref{Name: "main", FullName: "refs/heads/main", Type: "branch", SHA: "abc"})
		eq(t, "selection", f.selected, selection{Kind: selectCommit, SHA: "abc"})
		eq(t, "repo", f.selectedRepo, "/r")
		eq(t, "graph", f.graphRepo, "/r")
		eq(t, "paged", f.paged, false)
	})
}
