package main

import (
	"testing"

	"github.com/PierreThiollent/adar-mygo/internal/shared"
)

const splitOwner = "/p/landing"
const splitSite = splitOwner + "/site"

// splitFake captures launches, closures and focus requests.
type splitFake struct {
	opened          []shared.TerminalOpen
	closed, focused []string
	next            shared.TerminalInfo
	beforeOpen      func()
}

// TerminalOpen can simulate a dismissed choice while startup is pending.
func (f *splitFake) TerminalOpen(o shared.TerminalOpen) (shared.TerminalInfo, error) {
	f.opened = append(f.opened, o)
	if f.beforeOpen != nil {
		f.beforeOpen()
	}
	return f.next, nil
}

// TerminalClose records the affected terminal.
func (f *splitFake) TerminalClose(id string) error { f.closed = append(f.closed, id); return nil }

// splitInfo describes a shell in the test workspace.
func splitInfo(id, cwd string) shared.TerminalInfo {
	return shared.TerminalInfo{ID: id, Owner: splitOwner, Cwd: cwd, Launcher: "shell", Process: "zsh"}
}

// splitFixture begins with the keyboard in a shell below the project root.
func splitFixture() (*terminalSplits, *splitFake) {
	f := &splitFake{}
	return &terminalSplits{backend: f, focusChoice: func(id string) { f.focused = append(f.focused, id) }, settings: shared.DefaultSettings, infos: map[string]shared.TerminalInfo{"t1": splitInfo("t1", splitSite)}, workspaces: map[string]terminalWorkspace{splitOwner: {tabs: []terminalTab{{id: "tab1", tree: pane("t1"), focused: "t1"}}, active: "tab1"}}, focus: "t1", choices: map[string]terminalChoice{}}, f
}

// splitTab verifies the requested tab exists.
func splitTab(t *testing.T, s *terminalSplits, i int) terminalTab {
	t.Helper()
	tabs := s.workspaces[splitOwner].tabs
	if len(tabs) <= i {
		t.Fatalf("missing tab %d", i)
	}
	return tabs[i]
}

// splitTrees lists the current tabs' pane trees.
func splitTrees(s *terminalSplits) []*paneTree {
	var out []*paneTree
	for _, tab := range s.workspaces[splitOwner].tabs {
		out = append(out, tab.tree)
	}
	return out
}

// checkChoiceClose expects a successful dismissal.
func checkChoiceClose(t *testing.T, s *terminalSplits, id string) {
	t.Helper()
	if ok, err := s.closeTerminal(id); !ok || err != nil {
		t.Errorf("close = %v, %v", ok, err)
	}
}

// TestSplittingATerminal covers splitting a terminal.
func TestSplittingATerminal(t *testing.T) {
	t.Run("offers what to start in the new pane, and starts nothing", func(t *testing.T) {
		s, f := splitFixture()
		id := s.offerSplit(splitOwner, splitOwner, "row")
		eq(t, "choice", id != "" && isChoice(id), true)
		tab := splitTab(t, s, 0)
		eq(t, "panes", panesOf(tab.tree), []string{"t1", id})
		eq(t, "focused", tab.focused, id)
		eq(t, "origin", s.choices[id], terminalChoice{splitSite, "t1"})
		eq(t, "no open", len(f.opened), 0)
		eq(t, "focus shell choice", f.focused, []string{id})
	})
	t.Run("starts what was chosen in that pane", func(t *testing.T) {
		s, f := splitFixture()
		id := s.offerSplit(splitOwner, splitOwner, "column")
		f.next = splitInfo("t2", splitSite)
		got, err := s.openTerminal(splitOwner, splitSite, "claude", id)
		if err != nil {
			t.Error(err)
		}
		eq(t, "new", got, "t2")
		eq(t, "open", f.opened, []shared.TerminalOpen{{Owner: splitOwner, Cwd: splitSite, Cols: 80, Rows: 24, Launcher: "claude"}})
		eq(t, "tabs", len(s.workspaces[splitOwner].tabs), 1)
		tab := splitTab(t, s, 0)
		eq(t, "tree", tab.tree, testSplit("column", .5, pane("t1"), pane("t2")))
		eq(t, "focus", tab.focused, "t2")
		eq(t, "choices", len(s.choices), 0)
	})
	t.Run("closed with nothing chosen, gives the keyboard back to the pane it was split from", func(t *testing.T) {
		s, f := splitFixture()
		id := s.offerSplit(splitOwner, splitOwner, "row")
		s.focus = id
		checkChoiceClose(t, s, id)
		tab := splitTab(t, s, 0)
		eq(t, "tree", tab.tree, pane("t1"))
		eq(t, "focused", tab.focused, "t1")
		eq(t, "choices", len(s.choices), 0)
		eq(t, "focus", s.focus, "")
		eq(t, "no close", len(f.closed), 0)
	})
	t.Run("opens what was chosen in a tab of its own when the choice was closed meanwhile", func(t *testing.T) {
		s, f := splitFixture()
		id := s.offerSplit(splitOwner, splitOwner, "row")
		f.next = splitInfo("t2", splitSite)
		f.beforeOpen = func() {
			if _, err := s.closeTerminal(id); err != nil {
				t.Error(err)
			}
		}
		if _, err := s.openTerminal(splitOwner, splitOwner, "", id); err != nil {
			t.Error(err)
		}
		eq(t, "trees", splitTrees(s), []*paneTree{pane("t1"), pane("t2")})
	})
}
