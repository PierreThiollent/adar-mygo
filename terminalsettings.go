package main

// Settings → Terminal (src/renderer/src/components/modals/SettingsModal.tsx, TerminalSection): the launchers, the
// terminals' look and keys, and what their agents notify.

import (
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"github.com/PierreThiollent/adar-mygo/internal/shared"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	terminalFontSizes   = []int{10, 11, 12, 13, 14, 15, 16, 18, 20}
	terminalScrollbacks = []int{1000, 5000, 10000, 50000, 100000}
	terminalCursors     = []shared.TerminalCursor{shared.TerminalCursorBlock, shared.TerminalCursorBar, shared.TerminalCursorUnderline}
)

// numberSelect chooses a number for the setting key: one of values, or the current one when it is another.
func (a *app) numberSelect(label, key string, values []int, current int, text func(int) string) {
	if !slices.Contains(values, current) {
		values = append(slices.Clone(values), current)
		slices.Sort(values)
	}
	labels := make([]string, len(values))
	for i, v := range values {
		labels[i] = text(v)
	}
	chosen := ui.NewSignal(text(current))
	ui.Select(chosen, labels).Label(label).OnChange(func() {
		a.update(map[string]any{key: values[max(0, indexOf(labels, chosen.Peek()))]})
	})
}

// thousands writes 10000 as "10,000".
func thousands(n int) string {
	text := strconv.Itoa(n)
	for i := len(text) - 3; i > 0; i -= 3 {
		text = text[:i] + "," + text[i:]
	}
	return text
}

// terminalSettings is the Terminal page.
func (a *app) terminalSettings() {
	st := a.settings.Peek()
	settingGroup("LAUNCHERS", func() {
		settingRow("Programs", "What a new terminal can start with, besides your shell: each runs its command in your login shell, in the project's folder.", true, a.launcherEditor)
		a.switchRow("Let agents say what they are doing", "Claude Code is started with hooks that tell Adar when it works, asks or finishes (they do nothing outside Adar), and Codex with its terminal notifications on. That is what the dot on a tab shows.", "terminalAgentState", st.TerminalAgentState)
	})
	settingGroup("APPEARANCE", func() {
		settingRow("Font", "A font installed on this computer; empty for Geist Mono, the one Adar brings.", false, func() {
			family := ui.NewSignal(st.TerminalFontFamily)
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.TextInput(family).Placeholder(fontMono).Label("Terminal font").OnChange(func() {
					a.update(map[string]any{"terminalFontFamily": cutRunes(strings.TrimSpace(family.Peek()), 80)})
				}).Style(s.Width(170))
				a.numberSelect("Font size", "terminalFontSize", terminalFontSizes, int(st.TerminalFontSize), func(n int) string { return strconv.Itoa(n) + " px" })
			})
		})
		settingRow("Cursor", "", false, func() {
			cursor := ui.NewSignal(max(0, indexOf(terminalCursors, st.TerminalCursor)))
			ui.Segmented(cursor, "Block", "Bar", "Underline").OnChange(func() {
				a.update(map[string]any{"terminalCursor": terminalCursors[cursor.Peek()]})
			})
		})
		a.switchRow("Blinking cursor", "", "terminalCursorBlink", st.TerminalCursorBlink)
		a.switchRow("Dim the panes without focus", "With several panes in a tab, the one with the keyboard stands out.", "terminalDimUnfocused", st.TerminalDimUnfocused)
	})
	settingGroup("BEHAVIOUR", func() {
		settingRow("Scrollback", "Lines of output kept per terminal.", false, func() {
			a.numberSelect("Scrollback", "terminalScrollback", terminalScrollbacks, st.TerminalScrollback, func(n int) string { return thousands(n) + " lines" })
		})
		if runtime.GOOS == "darwin" {
			a.switchRow("Option key as Meta", "⌥ sends Meta (Alt) to the shell instead of typing its characters: ⌥← and ⌥→ move by words.", "terminalOptionAsMeta", st.TerminalOptionAsMeta)
			a.switchRow("Hold a key for its accents", "As elsewhere on the Mac: hold n and press 1 for ñ. Off, a held key repeats, as vim expects. Only while the Mac’s own press and hold is on.", "terminalPressAndHold", st.TerminalPressAndHold)
		}
		a.switchRow("Follow the shell’s folder and commands", "zsh tells Adar where it is and what it runs, so a pane’s header follows cd, a new pane starts where the one beside it is and a tab says the command running in it. Your own start-up files run as always; applies to new terminals.", "terminalShellIntegration", st.TerminalShellIntegration)
		a.switchRow("Complete file and folder names in any case", "“cd adar” and Tab finds Adar; commands and options stay exact. zsh only, while Adar follows the shell.", "terminalCompleteAnyCase", st.TerminalCompleteAnyCase)
		a.switchRow("Copy on select", "", "terminalCopyOnSelect", st.TerminalCopyOnSelect)
		a.switchRow("Ask before closing a terminal with a program running", "", "terminalConfirmClose", st.TerminalConfirmClose)
	})
	settingGroup("NOTIFICATIONS", func() {
		a.switchRow("An agent needs you", "It asks a question or for permission, in a terminal you are not looking at.", "notifyTerminalNeedsYou", st.NotifyTerminalNeedsYou)
		a.switchRow("An agent finishes its task", "Its turn ended, in a terminal you are not looking at.", "notifyTerminalFinished", st.NotifyTerminalFinished)
		a.switchRow("An agent commits or pushes", "Commits and pushes Adar did not make, in a project that is not in front.", "notifyAgentCommits", st.NotifyAgentCommits)
	})
}

// cutRunes is the first n characters of text.
func cutRunes(text string, n int) string {
	if r := []rune(text); len(r) > n {
		return string(r[:n])
	}
	return text
}

var notLauncherID = regexp.MustCompile("[^a-z0-9]+")

// addLauncher adds a program to the launchers, with an id of its own: its name in lower case, numbered when taken.
func addLauncher(list []shared.TerminalLauncher, name, command string) []shared.TerminalLauncher {
	name, command = strings.TrimSpace(name), strings.TrimSpace(command)
	if name == "" || command == "" || len(list) >= shared.MaxTerminalLaunchers {
		return list
	}
	base := cmpOr(strings.Trim(notLauncherID.ReplaceAllString(strings.ToLower(name), "-"), "-"), "launcher")
	taken := func(id string) bool {
		return id == shared.ShellLauncher || slices.ContainsFunc(list, func(l shared.TerminalLauncher) bool { return l.ID == id })
	}
	id := base
	for n := 2; taken(id); n++ {
		id = base + "-" + strconv.Itoa(n)
	}
	return append(slices.Clone(list), shared.TerminalLauncher{ID: id, Name: name, Command: command})
}

// launcherEditor lists the launchers, with a button to remove each and one to add another.
func (a *app) launcherEditor() {
	save := func(list []shared.TerminalLauncher) { a.update(map[string]any{"terminalLaunchers": list}) }
	launchers := ui.NewMemoFunc(func() []shared.TerminalLauncher { return a.settings.Get().TerminalLaunchers }, slices.Equal[[]shared.TerminalLauncher])
	name, command := ui.NewSignal(""), ui.NewSignal("")
	add := func() {
		list := launchers.Peek()
		if next := addLauncher(list, name.Peek(), command.Peek()); len(next) > len(list) {
			save(next)
			name.Set("")
			command.Set("")
		}
	}
	chip := s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.Height(26), s.Padding(0, 4, 0, 10), s.Radius(radiusSM), s.BorderWidth(1), s.BorderColor(tk.Border), s.Background(tk.Bg3), s.FontSize(fsSM))
	ui.Column().Style(s.Gap(10), s.Width(s.Fill)).Children(func() {
		ui.Row().Style(s.Wrap(true), s.Gap(6)).Children(func() {
			ui.Dynamic(func() {
				list := launchers.Get()
				for _, l := range list {
					ui.Row().Style(chip).Children(func() {
						ui.Text(l.Name).Style(s.TextColor(tk.Text0))
						ui.Text(l.Command).Style(textMono, s.TextColor(tk.Text2))
						ui.ButtonBase().Label("Remove "+l.Name).Style(s.Width(18), s.Height(18), s.Radius(4), s.Align(s.Center), s.Justify(s.Center), s.TextColor(tk.Text3), s.Hover(s.Background(tk.Bg4), s.TextColor(tk.Text0))).
							OnClick(func() {
								save(slices.DeleteFunc(slices.Clone(list), func(x shared.TerminalLauncher) bool { return x.ID == l.ID }))
							}).Children(func() { ui.Icon(icon("x")).Style(s.Width(11), s.Height(11)) })
					})
				}
			})
		})
		ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
			ui.TextInput(name).Placeholder("Aider").OnSubmit(add).Label("Launcher name").Style(s.Width(130))
			ui.TextInput(command).Placeholder("aider --model sonnet").OnSubmit(add).Label("Launcher command").Style(s.Width(260), s.Font(fontMono))
			ui.Button("Add").OnClick(add).Disabled(func() bool {
				return strings.TrimSpace(name.Get()) == "" || strings.TrimSpace(command.Get()) == "" || len(launchers.Get()) >= shared.MaxTerminalLaunchers
			})
		})
	})
}

// notificationSettings is the Notifications group of the General page.
func (a *app) notificationSettings() {
	st := a.settings.Peek()
	settingGroup("NOTIFICATIONS", func() {
		a.switchRow("Notify about new commits", "A notification when a fetch, auto-fetch included, brings new commits to a local branch that tracks a remote.", "notifyNewCommits", st.NotifyNewCommits)
		a.switchRow("Review requests", "Someone asks for your review, or asks again after pushing.", "notifyReviewRequests", st.NotifyReviewRequests)
		a.switchRow("Pull requests you follow", "New commits after your review or comment, and replies to you.", "notifyFollowedPulls", st.NotifyFollowedPulls)
		a.switchRow("Your pull requests", "A review or a comment, a failed check, or ready to merge.", "notifyOwnPulls", st.NotifyOwnPulls)
		a.switchRow("Follow what you review or comment on", "Pull requests you reviewed or commented on get a blue dot when they change. Off: only those you follow with the bell.", "followParticipated", st.FollowParticipated)
	})
}
