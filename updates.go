package main

// Updates through MyGo's updater plugin, which has its own window: Adar only keeps the choice to check in the
// background, and offers to check from the menu, the palette and the settings.

import (
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"
	"github.com/egoist/mygo/ui"
)

// updateStatus is what the settings say of updates: the version waiting, when Adar last checked, or why it does
// not. now tells how long ago the check was.
func updateStatus(enabled bool, available string, last, now time.Time) string {
	switch {
	case !enabled:
		return "This build does not update itself."
	case available != "":
		return "Version " + available + " is available."
	case last.IsZero():
		return "Not checked yet."
	}
	return "Last checked " + relativeTime(last.UnixMilli(), now.UnixMilli()) + "."
}

// updateChecker is what Adar asks of the updater; the app of a test has none.
type updateChecker interface {
	// Status is what the settings say of updates.
	Status() string
	// OnChange calls fn when Status may have changed, until off.
	OnChange(fn func()) (off func())
	SetAutomatic(on bool)
	// Check checks as the user asked, in the updater's window.
	Check()
}

// pluginUpdates are MyGo's updates, once main uses the plugin.
type pluginUpdates struct{}

func (pluginUpdates) Status() string {
	return updateStatus(mygo.Updater.Enabled(), updater.AvailableVersion(), updater.LastCheck(), time.Now())
}

func (pluginUpdates) OnChange(fn func()) (off func()) { return updater.OnChange(fn) }

func (pluginUpdates) SetAutomatic(on bool) { updater.SetAutomaticChecks(on) }

func (pluginUpdates) Check() { updater.CheckForUpdates() }

// followUpdateChoice turns the background checks on and off with the setting.
func (a *app) followUpdateChoice() {
	automatic := ui.NewMemo(func() bool { return a.settings.Get().CheckForUpdates })
	ui.Effect(func() { a.updates.SetAutomatic(automatic.Get()) })
}

// checkForUpdates checks for a new version as the user asked.
func (a *app) checkForUpdates() {
	if a.updates != nil {
		a.updates.Check()
	}
}

// updateSettings is the Updates group of the General page.
func (a *app) updateSettings() {
	if a.updates == nil {
		return
	}
	settingGroup("UPDATES", func() {
		a.switchRow("Check for updates automatically", "Look for new Adar releases on GitHub in the background.", "checkForUpdates", a.settings.Peek().CheckForUpdates)
		status := ui.NewSignal(a.updates.Status())
		ui.OnCleanup(a.updates.OnChange(func() { status.Set(a.updates.Status()) }))
		ui.DynamicOn(status.Get, func(text string) {
			settingRow("Adar "+a.info.Peek().Version, text, false, func() {
				ui.Button("Check now").OnClick(a.updates.Check)
			})
		})
	})
}
