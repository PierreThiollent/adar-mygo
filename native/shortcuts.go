package main

// The window's keyboard shortcuts: the commands' (commands.go), and the tabs' by number.

import (
	"math"
	"slices"

	"github.com/egoist/mygo/ui"
)

// Zoom bounds and step, as Electron's.
const (
	zoomMin, zoomMax, zoomStep = 0.5, 2.0, 0.1
)

// shortcuts registers the window's shortcuts.
func (a *app) shortcuts() {
	c := ui.Current()
	ui.Effect(func() { c.SetZoom(float32(a.settings.Get().Zoom)) })
	a.commandShortcuts()
	ui.Shortcut(ui.Cmd, ui.KeyT, func() { a.active.Set("") })
	for i, key := range []ui.Key{ui.Key1, ui.Key2, ui.Key3, ui.Key4, ui.Key5, ui.Key6, ui.Key7, ui.Key8, ui.Key9} {
		ui.Shortcut(ui.Cmd, key, func() { a.showTabAt(i) })
	}
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyEqual, func() { a.zoomStep(1) })
}

// stepTab shows the next (1) or previous (-1) tab, round the bar.
func (a *app) stepTab(dir int) {
	tabs := a.tabs.Peek()
	if len(tabs) == 0 {
		return
	}
	i := slices.IndexFunc(tabs, func(t openTab) bool { return t.Path == a.active.Peek() })
	a.active.Set(tabs[((i+dir)%len(tabs)+len(tabs))%len(tabs)].Path)
	a.saveTabs()
}

// showTabAt shows the tab at i; the ninth shows the last one, as browsers do.
func (a *app) showTabAt(i int) {
	tabs := a.tabs.Peek()
	if len(tabs) == 0 {
		return
	}
	if i == 8 || i >= len(tabs) {
		i = len(tabs) - 1
	}
	a.active.Set(tabs[i].Path)
	a.saveTabs()
}

// setZoom sets the window's zoom, kept in the settings.
func (a *app) setZoom(z float64) {
	z = math.Round(math.Min(zoomMax, math.Max(zoomMin, z))*100) / 100
	if s, err := a.b.UpdateSettings(map[string]any{"zoom": z}); err == nil {
		a.settings.Set(s)
	}
}
