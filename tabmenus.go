package main

// The menus of the tab bar and of the toolbar's repository name (TabBar.tsx, Toolbar.tsx).

import (
	"crypto/rand"
	"encoding/hex"
	"runtime"
	"slices"

	"github.com/PierreThiollent/adar-mygo/internal/shared"
)

// revealLabel is how the system names showing a file in its file manager.
func revealLabel() string {
	if runtime.GOOS == "darwin" {
		return "Reveal in Finder"
	}
	return "Show in Folder"
}

// repoMenu is the menu of the toolbar's repository name: the open and recent repositories, then what applies to
// this one.
func (a *app) repoMenu(repo string) []menuItem {
	type entry struct{ path, name string }
	var entries []entry
	seen := map[string]bool{}
	for _, t := range a.tabs.Peek() {
		if !seen[t.Path] {
			seen[t.Path] = true
			entries = append(entries, entry{t.Path, t.Info.Name})
		}
	}
	for _, r := range a.recent.Peek() {
		if !seen[r.Path] {
			seen[r.Path] = true
			entries = append(entries, entry{r.Path, r.Name})
		}
	}
	entries = entries[:min(len(entries), 15)]
	var named []namedPath
	for _, e := range entries {
		named = append(named, namedPath{Path: e.path, Name: e.name})
	}
	hints := distinctParents(named)
	items := []menuItem{{Kind: menuHeader, Label: "Repositories"}}
	for _, e := range entries {
		label := e.name
		if h, ok := hints[e.path]; ok {
			label += " — " + h
		}
		path := e.path
		items = append(items, menuItem{Label: label, Checked: path == repo, OnClick: func() {
			if path != repo {
				a.openRepo(path)
			}
		}})
	}
	items = append(items,
		menuItem{Kind: menuSeparator},
		menuItem{Label: "Open Repository…", OnClick: a.openRepoDialog},
	)
	if onWindows() {
		items = append(items, menuItem{Label: "Open in WSL…", OnClick: a.openWSLRepoDialog})
	}
	items = append(items,
		menuItem{Label: "Clone Repository…", OnClick: func() { a.cloneOpen.Set(true) }},
		menuItem{Label: "Start a Local Repository…", OnClick: func() { a.initOpen.Set(true) }},
	)
	items = append(items, a.openGroupItems()...)
	items = append(items,
		menuItem{Kind: menuSeparator},
		menuItem{Label: revealLabel(), OnClick: func() { a.showInFolder(repo) }},
		menuItem{Label: "Refresh", OnClick: func() { a.refresh(repo) }},
	)
	return items
}

// tabMenu is a tab's context menu.
func (a *app) tabMenu(path string) []menuItem {
	tabs := a.tabs.Peek()
	i := slices.IndexFunc(tabs, func(t openTab) bool { return t.Path == path })
	name := repoName(path)
	if i >= 0 {
		name = tabs[i].Info.Name
	}
	items := []menuItem{
		{Kind: menuHeader, Label: name},
		{Label: "Close", OnClick: func() { a.closeTab(path) }},
		{Label: "Close Others", Disabled: len(tabs) < 2, OnClick: func() { a.closeOthers(path) }},
		{Label: "Close Tabs to the Right", Disabled: i < 0 || i >= len(tabs)-1, OnClick: func() { a.closeToRight(path) }},
		{Kind: menuSeparator},
	}
	if g := groupOf(a.groupsPeek(), path); g != nil {
		items = append(items, menuItem{Label: "Remove from Group", OnClick: func() { a.setMembership(path, "") }})
	} else {
		items = append(items, menuItem{Label: "Add to New Group", OnClick: func() { a.newGroup(path) }})
		for _, g := range a.settings.Peek().TabGroups {
			id := g.ID
			label := g.Name
			if label == "" {
				label = "Unnamed group"
			}
			items = append(items, menuItem{Label: "Add to " + label, OnClick: func() { a.setMembership(path, id) }})
		}
	}
	items = append(items,
		menuItem{Kind: menuSeparator},
		menuItem{Label: revealLabel(), OnClick: func() { a.showInFolder(path) }},
		menuItem{Label: "Copy Path", OnClick: func() {
			a.CopyText(path, "Path copied")
		}},
	)
	return items
}

// groupsPeek are the saved groups, read once.
func (a *app) groupsPeek() []*shared.TabGroup {
	var out []*shared.TabGroup
	for _, g := range a.settings.Peek().TabGroups {
		out = append(out, &g)
	}
	return out
}

// closeOthers closes every tab but path's.
func (a *app) closeOthers(path string) {
	var others []string
	for _, t := range a.tabs.Peek() {
		if t.Path != path {
			others = append(others, t.Path)
		}
	}
	a.active.Set(path)
	a.closeTabs(others)
}

// closeToRight closes the tabs after path's.
func (a *app) closeToRight(path string) {
	tabs := a.tabs.Peek()
	i := slices.IndexFunc(tabs, func(t openTab) bool { return t.Path == path })
	var after []string
	for _, t := range tabs[i+1:] {
		after = append(after, t.Path)
	}
	a.closeTabs(after)
}

// saveGroups keeps the groups in the settings.
func (a *app) saveGroups(groups []*shared.TabGroup) {
	list := []shared.TabGroup{}
	for _, g := range groups {
		list = append(list, *g)
	}
	if s, err := a.b.UpdateSettings(map[string]any{"tabGroups": list}); err == nil {
		a.settings.Set(s)
	}
	a.endGoneGroups()
}

// setMembership moves path into the group id ("" out of any group) and keeps the group's tabs together.
func (a *app) setMembership(path, id string) {
	a.saveGroups(withMembership(a.groupsPeek(), path, id))
	a.arrangeTabs()
}

// newGroup makes a group of path, named after its folder.
func (a *app) newGroup(path string) {
	groups := a.groupsPeek()
	g := &shared.TabGroup{ID: newGroupID(), Name: folderName(parentFolder(path)), Color: shared.GroupColor(nextGroupColor(groups)), Repos: []string{path}}
	a.saveGroups(append(withMembership(groups, path, ""), g))
	a.arrangeTabs()
}

// arrangeTabs brings each group's tabs together.
func (a *app) arrangeTabs() {
	tabs := a.tabs.Peek()
	var paths []string
	for _, t := range tabs {
		paths = append(paths, t.Path)
	}
	arranged := arrangeTabs(paths, a.groupsPeek())
	out := make([]openTab, 0, len(tabs))
	for _, p := range arranged {
		out = append(out, tabs[slices.IndexFunc(tabs, func(t openTab) bool { return t.Path == p })])
	}
	a.tabs.Set(out)
	a.saveTabs()
}

// showInFolder shows path in the file manager.
func (a *app) showInFolder(path string)   { a.launch(path, a.b.ShowInFolder) }
func (a *app) openInEditor(path string)   { a.launch(path, a.b.OpenInEditor) }
func (a *app) openInTerminal(path string) { a.launch(path, a.b.OpenInTerminal) }

func (a *app) launch(path string, open func(string) error) {
	var err error
	a.run(func() { err = open(path) }, func() {
		if err != nil {
			a.toastError(err)
		}
	})
}

// newGroupID is a fresh group id.
func newGroupID() string {
	var b [8]byte
	rand.Read(b[:])
	return "g" + hex.EncodeToString(b[:])
}
