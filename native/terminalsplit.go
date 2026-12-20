package main

import "github.com/PierreThiollent/adar-mygo/native/internal/shared"

// splitBackend starts or ends a terminal without depending on the terminal widget.
type splitBackend interface {
	TerminalOpen(shared.TerminalOpen) (shared.TerminalInfo, error)
	TerminalClose(string) error
}

// terminalWorkspace holds the terminal strip of one owner.
type terminalWorkspace struct {
	tabs   []terminalTab
	active string
}

// terminalChoice remembers where to start and which pane to return to.
type terminalChoice struct{ cwd, from string }

// terminalSplits models the workspace. MyGo signals will publish changes via c.Post
// and focusChoice will focus the first launcher button after layout.
type terminalSplits struct {
	backend     splitBackend
	focusChoice func(string)
	settings    shared.AppSettings
	infos       map[string]shared.TerminalInfo
	workspaces  map[string]terminalWorkspace
	focus       string
	choices     map[string]terminalChoice
}

// offerSplit offers a launcher next to the focused pane.
func (s *terminalSplits) offerSplit(owner, cwd string, dir paneAxis) string {
	// not ported
	return ""
}

// offerTab offers a launcher in a new tab.
func (s *terminalSplits) offerTab(owner, cwd string) string {
	// not ported
	return ""
}

// openTerminal starts the selected program and places its pane.
func (s *terminalSplits) openTerminal(owner, cwd, launcher, into string) (string, error) {
	// not ported
	return "", nil
}

// closeTerminal dismisses a choice or closes a live terminal.
func (s *terminalSplits) closeTerminal(id string) (bool, error) {
	// not ported
	return false, nil
}
