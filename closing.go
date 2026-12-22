package main

// What Adar asks before work is lost: closing a repository's tab, or quitting, with files not saved, programs running
// in terminals, or reminders an agent set in them (src/main/quitGuard.ts and the close guards of the renderer).

import (
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/PierreThiollent/adar-mygo/internal/shared"
	"github.com/egoist/mygo"
)

// ownerTerminals are the terminals of an owner, in the order of their tabs.
func (a *app) ownerTerminals(owner string) []shared.TerminalInfo {
	var out []shared.TerminalInfo
	for _, t := range a.terms.workspaces[owner].tabs {
		out = append(out, a.terminalInfos(panesOf(t.tree))...)
	}
	return out
}

// terminalInfos are the running terminals among panes.
func (a *app) terminalInfos(panes []string) []shared.TerminalInfo {
	var out []shared.TerminalInfo
	for _, id := range panes {
		if info, ok := a.terms.infos[id]; ok {
			out = append(out, info)
		}
	}
	return out
}

// programName is the program in front in a terminal.
func programName(t shared.TerminalInfo, otherwise string) string {
	return cmpOr(t.Name, cmpOr(t.Process, otherwise))
}

// askTerminals is what to ask before terminals close; "" for nothing.
func (a *app) askTerminals(list []shared.TerminalInfo, running func(busy []shared.TerminalInfo) string) string {
	return closeQuestion(list, a.settings.Peek().TerminalConfirmClose, running, time.Now().UnixMilli(), dateLocale)
}

// unsavedText says which files have changes not saved; "" for none.
func unsavedText(docs []*editorDoc) string {
	if len(docs) == 0 {
		return ""
	}
	names := make([]string, len(docs))
	for i, d := range docs {
		names[i] = d.name
	}
	verb := " have"
	if len(docs) == 1 {
		verb = " has"
	}
	return summarizeList(names, 3) + verb + " changes not saved."
}

// closeTab closes the tab of path and its terminals, once the user agrees to lose what is open there.
func (a *app) closeTab(path string) { a.closeTabs([]string{path}) }

// closeTabs closes tabs, asking once for them all.
func (a *app) closeTabs(paths []string) {
	var terminals []shared.TerminalInfo
	var docs []*editorDoc
	for _, p := range paths {
		terminals = append(terminals, a.ownerTerminals(p)...)
		docs = append(docs, a.unsavedDocs(p)...)
	}
	var parts []string
	if text := unsavedText(docs); text != "" {
		parts = append(parts, text)
	}
	if text := a.askTerminals(terminals, func(busy []shared.TerminalInfo) string {
		var names []string
		for _, t := range busy {
			if n := programName(t, "a program"); !slices.Contains(names, n) {
				names = append(names, n)
			}
		}
		return countIs(len(busy), "A terminal is", "terminals are") + " still running " + strings.Join(names, ", ") + ", and will be stopped."
	}); text != "" {
		parts = append(parts, text)
	}
	run := func() {
		for _, p := range paths {
			for _, d := range a.unsavedDocs(p) {
				a.closeDoc(d.key)
			}
			a.closeTerminals(p)
			a.removeTab(p)
		}
	}
	if len(parts) == 0 {
		run()
		return
	}
	title := "Close this tab?"
	if len(paths) > 1 {
		title = "Close these tabs?"
	}
	a.confirmAction(title, strings.Join(parts, " "), "Close", true, run)
}

// countIs is "A terminal is" for one, "3 terminals are" for more.
func countIs(n int, one, more string) string {
	if n == 1 {
		return one
	}
	return strconv.Itoa(n) + " " + more
}

// closeTerminals ends every terminal of an owner.
func (a *app) closeTerminals(owner string) {
	for _, t := range slices.Clone(a.terms.workspaces[owner].tabs) {
		for _, id := range panesOf(t.tree) {
			// A terminal already gone is not there to close.
			_, _ = a.terms.closeTerminal(id)
			a.dropTerm(id)
		}
	}
	a.termsChanged()
}

// quitQuestion is what quitting now would lose; "" for nothing.
func (a *app) quitQuestion(now time.Time) string {
	var parts []string
	if text := unsavedText(a.unsavedDocs("")); text != "" {
		parts = append(parts, text)
	}
	if busy := a.busy.Peek(); len(busy.keys) > 0 {
		parts = append(parts, "Git is still working: "+busy.labels[busy.keys[0]])
	}
	var all []shared.TerminalInfo
	for _, t := range a.terms.infos {
		all = append(all, t)
	}
	slices.SortFunc(all, func(x, y shared.TerminalInfo) int { return strings.Compare(x.ID, y.ID) })
	if a.settings.Peek().TerminalConfirmClose {
		busy := 0
		for _, t := range all {
			if t.Busy {
				busy++
			}
		}
		if busy > 0 {
			parts = append(parts, countIs(busy, "A program is", "programs are")+" still running in a terminal, and will be stopped.")
		}
	}
	where := func(owner string) string {
		if shared.IsGroupOwner(owner) {
			return "a tab group"
		}
		return filepath.Base(owner)
	}
	if lines := shared.ReminderLines(all, where, now, dateLocale); len(lines) > 0 {
		parts = append(parts, "This would be lost:\n• "+strings.Join(lines, "\n• ")+"\n\n"+shared.ResumeHint)
	}
	return strings.Join(parts, "\n\n")
}

// guardQuit asks before quitting when something would be lost; it runs on the main thread.
func (a *app) guardQuit(e *mygo.QuitEvent) {
	if a.quitting || e.SessionEnding || a.window == nil {
		return
	}
	quit := func() {
		a.quitting = true
		mygo.App.Quit()
	}
	ask := func(question string) {
		focusAdar()
		a.confirmAction("Quit Adar?", question, "Quit", true, quit)
	}
	question := a.quitQuestion(time.Now())
	if !a.draftsToKeep() {
		if question != "" {
			e.PreventDefault()
			ask(question)
		}
		return
	}
	// What was just typed in a draft is written first.
	e.PreventDefault()
	a.keepDrafts("", func(failed []*editorDoc) {
		if len(failed) > 0 {
			question = strings.TrimSpace(unsavedText(failed) + "\n\n" + question)
		}
		if question == "" {
			quit()
			return
		}
		ask(question)
	})
}

// draftsToKeep tells whether an open draft has text not written yet.
func (a *app) draftsToKeep() bool {
	for _, d := range a.docs {
		if d.draft && d.state.Buffer.Modified() {
			return true
		}
	}
	return false
}
