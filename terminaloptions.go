package main

// How the terminals look and behave, from the settings, and where their links lead
// (src/renderer/src/components/terminal/terminalStore.ts).

import (
	"slices"
	"strings"

	"github.com/PierreThiollent/adar-mygo/internal/shared"
	"github.com/egoist/mygo/plugins/terminal"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// terminalLook is what the settings say of a terminal's look and keys.
type terminalLook struct {
	family     string
	size       float64
	cursor     shared.TerminalCursor
	blink      bool
	scrollback int
	optionMeta bool
	copySelect bool
}

func terminalLookOf(st shared.AppSettings) terminalLook {
	return terminalLook{st.TerminalFontFamily, st.TerminalFontSize, st.TerminalCursor, st.TerminalCursorBlink, st.TerminalScrollback, st.TerminalOptionAsMeta, st.TerminalCopyOnSelect}
}

// font is the user's font, then Geist Mono and fonts with the symbols prompts use.
func (l terminalLook) font() terminal.Font {
	family := fontMono + ", Symbols Nerd Font Mono, monospace"
	if own := strings.TrimSpace(strings.NewReplacer(",", "", "\"", "").Replace(l.family)); own != "" {
		family = own + ", " + family
	}
	return terminal.Font{Family: family, Size: float32(l.size), LineHeight: 1.1}
}

func (l terminalLook) copyOnSelect() terminal.CopyOnSelect {
	if l.copySelect {
		return terminal.CopyOnSelectClipboard
	}
	return terminal.CopyOnSelectNone
}

// options are what a terminal is made with.
func (l terminalLook) options() terminal.Options {
	cursor := terminal.CursorBlock
	switch l.cursor {
	case shared.TerminalCursorBar:
		cursor = terminal.CursorBar
	case shared.TerminalCursorUnderline:
		cursor = terminal.CursorUnderline
	}
	return terminal.Options{
		NoExitMessage:   true,
		Font:            l.font(),
		Theme:           &terminalDay,
		DarkTheme:       &terminalNight,
		Cursor:          cursor,
		NoBlink:         !l.blink,
		Scrollback:      l.scrollback,
		OptionAsAlt:     l.optionMeta,
		CopyOnSelect:    l.copyOnSelect(),
		MinimumContrast: 3,
	}
}

// The terminals' colors in Basoa's two themes (the --term-* of theme.css).
var (
	terminalNight = terminal.Theme{
		Foreground: s.Hex("#cad3cb"), Background: s.Hex("#0b0f0e"), Cursor: s.Hex("#f3f6f1"),
		Selection: s.Hex("#c5f56a").Alpha(0.26), Search: s.Hex("#33401f"), SearchText: s.Hex("#f3f6f1"), SearchSelected: s.Hex("#7a5c00"), SearchSelectedText: s.Hex("#ffffff"),
		Palette: terminalPalette("#1b2220", "#ff8c5f", "#46e2b4", "#ffd36e", "#6cb4ff", "#b595ff", "#6fd8e0", "#cad3cb",
			"#77837c", "#ffa988", "#7af0cc", "#ffe19a", "#9ccbff", "#cbb5ff", "#9be7ec", "#f3f6f1"),
	}
	terminalDay = terminal.Theme{
		Foreground: s.Hex("#2d3631"), Background: s.Hex("#ffffff"), Cursor: s.Hex("#0c110e"),
		Selection: s.Hex("#3f6a06").Alpha(0.2), Search: s.Hex("#dfe8c4"), SearchText: s.Hex("#0c110e"), SearchSelected: s.Hex("#f2d27a"), SearchSelectedText: s.Hex("#0c110e"),
		Palette: terminalPalette("#0c110e", "#c4471b", "#12825f", "#8a6400", "#1f6fd1", "#5b3cc0", "#0f7c8a", "#66716a",
			"#66716a", "#a8461c", "#0c684f", "#6f5000", "#1b5fb0", "#4a2fa3", "#0b6470", "#2d3631"),
	}
)

func terminalPalette(colors ...string) (out [16]s.Color) {
	for i, c := range colors {
		out[i] = s.Hex(c)
	}
	return out
}

// followTerminalLook applies the settings to the terminals already drawn.
func (a *app) followTerminalLook() {
	ui.Watch(func() terminalLook { return terminalLookOf(a.settings.Get()) }, func(look, before terminalLook) {
		font := look
		font.family, font.size, font.copySelect = before.family, before.size, before.copySelect
		if font == before {
			for _, e := range a.termObjs {
				e.term.SetFont(look.font())
				e.term.SetCopyOnSelect(look.copyOnSelect())
			}
			return
		}
		// The rest is set as a terminal is made: each is made again, showing what it showed.
		for id, e := range a.termObjs {
			shown := string(e.term.Snapshot())
			rest := e.conn.rest()
			a.dropTerm(id)
			if err := a.drawTerm(id, shown+rest); err != nil {
				a.toastError(err)
			}
		}
		a.termsChanged()
	})
}

// openTerminalLink opens what a terminal's link leads to: the web in the browser, a picture large, a Markdown
// document's preview, a file of text to edit at its line, a web page or a PDF with its app, any other file in its
// folder. It reports whether the link leads anywhere.
func (a *app) openTerminalLink(id, link string) bool {
	target := linkTarget(link, a.terms.infos[id].Cwd, a.info.Peek().HomeDir)
	if target == nil {
		return false
	}
	try := func(open func() error) {
		var err error
		a.run(func() { err = open() }, func() {
			if err != nil {
				a.toastError(err)
			}
		})
	}
	switch target.kind {
	case terminalLinkWeb:
		try(func() error { return a.b.OpenExternal(target.url) })
	case terminalLinkImage:
		a.showTerminalImage(target.path)
	case terminalLinkMarkdown:
		a.openMarkdown(target.path, "", false)
	case terminalLinkCode:
		a.editFileAt(target.path, target.line, target.column)
	case terminalLinkPage:
		try(func() error { return a.b.TerminalOpenFile(target.path) })
	default:
		try(func() error { return a.b.ShowInFolder(target.path) })
	}
	return true
}

// editFileAt edits a file with the caret at line and column (from 1; 0 for none given).
func (a *app) editFileAt(path string, line, column int) {
	a.editAnyFile(path)
	d := a.docs[path]
	if d == nil || line == 0 {
		return
	}
	at := editor.Pos{Line: line - 1, Col: max(column-1, 0)}
	if d.phase == docReady {
		d.state.GoTo(at)
		return
	}
	d.goTo = &at
}

// terminalPicture is a picture a terminal links to.
type terminalPicture struct {
	name  string
	image ui.ImageSource
}

// showTerminalImage shows a picture large.
func (a *app) showTerminalImage(path string) {
	var picture ui.ImageSource
	var err error
	a.run(func() {
		var file *shared.TerminalImage
		if file, err = a.b.TerminalImage(path); err == nil && file != nil {
			picture, err = dataImage(file.URL)
		}
	}, func() {
		switch {
		case err != nil:
			a.toastError(err)
		case picture == nil:
			a.toast("There is no picture at " + shortFolder(path))
		default:
			a.picture.Set(&terminalPicture{name: terminalFileName(path), image: picture})
		}
	})
}

// pictureDialog shows the picture a terminal's link leads to, if any.
func (a *app) pictureDialog() {
	ui.DialogFor(a.picture, func(p *terminalPicture, panel ui.Element) {
		panel.Label(p.name).Style(s.MaxWidth(1100), s.Padding(14), s.Gap(10))
		ui.Text(p.name).Style(textMono, s.TextColor(tk.Text2))
		ui.Image(func() ui.ImageSource { return p.image }).Fit(ui.ScaleDown).Label(p.name).Style(s.MaxWidth(1070), s.MaxHeight(720))
	})
}

// showTerminal brings a terminal to the front, for the notification about it.
func (a *app) showTerminal(owner, id string) {
	if a.repoTab(owner) == nil {
		return
	}
	a.active.Set(owner)
	if ui.Untrack(func() bool { return a.terminalView(owner) == shared.TerminalViewModeGraph }) {
		a.setTerminalView(owner, shared.TerminalViewModeTerminal)
	}
	a.focusTermPane(id)
}

// terminalOnScreen tells whether the user can see a terminal now.
func (a *app) terminalOnScreen(id string) bool {
	owner, i, ok := a.terms.locate(id)
	if !ok || !a.windowActive() || a.active.Peek() != owner {
		return false
	}
	if ui.Untrack(func() bool { return a.terminalView(owner) == shared.TerminalViewModeGraph }) {
		return false
	}
	ws := a.terms.workspaces[owner]
	tab := activeTermTab(ws)
	return tab.id == ws.tabs[i].id && (!tab.zoomed || tab.focused == id)
}

// onTerminalInfo follows what a terminal says of itself, with a notification when its agent asks or finishes where the
// user is not looking.
func (a *app) onTerminalInfo(info shared.TerminalInfo) {
	before := a.terms.infos[info.ID]
	a.terms.infos[info.ID] = info
	a.termsChanged()
	if info.State == nil || before.State != nil && *before.State == *info.State {
		return
	}
	if a.terminalOnScreen(info.ID) {
		a.seenTerminal(info.ID)
		return
	}
	if !shouldNotify(info, a.settings.Peek()) {
		return
	}
	tabs := make([]repoTab, 0, len(a.tabs.Peek()))
	for _, t := range a.tabs.Peek() {
		tab := repoTab{Path: t.Path, Name: t.Info.Name}
		if status, ok := a.status.Peek()[t.Path]; ok {
			tab.Status = &status
		}
		tabs = append(tabs, tab)
	}
	if n := noticeFor(info, tabs, a.settings.Peek().TabGroups); n != nil {
		// Without notifications there is nobody to tell.
		_ = a.b.NotifyTerminal(*n)
	}
}

// moveTermFocus gives the keyboard to another pane: the one on a side ("left", "right", "up", "down"), or the next or
// previous one ("next", "previous").
func (a *app) moveTermFocus(owner, to string) {
	tab := activeTermTab(a.terms.workspaces[owner])
	if tab == nil {
		return
	}
	id := ""
	switch to {
	case "next":
		id = stepPane(tab.tree, tab.focused, 1)
	case "previous":
		id = stepPane(tab.tree, tab.focused, -1)
	default:
		id = neighbour(tab.tree, tab.focused, to)
	}
	if id != "" && id != tab.focused {
		a.focusTermPane(id)
	}
}

// resizeTermPane moves the divider nearest the focused pane.
func (a *app) resizeTermPane(owner, dir string) {
	a.workspaceEdit(owner, func(ws *terminalWorkspace) {
		if t := activeTermTab(*ws); t != nil {
			t.tree = nudge(t.tree, t.focused, dir, 0.05)
		}
	})
}

// stepTermTab brings the next (1) or previous (-1) tab to the front, round the strip.
func (a *app) stepTermTab(owner string, step int) {
	ws := a.terms.workspaces[owner]
	n := len(ws.tabs)
	if n < 2 {
		return
	}
	i := slices.IndexFunc(ws.tabs, func(t terminalTab) bool { return t.id == ws.active })
	a.selectTermTab(owner, ws.tabs[((i+step)%n+n)%n].id)
}

// clearTerm clears the focused terminal's screen and scrollback.
func (a *app) clearTerm(owner string) {
	if e := a.termObjs[a.terms.currentTerminal(owner)]; e != nil {
		e.term.ClearScreen()
	}
}
