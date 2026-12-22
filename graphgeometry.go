package main

import (
	"math"
	"strconv"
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
	// minMsgHideW is the message width below which the optional columns hide and the auto graph column stops
	// growing.
	minMsgHideW = 150.0
	// minMsgCSSW is the message column's minimum; fitting the lanes may squeeze the messages down to it.
	minMsgCSSW = 120.0
	// autoCapRatio caps the auto graph column as a share of the centre panel.
	autoCapRatio = 0.45
)

// Bounds of the auto graph column and the gap of a pinned node.
const (
	autoFloorW = 140.0
	autoMinW   = 64.0
	autoMaxW   = 360.0
	pinGap     = 3.0
)

// graphDash is the dash pattern of dashed lines.
var graphDash = []float64{4, 4}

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

// autoGraphCap is the widest the auto graph column grows in a centre panel inner wide: 45% (at least about 7
// lanes), never more than what is left after reserved (the refs column and the messages' minimum).
func autoGraphCap(inner, reserved float64) float64 {
	if math.IsInf(inner, 0) || math.IsNaN(inner) || inner <= 0 {
		return autoMaxW
	}
	share := math.Max(autoFloorW, math.Floor(inner*autoCapRatio))
	return math.Min(share, math.Max(autoMinW, math.Floor(inner-reserved)))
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

// colorOf is the theme colour of a colour index; negative indexes are neutral (stash connectors).
func colorOf(index int) string {
	if index < 0 {
		return "var(--text-3)"
	}
	return "var(--lane-" + strconv.Itoa(lanePaletteIndex(index)+1) + ")"
}

// inkOf is the theme colour of text on the wash of a colour index (ref pills).
func inkOf(index int) string {
	if index < 0 {
		return "var(--text-2)"
	}
	return "var(--lane-" + strconv.Itoa(lanePaletteIndex(index)+1) + "-ink)"
}

// edgePath is the path (SVG path data) of an edge in a row h high: lane changes turn with rounded corners that
// meet the node horizontally.
func edgePath(e graphEdge, h float64) string {
	mid := h / 2
	xf, xt := laneX(e.From), laneX(e.To)
	f := func(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }
	dir, r := 1.0, math.Min(mid, math.Abs(xt-xf))
	if xt < xf {
		dir = -1
	}
	switch {
	case e.Kind == edgePass:
		return "M" + f(xf) + " 0V" + f(h)
	case e.Kind == edgeIn && e.From == e.To:
		return "M" + f(xf) + " 0V" + f(mid)
	case e.Kind == edgeIn:
		return "M" + f(xf) + " 0V" + f(mid-r) + "Q" + f(xf) + " " + f(mid) + " " + f(xf+dir*r) + " " + f(mid) + "H" + f(xt)
	case e.From == e.To:
		return "M" + f(xf) + " " + f(mid) + "V" + f(h)
	}
	return "M" + f(xf) + " " + f(mid) + "H" + f(xt-dir*r) + "Q" + f(xt) + " " + f(mid) + " " + f(xt) + " " + f(mid+r) + "V" + f(h)
}

// pathGroup is the edges of a row of one colour and dash, as one path.
type pathGroup struct {
	Key    string
	Color  int
	Dashed bool
	D      string
}

// rowPaths merges a row's edges into one path per colour and dash, so a row draws a handful of paths;
// pass-through lines come first so lane changes paint over them.
func rowPaths(edges []graphEdge, h float64) []pathGroup {
	collect := func(pass bool, prefix string) []pathGroup {
		var out []pathGroup
		at := map[string]int{}
		for _, e := range edges {
			if (e.Kind == edgePass) != pass {
				continue
			}
			key := strconv.Itoa(e.Color) + "|0"
			if e.Dashed {
				key = strconv.Itoa(e.Color) + "|1"
			}
			if i, ok := at[key]; ok {
				out[i].D += edgePath(e, h)
				continue
			}
			at[key] = len(out)
			out = append(out, pathGroup{Key: prefix + key, Color: e.Color, Dashed: e.Dashed, D: edgePath(e, h)})
		}
		return out
	}
	// Straight lines first, so lane changes paint over them.
	return append(collect(true, ""), collect(false, "c")...)
}
