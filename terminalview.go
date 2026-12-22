package main

// A repository's terminals (src/renderer/src/components/terminal/TerminalView.tsx): a strip of tabs, each a tree of
// panes split right or down, a terminal in each, or what to start there; and, with no terminal yet, the choice of
// what to start: the shell or one of the launchers.

import (
	"slices"
	"strconv"
	"time"

	"github.com/PierreThiollent/adar-mygo/internal/shared"
	"github.com/egoist/mygo/plugins/terminal"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// termShortcut is a terminal shortcut as macOS writes it (Cmd), or Ctrl+Shift elsewhere, where Ctrl is the shell's.
func termShortcut(key string, shift bool) string {
	if shortcutLabel("Mod") == "⌘" {
		if shift {
			return "⌘⇧" + key
		}
		return "⌘" + key
	}
	return "Ctrl+Shift+" + key
}

// terminalWorkspace is owner's terminals, started in cwd.
func (a *app) terminalWorkspace(owner, cwd string) {
	ws := func() terminalWorkspace { a.termRev.Get(); return a.terms.workspaces[owner] }
	col := ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Width(s.Fill), s.Height(s.Fill), s.Background(tk.Bg0))
	a.termHasFocus[owner] = col.FocusWithin
	ui.OnCleanup(func() { delete(a.termHasFocus, owner) })
	col.Children(func() {
		ui.Row().Style(s.Align(s.Stretch), s.Height(34), s.NoShrink(true), s.Width(s.Fill), s.Padding(0, 8, 0, 6), s.Background(tk.Bg1), s.BorderWidth(0, 0, 1, 0), s.BorderColor(tk.Border)).Children(func() {
			ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Stretch), s.Gap(2), s.Overflow(s.Clip)).Children(func() {
				ui.Dynamic(func() {
					w := ws()
					tab := activeTermTab(w)
					sources := make([]terminalTabSource, len(w.tabs))
					for i, t := range w.tabs {
						src := terminalTabSource{name: t.name}
						if info, ok := a.terms.infos[namingPane(t, func(c string) string { return a.terms.choices[c].from })]; ok {
							src.info = &info
						}
						sources[i] = src
					}
					labels := tabLabels(sources, cwd)
					for i, t := range w.tabs {
						a.terminalTabButton(owner, t, labels[i], tab != nil && t.id == tab.id, i > 0, i+1 < len(w.tabs))
					}
				})
				ui.ButtonBase().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(2), s.Padding(0, 8), s.TextColor(tk.Text2), s.Cursor(s.CursorPointer), s.Hover(s.TextColor(tk.Text0))).
					Label("New terminal").Tooltip("New terminal (" + termShortcut("T", false) + ")").Menu(func(m *ui.Menu) { fillMenu(m, a.launcherItems(owner, cwd, "")) }).Children(func() {
					ui.Icon(icon("plus")).Style(s.Width(14), s.Height(14))
					ui.Icon(icon("chevron-down")).Style(s.Width(11), s.Height(11))
				})
			})
			ui.Row().Style(s.Align(s.Center), s.Gap(2), s.NoShrink(true), s.TextColor(tk.Text2)).Children(func() {
				tool := func(name, label string, enabled func() bool, onClick func()) {
					ui.ButtonBase().Style(s.Width(28), s.Height(26), s.Radius(5), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer), s.Hover(s.Background(tk.Bg3), s.TextColor(tk.Text0)), s.Disabled(s.Opacity(0.4), s.Cursor(s.CursorDefault))).
						Label(label).Tooltip(label).Disabled(func() bool { return !enabled() }).OnClick(onClick).Children(func() {
						ui.Icon(icon(name)).Style(s.Width(15), s.Height(15))
					})
				}
				hasTab := func() bool { return activeTermTab(ws()) != nil }
				tool("columns-2", "Split right ("+termShortcut("D", false)+")", hasTab, func() { a.splitTerminal(owner, cwd, paneAxisRow) })
				tool("rows-2", "Split down ("+termShortcut("D", true)+")", hasTab, func() { a.splitTerminal(owner, cwd, paneAxisColumn) })
				tool("maximize-2", "Zoom the focused pane ("+termShortcut("↩", true)+")", func() bool {
					t := activeTermTab(ws())
					return t != nil && len(panesOf(t.tree)) > 1
				}, func() { a.toggleTermZoom(owner) })
				tool("search", "Find ("+termShortcut("F", false)+")", func() bool {
					t := activeTermTab(ws())
					return t != nil && !isChoice(t.focused)
				}, func() {
					if a.termFind.PeekHas(owner) {
						a.closeTermFind(owner)
					} else {
						a.findInTerminal(owner)
					}
				})
			})
		})
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
			a.terminalBody(owner, cwd, ws)
			a.terminalFind(owner)
		})
	})
}

// terminalBody is the active tab's panes, or what to start.
func (a *app) terminalBody(owner, cwd string, ws func() terminalWorkspace) {
	ui.Dynamic(func() {
		w := ws()
		tab := activeTermTab(w)
		switch {
		case tab == nil:
			a.startChoice(owner, cwd, "")
		case tab.zoomed:
			a.terminalPane(owner, cwd, *tab, tab.focused, true)
		default:
			a.paneTreeView(owner, cwd, *tab, tab.tree, nil, len(panesOf(tab.tree)) == 1)
		}
	})
}

// launcherItems are the programs a new terminal can start: the shell, then the launchers.
func (a *app) launcherItems(owner, cwd, into string) []menuItem {
	items := []menuItem{{Label: "Shell", Icon: "square-terminal", OnClick: func() { a.openTerminal(owner, cwd, shared.ShellLauncher, into) }}}
	for _, l := range a.settings.Peek().TerminalLaunchers {
		id := l.ID
		items = append(items, menuItem{Label: l.Name, Icon: "bot", OnClick: func() { a.openTerminal(owner, cwd, id, into) }})
	}
	return items
}

// terminalTabButton is a tab of the strip.
func (a *app) terminalTabButton(owner string, t terminalTab, label terminalTabLabel, active, canMoveLeft, canMoveRight bool) {
	look := s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.Padding(0, 4, 0, 12), s.FontSize(fsSM), s.TextColor(tk.Text2), s.Cursor(s.CursorPointer), s.Hover(s.TextColor(tk.Text0)))
	if active {
		look = s.Of(look, s.TextColor(tk.Text0), s.FontWeight(s.Medium), s.BorderWidth(0, 0, 2, 0), s.BorderColor(tk.Accent))
	}
	ids := panesOf(t.tree)
	var tab ui.Element
	edge := ui.NewSignal(0)
	position := func(at ui.Point) int {
		x, _, ok := tab.WindowToLocal(at.X, at.Y)
		if !ok {
			return 0
		}
		if x > tab.Bounds().W/2 {
			return 1
		}
		return -1
	}
	ui.Row().Ref(&tab).Label(label.text).Style(look, s.Dynamic(func() s.Attr {
		if edge.Get() != 0 {
			return s.Background(tk.Bg3)
		}
		return s.Attr{}
	})).Tooltip(labelText(label)).OnClick(func() { a.selectTermTab(owner, t.id) }).
		Drag(draggedTerminalTab{owner: owner, id: t.id}).
		OnDragOver(func(_ draggedTerminalTab, over bool) {
			if !over {
				edge.Set(0)
			}
		}).
		OnDragMove(func(from draggedTerminalTab, at ui.Point) {
			if from.owner == owner && from.id != t.id {
				edge.Set(position(at))
			}
		}).
		OnDrop(func(from draggedTerminalTab, at ui.Point) {
			side := position(at)
			if from.owner == owner && side != 0 {
				a.dropTerminalTab(owner, from.id, t.id, side > 0)
			}
		}).ContextMenu(func(m *ui.Menu) {
		fillMenu(m, []menuItem{
			{Label: "Rename Tab…", OnClick: func() { a.askTerminalTabName(owner, t, label) }},
			{Label: "Move Tab Left", Disabled: !canMoveLeft, OnClick: func() { a.moveTerminalTabBy(owner, t.id, -1) }},
			{Label: "Move Tab Right", Disabled: !canMoveRight, OnClick: func() { a.moveTerminalTabBy(owner, t.id, 1) }},
			{Kind: menuSeparator},
			{Label: "Close Tab", Danger: true, OnClick: func() { a.closeTermTab(owner, t.id) }},
		})
	}).Children(func() {
		ui.Show(func() bool { return edge.Get() != 0 }, func() {
			ui.Box().Style(s.Position(s.Absolute), s.Top(4), s.Bottom(4), s.Width(2), s.Background(tk.Accent),
				s.Dynamic(func() s.Attr {
					if edge.Get() < 0 {
						return s.Left(0)
					}
					return s.Right(0)
				}))
		})
		if st := tabState(ids, a.terms.infos); st != nil {
			stateDot(*st)
		}
		ui.Text(label.text).Style(s.MaxWidth(180), s.MaxLines(1))
		if label.detail != "" {
			ui.Text(label.detail).Style(s.MaxWidth(220), s.MaxLines(1), s.TextColor(tk.Text3))
		}
		if len(ids) > 1 {
			ui.Text(strconv.Itoa(len(ids))+" panes").Style(s.FontSize(fsXS), s.TextColor(tk.Text3))
		}
		ui.ButtonBase().Style(s.Width(18), s.Height(18), s.Radius(4), s.Align(s.Center), s.Justify(s.Center), s.TextColor(tk.Text3), s.Hover(s.Background(tk.Bg3), s.TextColor(tk.Text0))).
			Label("Close tab").Tooltip("Close tab").OnClick(func() { a.closeTermTab(owner, t.id) }).Children(func() {
			ui.Icon(icon("x")).Style(s.Width(12), s.Height(12))
		})
	})
}

// draggedTerminalTab identifies the tab and its owning workspace.
type draggedTerminalTab struct{ owner, id string }

// dropTerminalTab moves a tab before or after a target in the same workspace.
func (a *app) dropTerminalTab(owner, from, over string, after bool) {
	ws := a.terms.workspaces[owner]
	tabs := dropTerminalTab(ws.tabs, from, over, after)
	a.updateTerminalTabOrder(owner, ws, tabs)
}

// moveTerminalTabBy reorders a workspace's tabs without changing the active terminal.
func (a *app) moveTerminalTabBy(owner, id string, step int) {
	ws := a.terms.workspaces[owner]
	a.updateTerminalTabOrder(owner, ws, stepTerminalTabPlace(ws.tabs, id, step))
}

func (a *app) updateTerminalTabOrder(owner string, ws terminalWorkspace, tabs []terminalTab) {
	if len(tabs) == 0 || &tabs[0] == &ws.tabs[0] {
		return
	}
	ws.tabs = tabs
	a.terms.workspaces[owner] = ws
	a.termsChanged()
}

// askTerminalTabName names a tab without touching its sessions or focus.
func (a *app) askTerminalTabName(owner string, t terminalTab, label terminalTabLabel) {
	q := &question{title: "Rename terminal tab", confirm: "Rename"}
	q.field.label = "Name"
	q.field.value = t.name
	if q.field.value == "" {
		q.field.value = label.text
	}
	q.onConfirm = func(name string) {
		ws, ok := a.terms.workspaces[owner]
		if !ok {
			return
		}
		ws.tabs = slices.Clone(ws.tabs)
		if !renameTerminalTab(ws.tabs, t.id, name) {
			return
		}
		a.terms.workspaces[owner] = ws
		a.termsChanged()
	}
	a.ask(q)
}

// tabState is what the most urgent pane of a tab says its agent does.
func tabState(ids []string, infos map[string]shared.TerminalInfo) *shared.AgentRunState {
	rank := func(x *shared.AgentRunState) int {
		switch {
		case x == nil:
			return 0
		case *x == shared.AgentRunStateNeedsYou:
			return 3
		case *x == shared.AgentRunStateFinished:
			return 2
		case *x == shared.AgentRunStateWorking:
			return 1
		}
		return 0
	}
	var top *shared.AgentRunState
	for _, id := range ids {
		if st := infos[id].State; rank(st) > rank(top) {
			top = st
		}
	}
	return top
}

// stateDot is a dot in the color of what an agent does.
func stateDot(st shared.AgentRunState) {
	color := tk.Accent
	switch st {
	case shared.AgentRunStateNeedsYou:
		color = tk.Warning
	case shared.AgentRunStateFinished:
		color = tk.Success
	}
	ui.Box().Style(s.Width(7), s.Height(7), s.Radius(4), s.NoShrink(true), s.Background(color))
}

// paneTreeView lays out a tab's panes, splits within splits.
func (a *app) paneTreeView(owner, cwd string, tab terminalTab, node *paneTree, at []int, only bool) {
	if node.Kind == paneKindPane {
		a.terminalPane(owner, cwd, tab, node.ID, only)
		return
	}
	ratio := node.Ratio
	if ratio == 0 {
		ratio = 0.5
	}
	size := ui.NewSignal(float32(ratio * 100))
	path := append([]int{}, at...)
	ui.Watch(size.Get, func(v, _ float32) {
		if v == float32(ratio*100) {
			return
		}
		a.setTermRatio(owner, tab.id, path, float64(v)/100)
	})
	first := func() { a.paneTreeView(owner, cwd, tab, node.A, append(append([]int{}, path...), 0), false) }
	second := func() { a.paneTreeView(owner, cwd, tab, node.B, append(append([]int{}, path...), 1), false) }
	var sp *ui.SplitElement
	if node.Dir == paneAxisColumn {
		sp = ui.SplitVerticalPercent(size, first, second)
	} else {
		sp = ui.SplitPercent(size, first, second)
	}
	sp.Style(s.Grow(1), s.Width(s.Fill), s.Height(s.Fill), s.MinWidth(0), s.MinHeight(0))
}

// terminalPane is a pane: a terminal, or what to start in it.
func (a *app) terminalPane(owner, cwd string, tab terminalTab, id string, only bool) {
	if isChoice(id) {
		ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Height(s.Fill), s.MinWidth(0), s.MinHeight(0)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Height(26), s.NoShrink(true), s.Padding(0, 6, 0, 10), s.Background(tk.Bg1), s.BorderWidth(0, 0, 1, 0), s.BorderColor(tk.Border), s.FontSize(fsXS), s.TextColor(tk.Text2)).Children(func() {
				ui.Text("new terminal").Style(s.FontWeight(s.Medium))
				ui.Text(shortFolder(a.terms.choices[id].cwd)).Style(s.Grow(1), s.MinWidth(0), s.MaxLines(1), s.TextColor(tk.Text3))
				searchButton("x", "Close (Esc)", func() { a.closeTerminal(id) })
			})
			a.startChoice(owner, cwd, id)
		})
		return
	}
	e, err := a.termOf(id)
	if err != nil {
		viewMessage("triangle-alert", "This terminal is not running any more", shared.DescribeError(err), nil)
		return
	}
	focused := tab.focused == id
	var box ui.Element
	side := ui.NewSignal("")
	sideOf := func(at ui.Point) string {
		x, y, ok := box.WindowToLocal(at.X, at.Y)
		b := box.Bounds()
		if !ok || b.W == 0 || b.H == 0 {
			return ""
		}
		return sideAt(float64(x/b.W), float64(y/b.H))
	}
	ui.Column().Ref(&box).Style(s.Grow(1), s.Width(s.Fill), s.Height(s.Fill), s.MinWidth(0), s.MinHeight(0), s.Dynamic(func() s.Attr {
		if !only && !focused && a.settings.Get().TerminalDimUnfocused {
			return s.Opacity(0.72)
		}
		return s.Of()
	})).OnPress(func(down bool) {
		if down && !focused {
			a.focusTermPane(id)
		}
	}).ContextMenu(func(m *ui.Menu) { fillMenu(m, a.paneMenu(owner, cwd, tab, id, only)) }).
		OnDragOver(func(_ draggedPane, over bool) {
			if !over {
				side.Set("")
			}
		}).
		OnDragMove(func(from draggedPane, at ui.Point) {
			if from.tab == tab.id && from.id != id {
				side.Set(sideOf(at))
			}
		}).
		OnDrop(func(from draggedPane, at ui.Point) {
			if to := sideOf(at); from.tab == tab.id && to != "" {
				a.moveTermPane(owner, from, id, to)
			}
		}).Children(func() {
		a.paneHeader(tab, id, focused, only)
		ui.Show(func() bool { return side.Get() != "" }, func() {
			ui.Box().Style(s.Position(s.Absolute), s.BorderWidth(1), s.BorderColor(tk.Accent), s.Radius(4), s.Background(tk.Accent.Alpha(0.16)), s.Dynamic(func() s.Attr { return paneDropEdge(side.Get()) }))
		})
		var v ui.Element
		ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
			v = terminal.View(e.term).Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).
				OnKey(func(ev ui.KeyEvent) bool { return a.accentKeyPressed(id, e, ev) }).
				OnFocusLeave(func() { a.closeAccents(id) })
			a.accentsView(id, e, v.Bounds)
		})
		if focused {
			v.Focus()
			a.seenTerminal(id)
		}
	})
}

// draggedPane is a pane dragged by its header, within its tab.
type draggedPane struct{ tab, id string }

// paneDropEdge covers the half of a pane where a dragged one would go.
func paneDropEdge(side string) s.Attr {
	half := s.Percent(50)
	switch side {
	case "left":
		return s.Of(s.Left(0), s.Top(0), s.Bottom(0), s.Width(half))
	case "right":
		return s.Of(s.Right(0), s.Top(0), s.Bottom(0), s.Width(half))
	case "up":
		return s.Of(s.Left(0), s.Right(0), s.Top(0), s.Height(half))
	}
	return s.Of(s.Left(0), s.Right(0), s.Bottom(0), s.Height(half))
}

// moveTermPane moves a dragged pane to a side of another.
func (a *app) moveTermPane(owner string, from draggedPane, target, side string) {
	a.workspaceEdit(owner, func(ws *terminalWorkspace) {
		for i := range ws.tabs {
			if ws.tabs[i].id == from.tab {
				ws.tabs[i].tree = movePane(ws.tabs[i].tree, from.id, target, side)
				ws.tabs[i].focused = from.id
			}
		}
	})
}

// stateLabels say what an agent does, in a pane's header.
var stateLabels = map[shared.AgentRunState]string{
	shared.AgentRunStateWorking:  "working",
	shared.AgentRunStateNeedsYou: "needs you",
	shared.AgentRunStateFinished: "finished",
}

// paneHeader names a pane: its program and folder, what its agent set for later and does, and a button to close it. A
// pane that is not alone is dragged by it.
func (a *app) paneHeader(tab terminalTab, id string, focused, only bool) {
	info := a.terms.infos[id]
	name, edge := tk.Text2, s.Of()
	if focused {
		name = tk.Text0
		if !only {
			edge = s.Of(s.BorderWidth(2, 0, 1, 0), s.BorderColor(tk.BorderStrong))
		}
	}
	head := ui.Row().Style(s.Align(s.Center), s.Gap(9), s.Height(27), s.NoShrink(true), s.Width(s.Fill), s.Padding(0, 6, 0, 12), s.Background(tk.Bg1), s.BorderWidth(0, 0, 1, 0), s.BorderColor(tk.Border), s.FontSize(fsXS), s.TextColor(tk.Text3), edge)
	if !only {
		head.Drag(draggedPane{tab: tab.id, id: id}).Style(s.Cursor(s.CursorGrab))
	}
	head.Children(func() {
		ui.Text(terminalLabel(&info)).Style(s.Font(fontMono), s.FontWeight(s.Medium), s.TextColor(name), s.MaxLines(1), s.NoShrink(true))
		ui.Text(shortFolder(info.Cwd)).Style(s.Grow(1), s.MinWidth(0), s.MaxLines(1)).Tooltip(info.Cwd)
		if len(info.Reminders) > 0 {
			ui.Row().Style(s.Align(s.Center), s.Gap(4), s.MinWidth(0)).Tooltip(shared.ReminderTitle(info.Reminders, info.Name, time.Now(), dateLocale)).Children(func() {
				ui.Icon(icon("alarm-clock")).Style(s.Width(12), s.Height(12))
				ui.Text(pluralize(len(info.Reminders), "reminder", "reminders")).Style(s.MaxLines(1))
			})
		}
		if info.State != nil && stateLabels[*info.State] != "" {
			state := ui.Row().Style(s.Align(s.Center), s.Gap(5), s.NoShrink(true)).Children(func() {
				stateDot(*info.State)
				ui.Text(stateLabels[*info.State])
			})
			if info.Message != "" {
				state.Tooltip(info.Message)
			}
		}
		searchButton("x", "Close pane ("+termShortcut("W", false)+")", func() { a.closeTerminal(id) })
	})
}

// paneMenu is a pane's menu.
func (a *app) paneMenu(owner, cwd string, tab terminalTab, id string, only bool) []menuItem {
	zoom := "Zoom Pane"
	if tab.zoomed {
		zoom = "Show Every Pane"
	}
	return []menuItem{
		{Label: "Split Right", OnClick: func() { a.splitTerminal(owner, cwd, paneAxisRow) }},
		{Label: "Split Down", OnClick: func() { a.splitTerminal(owner, cwd, paneAxisColumn) }},
		{Label: zoom, Disabled: only && !tab.zoomed, OnClick: func() { a.toggleTermZoom(owner) }},
		{Label: "Equalize Splits", Disabled: only, OnClick: func() { a.equalizeTerms(owner) }},
		sep,
		{Label: "Find…", OnClick: func() { a.findInTerminal(owner) }},
		sep,
		{Label: "Close Pane", Danger: true, OnClick: func() { a.closeTerminal(id) }},
	}
}

// startChoice is what to start: over the whole view with no terminal yet, or in the pane a split made (into).
func (a *app) startChoice(owner, cwd, into string) {
	type option struct{ id, name, what string }
	options := []option{{shared.ShellLauncher, "Shell", "Your login shell"}}
	for _, l := range a.settings.Get().TerminalLaunchers {
		options = append(options, option{l.ID, l.Name, l.Command})
	}
	start := func(id string) { a.openTerminal(owner, cwd, id, into) }
	ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Center), s.Justify(s.Center), s.Gap(4), s.Padding(20, 16), s.TextColor(tk.Text3)).Children(func() {
		if into == "" {
			ui.Text("Start a terminal").Style(s.FontSize(fsLG), s.FontWeight(s.Semibold), s.TextColor(tk.Text1))
			ui.Text(shortFolder(cwd)).Style(s.Font(fontMono), s.FontSize(fsXS), s.MaxLines(1)).Tooltip(cwd)
		}
		ui.Row().Style(s.Wrap(true), s.Justify(s.Center), s.Gap(10), s.MaxWidth(680), s.MarginTop(16)).Children(func() {
			for i, o := range options {
				name := "bot"
				if o.id == shared.ShellLauncher {
					name = "square-terminal"
				}
				ui.ButtonBase().Style(s.Width(200), s.Direction(s.Vertical), s.Align(s.Start), s.Gap(3), s.Padding(12, 14), s.Radius(8), s.BorderWidth(1), s.BorderColor(tk.Border), s.Background(tk.Bg1), s.TextColor(tk.Text1), s.Cursor(s.CursorPointer), s.Hover(s.Background(tk.Bg3), s.BorderColor(tk.BorderStrong))).
					Label("Start " + o.name).OnClick(func() { start(o.id) }).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(10), s.Width(s.Fill)).Children(func() {
						ui.Icon(icon(name)).Style(s.Width(16), s.Height(16), s.NoShrink(true))
						ui.Text(o.name).Style(s.FontWeight(s.Medium), s.Grow(1), s.MaxLines(1))
						if i < 9 {
							ui.Text(strconv.Itoa(i+1)).Style(s.Font(fontMono), s.FontSize(fsXS), s.TextColor(tk.Text3))
						}
					})
					ui.Text(o.what).Style(s.PaddingLeft(26), s.Font(fontMono), s.FontSize(fsXS), s.TextColor(tk.Text3), s.MaxLines(1))
				})
				if i < 9 {
					key := []ui.Key{ui.Key1, ui.Key2, ui.Key3, ui.Key4, ui.Key5, ui.Key6, ui.Key7, ui.Key8, ui.Key9}[i]
					ui.Shortcut(0, key, func() { start(o.id) })
				}
			}
		})
	})
}
