package main

// The window's keyboard shortcuts for tabs and zoom (the commands of src/renderer/src/commands.ts that feature 1
// covers; the palette and the rest come with feature 7).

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
	ui.Shortcut(ui.Cmd, ui.KeyComma, func() { a.settingsOpen.Set(true) })
	ui.Shortcut(ui.Cmd, ui.KeyT, func() { a.active.Set("") })
	ui.Shortcut(ui.Cmd, ui.KeyO, a.openRepoDialog)
	ui.Shortcut(ui.Cmd, ui.KeyF, func() {
		if a.active.Peek() != "" {
			a.searchOpen.Set(true)
		}
	})
	ui.Shortcut(ui.Cmd, ui.KeyW, func() {
		if p := a.active.Peek(); p != "" {
			a.closeTab(p)
		}
	})
	ui.Shortcut(ui.Ctrl, ui.KeyTab, func() { a.stepTab(1) })
	ui.Shortcut(ui.Ctrl|ui.Shift, ui.KeyTab, func() { a.stepTab(-1) })
	for i, key := range []ui.Key{ui.Key1, ui.Key2, ui.Key3, ui.Key4, ui.Key5, ui.Key6, ui.Key7, ui.Key8, ui.Key9} {
		ui.Shortcut(ui.Cmd, key, func() { a.showTabAt(i) })
	}
	ui.Shortcut(ui.Cmd, ui.KeyEqual, func() { a.zoomBy(zoomStep) })
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyEqual, func() { a.zoomBy(zoomStep) })
	ui.Shortcut(ui.Cmd, ui.KeyMinus, func() { a.zoomBy(-zoomStep) })
	ui.Shortcut(ui.Cmd, ui.Key0, func() { a.setZoom(1) })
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

func (a *app) zoomBy(d float64) { a.setZoom(a.settings.Peek().Zoom + d) }

// setZoom sets the window's zoom, kept in the settings.
func (a *app) setZoom(z float64) {
	z = math.Round(math.Min(zoomMax, math.Max(zoomMin, z))*10) / 10
	if s, err := a.b.UpdateSettings(map[string]any{"zoom": z}); err == nil {
		a.settings.Set(s)
	}
}
