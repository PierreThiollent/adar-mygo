package main

import (
	"math"
)

// Where the commit graph draws: lane positions, column widths, edge paths and colours.

// Sizes of the graph, in pixels.
const (
	laneW       = 18.0
	graphPad    = 6.0
	nodeR       = 7.0
	ringR       = 5.5
	haloR       = 11.0
	mergeR      = 3.5
	wipR        = 6.0
	defaultRowH = 32.0

	// minMsgCSSW is the message column's minimum; fitting the lanes may squeeze the messages down to it.
	minMsgCSSW = 120.0
)

// Bounds of the auto graph column and the gap of a pinned node.
const (
	autoFloorW = 140.0
	autoMinW   = 64.0
	autoMaxW   = 360.0
	pinGap     = 3.0
)

// laneX is the x of a lane's centre, an integer so 2px strokes stay crisp.
func laneX(lane int) float64 { return graphPad + float64(lane)*laneW + laneW/2 }

// graphContentWidth is the width drawing lanes needs.
func graphContentWidth(lanes int) float64 { return graphPad*2 + float64(max(1, lanes))*laneW }

// lanesFitting is how many lanes' nodes fit entirely in a graph column width wide: graphContentWidth(n) fits n.
func lanesFitting(width float64) int {
	return max(0, int(math.Floor((width-graphPad-laneW/2-nodeR)/laneW))+1)
}

// hiddenLanes is how many of lanes a graph column width wide cannot show.
func hiddenLanes(lanes int, width float64) int { return max(0, lanes-lanesFitting(width)) }

// pinnedNodeX is the centre x of lane's node pinned to the right edge of a graph column colW wide; ok is false
// when the node fits in place or the width is unknown.
func pinnedNodeX(lane int, colW float64) (x float64, ok bool) {
	if !(colW > 0) || laneX(lane)+nodeR <= colW {
		return 0, false
	}
	return math.Max(nodeR, colW-nodeR-pinGap), true
}

// fitGraphWidth is the width that fits the lanes in view on request (the "+N" badge): the lanes' width, bounded by
// the room left after the refs column and the minimum message width (inner is math.Inf(1) when unmeasured), never
// narrower than the column is.
func fitGraphWidth(lanes int, current, inner, refsW float64) float64 {
	room := math.Inf(1)
	if !math.IsInf(inner, 0) && !math.IsNaN(inner) {
		room = inner - refsW - minMsgCSSW
	}
	return math.Max(current, math.Min(graphContentWidth(lanes), room))
}

// autoWidth tunes autoGraphWidth.
type autoWidth struct {
	// Available is the room left for the graph after the other columns and the messages' minimum; math.Inf(1)
	// when unmeasured.
	Available float64
	// MustShow is how many lanes stay visible even when Available is short (selection, HEAD, WIP).
	MustShow int
	// Cap bounds the width (see autoGraphCap); 0 is the cap used before the panel is measured.
	Cap float64
}

// autoGraphWidth is the auto width of the graph column: it fits lanes up to the cap but gives way to the messages
// when room is short, never below about 7 lanes or the lanes that must show (still within the cap).
func autoGraphWidth(lanes int, opts autoWidth) float64 {
	limit := opts.Cap
	if limit == 0 {
		limit = autoMaxW
	}
	want := math.Min(limit, graphContentWidth(lanes))
	floor := math.Min(want, math.Max(autoFloorW, graphContentWidth(opts.MustShow)))
	return math.Max(autoMinW, math.Max(floor, math.Min(want, math.Floor(opts.Available))))
}
