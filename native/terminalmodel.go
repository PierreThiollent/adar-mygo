package main

import (
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// terminalTabLabel separates a program name from its task.
type terminalTabLabel struct{ text, detail string }

// terminalTabSource combines a custom name with the pane supplying its label.
type terminalTabSource struct {
	name string
	info *shared.TerminalInfo
}

// terminalLabel names the foreground program.
// The launcher or agent while its program runs, else the command the shell says it runs, else the program in front.
func terminalLabel(info *shared.TerminalInfo) string {
	switch {
	case info == nil:
		return "terminal"
	case info.Busy:
		return cmpOr(info.Name, cmpOr(info.Command, cmpOr(info.Process, "shell")))
	}
	return cmpOr(info.Process, "shell")
}

// agentTitles are what agents call their terminal before they have a task to name.
var agentTitles = map[string]bool{"claude code": true, "claude": true, "codex": true, "openai codex": true}

// titleMarks are the marks an agent puts in front of its title ("✳ Fix the login form").
var titleMarks = regexp.MustCompile(`^(?:[\p{S}\p{P}]\s+)+`)

// actionRequired is what Codex adds to its title while it waits.
var actionRequired = regexp.MustCompile(`(?i)^action required$`)

// lastPart is the last part of a path.
func lastPart(p string) string {
	parts := strings.FieldsFunc(p, func(r rune) bool { return r == '/' || r == '\\' })
	if len(parts) == 0 {
		return ""
	}
	return parts[len(parts)-1]
}

// taskOf extracts the agent task from the title.
// "✳ Fix the login form" → "Fix the login form"; "" while the title only names the program. Codex's folder and its
// "Action Required" are left out too.
func taskOf(info shared.TerminalInfo) string {
	folders := map[string]bool{strings.ToLower(lastPart(info.Cwd)): true, strings.ToLower(lastPart(info.Owner)): true}
	var kept []string
	for _, part := range strings.Split(titleMarks.ReplaceAllString(info.Title, ""), " | ") {
		part = strings.TrimSpace(part)
		if part != "" && !folders[strings.ToLower(part)] && !actionRequired.MatchString(part) {
			kept = append(kept, part)
		}
	}
	task := strings.Join(kept, " | ")
	low := strings.ToLower(task)
	if task == "" || agentTitles[low] {
		return ""
	}
	for _, own := range []string{info.Name, info.Process, info.Command} {
		if own != "" && strings.ToLower(own) == low {
			return ""
		}
	}
	// A shell's own title for what it runs is the command again, perhaps cut short.
	if info.Command != "" && strings.HasPrefix(strings.ToLower(info.Command), strings.TrimSuffix(strings.TrimSuffix(low, "..."), "…")) {
		return ""
	}
	return task
}

// labelText joins a program and task.
func labelText(label terminalTabLabel) string {
	if label.detail != "" {
		return label.text + " · " + label.detail
	}
	return label.text
}

// placeOf is the folder an idle shell is in, by its own name; "" in the folder its terminals start in.
func placeOf(cwd, folder string) string {
	trim := func(p string) string {
		if len(p) > 1 {
			return strings.TrimRight(p, "/\\")
		}
		return p
	}
	if cwd == "" || trim(cwd) == trim(folder) {
		return ""
	}
	if shortFolder(trim(cwd)) == "~" {
		return "~"
	}
	return cmpOr(lastPart(trim(cwd)), cwd)
}

// tabLabel describes a terminal relative to its starting folder.
func tabLabel(info *shared.TerminalInfo, folder string) terminalTabLabel {
	switch {
	case info == nil:
		return terminalTabLabel{text: "terminal"}
	case info.Busy:
		detail := ""
		if info.Name != "" {
			detail = taskOf(*info)
		}
		return terminalTabLabel{text: terminalLabel(info), detail: detail}
	}
	return terminalTabLabel{text: cmpOr(placeOf(info.Cwd, folder), cmpOr(info.Process, "shell"))}
}

// tabLabels numbers duplicate automatic labels.
func tabLabels(tabs []terminalTabSource, folder string) []terminalTabLabel {
	seen := map[string]int{}
	out := make([]terminalTabLabel, len(tabs))
	for i, t := range tabs {
		if t.name != "" {
			out[i] = terminalTabLabel{text: t.name}
			continue
		}
		label := tabLabel(t.info, folder)
		key := labelText(label)
		seen[key]++
		if n := seen[key]; n > 1 {
			label.text += " " + strconv.Itoa(n)
		}
		out[i] = label
	}
	return out
}

// homePrefix matches a folder under the user's home, told by the path itself.
var homePrefix = regexp.MustCompile(`^(/Users/[^/]+|/home/[^/]+|[A-Za-z]:\\Users\\[^\\]+)(?:[\\/]|$)`)

// shortFolder abbreviates home folders.
func shortFolder(cwd string) string {
	if m := homePrefix.FindStringSubmatch(cwd); m != nil {
		return "~" + cwd[len(m[1]):]
	}
	return cwd
}

// ownerState selects the most urgent terminal state.
func ownerState(infos map[string]shared.TerminalInfo, owner string) *shared.AgentRunState {
	var states []shared.AgentRunState
	for _, t := range infos {
		if t.Owner == owner && t.State != nil {
			states = append(states, *t.State)
		}
	}
	if top := shared.TopState(states); top != "" {
		return &top
	}
	return nil
}

// ownerCount counts the owner's terminals.
func ownerCount(infos map[string]shared.TerminalInfo, owner string) int {
	n := 0
	for _, t := range infos {
		if t.Owner == owner {
			n++
		}
	}
	return n
}

// whereOf identifies a terminal's project or group.
// "Basoa › landing", or "Basoa · group" for a group's own.
func whereOf(owner string, tabs []repoTab, groups []shared.TabGroup) string {
	if shared.IsGroupOwner(owner) {
		for _, g := range groups {
			if "group:"+g.ID == owner {
				return g.Name + " · group"
			}
		}
		return "A tab group"
	}
	repo := cmpOr(lastPart(owner), owner)
	for _, t := range tabs {
		if t.Path == owner {
			repo = t.Name
			break
		}
	}
	if g := settingsGroupOf(groups, owner); g != nil {
		return g.Name + " › " + repo
	}
	return repo
}

// changesText summarises uncommitted changes.
func changesText(status *shared.WorkingStatus) string {
	if status == nil {
		return ""
	}
	files := map[string]bool{}
	for _, list := range [][]shared.FileChange{status.Staged, status.Unstaged} {
		for _, f := range list {
			files[f.Path] = true
		}
	}
	for _, f := range status.Conflicted {
		files[f.Path] = true
	}
	if len(files) == 0 {
		return "No changes left to commit"
	}
	return pluralize(len(files), "file", "files") + " changed, not committed yet"
}

// noticeFor describes a terminal event worth reporting.
func noticeFor(info shared.TerminalInfo, tabs []repoTab, groups []shared.TabGroup) *shared.TerminalNotice {
	if info.State == nil {
		return nil
	}
	who := cmpOr(info.Name, cmpOr(info.Process, "A terminal"))
	subtitle := whereOf(info.Owner, tabs, groups)
	open := shared.TerminalNoticeOpen{Owner: info.Owner, ID: info.ID}
	switch *info.State {
	case "needs-you":
		return &shared.TerminalNotice{Title: who + " needs you", Subtitle: subtitle, Body: cmpOr(info.Message, "It asked something and waits for your answer."), Open: open}
	case "finished":
		var status *shared.WorkingStatus
		for _, t := range tabs {
			if t.Path == info.Owner {
				status = t.Status
			}
		}
		return &shared.TerminalNotice{Title: who + " finished", Subtitle: subtitle, Body: changesText(status), Open: open}
	}
	return nil
}

// shouldNotify checks the terminal notification preferences.
func shouldNotify(info shared.TerminalInfo, s shared.AppSettings) bool {
	switch {
	case info.State == nil:
		return false
	case *info.State == "needs-you":
		return s.NotifyTerminalNeedsYou
	case *info.State == "finished":
		return s.NotifyTerminalFinished
	}
	return false
}

// closeQuestion warns about running programs and lost reminders.
// What to ask before terminals are closed, "" when there is nothing to ask: the programs that would be stopped (for
// those who want to be asked), and what an agent set for later in them, whatever the setting says.
func closeQuestion(terminals []shared.TerminalInfo, askRunning bool, running func([]shared.TerminalInfo) string, now int64, locale string) string {
	var parts []string
	if askRunning {
		var busy []shared.TerminalInfo
		for _, t := range terminals {
			if t.Busy {
				busy = append(busy, t)
			}
		}
		if len(busy) > 0 {
			if r := running(busy); r != "" {
				parts = append(parts, r)
			}
		}
	}
	if lost := shared.LostReminders(terminals, time.UnixMilli(now), locale); lost != "" {
		parts = append(parts, lost)
	}
	return strings.Join(parts, " ")
}
