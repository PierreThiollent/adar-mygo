package main

// A tab group's own view (src/renderer/src/components/terminal/GroupView.tsx): its terminals, started in the folder its
// repositories share, where an agent works across all of them, with the repositories on the left. The group is then the
// active tab, by the key of its terminals ("group:<id>").

import (
	"slices"
	"strconv"
	"strings"

	"github.com/PierreThiollent/adar-mygo/internal/shared"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// activeRepo is the repository of the tab in front, following the choice; "" on the welcome screen and in a group's
// view.
func (a *app) activeRepo() string {
	if p := a.active.Get(); !shared.IsGroupOwner(p) {
		return p
	}
	return ""
}

// activeGroup is the group whose view is in front, following the choice.
func (a *app) activeGroup() (shared.TabGroup, bool) {
	id, ok := strings.CutPrefix(a.active.Get(), shared.GroupOwner(""))
	if !ok {
		return shared.TabGroup{}, false
	}
	groups := a.settings.Get().TabGroups
	i := slices.IndexFunc(groups, func(g shared.TabGroup) bool { return g.ID == id })
	if i < 0 {
		return shared.TabGroup{}, false
	}
	return groups[i], true
}

// commonFolder is the folder paths share, the one above for a single path; their separator is Windows' or the others'.
func commonFolder(paths []string) string {
	if len(paths) == 0 {
		return ""
	}
	sep := "/"
	if strings.Contains(paths[0], "\\") && !strings.Contains(paths[0], "/") {
		sep = "\\"
	}
	folders := func(path string) []string {
		parts := strings.FieldsFunc(path, func(r rune) bool { return r == '/' || r == '\\' })
		return parts[:max(0, len(parts)-1)]
	}
	common := folders(paths[0])
	for _, p := range paths[1:] {
		other := folders(p)
		n := 0
		for n < min(len(common), len(other)) && common[n] == other[n] {
			n++
		}
		common = common[:n]
	}
	// What precedes the first name: "/", a server's two backslashes, or nothing before a drive.
	lead := paths[0][:len(paths[0])-len(strings.TrimLeft(paths[0], "/\\"))]
	if len(common) == 0 {
		return cmpOr(lead, sep)
	}
	return lead + strings.Join(common, sep)
}

// groupFolder is where a group's terminals start: the folder chosen for it, else the one its repositories share.
func groupFolder(g shared.TabGroup) string { return cmpOr(g.Folder, commonFolder(g.Repos)) }

// terminalFolder is where an owner's new terminals start.
func (a *app) terminalFolder(owner string) string {
	id, ok := strings.CutPrefix(owner, shared.GroupOwner(""))
	if !ok {
		return owner
	}
	g, _ := a.groupByID(id)
	return groupFolder(g)
}

// openGroupTerminal shows a group's view.
func (a *app) openGroupTerminal(id string) { a.active.Set(shared.GroupOwner(id)) }

// endGoneGroups ends the terminals of the groups that are no more, and leaves their view.
func (a *app) endGoneGroups() {
	alive := map[string]bool{}
	for _, g := range a.settings.Peek().TabGroups {
		alive[shared.GroupOwner(g.ID)] = true
	}
	for owner := range a.terms.workspaces {
		if shared.IsGroupOwner(owner) && !alive[owner] {
			a.closeTerminals(owner)
		}
	}
	if p := a.active.Peek(); shared.IsGroupOwner(p) && !alive[p] {
		next := ""
		if tabs := a.tabs.Peek(); len(tabs) > 0 {
			next = tabs[0].Path
		}
		a.active.Set(next)
	}
}

// chooseGroupFolder asks where a group's terminals start.
func (a *app) chooseGroupFolder(g shared.TabGroup) {
	var picked string
	var err error
	a.run(func() {
		picked, err = a.b.PickDirectory(shared.PickDirectoryOptions{Title: "Folder for the terminals of " + tabGroupName(g), DefaultPath: groupFolder(g)})
	}, func() {
		if err != nil {
			a.toastError(err)
		} else if picked != "" {
			a.changeGroup(g.ID, func(g *shared.TabGroup) { g.Folder = picked })
		}
	})
}

// groupWorkspace is a group's view.
func (a *app) groupWorkspace(id string) {
	group := func() shared.TabGroup {
		groups := a.settings.Get().TabGroups
		if i := slices.IndexFunc(groups, func(g shared.TabGroup) bool { return g.ID == id }); i >= 0 {
			return groups[i]
		}
		return shared.TabGroup{}
	}
	folder := func() string { return groupFolder(group()) }
	// The tabs restored at start are read when they show first: here all of them do.
	for _, path := range a.openMembersOf(ui.Untrack(group)) {
		if _, ok := a.refs.Peek()[path]; !ok {
			a.loadRefs(path)
		}
	}
	pick := s.Of(s.Radius(radiusSM), s.Padding(2, 4), s.Margin(-2, -4), s.Hover(s.Background(tk.Bg3)))
	ui.Row().DragWindow().Style(toolbarLook).Children(func() {
		ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(10)).Children(func() {
			ui.ButtonBase().Label("Rename the group").Tooltip("Rename the group").Style(pick).OnClick(func() { a.renameGroup(id) }).
				Children(func() { a.picker("GROUP", func() string { return tabGroupName(group()) }, false) })
			ui.Text("/").Style(s.FontSize(16), s.TextColor(tk.Text3))
			ui.ButtonBase().Label("Folder of the terminals").Tooltip(folder).Style(pick).Menu(func(m *ui.Menu) {
				g := ui.Untrack(group)
				fillMenu(m, []menuItem{
					{Kind: menuHeader, Label: "The group’s terminals start here"},
					{Label: "Choose Folder…", Icon: "folder-open", OnClick: func() { a.chooseGroupFolder(g) }},
					{Label: "Use the Folder Its Repositories Share", Disabled: g.Folder == "", OnClick: func() { a.changeGroup(id, func(g *shared.TabGroup) { g.Folder = "" }) }},
					sep,
					{Label: revealLabel(), OnClick: func() { a.showInFolder(groupFolder(g)) }},
				})
			}).Children(func() { a.picker("FOLDER", func() string { return shortFolder(folder()) }, false) })
		})
		ui.ButtonBase().Label("Settings").Tooltip("Settings").Style(toolIcon).OnClick(func() { a.settingsOpen.Set(true) }).
			Children(func() { ui.Icon(icon("settings")).Style(s.Width(16), s.Height(16)) })
	})
	width := ui.NewSignal(float32(max(180, a.settings.Peek().LeftPanelWidth)))
	ui.Split(width, func() {
		ui.Column().Style(s.Height(s.Fill), s.Width(s.Fill), s.Background(tk.Bg1)).Children(func() {
			ui.Row().Style(s.Height(36), s.NoShrink(true), s.Align(s.Center), s.Padding(0, 12), s.Width(s.Fill)).Children(func() {
				ui.Text("REPOSITORIES").Style(detLabel, s.Grow(1))
				ui.Text(func() string { return strconv.Itoa(len(group().Repos)) }).Style(s.FontSize(fsXS), s.TextColor(tk.Text3))
			})
			ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
				ui.Dynamic(func() {
					for _, path := range group().Repos {
						a.groupRepoRow(path)
					}
				})
			})
		})
	}, func() {
		owner := shared.GroupOwner(id)
		ui.Dynamic(func() { a.terminalWorkspace(owner, folder()) })
	}).Collapsed(a.leftHidden.Get).Reset(260).Limits(ui.SplitLimits{FirstMin: 180, FirstMax: 520, SecondMin: 400}).
		Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill))
}

// groupRepoRow is a repository of a group: its branch and what changed in it. A click goes to its tab, or opens it.
func (a *app) groupRepoRow(path string) {
	open := func() bool { return slices.ContainsFunc(a.tabs.Get(), func(t openTab) bool { return t.Path == path }) }
	ui.ButtonBase().Label(folderName(path)).Tooltip(path).Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(10), s.Width(s.Fill), s.Padding(8, 12), s.Hover(s.Background(tk.Bg3))).
		OnClick(func() { a.openRepo(path) }).Children(func() {
		ui.Icon(icon("folder-git-2")).Style(s.Width(15), s.Height(15), s.NoShrink(true), s.TextColor(tk.Text3))
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(7), s.MinWidth(0), s.Width(s.Fill)).Children(func() {
				ui.Text(folderName(path)).Style(s.FontWeight(s.Medium), s.TextColor(tk.Text0), s.MaxLines(1))
				ui.Dynamic(func() {
					a.termRev.Get()
					if st := ownerState(a.terms.infos, path); st != nil {
						stateDot(*st)
					}
				})
				ui.Text(func() string {
					head := a.refs.Get()[path].Head
					if head.Branch != nil {
						return *head.Branch
					}
					return short(orStr(head.SHA, ""))
				}).Style(s.Font(fontMono), s.FontSize(fsXS), s.TextColor(tk.Text2), s.MaxLines(1), s.MinWidth(0))
			})
			ui.Text(func() string {
				if !open() {
					return "not open"
				}
				st, ok := a.status.Get()[path]
				if !ok {
					return ""
				}
				b := badgesOf(st)
				text := "no changes"
				if n := b.changes + b.conflicts; n > 0 {
					text = pluralize(n, "file", "files") + " changed"
				}
				if b.ahead > 0 {
					text += " · ↑" + strconv.Itoa(b.ahead) + " not pushed"
				}
				return text
			}).Style(s.FontSize(fsXS), s.TextColor(tk.Text3), s.MaxLines(1))
		})
	})
}
