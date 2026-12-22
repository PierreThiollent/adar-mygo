package main

import (
	"embed"
	"fmt"
	"runtime"
	"time"

	"github.com/PierreThiollent/adar-mygo/internal/shared"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

//go:embed resources/tray/*.png
var trayImages embed.FS

// The tray's template images: at rest, with commits to pull, and the frames shown while git talks to a remote.
const (
	trayRest = "trayTemplate"
	trayNews = "trayNewTemplate"
	// trayFrameEvery is how long a frame shows.
	trayFrameEvery = 170 * time.Millisecond
)

var trayFetching = []string{"trayFetch1Template", "trayFetch2Template", "trayFetch3Template", "trayFetch4Template", "trayFetch4Template", "trayFetch4Template"}

func trayImage(name string) []byte {
	data, _ := trayImages.ReadFile("resources/tray/" + name + "@2x.png")
	return data
}

func trayLabel(name string, head shared.HeadInfo, status shared.WorkingStatus) string {
	branch := status.Branch
	if head.Branch != nil {
		branch = head.Branch
	}
	if head.Detached {
		name += " · HEAD"
	} else if branch != nil {
		name += " · " + *branch
	}
	b := badgesOf(status)
	if b.behind > 0 {
		name += fmt.Sprintf(" ↓%d", b.behind)
	}
	if b.ahead > 0 {
		name += fmt.Sprintf(" ↑%d", b.ahead)
	}
	if b.changes > 0 {
		name += fmt.Sprintf(" ±%d", b.changes)
	}
	if b.conflicts > 0 {
		name += fmt.Sprintf(" !%d", b.conflicts)
	}
	return name
}

func (a *app) installTray(post func(func())) {
	if runtime.GOOS != "darwin" {
		return
	}
	var tray *mygo.Tray
	var timer *time.Timer
	var frame int
	stop := func() {
		if timer != nil {
			timer.Stop()
			timer = nil
		}
	}
	destroy := func() {
		stop()
		if tray != nil {
			tray.Destroy()
			tray = nil
		}
	}
	ui.OnCleanup(destroy)
	var animate func()
	animate = func() {
		_ = tray.SetIcon(trayImage(trayFetching[frame]), true)
		frame = (frame + 1) % len(trayFetching)
		var next *time.Timer
		next = time.AfterFunc(trayFrameEvery, func() {
			post(func() {
				if timer == next {
					animate()
				}
			})
		})
		timer = next
	}
	item := func(label string, run func()) *mygo.MenuItem {
		return &mygo.MenuItem{Label: label, Click: func(*mygo.MenuItem, *mygo.Window) { focusAdar(); post(run) }}
	}
	ui.Effect(func() {
		settings := a.settings.Get()
		if !settings.MenuBarIcon {
			destroy()
			return
		}
		tabs, active := a.tabs.Get(), a.active.Get()
		refs, status, busy := a.refs.Get(), a.status.Get(), a.busy.Get()
		items := []*mygo.MenuItem{item("Open Adar", func() {})}
		icon := trayRest
		if len(tabs) > 0 {
			items = append(items, mygo.Separator())
		}
		for _, tab := range tabs {
			path := tab.Path
			label := trayLabel(tab.Info.Name, refs[path].Head, status[path])
			if group := menuGroupOf(settings, path); group != nil {
				label = group.name + " › " + label
			}
			if path == active {
				label = "✓ " + label
			}
			if status[path].Behind > 0 {
				icon = trayNews
			}
			items = append(items, item(label, func() {
				for _, t := range a.tabs.Peek() {
					if t.Path == path {
						a.active.Set(path)
						return
					}
				}
			}))
		}
		for _, key := range busy.keys {
			items = append(items, &mygo.MenuItem{Label: busy.labels[key], Disabled: true})
		}
		if active != "" {
			items = append(items, mygo.Separator())
			for _, cmd := range []struct{ id, label string }{{"fetch", "Fetch All"}, {"pull", "Pull"}, {"push", "Push"}} {
				items = append(items, item(cmd.label, func() {
					if a.active.Peek() == active {
						a.runCommand(cmd.id)
					}
				}))
			}
		}
		items = append(items, mygo.Separator(), item("Settings…", func() { a.runCommand("settings") }), &mygo.MenuItem{Role: mygo.RoleQuit})
		menu := mygo.NewMenu(items)
		if tray == nil {
			var err error
			tray, err = mygo.NewTray(mygo.TrayOptions{Icon: trayImage(icon), IconIsTemplate: true, ToolTip: "Adar", Menu: menu})
			if err != nil {
				post(func() { a.toast("Could not show the menu bar icon") })
				return
			}
		} else {
			tray.SetMenu(menu)
		}
		if len(busy.keys) == 0 {
			stop()
			_ = tray.SetIcon(trayImage(icon), true)
		} else if timer == nil {
			frame = 0
			animate()
		}
	})
}
