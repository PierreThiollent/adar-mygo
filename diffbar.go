package main

// What the bar above a diff leaves out as it narrows, so that it stays on one line and the file's name keeps some room.

import (
	"slices"

	"github.com/PierreThiollent/adar-mygo/internal/shared"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// diffFit is what a diff's bar has no room for: labels leave their icon, folded options go to the "⋯" menu.
type diffFit struct {
	noTarget, noFullLabel, noLayoutLabels, noDiscardLabel, noCount, noActLabel, noStats, folded bool
}

// fitDiffBar is what a diff's bar width wide leaves out, the least important first. The steps are the Electron
// version's, less the room of its Edit, History and Blame buttons, which are in the menu here. A bar not laid out yet,
// 0 wide, shows everything.
func fitDiffBar(width float32) diffFit {
	under := func(w float32) bool { return width > 0 && width <= w }
	return diffFit{
		noTarget: under(900), noFullLabel: under(900), noLayoutLabels: under(850), noDiscardLabel: under(780),
		noCount: under(680), noActLabel: under(630), noStats: under(500), folded: under(420),
	}
}

// fitHistoryBar is fitDiffBar for the options of a file's history, which wrap: only their labels go.
func fitHistoryBar(width float32) diffFit {
	return diffFit{noLayoutLabels: width > 0 && width <= 380, noFullLabel: width > 0 && width <= 300}
}

// diffLayout is a way to lay a diff out, as its bar offers it.
type diffLayout struct {
	mode                 shared.DiffViewMode
	label, icon, tooltip string
}

var diffLayouts = []diffLayout{
	{shared.DiffViewUnified, "Unified", "rows-2", "Unified: removed and added lines in one column"},
	{shared.DiffViewSplit, "Split", "columns-2", "Split: old and new versions side by side"},
}

var (
	diffSeg     = s.Of(s.Gap(2), s.Height(28), s.Padding(2), s.NoShrink(true), s.Radius(radius), s.BorderWidth(1), s.BorderColor(tk.Border))
	diffSegItem = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(5), s.Height(22), s.Padding(0, 8), s.Radius(radiusSM), s.FontSize(fsSM), s.TextColor(tk.Text1), s.Cursor(s.CursorPointer), s.Hover(s.TextColor(tk.Text0)), s.Checked(s.Background(tk.Bg4), s.TextColor(tk.Text0)))
)

// diffLayoutSwitch chooses between a diff unified and split, by icons alone when its bar has no room for labels.
func (a *app) diffLayoutSwitch(mode ui.Reader[shared.DiffViewMode], fit ui.Reader[diffFit]) {
	indexOf := func(m shared.DiffViewMode) int {
		return max(0, slices.IndexFunc(diffLayouts, func(l diffLayout) bool { return l.mode == m }))
	}
	chosen := ui.NewSignal(indexOf(mode.Peek()))
	ui.Watch(mode.Get, func(m, _ shared.DiffViewMode) { chosen.Set(indexOf(m)) })
	ui.Watch(chosen.Get, func(i, _ int) {
		if m := diffLayouts[i].mode; m != mode.Peek() {
			a.update(map[string]any{"diffViewMode": string(m)})
		}
	})
	seg := ui.SegmentedBase(chosen)
	seg.Group.Label("Diff layout").Style(diffSeg).Children(func() {
		for _, l := range diffLayouts {
			seg.Segment().Style(diffSegItem).Label(l.label).Tooltip(l.tooltip).Children(func() {
				ui.Icon(icon(l.icon)).Style(s.Width(13), s.Height(13))
				ui.Show(func() bool { return !fit.Get().noLayoutLabels }, func() { ui.Text(l.label) })
			})
		}
	})
}

// diffLayoutItems are the options of a bar too narrow to show them, as the first items of its menu.
func (a *app) diffLayoutItems() []menuItem {
	st := a.settings.Peek()
	var items []menuItem
	for _, l := range diffLayouts {
		items = append(items, menuItem{Label: l.label, Icon: l.icon, Checked: st.DiffViewMode == l.mode, OnClick: func() { a.update(map[string]any{"diffViewMode": string(l.mode)}) }})
	}
	return append(items, menuItem{Label: "Full file", Icon: "unfold-vertical", Checked: st.DiffFullFile, OnClick: func() { a.update(map[string]any{"diffFullFile": !st.DiffFullFile}) }}, sep)
}
