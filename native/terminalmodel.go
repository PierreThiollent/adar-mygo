package main

import "github.com/PierreThiollent/adar-mygo/native/internal/shared"

// terminalTabLabel separates a program name from its task.
type terminalTabLabel struct{ text, detail string }

// terminalTabSource combines a custom name with the pane supplying its label.
type terminalTabSource struct {
	name string
	info *shared.TerminalInfo
}

// terminalLabel names the foreground program.
func terminalLabel(info *shared.TerminalInfo) string {
	// not ported
	return ""
}

// taskOf extracts the agent task from the title.
func taskOf(info shared.TerminalInfo) string {
	// not ported
	return ""
}

// labelText joins a program and task.
func labelText(label terminalTabLabel) string {
	// not ported
	return ""
}

// tabLabel describes a terminal relative to its starting folder.
func tabLabel(info *shared.TerminalInfo, folder string) terminalTabLabel {
	// not ported
	return terminalTabLabel{}
}

// tabLabels numbers duplicate automatic labels.
func tabLabels(tabs []terminalTabSource, folder string) []terminalTabLabel {
	// not ported
	return nil
}

// shortFolder abbreviates home folders.
func shortFolder(cwd string) string {
	// not ported
	return ""
}

// ownerState selects the most urgent terminal state.
func ownerState(infos map[string]shared.TerminalInfo, owner string) *shared.AgentRunState {
	// not ported
	return nil
}

// ownerCount counts the owner's terminals.
func ownerCount(infos map[string]shared.TerminalInfo, owner string) int {
	// not ported
	return 0
}

// whereOf identifies a terminal's project or group.
func whereOf(owner string, tabs []repoTab, groups []shared.TabGroup) string {
	// not ported
	return ""
}

// changesText summarises uncommitted changes.
func changesText(status *shared.WorkingStatus) string {
	// not ported
	return ""
}

// noticeFor describes a terminal event worth reporting.
func noticeFor(info shared.TerminalInfo, tabs []repoTab, groups []shared.TabGroup) *shared.TerminalNotice {
	// not ported
	return nil
}

// shouldNotify checks the terminal notification preferences.
func shouldNotify(info shared.TerminalInfo, s shared.AppSettings) bool {
	// not ported
	return false
}

// closeQuestion warns about running programs and lost reminders.
func closeQuestion(terminals []shared.TerminalInfo, askRunning bool, running func([]shared.TerminalInfo) string, now int64, locale string) string {
	// not ported
	return ""
}
