package main

// The tab bar: a tab per open repository, under the window's own controls (src/renderer/src/components/layout/TabBar.tsx).

import (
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
			ui.For(a.tabs, func(t openTab) string { return t.Path }, func(t openTab) {
				a.tab(t, hints)
			})
			ui.ButtonBase().Style(tabAdd).Label("New tab").Tooltip("New tab").OnClick(func() { a.active.Set("") }).Children(func() {
				ui.Icon(icon("plus")).Style(s.Width(15), s.Height(15))
			})
		})
	})
}

// tab is an open repository's tab: its icon, name and folder hint, and its close button.
func (a *app) tab(t openTab, hints ui.Reader[map[string]string]) {
	isActive := func() bool { return a.active.Get() == t.Path }
	ui.ButtonBase().Label(t.Info.Name).Tooltip(t.Path).OnClick(func() { a.active.Set(t.Path) }).
		Style(s.Dynamic(func() s.Attr {
			if isActive() {
				return s.Of(tabLook, tabActive)
			}
			return tabLook
		})).Children(func() {
		ui.Icon(icon("folder-git-2")).Style(s.Width(14), s.Height(14), s.NoShrink(true), s.Dynamic(func() s.Attr {
			if isActive() {
				return s.TextColor(tk.Accent)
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
