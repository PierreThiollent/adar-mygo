package main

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
	// not ported
	return columnWidths{}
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
	// not ported
	return shownColumns{}
}

// setWidth sets a column's width, rounded and within its limits; nil resets it (the graph to its auto width).
func setWidth(widths columnWidths, id columnID, value *float64) columnWidths {
	// not ported
	return columnWidths{}
}
