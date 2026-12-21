package main

import (
	"strconv"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
	"github.com/egoist/mygo/plugins/terminal"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var termFindLook = s.Of(s.Position(s.Absolute), s.Top(8), s.Right(14), s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.Height(32),
	s.Padding(0, 4, 0, 10), s.Radius(radius), s.Background(tk.Bg2), s.BorderWidth(1), s.BorderColor(tk.BorderStrong), s.TextColor(tk.Text2))

// findInTerminal opens the find bar of owner's focused terminal; a pane offering what to start has nothing to find in.
func (a *app) findInTerminal(owner string) bool {
	id := a.terms.currentTerminal(owner)
	if id == "" || isChoice(id) {
		return false
	}
	a.termFind.Add(owner)
	return true
}

// closeTermFind closes owner's find bar and gives the keyboard back to the terminal.
func (a *app) closeTermFind(owner string) {
	if !a.termFind.Set(owner, false) {
		return
	}
	if id := a.terms.currentTerminal(owner); id != "" {
		a.focusTermPane(id)
	}
}

// terminalWantsFind tells whether Find goes to owner's terminal: shown alone, or holding the keyboard.
func (a *app) terminalWantsFind(owner string) bool {
	switch a.terminalView(owner) {
	case shared.TerminalViewModeTerminal:
		return true
	case shared.TerminalViewModeBoth:
		has := a.termHasFocus[owner]
		return has != nil && has()
	}
	return false
}

// terminalFind is owner's find bar, over its focused terminal while it is open.
func (a *app) terminalFind(owner string) {
	ui.DynamicOn(func() string {
		a.termRev.Get()
		if !a.termFind.Has(owner) {
			return ""
		}
		if id := a.terms.currentTerminal(owner); !isChoice(id) {
			return id
		}
		return ""
	}, func(id string) {
		if e := a.termObjs[id]; e != nil {
			a.terminalFindBar(owner, e)
		}
	})
}

// terminalFindBar searches a terminal as it is typed: Enter for the next match, Shift+Enter the previous, Esc closes.
func (a *app) terminalFindBar(owner string, e *termEntry) {
	query := ui.NewSignal("")
	ui.OnCleanup(e.term.EndSearch)
	ui.Row().Style(termFindLook).Children(func() {
		ui.Icon(icon("search")).Style(s.Width(13), s.Height(13), s.NoShrink(true))
		in := ui.TextInput(query).Placeholder(func() string { return "Find" }).
			OnChange(func() { e.term.Search(query.Peek()) }).
			OnTextKey(func(k ui.TextKey) bool {
				switch {
				case k.Key == ui.KeyEscape:
					a.closeTermFind(owner)
				case k.Key == ui.KeyEnter && k.Mods&ui.Shift != 0:
					e.term.SearchPrevious()
				case k.Key == ui.KeyEnter:
					e.term.SearchNext()
				default:
					return false
				}
				return true
			})
		in.Label("Find in the terminal").Style(s.Width(200), s.BorderWidth(0), s.Background(s.Transparent), s.Padding(0), s.FontSize(fsSM), s.TextColor(tk.Text0))
		in.Focus()
		ui.Text(func() string { return termFindCount(e.search.Get()) }).Style(s.Dynamic(func() s.Attr {
			if st := e.search.Get(); st.Text != "" && st.Total == 0 && !st.Searching {
				return s.Of(s.FontSize(fsXS), s.TextColor(tk.Danger), s.NoShrink(true))
			}
			return s.Of(s.FontSize(fsXS), s.Font(fontMono), s.TextColor(tk.Text2), s.NoShrink(true))
		}))
		searchButton("x", "Close (Esc)", func() { a.closeTermFind(owner) })
	})
}

// termFindCount is what the find bar says of a search: "2 of 5", "No results", or nothing yet.
func termFindCount(st terminal.SearchStatus) string {
	switch {
	case st.Text == "":
		return ""
	case st.Total > 0:
		more := ""
		if st.Searching {
			more = "+"
		}
		return strconv.Itoa(max(st.Selected, 1)) + " of " + strconv.Itoa(st.Total) + more
	case st.Searching:
		return "…"
	}
	return "No results"
}
