package main

// The graph's columns on screen (GraphHeader.tsx): their widths, dragged by the handles of the header, and the
// optional ones that fit.

import (
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// graphCols are the widths of the graph's columns and which of the optional ones show.
type graphCols struct {
	a *app
	// room is the width of the list, and graphW the width the lanes take by themselves.
	room   *ui.Signal[float32]
	graphW ui.Reader[float64]
	shown  ui.Reader[shownColumns]
	// lanes is how many lanes drawing every row needs.
	lanes ui.Reader[int]
}

// graphColumns follows the graph's widths and the columns the settings show, dropping those that do not fit.
func (a *app) graphColumns(view ui.Reader[*graphView]) *graphCols {
	g := &graphCols{a: a, room: ui.NewSignal(float32(800))}
	g.lanes = ui.NewMemo(func() int {
		if v := view.Get(); v != nil {
			return v.model.MaxLanes
		}
		return 0
	})
	g.graphW = ui.NewMemo(func() float64 {
		if w := a.columns.Get().Graph; w != nil {
			return float64(*w)
		}
		if v := view.Get(); v != nil {
			return v.graphW
		}
		return 64
	})
	g.shown = ui.NewMemo(func() shownColumns {
		w, on := a.columns.Get(), a.settings.Get().GraphColumns
		// The messages keep 120 DIPs.
		room := int(g.room.Get()) - w.Refs - int(g.graphW.Get()) - 120
		return fitColumns(shownColumns{Author: on.Author, Date: on.Date, SHA: on.SHA}, w, room)
	})
	return g
}

// widthOf is a column's width.
func (g *graphCols) widthOf(id columnID) float64 {
	w := g.a.columns.Get()
	switch id {
	case columnRefs:
		return float64(w.Refs)
	case columnGraph:
		return g.graphW.Get()
	case columnAuthor:
		return float64(w.Author)
	case columnDate:
		return float64(w.Date)
	}
	return float64(w.SHA)
}

// showing says whether a column shows: the optional ones may not fit.
func (g *graphCols) showing(id columnID) bool {
	sh := g.shown.Get()
	switch id {
	case columnAuthor:
		return sh.Author
	case columnDate:
		return sh.Date
	case columnSHA:
		return sh.SHA
	}
	return true
}

// width is a column's width as a style, following its handle.
func (g *graphCols) width(id columnID) s.Attr {
	return s.Dynamic(func() s.Attr { return s.Width(g.widthOf(id)) })
}

// cell is an optional column's cell of a row, while it shows.
func (g *graphCols) cell(id columnID, look s.Attr, children func()) {
	ui.Show(func() bool { return g.showing(id) }, func() {
		ui.Row().Style(grCell, g.width(id), s.NoShrink(true), look).Children(children)
	})
}

// columnHeader is a column's title with the handle that resizes it: at its end for the branches and the graph,
// at its start for the columns after the messages; the header's menu puts them all back.
func (a *app) columnHeader(label string, id columnID, g *graphCols) {
	ui.Show(func() bool { return g.showing(id) }, func() {
		atStart := id == columnAuthor || id == columnDate || id == columnSHA
		look := s.Of(g.width(id), s.NoShrink(true), s.Height(s.Fill), s.Align(s.Center))
		if id != columnRefs {
			look = s.Of(look, grHeaderRule)
		}
		ui.Row().Style(look).Children(func() {
			if atStart {
				a.columnHandle(id, g, true)
			}
			ui.Text(label).Style(s.Padding(0, 8), s.MaxLines(1), s.Grow(1))
			if id == columnGraph {
				a.hiddenLanesBadge(g)
			}
			if !atStart {
				a.columnHandle(id, g, false)
			}
		})
	})
}

// columnHandle drags a column's width. Scrub raises its value to the right: a handle at a column's start drags
// the width's opposite.
func (a *app) columnHandle(id columnID, g *graphCols, atStart bool) {
	sign := 1.0
	if atStart {
		sign = -1
	}
	lim := columnLimits[id]
	lo, hi := float64(lim.Min), float64(lim.Max)
	if atStart {
		lo, hi = -hi, -lo
	}
	value := ui.NewSignal(sign * ui.Untrack(func() float64 { return g.widthOf(id) }))
	ui.Watch(func() float64 { return g.widthOf(id) }, func(w, _ float64) { value.Set(sign * w) })
	ui.Watch(value.Get, func(v, _ float64) {
		if w := sign * v; w != ui.Untrack(func() float64 { return g.widthOf(id) }) {
			a.columns.Set(setWidth(a.columns.Peek(), id, &w))
		}
	})
	ui.Box().Style(s.Width(6), s.Height(s.Fill), s.NoShrink(true), s.Hover(s.Background(tk.Accent.Alpha(0.4)))).
		Scrub(value, lo, hi, 1, ui.ScrubOptions{Pixels: 1}).
		Tooltip("Drag to resize")
}

// hiddenLanesBadge is "+N" in the graph's header while the column is too narrow for N lanes: a click widens it to
// fit them, as far as the messages leave room.
func (a *app) hiddenLanesBadge(g *graphCols) {
	hidden := ui.NewMemo(func() int { return hiddenLanes(g.lanes.Get(), g.graphW.Get()) })
	ui.Show(func() bool { return hidden.Get() > 0 }, func() {
		title := func() string {
			n := hidden.Get()
			return pluralize(n, "lane", "lanes") + " hidden — drag to widen, or click to fit"
		}
		ui.ButtonBase().Style(s.NoShrink(true), s.Height(16), s.MinWidth(22), s.Padding(0, 5), s.MarginEnd(6), s.Radius(8), s.BorderWidth(1), s.BorderColor(tk.Accent.Alpha(0.45)), s.Background(tk.AccentSoft), s.TextColor(tk.Accent), s.FontSize(10), s.FontWeight(s.Bold), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer), s.Hover(s.Background(tk.Accent.Alpha(0.24)))).
			Label(title).Tooltip(title).OnClick(func() {
			w := fitGraphWidth(g.lanes.Peek(), g.graphW.Peek(), float64(g.room.Peek()), float64(a.columns.Peek().Refs))
			a.columns.Set(setWidth(a.columns.Peek(), columnGraph, &w))
		}).Children(func() {
			ui.Text(func() string { return "+" + strconv.Itoa(hidden.Get()) })
		})
	})
}
