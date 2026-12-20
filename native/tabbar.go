package main

// The tab bar: a tab per open repository, under the window's own controls (src/renderer/src/components/layout/TabBar.tsx).

import (
	"slices"
	"strconv"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	tabStrip  = s.Of(s.Grow(1), s.MinWidth(0), s.Direction(s.Horizontal), s.Align(s.End), s.Gap(2), s.Padding(0, 6))
	tabLook   = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(7), s.Grow(1), s.Shrink(1), s.Basis(200), s.MinWidth(64), s.MaxWidth(220), s.Height(tabbarH-5), s.Padding(0, 5, 0, 12), s.Radius(radius, radius, 0, 0), s.TextColor(tk.Text2), s.FontSize(fsSM), s.Cursor(s.CursorPointer), s.Hover(s.Background(tk.Text0.Alpha(0.05)), s.TextColor(tk.Text1)))
	tabActive = s.Of(s.MinWidth(120), s.Background(tk.Bg2), s.TextColor(tk.Text0), s.BorderWidth(1, 1, 0, 1), s.BorderColor(tk.Border), s.Hover(s.Background(tk.Bg2), s.TextColor(tk.Text0)))
	tabClose  = s.Of(s.Width(18), s.Height(18), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), s.Radius(radiusSM), s.TextColor(tk.Text2), s.Hover(s.Background(tk.Bg4), s.TextColor(tk.Text0)))
	tabAdd    = s.Of(s.Width(26), s.Height(26), s.NoShrink(true), s.AlignSelf(s.Center), s.Margin(2, 2, 0, 6), s.Align(s.Center), s.Justify(s.Center), s.Radius(radius), s.TextColor(tk.Text2), s.Hover(s.Background(tk.Bg3), s.TextColor(tk.Text0)))
)

// tabBar shows the open repositories' tabs and the button for a new one.
func (a *app) tabBar() {
	bar := ui.Current().TitleBar()
	ui.Row().DragWindow().Style(s.Dynamic(func() s.Attr {
		b := bar.Get()
		return s.Of(s.Height(tabbarH), s.NoShrink(true), s.Width(s.Fill), s.Background(tk.Chrome), s.Align(s.Stretch), s.PaddingLeft(b.Left), s.PaddingRight(b.Right))
	})).Children(func() {
		ui.Row().Style(tabStrip).Children(func() {
			hints := ui.NewMemoFunc(func() map[string]string {
				var tabs []namedPath
				for _, t := range a.tabs.Get() {
					tabs = append(tabs, namedPath{Path: t.Path, Name: t.Info.Name})
				}
				var groups [][]string
				for _, g := range a.settings.Get().TabGroups {
					groups = append(groups, g.Repos)
				}
				return tabHints(tabs, groups)
			}, deepEqual[map[string]string])
			// The tabs and the runs of each group, a chip leading each run.
			segments := ui.NewMemoFunc(func() []tabSegment {
				var paths []string
				for _, t := range a.tabs.Get() {
					paths = append(paths, t.Path)
				}
				return tabSegments(paths, a.groups())
			}, deepEqual[[]tabSegment])
			ui.For(segments, func(seg tabSegment) string {
				if seg.group != nil {
					return "group:" + seg.group.ID
				}
				return seg.tab.path
			}, func(seg tabSegment) {
				if seg.group == nil {
					a.tab(seg.tab.path, hints, nil)
					return
				}
				a.groupRun(seg, hints)
			})
			ui.ButtonBase().Style(tabAdd).Label("New tab").Tooltip("New tab").OnClick(func() { a.active.Set("") }).Children(func() {
				ui.Icon(icon("plus")).Style(s.Width(15), s.Height(15))
			})
		})
	})
}

// groups are the saved tab groups.
func (a *app) groups() []*shared.TabGroup {
	var out []*shared.TabGroup
	for _, g := range a.settings.Get().TabGroups {
		out = append(out, &g)
	}
	return out
}

// groupRun is a group's chip and its open tabs; a collapsed group shows only its active tab.
func (a *app) groupRun(seg tabSegment, hints ui.Reader[map[string]string]) {
	g := *seg.group
	line, ink := groupColorOf(g.Color)
	ui.Row().Style(s.Align(s.End), s.Gap(2), s.Shrink(1), s.MinWidth(0), s.Grow(float32(len(seg.tabs))), s.Basis(float32(200*len(seg.tabs))), s.MaxWidth(float32(222*len(seg.tabs)+100))).Children(func() {
		ui.ButtonBase().Label(g.Name).Tooltip(g.Name).OnClick(func() { a.toggleGroup(g.ID) }).
			Style(s.AlignSelf(s.Center), s.MaxWidth(160), s.Height(24), s.MarginTop(3), s.Padding(0, 8, 0, 7), s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(7), s.Radius(radiusSM), s.TextColor(ink), s.FontSize(fsSM), s.FontWeight(s.Semibold), s.NoShrink(true), s.Hover(s.Background(line.Alpha(0.16)))).
			Children(func() {
				ui.Box().Style(s.Width(8), s.Height(8), s.Radius(4), s.Background(line), s.NoShrink(true))
				name := g.Name
				if name == "" {
					name = "Unnamed group"
				}
				ui.Text(name).Style(s.NoWrap(true), s.Ellipsis("…"))
				if g.Collapsed {
					ui.Text(strconv.Itoa(len(seg.tabs))).Style(s.Font(fontMono), s.FontSize(10.5), s.Padding(0, 5), s.MinWidth(18), s.Radius(8), s.Background(line.Alpha(0.2)), s.TextAlign(s.Center))
				}
			})
		for _, it := range seg.tabs {
			if g.Collapsed {
				ui.Show(func() bool { return a.active.Get() == it.path }, func() { a.tab(it.path, hints, &g) })
				continue
			}
			a.tab(it.path, hints, &g)
		}
	})
}

// toggleGroup collapses or opens a group.
func (a *app) toggleGroup(id string) {
	groups := slices.Clone(a.settings.Peek().TabGroups)
	for i := range groups {
		if groups[i].ID == id {
			groups[i].Collapsed = !groups[i].Collapsed
		}
	}
	if s, err := a.b.UpdateSettings(map[string]any{"tabGroups": groups}); err == nil {
		a.settings.Set(s)
	}
}

// tabOf is the open tab of path.
func (a *app) tabOf(path string) openTab {
	for _, t := range a.tabs.Get() {
		if t.Path == path {
			return t
		}
	}
	return openTab{Path: path, Info: shared.RepoInfo{Name: repoName(path)}}
}

// tab is an open repository's tab: its icon, name and folder hint, and its close button; in a group, its colour.
func (a *app) tab(path string, hints ui.Reader[map[string]string], group *shared.TabGroup) {
	t := ui.Untrack(func() openTab { return a.tabOf(path) })
	isActive := func() bool { return a.active.Get() == t.Path }
	accent := tk.Accent
	if group != nil {
		_, accent = groupColorOf(group.Color)
	}
	ui.ButtonBase().Label(t.Info.Name).Tooltip(t.Path).OnClick(func() { a.active.Set(t.Path) }).
		ContextMenu(func(m *ui.Menu) { fillMenu(m, a.tabMenu(t.Path)) }).
		Style(s.Dynamic(func() s.Attr {
			if isActive() {
				return s.Of(tabLook, tabActive)
			}
			return tabLook
		})).Children(func() {
		ui.Icon(icon("folder-git-2")).Style(s.Width(14), s.Height(14), s.NoShrink(true), s.Dynamic(func() s.Attr {
			if isActive() {
				return s.TextColor(accent)
			}
			return s.TextColor(tk.Text3)
		}))
		ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Baseline)).Children(func() {
			ui.Text(t.Info.Name).Style(s.FontWeight(s.Medium), s.NoWrap(true), s.Ellipsis("…"))
			ui.Text(func() string { return hints.Get()[t.Path] }).Style(s.MarginLeft(6), s.TextColor(tk.Text3), s.NoWrap(true), s.Ellipsis("…"))
		})
		ui.ButtonBase().Style(tabClose).Label("Close " + t.Info.Name).OnClick(func() { a.closeTab(t.Path) }).Children(func() {
			ui.Icon(icon("x")).Style(s.Width(13), s.Height(13))
		})
	})
}
