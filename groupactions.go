package main

// What can be done with a tab group (src/renderer/src/actions/groups.tsx and the chip's menu of TabBar.tsx): name it,
// give it a colour, open, fetch or close its repositories, move it, forget it.

import (
	"fmt"
	"slices"
	"strconv"

	"github.com/PierreThiollent/adar-mygo/internal/shared"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// tabGroupName is a group's name, or what stands for it.
func tabGroupName(g shared.TabGroup) string { return cmpOr(g.Name, "Unnamed group") }

// groupByID is a saved group.
func (a *app) groupByID(id string) (shared.TabGroup, bool) {
	groups := a.settings.Peek().TabGroups
	i := slices.IndexFunc(groups, func(g shared.TabGroup) bool { return g.ID == id })
	if i < 0 {
		return shared.TabGroup{}, false
	}
	return groups[i], true
}

// changeGroup saves a group changed by f.
func (a *app) changeGroup(id string, f func(*shared.TabGroup)) {
	groups := slices.Clone(a.settings.Peek().TabGroups)
	for i := range groups {
		if groups[i].ID == id {
			f(&groups[i])
		}
	}
	a.update(map[string]any{"tabGroups": groups})
}

// openMembersOf are the open tabs of a group.
func (a *app) openMembersOf(g shared.TabGroup) []string {
	var open []string
	for _, t := range a.tabs.Peek() {
		if slices.Contains(g.Repos, t.Path) {
			open = append(open, t.Path)
		}
	}
	return open
}

// renameGroup asks a group's name.
func (a *app) renameGroup(id string) {
	g, ok := a.groupByID(id)
	if !ok {
		return
	}
	q := &question{title: "Rename group", confirm: "Rename"}
	q.field.label, q.field.value = "Name", g.Name
	q.onConfirm = func(name string) { a.changeGroup(id, func(g *shared.TabGroup) { g.Name = name }) }
	a.ask(q)
}

// setGroupColor gives a group a colour; a custom one is remembered among the recent ones.
func (a *app) setGroupColor(id string, color shared.GroupColor) {
	a.changeGroup(id, func(g *shared.TabGroup) { g.Color = color })
	if shared.IsCustomGroupColor(color) {
		a.update(map[string]any{"recentGroupColors": rememberGroupColor(a.settings.Peek().RecentGroupColors, color)})
	}
}

// closeGroup closes a group's tabs; the group stays, to open again.
func (a *app) closeGroup(id string) {
	if g, ok := a.groupByID(id); ok {
		a.closeTabs(a.openMembersOf(g))
	}
}

// forgetGroup forgets a group; its open tabs stay, on their own. Its own terminals end with it, which is asked first when
// a program runs in one.
func (a *app) forgetGroup(id string) {
	forget := func() {
		a.saveGroups(slices.DeleteFunc(a.groupsPeek(), func(g *shared.TabGroup) bool { return g.ID == id }))
	}
	question := a.askTerminals(a.ownerTerminals(shared.GroupOwner(id)), func(busy []shared.TerminalInfo) string {
		return countIs(len(busy), programName(busy[0], "A program")+" is", "programs are") + " still running in it and will be stopped."
	})
	if question != "" {
		a.confirmAction("Ungroup and close the group’s terminals?", question, "Ungroup", true, forget)
		return
	}
	forget()
}

// fetchGroup fetches a group's open repositories side by side, with one toast for them all.
func (a *app) fetchGroup(id string) {
	g, ok := a.groupByID(id)
	if !ok {
		return
	}
	open := a.openMembersOf(g)
	left, fetched := len(open), 0
	for _, repo := range open {
		a.fetchThen(repo, shared.FetchOptions{All: true, Prune: true, OpID: a.newOpID("fetch")}, func(err error) {
			if left--; err == nil {
				fetched++
			}
			if left == 0 && fetched > 0 {
				a.toastSuccess("Fetched " + pluralize(fetched, "repository", "repositories") + " in “" + tabGroupName(g) + "”")
			}
		})
	}
}

// moveGroup moves a group's tabs past the tab, or the group, on its left (-1) or right (1).
func (a *app) moveGroup(id string, dir int) {
	paths, over := a.groupNeighbour(id, dir)
	if over < 0 {
		return
	}
	order := moveGroupTabs(paths, a.groupsPeek(), id, over, dir > 0)
	tabs := a.tabs.Peek()
	out := make([]openTab, 0, len(tabs))
	for _, p := range order {
		out = append(out, tabs[slices.Index(paths, p)])
	}
	a.tabs.Set(out)
	a.saveTabs()
}

// groupNeighbour is the open tabs, and the index of the one beside a group's run; -1 for none.
func (a *app) groupNeighbour(id string, dir int) (paths []string, over int) {
	first, last := -1, -1
	g, _ := a.groupByID(id)
	for i, t := range a.tabs.Peek() {
		paths = append(paths, t.Path)
		if slices.Contains(g.Repos, t.Path) {
			if first < 0 {
				first = i
			}
			last = i
		}
	}
	switch {
	case first < 0:
		return paths, -1
	case dir < 0:
		return paths, first - 1
	case last+1 < len(paths):
		return paths, last + 1
	}
	return paths, -1
}

// groupMenu is the menu of a group's chip.
func (a *app) groupMenu(id string) []menuItem {
	g, ok := a.groupByID(id)
	if !ok {
		return nil
	}
	groups := a.settings.Peek().TabGroups
	color := func(c shared.GroupColor) menuItem {
		line, _ := groupColorOf(c)
		used := ""
		for _, other := range groups {
			if other.ID != id && other.Color == c {
				used = tabGroupName(other)
			}
		}
		return menuItem{Label: groupColorLabel(c), Icon: "circle", IconColor: line, Checked: c == g.Color, Shortcut: used, OnClick: func() { a.setGroupColor(id, c) }}
	}
	var colors []menuItem
	for _, c := range shared.TabGroupColors {
		colors = append(colors, color(shared.GroupColor(c)))
	}
	colors = append(colors, sep)
	if custom := recentColorChoices(groups, a.settings.Peek().RecentGroupColors, recentGroupColors); len(custom) > 0 {
		for _, c := range custom {
			colors = append(colors, color(shared.GroupColor(c.color)))
		}
		colors = append(colors, sep)
	}
	colors = append(colors, menuItem{Label: "Custom Colour…", OnClick: func() { a.groupColorFor.Set(&g) }})

	open := len(a.openMembersOf(g))
	_, left := a.groupNeighbour(id, -1)
	_, right := a.groupNeighbour(id, 1)
	collapse := "Collapse"
	if g.Collapsed {
		collapse = "Expand"
	}
	items := []menuItem{
		{Kind: menuHeader, Label: tabGroupName(g)},
		{Label: "Rename Group…", OnClick: func() { a.renameGroup(id) }},
		{Label: "Colour", Submenu: colors},
		{Label: collapse, OnClick: func() { a.toggleGroup(id) }},
		{Label: "Open the Group’s Terminal", Icon: "square-terminal", OnClick: func() { a.openGroupTerminal(id) }},
		{Label: "Move Group Left", Icon: "arrow-left", Disabled: left < 0, OnClick: func() { a.moveGroup(id, -1) }},
		{Label: "Move Group Right", Icon: "arrow-right", Disabled: right < 0, OnClick: func() { a.moveGroup(id, 1) }},
	}
	if open < len(g.Repos) {
		items = append(items, menuItem{Label: "Open All Repositories", OnClick: func() { a.openGroup(id) }})
	}
	fetch := "Fetch All"
	if open > 1 {
		fetch = fmt.Sprintf("Fetch All (%d repositories)", open)
	}
	return append(items,
		menuItem{Label: fetch, Icon: "refresh-cw", Disabled: open == 0, OnClick: func() { a.fetchGroup(id) }},
		sep,
		menuItem{Label: "Ungroup", OnClick: func() { a.forgetGroup(id) }},
		menuItem{Label: "Close Group", Icon: "x", OnClick: func() { a.closeGroup(id) }})
}

// openGroupItems are the saved groups to open, under a separator; none without groups.
func (a *app) openGroupItems() []menuItem {
	groups := a.settings.Peek().TabGroups
	if len(groups) == 0 {
		return nil
	}
	var list []menuItem
	for _, g := range groups {
		line, _ := groupColorOf(g.Color)
		list = append(list, menuItem{Label: tabGroupName(g) + " (" + strconv.Itoa(len(g.Repos)) + ")", Icon: "circle", IconColor: line, Checked: len(a.openMembersOf(g)) == len(g.Repos), OnClick: func() { a.openGroup(g.ID) }})
	}
	return []menuItem{sep, {Label: "Open Group", Icon: "layers", Submenu: list}}
}

// groupColorDialog chooses a custom colour for a group, shown as both themes draw it.
func (a *app) groupColorDialog() {
	ui.DialogFor(a.groupColorFor, func(g *shared.TabGroup, panel ui.Element) {
		start := "#e8559a"
		if recent := a.settings.Peek().RecentGroupColors; len(recent) > 0 {
			start = string(recent[0])
		}
		if shared.IsCustomGroupColor(g.Color) {
			start = string(g.Color)
		}
		draft := ui.NewSignal(s.Hex(start))
		hex := func() shared.GroupColor {
			c := draft.Get()
			return shared.GroupColor(fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B))
		}
		panel.Label("Group colour").Style(s.Width(380), s.Gap(14))
		ui.Text("Colour of “"+tabGroupName(*g)+"”").Style(s.FontSize(fsLG), s.FontWeight(s.Semibold))
		ui.Row().Style(s.Align(s.Center), s.Gap(12)).Children(func() {
			ui.ColorWell(draft).Label("Custom group colour")
			ui.Text(func() string { return groupColorLabel(hex()) }).Style(textMono)
			ui.Dynamic(func() {
				v := shared.GroupColorVariantsOf(shared.CustomGroupColor(hex()))
				for _, look := range []struct{ line, ink, ground string }{{string(v.Night), string(v.Night), "#0b0f0e"}, {string(v.Day), string(v.DayInk), "#f4f1e8"}} {
					ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Height(26), s.Padding(0, 9), s.Radius(radiusSM), s.Background(s.Hex(look.ground))).Children(func() {
						ui.Box().Style(s.Width(8), s.Height(8), s.Radius(4), s.Background(s.Hex(look.line)))
						ui.Text(tabGroupName(*g)).Style(s.FontSize(fsSM), s.FontWeight(s.Semibold), s.TextColor(s.Hex(look.ink)), s.MaxWidth(80), s.MaxLines(1))
					})
				}
			})
		})
		ui.Text("Lighter in Gaua, deeper in Eguna, so that the name stays readable.").Style(s.FontSize(fsSM), s.TextColor(tk.Text2))
		ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
			ui.Button("Cancel").OnClick(func() { a.groupColorFor.Set(nil) })
			ui.PrimaryButton("Use colour").OnClick(func() {
				a.setGroupColor(g.ID, ui.Untrack(hex))
				a.groupColorFor.Set(nil)
			})
		})
	})
}

// maxProjectRepos is how many repositories a project's folder holds at most: more is a folder of all one's code.
const maxProjectRepos = 8

// suggestGroup offers, once per folder, to group a repository just opened with those open from the same folder.
func (a *app) suggestGroup(path string) {
	var tabs []string
	for _, t := range a.tabs.Peek() {
		tabs = append(tabs, t.Path)
	}
	hit := groupSuggestion(tabs, a.groupsPeek(), path, a.info.Peek().HomeDir)
	if hit == nil || a.suggested[hit.folder] || slices.Contains(a.settings.Peek().GroupSuggestionsDismissed, hit.folder) {
		return
	}
	a.suggested[hit.folder] = true
	var found []shared.FoundRepo
	var err error
	a.run(func() { found, err = a.b.FindRepositories(hit.folder) }, func() {
		if err != nil || len(found) > maxProjectRepos {
			return
		}
		var names []string
		for _, p := range hit.paths {
			names = append(names, folderName(p))
		}
		q := &question{title: "Group these repositories?", confirm: "Continue", choiceLabel: "In the tab bar",
			message: summarizeList(names, 6) + " are in the same folder."}
		group, never := "Keep them together as “"+hit.name+"”", "Leave them, and do not ask for this folder"
		q.choices = []string{group, never}
		q.onConfirm = func(answer string) {
			if answer == never {
				a.update(map[string]any{"groupSuggestionsDismissed": append(slices.Clone(a.settings.Peek().GroupSuggestionsDismissed), hit.folder)})
				return
			}
			a.groupTabs(hit.name, hit.paths)
		}
		a.notify(toastInfo, summarizeList(names, 6)+" are in the same folder.", toastOpts{action: "Group them…", onAction: func() { a.ask(q) }})
	})
}

// groupTabs makes a group of open repositories.
func (a *app) groupTabs(name string, paths []string) {
	groups := a.groupsPeek()
	g := &shared.TabGroup{ID: newGroupID(), Name: name, Color: shared.GroupColor(nextGroupColor(groups)), Repos: slices.Clone(paths)}
	for _, p := range paths {
		groups = withMembership(groups, p, "")
	}
	a.saveGroups(append(groups, g))
	a.arrangeTabs()
}

// welcomeGroups are the saved groups on the welcome screen: a click opens a project's repositories again.
func (a *app) welcomeGroups() {
	ui.Dynamic(func() {
		groups := a.settings.Get().TabGroups
		if len(groups) == 0 {
			return
		}
		ui.Column().Style(wlCard).Children(func() {
			ui.Text("GROUPS").Style(wlSection, s.MarginBottom(8))
			ui.Column().Style(s.MarginX(-8)).Children(func() {
				for _, g := range groups {
					line, _ := groupColorOf(g.Color)
					var names []string
					for _, p := range g.Repos {
						names = append(names, folderName(p))
					}
					row := ui.ButtonBase().Style(wlItem).Label(tabGroupName(g)).OnClick(func() { a.openGroup(g.ID) }).
						ContextMenu(func(m *ui.Menu) {
							fillMenu(m, []menuItem{
								{Label: "Open All", OnClick: func() { a.openGroup(g.ID) }},
								{Label: "Rename…", OnClick: func() { a.renameGroup(g.ID) }},
								{Label: "Forget Group", Danger: true, OnClick: func() { a.forgetGroup(g.ID) }},
							})
						})
					row.Children(func() {
						ui.Row().Style(s.Width(30), s.Height(30), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), s.Radius(radius), s.Background(line.Alpha(0.14)), s.TextColor(line)).Children(func() {
							ui.Icon(icon("layers")).Style(s.Width(16), s.Height(16))
						})
						ui.Column().Style(s.Grow(1), s.Shrink(1), s.Basis(0), s.MinWidth(0), s.Gap(1)).Children(func() {
							ui.Text(tabGroupName(g)).Style(s.FontWeight(s.Semibold), s.TextColor(tk.Text0), s.MaxLines(1))
							ui.Text(summarizeList(names, 5)).Style(wlPath)
						})
						ui.Text(pluralize(len(g.Repos), "repository", "repositories")).Style(s.FontSize(fsXS), s.TextColor(tk.Text3), s.NoWrap(true), s.NoShrink(true))
						ui.ButtonBase().Style(s.Width(22), s.Height(22), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), s.Radius(radiusSM), s.TextColor(tk.Text2), s.Opacity(0), s.GroupHover(s.Opacity(1)), s.Hover(s.Background(tk.Bg4), s.TextColor(tk.Danger))).
							Label("Forget group " + g.Name).Tooltip("Forget this group (its repositories stay in the recent list)").OnClick(func() { a.forgetGroup(g.ID) }).
							Children(func() { ui.Icon(icon("x")).Style(s.Width(13), s.Height(13)) })
					})
					row.Group()
				}
			})
		})
	})
}
