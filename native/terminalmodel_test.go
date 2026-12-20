package main

import (
	"fmt"
	"testing"
	"time"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

const modelFolder = "/Users/ana/Projects/basoa/landing"

// modelInfo creates a busy agent in the landing project.
func modelInfo() *shared.TerminalInfo {
	return &shared.TerminalInfo{ID: "t1", Owner: "/p/landing", Cwd: modelFolder, Launcher: "claude", Name: "Claude Code", Process: "claude", Busy: true}
}

// modelShell creates an idle shell in the same project.
func modelShell() *shared.TerminalInfo {
	p := modelInfo()
	p.Launcher = "shell"
	p.Name = ""
	p.Process = "zsh"
	p.Busy = false
	return p
}

// modelProjects includes one file with both staged and unstaged changes.
func modelProjects() ([]repoTab, []shared.TabGroup) {
	return []repoTab{{Path: "/p/landing", Name: "landing", Status: &shared.WorkingStatus{Branch: strp("main"), Staged: []shared.FileChange{{Path: "a.css"}}, Unstaged: []shared.FileChange{{Path: "a.css"}, {Path: "b.css"}}}}}, []shared.TabGroup{{ID: "g1", Name: "Basoa", Color: "fern", Repos: []string{"/p/landing"}}}
}

// checkTerminalNotice checks only the title and body of a notice.
func checkTerminalNotice(t *testing.T, n *shared.TerminalNotice, title, body string) {
	t.Helper()
	if n == nil || n.Title != title || n.Body != body {
		t.Errorf("notice = %+v, want %q / %q", n, title, body)
	}
}

// TestTerminalsInTheUI covers terminals in the UI.
func TestTerminalsInTheUI(t *testing.T) {
	t.Run("names a terminal by its launcher while that runs, else by the program in front", func(t *testing.T) {
		p := modelInfo()
		eq(t, "launcher", terminalLabel(p), "Claude Code")
		p.Busy = false
		p.Process = "zsh"
		eq(t, "idle", terminalLabel(p), "zsh")
		p = modelShell()
		p.Busy = true
		p.Process = "node"
		eq(t, "program", terminalLabel(p), "node")
		eq(t, "missing", terminalLabel(nil), "terminal")
		p.Command = "npm run dev"
		eq(t, "command", terminalLabel(p), "npm run dev")
		p.Process = "zsh"
		p.Busy = false
		eq(t, "idle", terminalLabel(p), "zsh")
		eq(t, "mac", shortFolder("/Users/ana/Projects/landing"), "~/Projects/landing")
		eq(t, "linux", shortFolder("/home/ana"), "~")
		eq(t, "other", shortFolder("/opt/code/landing"), "/opt/code/landing")
	})
	t.Run("takes an agent’s task from the title it gives its terminal", func(t *testing.T) {
		{
			p := modelInfo()
			p.Title = "✳ Claude Code"
			eq(t, p.Title, taskOf(*p), "")
		}
		{
			p := modelInfo()
			p.Title = "◐ Claude Code"
			eq(t, p.Title, taskOf(*p), "")
		}
		{
			p := modelInfo()
			p.Title = "◐ Pricing section heading rename"
			eq(t, p.Title, taskOf(*p), "Pricing section heading rename")
		}
		{
			p := modelInfo()
			p.Title = "◑ Pricing section heading rename"
			eq(t, p.Title, taskOf(*p), "Pricing section heading rename")
		}
		{
			p := modelInfo()
			p.Title = "✳ Pricing section heading rename"
			eq(t, p.Title, taskOf(*p), "Pricing section heading rename")
		}
		{
			p := modelInfo()
			p.Title = ""
			eq(t, p.Title, taskOf(*p), "")
		}
		{
			p := modelInfo()
			p.Title = "[WIP] ~/landing: fix #12"
			eq(t, p.Title, taskOf(*p), "[WIP] ~/landing: fix #12")
		}
		{
			p := modelInfo()
			p.Name = "Claude (fast)"
			p.Title = "Claude (fast)"
			eq(t, p.Title, taskOf(*p), "")
		}
		{
			p := modelInfo()
			p.Title = "CLAUDE"
			eq(t, p.Title, taskOf(*p), "")
		}
		{
			p := modelInfo()
			p.Name = "Codex"
			p.Process = "codex"
			p.Title = "codex"
			eq(t, p.Title, taskOf(*p), "")
		}
		{
			p := modelInfo()
			p.Command = "claude --resume --model opus"
			p.Title = "claude --resume"
			eq(t, p.Title, taskOf(*p), "")
		}
		{
			p := modelInfo()
			p.Command = "claude --resume --model opus"
			p.Title = "claude --resume --mo…"
			eq(t, p.Title, taskOf(*p), "")
		}
	})
	t.Run("takes Codex’s task from its title, without its folder", func(t *testing.T) {
		p := modelInfo()
		p.Launcher = "codex"
		p.Name = "Codex"
		p.Process = "node"
		p.Title = "landing"
		eq(t, p.Title, taskOf(*p), "")
		p.Title = "⠦ Fix the login form | landing"
		eq(t, p.Title, taskOf(*p), "Fix the login form")
		p.Title = "[ ! ] Action Required | Fix the login form | landing"
		eq(t, p.Title, taskOf(*p), "Fix the login form")
		p.Title = "[ . ] Action Required | Fix the login form | landing"
		eq(t, p.Title, taskOf(*p), "Fix the login form")
		p.Title = "Fix the login form | landing"
		eq(t, p.Title, taskOf(*p), "Fix the login form")
		p.Title = "⠦ Fix the login form | landing"
		eq(t, "tab", tabLabel(p, modelFolder), terminalTabLabel{"Codex", "Fix the login form"})
	})
	t.Run("says on a tab what goes on in it", func(t *testing.T) {
		p := modelInfo()
		eq(t, "agent", tabLabel(p, modelFolder), terminalTabLabel{"Claude Code", ""})
		p.Title = "◐ Pricing section heading rename"
		eq(t, "task", tabLabel(p, modelFolder), terminalTabLabel{"Claude Code", "Pricing section heading rename"})
		eq(t, "text", labelText(tabLabel(p, modelFolder)), "Claude Code · Pricing section heading rename")
		s := modelShell()
		s.Busy = true
		s.Process = "node"
		s.Command = "npm run dev"
		s.Title = "vite"
		eq(t, "command", tabLabel(s, modelFolder), terminalTabLabel{"npm run dev", ""})
		s.Command = ""
		s.Title = ""
		eq(t, "process", tabLabel(s, modelFolder), terminalTabLabel{"node", ""})
		s = modelShell()
		eq(t, "shell", tabLabel(s, modelFolder), terminalTabLabel{"zsh", ""})
		for cwd, want := range map[string]string{modelFolder + "/": "zsh", modelFolder + "/site": "site", modelFolder + "/site/src/pages": "pages", "/Users/ana": "~", "/": "/"} {
			s.Cwd = cwd
			eq(t, cwd, tabLabel(s, modelFolder).text, want)
		}
		s.Cwd = `C:\Users\ana\code\api`
		s.Process = "powershell"
		eq(t, "windows", tabLabel(s, `C:\Users\ana\code`).text, "api")
		s = modelShell()
		s.Title = "✳ Pricing section heading rename"
		eq(t, "old title", tabLabel(s, modelFolder), terminalTabLabel{"zsh", ""})
		eq(t, "missing", tabLabel(nil, modelFolder), terminalTabLabel{"terminal", ""})
	})
	t.Run("numbers the tabs that would read the same, and leaves the user’s names alone", func(t *testing.T) {
		a, b := modelInfo(), modelInfo()
		a.Title = "◐ Fix the login form"
		b.Title = "✳ Fix the login form"
		site, server := modelShell(), modelShell()
		site.Cwd += "/site"
		server.Busy = true
		server.Process = "node"
		server.Command = "npm run dev"
		labels := tabLabels([]terminalTabSource{{"", modelShell()}, {"", a}, {"", modelShell()}, {"zsh", modelShell()}, {"", site}, {"", b}, {"", modelShell()}, {"server", server}}, modelFolder)
		var got []string
		for _, l := range labels {
			got = append(got, labelText(l))
		}
		eq(t, "labels", got, []string{"zsh", "Claude Code · Fix the login form", "zsh 2", "zsh", "site", "Claude Code 2 · Fix the login form", "zsh 3", "server"})
	})
	t.Run("adds an owner’s terminals up to its most urgent state", func(t *testing.T) {
		infos := map[string]shared.TerminalInfo{}
		for id, state := range map[string]shared.AgentRunState{"a": "working", "b": "finished", "c": "needs-you"} {
			p := modelInfo()
			p.ID = id
			p.State = &state
			if id == "c" {
				p.Owner = "group:g1"
			}
			infos[id] = *p
		}
		eq(t, "repo", ownerState(infos, "/p/landing"), new(shared.AgentRunState("finished")))
		eq(t, "group", ownerState(infos, "group:g1"), new(shared.AgentRunState("needs-you")))
		eq(t, "absent", ownerState(infos, "/p/api") == nil, true)
		eq(t, "count", ownerCount(infos, "/p/landing"), 2)
	})
	t.Run("says where a terminal is and what changed there", func(t *testing.T) {
		tabs, groups := modelProjects()
		for owner, want := range map[string]string{"/p/landing": "Basoa › landing", "/p/api": "api", "group:g1": "Basoa · group"} {
			eq(t, owner, whereOf(owner, tabs, groups), want)
		}
		eq(t, "changed", changesText(tabs[0].Status), "2 files changed, not committed yet")
		eq(t, "clean", changesText(&shared.WorkingStatus{Branch: strp("main")}), "No changes left to commit")
		eq(t, "unknown", changesText(nil), "")
	})
	t.Run("notifies when an agent needs the user or finished, as the settings say", func(t *testing.T) {
		tabs, groups := modelProjects()
		p := modelInfo()
		p.State = new(shared.AgentRunState("needs-you"))
		p.Message = "Claude needs your permission to use Bash"
		eq(t, "notice", noticeFor(*p, tabs, groups), &shared.TerminalNotice{Title: "Claude Code needs you", Subtitle: "Basoa › landing", Body: p.Message, Open: shared.TerminalNoticeOpen{Owner: "/p/landing", ID: "t1"}})
		p.Message = ""
		settings := shared.DefaultSettings
		eq(t, "enabled", shouldNotify(*p, settings), true)
		settings.NotifyTerminalNeedsYou = false
		eq(t, "off", shouldNotify(*p, settings), false)
		p.State = new(shared.AgentRunState("finished"))
		settings = shared.DefaultSettings
		settings.NotifyTerminalFinished = false
		eq(t, "finished off", shouldNotify(*p, settings), false)
		checkTerminalNotice(t, noticeFor(*p, tabs, groups), "Claude Code finished", "2 files changed, not committed yet")
		p.State = new(shared.AgentRunState("working"))
		eq(t, "working", noticeFor(*p, tabs, groups) == nil, true)
		eq(t, "quiet", shouldNotify(*p, shared.DefaultSettings), false)
		s := modelShell()
		s.Busy = true
		s.State = new(shared.AgentRunState("needs-you"))
		checkTerminalNotice(t, noticeFor(*s, tabs, groups), "zsh needs you", "It asked something and waits for your answer.")
	})
	t.Run("asks before closing what an agent left set for later, whatever the setting says about programs", func(t *testing.T) {
		now := time.Date(2026, 11, 30, 18, 31, 0, 0, time.Local).UnixMilli()
		running := func(busy []shared.TerminalInfo) string { return fmt.Sprintf("%d running.", len(busy)) }
		waits := *modelInfo()
		waits.Reminders = []shared.TerminalReminder{{ReminderSeen: shared.ReminderSeen{ID: "a1", Schedule: "0 9 1 12 *"}, Since: now}}
		shell := *modelShell()
		shell.ID = "t2"
		other := *modelInfo()
		other.ID = "t3"
		const lost = "A reminder for tomorrow at 9:00 will be lost with it, unless that session is resumed before then (claude --resume)."
		for _, tc := range []struct {
			list []shared.TerminalInfo
			ask  bool
			want string
		}{{[]shared.TerminalInfo{*modelInfo()}, true, "1 running."}, {[]shared.TerminalInfo{waits, other, shell}, true, "2 running. " + lost}, {[]shared.TerminalInfo{waits, shell}, false, lost}, {[]shared.TerminalInfo{*modelInfo(), shell}, false, ""}, {[]shared.TerminalInfo{shell}, true, ""}, {nil, true, ""}} {
			eq(t, "question", closeQuestion(tc.list, tc.ask, running, now, "en-GB"), tc.want)
		}
	})
}
