package main

// The app's menu bar (the template of src/main/index.ts): its items run the commands of commands.go, and take
// their shortcuts.

import (
	"runtime"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"
)

// menuEntry is an item of the menu bar: a command, or a separator when id is "".
type menuEntry struct {
	label, id, shortcut string
}

// menuSection is a menu of the menu bar.
type menuSection struct {
	label   string
	entries []menuEntry
}

// appMenuSections are the menus of the menu bar after the app's own, for goos.
func appMenuSections(goos string) []menuSection {
	mac := goos == "darwin"
	reveal := "Show in Folder"
	if mac {
		reveal = "Reveal in Finder"
	}
	open := []menuEntry{{"Open Repository…", "open-repo", "Mod+O"}}
	if goos == "windows" {
		open = append(open, menuEntry{"Open Repository in WSL…", "open-repo-wsl", ""})
	}
	return []menuSection{
		{"File", append(open, []menuEntry{
			{"Clone Repository…", "clone-repo", "Mod+Shift+N"},
			{"Init Repository…", "init-repo", "Mod+Alt+N"},
			{},
			{"Open File…", "open-file", ""},
			{"Open Markdown File…", "open-markdown", ""},
			{},
			{"Close Tab", "close-tab", "Mod+W"},
			{"Next Tab", "next-tab", "Ctrl+Tab"},
			{"Previous Tab", "prev-tab", "Ctrl+Shift+Tab"},
		}...)},
		{"Edit", []menuEntry{
			{"Find…", "find", "Mod+F"},
			{"Find Commit…", "search-commits", ""},
			{"Command Palette…", "command-palette", "Mod+P"},
		}},
		{"View", []menuEntry{
			{"Refresh", "refresh", "Mod+R"},
			{"Edit Files", "show-files", "Mod+Shift+E"},
			{},
			{"Toggle Left Panel", "toggle-left-panel", "Mod+J"},
			{"Toggle Right Panel", "toggle-right-panel", "Mod+K"},
			{},
			{"Zoom In", "zoom-in", "Mod+="},
			{"Zoom Out", "zoom-out", "Mod+-"},
			{"Actual Size", "zoom-reset", "Mod+0"},
		}},
		{"Terminal", []menuEntry{
			{"Show the Graph Only", "view-graph", ""},
			{"Show the Graph and the Terminal", "view-both", ""},
			{"Show the Terminal Only", "view-terminal", ""},
			{"Switch Between Graph and Terminal", "toggle-terminal", "Mod+E"},
			{},
			{"New Terminal", "terminal-new", ""},
			{"Split Right", "terminal-split-right", ""},
			{"Split Down", "terminal-split-down", ""},
			{"Zoom Pane", "terminal-zoom", ""},
			{"Equalize Splits", "terminal-equalize", ""},
			{},
			{"Next Pane", "terminal-next-pane", ""},
			{"Previous Pane", "terminal-previous-pane", ""},
			{"Next Tab", "terminal-next-tab", ""},
			{"Previous Tab", "terminal-previous-tab", ""},
			{},
			{"Find in Terminal…", "terminal-find", ""},
			{"Clear", "terminal-clear", ""},
			{"Close Pane", "terminal-close", ""},
		}},
		{"Repository", []menuEntry{
			{"Fetch All", "fetch", "Mod+Shift+F"},
			{"Pull", "pull", "Mod+Shift+Down"},
			{"Push", "push", "Mod+Shift+Up"},
			{},
			{"Create Branch…", "create-branch", "Mod+B"},
			{"Stash", "stash", "Mod+Shift+S"},
			{"Pop Stash", "pop-stash", "Mod+Alt+S"},
			{},
			{"Stage All Changes", "stage-all", "Mod+Shift+A"},
			{"Commit", "commit", ""},
			{},
			{"Undo Last Git Action", "undo", ""},
			{"Redo Git Action", "redo", ""},
			{"Recover Lost Commits…", "recover-lost-commits", ""},
			{"Show Reflog", "show-reflog", ""},
			{},
			{"Pull Requests", "pull-requests", "Mod+Shift+R"},
			{"Review the Work in This Worktree", "review-work", ""},
			{},
			{"Open in External Terminal", "open-in-terminal", "Mod+Alt+T"},
			{"Open in Editor", "open-in-editor", ""},
			{reveal, "open-in-finder", "Mod+Alt+R"},
			{"Git Console", "git-console", "Ctrl+`"},
		}},
	}
}

// installAppMenu makes the menu bar, whose items run their command through run.
func (a *app) installAppMenu(run func(id string)) {
	item := func(e menuEntry) *mygo.MenuItem {
		if e.id == "" {
			return mygo.Separator()
		}
		menuCommands[e.id] = e.shortcut != ""
		id := e.id
		return &mygo.MenuItem{Label: e.label, Accelerator: accelerator(e.shortcut), Click: func(*mygo.MenuItem, *mygo.Window) { run(id) }}
	}
	var bar []*mygo.MenuItem
	if runtime.GOOS == "darwin" {
		bar = append(bar, &mygo.MenuItem{Label: "Adar", Submenu: []*mygo.MenuItem{
			{Role: mygo.RoleAbout},
			updater.MenuItem(),
			mygo.Separator(),
			item(menuEntry{"Settings…", "settings", "Mod+,"}),
			item(menuEntry{"Install Command Line Tool…", "install-cli", ""}),
			item(menuEntry{"Open Markdown Files with Adar by Default…", "markdown-default-app", ""}),
			mygo.Separator(),
			{Role: mygo.RoleServices},
			mygo.Separator(),
			{Role: mygo.RoleHide},
			{Role: mygo.RoleHideOthers},
			{Role: mygo.RoleUnhide},
			mygo.Separator(),
			{Role: mygo.RoleQuit},
		}})
	}
	for _, sec := range appMenuSections(runtime.GOOS) {
		var items []*mygo.MenuItem
		if sec.label == "Edit" {
			items = append(items, &mygo.MenuItem{Role: mygo.RoleUndo}, &mygo.MenuItem{Role: mygo.RoleRedo}, mygo.Separator(),
				&mygo.MenuItem{Role: mygo.RoleCut}, &mygo.MenuItem{Role: mygo.RoleCopy}, &mygo.MenuItem{Role: mygo.RolePaste},
				&mygo.MenuItem{Role: mygo.RoleSelectAll}, mygo.Separator())
		}
		for _, e := range sec.entries {
			items = append(items, item(e))
		}
		if sec.label == "File" && runtime.GOOS != "darwin" {
			items = append(items, mygo.Separator(), item(menuEntry{"Settings…", "settings", "Ctrl+,"}), updater.MenuItem(), &mygo.MenuItem{Role: mygo.RoleQuit})
		}
		if sec.label == "View" {
			items = append(items, mygo.Separator(), &mygo.MenuItem{Role: mygo.RoleToggleFullScreen})
		}
		bar = append(bar, &mygo.MenuItem{Label: sec.label, Submenu: items})
	}
	bar = append(bar, &mygo.MenuItem{Role: mygo.RoleWindowMenu})
	mygo.App.SetMenu(mygo.NewMenu(bar))
	a.nativeMenu = true
}
