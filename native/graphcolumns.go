package main

import "math"

// The commit graph's columns: their widths, kept between runs, and which optional ones fit.

// columnWidths are the widths of the graph's columns.
type columnWidths struct {
	Refs int `json:"refs"`
	// Graph is nil when it sizes itself to the lanes.
	Graph  *int `json:"graph"`
	Author int  `json:"author"`
	Date   int  `json:"date"`
	SHA    int  `json:"sha"`
}

// columnID names a column of columnWidths, as stored.
type columnID string

// The graph's columns.
const (
	columnRefs   columnID = "refs"
	columnGraph  columnID = "graph"
	columnAuthor columnID = "author"
	columnDate   columnID = "date"
	columnSHA    columnID = "sha"
)

// defaultWidths are the widths before the user changes them.
var defaultWidths = columnWidths{Refs: 170, Author: 130, Date: 104, SHA: 80}

// columnLimit bounds a column's width.
type columnLimit struct{ Min, Max int }

// columnLimits are the bounds of each column.
var columnLimits = map[columnID]columnLimit{
	columnRefs:   {60, 520},
	columnGraph:  {40, 900},
	columnAuthor: {60, 360},
	columnDate:   {60, 260},
	columnSHA:    {52, 200},
}

// sanitizeWidths reads stored widths (decoded JSON, untrusted): unknown or invalid values fall back to defaults.
func sanitizeWidths(raw any) columnWidths {
	out := defaultWidths
	m, ok := raw.(map[string]any)
	if !ok {
		return out
	}
	for _, id := range []columnID{columnRefs, columnGraph, columnAuthor, columnDate, columnSHA} {
		v, set := m[string(id)]
		if !set {
			continue
		}
		if id == columnGraph && v == nil {
			out.Graph = nil
			continue
		}
		n, ok := v.(float64)
		if !ok || math.IsNaN(n) || math.IsInf(n, 0) {
			continue
		}
		w := clampWidth(id, n)
		switch id {
		case columnRefs:
			out.Refs = w
		case columnGraph:
			out.Graph = &w
		case columnAuthor:
			out.Author = w
		case columnDate:
			out.Date = w
		case columnSHA:
			out.SHA = w
		}
	}
	return out
}

// clampWidth is a width rounded within the column's limits.
func clampWidth(id columnID, v float64) int {
	l := columnLimits[id]
	return int(math.Round(math.Max(float64(l.Min), math.Min(float64(l.Max), v))))
}

// shownColumns says which optional columns show.
type shownColumns struct {
	Author bool `json:"author"`
	Date   bool `json:"date"`
	SHA    bool `json:"sha"`
}

// fitColumns is the enabled optional columns that fit in room (the width left after the refs, graph and
// messages' minimum): it drops the SHA, then the date, then the author, so a narrow panel keeps readable messages.
func fitColumns(enabled shownColumns, widths columnWidths, room int) shownColumns {
	out := enabled
	used := func() int {
		n := 0
		if out.Author {
			n += widths.Author
		}
		if out.Date {
			n += widths.Date
		}
		if out.SHA {
			n += widths.SHA
		}
		return n
	}
	for _, drop := range []*bool{&out.SHA, &out.Date, &out.Author} {
		if used() <= room {
			break
		}
		*drop = false
	}
	return out
}

// setWidth sets a column's width, rounded and within its limits; nil resets it (the graph to its auto width).
func setWidth(widths columnWidths, id columnID, value *float64) columnWidths {
	out := widths
	if value == nil {
		switch id {
		case columnGraph:
			out.Graph = nil
		case columnRefs:
			out.Refs = defaultWidths.Refs
		case columnAuthor:
			out.Author = defaultWidths.Author
		case columnDate:
			out.Date = defaultWidths.Date
		case columnSHA:
			out.SHA = defaultWidths.SHA
		}
		return out
	}
	w := clampWidth(id, *value)
	switch id {
	case columnRefs:
		out.Refs = w
	case columnGraph:
		out.Graph = &w
	case columnAuthor:
		out.Author = w
	case columnDate:
		out.Date = w
	case columnSHA:
		out.SHA = w
	}
	return out
}
