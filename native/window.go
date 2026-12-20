package main

// The window: the tab bar on top, the welcome screen or the open repository, the status bar at the bottom
// (src/renderer/src/App.tsx).

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	appRoot = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Background(tk.Bg1), s.TextColor(tk.Text0), s.Font(fontUI), s.FontSize(fsMD))
	appBody = s.Of(s.Grow(1), s.MinHeight(0), s.Width(s.Fill))
)

// view makes the window's interface.
func (a *app) view() {
	c := ui.Current()
	ui.Effect(func() { applyTheme(c, a.settings.Get().Theme) })
	// The active repository's refs are read when it shows first.
	ui.Watch(func() string { return a.active.Get() }, func(path, _ string) {
		if _, ok := a.refs.Peek()[path]; path != "" && !ok {
			a.loadRefs(path)
		}
	})
	a.shortcuts()
	ui.Column().Style(appRoot).Children(func() {
		a.tabBar()
		ui.Column().Style(appBody).Children(func() {
			ui.Show(func() bool { _, ok := a.activeTab(); return ok }, a.workspace, a.welcome)
		})
		a.statusBar()
	})
	a.trustDialog()
	a.settingsDialog(a.settingsOpen)
	a.initDialog()
	a.cloneDialog()
}

// workspace shows the active repository: its toolbar and, until the graph is ported, an empty centre.
func (a *app) workspace() {
	a.toolbar()
	ui.Row().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Align(s.Stretch)).Children(func() {
		a.leftPanel()
		a.graph()
		a.rightPanel()
	})
}
