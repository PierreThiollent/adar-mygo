package main

// The toolbar of a repository's tab: the repository and its branch, undo and redo, pull and push, branch, stash
// and pop, and the tools on the right (src/renderer/src/components/layout/Toolbar.tsx). The actions come with
// their features: until then the buttons show, disabled.

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	toolbarLook  = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Height(toolbarH), s.NoShrink(true), s.Width(s.Fill), s.Padding(0, 10, 0, 18), s.Gap(4), s.Background(tk.Bg2), s.BorderWidth(0, 0, 1, 0), s.BorderColor(tk.Border))
	toolButton   = s.Of(s.Direction(s.Vertical), s.Align(s.Center), s.Justify(s.Center), s.Gap(3), s.MinWidth(48), s.Height(42), s.Padding(0, 6), s.Radius(radius), s.TextColor(tk.Text1), s.FontSize(fsXS), s.Hover(s.Background(tk.Bg3), s.TextColor(tk.Text0)), s.Disabled(s.Opacity(0.4)))
	toolIcon     = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center), s.Width(32), s.Height(32), s.Radius(radius), s.TextColor(tk.Text1), s.Hover(s.Background(tk.Bg3), s.TextColor(tk.Text0)), s.Disabled(s.Opacity(0.4)))
	toolLabel    = s.Of(s.FontSize(10), s.LetterSpacing(0.8), s.TextColor(tk.Text3))
	toolDivider  = s.Of(s.Width(1), s.Height(24), s.MarginX(8), s.Background(tk.Border))
	toolPickName = s.Of(s.FontWeight(s.Semibold), s.FontSize(fsMD), s.TextColor(tk.Text0), s.NoWrap(true), s.Ellipsis("…"), s.MaxWidth(180))
)

// toolbar shows the active repository's toolbar.
func (a *app) toolbar() {
	ui.Row().Style(toolbarLook).Children(func() {
		ui.Row().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Align(s.Center), s.Gap(10)).Children(func() {
			a.picker("REPOSITORY", func() string { t, _ := a.activeTab(); return t.Info.Name }, false)
			ui.Text("/").Style(s.FontSize(16), s.TextColor(tk.Text3))
			a.picker("BRANCH", func() string { t, _ := a.activeTab(); return headLabel(headOf(t)) }, true)
		})
		ui.Row().Style(s.NoShrink(true), s.Align(s.Center), s.Gap(2)).Children(func() {
			toolAction("undo-2", "Undo")
			toolAction("redo-2", "Redo")
			ui.Box().Style(toolDivider)
			toolAction("arrow-down-to-line", "Pull")
			toolAction("arrow-up-from-line", "Push")
			ui.Box().Style(toolDivider)
			toolAction("git-branch-plus", "Branch")
			toolAction("archive", "Stash")
			toolAction("archive-restore", "Pop")
		})
		ui.Row().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Align(s.Center), s.Justify(s.End), s.Gap(4)).Children(func() {
			toolTool("search", "Search commits")
			toolTool("square-terminal", "Terminal")
			toolTool("terminal", "Git console")
			toolTool("settings", "Settings")
		})
	})
}

// picker is the repository's or the branch's name under its label.
func (a *app) picker(label string, name func() string, dot bool) {
	ui.Column().Style(s.Gap(2), s.MinWidth(0)).Children(func() {
		ui.Text(label).Style(toolLabel)
		ui.Row().Style(s.Align(s.Center), s.Gap(6), s.MinWidth(0)).Children(func() {
			if dot {
				ui.Box().Style(s.Width(9), s.Height(9), s.Radius(5), s.BorderWidth(2), s.BorderColor(tk.Accent), s.NoShrink(true))
			}
			ui.Text(name).Style(toolPickName)
			ui.Icon(icon("chevron-down")).Style(s.Width(13), s.Height(13), s.TextColor(tk.Text2), s.NoShrink(true))
		})
	})
}

// toolAction is a toolbar button: its icon over its label.
func toolAction(iconName, label string) {
	ui.ButtonBase().Style(toolButton).Label(label).Disabled(true).Children(func() {
		ui.Icon(icon(iconName)).Style(s.Width(18), s.Height(18))
		ui.Text(label)
	})
}

// toolTool is an icon button on the toolbar's right.
func toolTool(iconName, label string) {
	ui.ButtonBase().Style(toolIcon).Label(label).Tooltip(label).Disabled(true).Children(func() {
		ui.Icon(icon(iconName)).Style(s.Width(17), s.Height(17))
	})
}
