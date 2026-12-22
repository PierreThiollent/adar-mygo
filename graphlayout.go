package main

import "slices"

// The commit graph's lane layout, pure.
//
// Input: commits in git log --date-order order (every child before its parents). Output: for every row the lane
// (column) of its node, the node colour and the edge segments drawn inside that row, plus the lane count.
//
// Algorithm ("expected parent per lane"):
//   - lanes[l] holds the sha lane l waits for ("" = free slot).
//   - The first lane expecting the current commit becomes its node lane; every other lane expecting it converges
//     into the node (top half of the row) and is freed. A commit nobody expects (a branch tip) takes the first free
//     slot.
//   - The first parent continues in the node lane (even when another lane also expects it: both lanes then meet at
//     the parent).
//   - Every other parent (merge) reuses a lane already expecting it or takes the first free slot.
//   - Parents that never show up (pagination, shallow history) keep their lane running to the bottom of the list.
//
// Lanes never move sideways, so a line keeps its column, and its colour, from the row it starts in to the row it
// ends in. Lines that leave a loose commit (one only a detached HEAD keeps) are dashed down to the parent; a lane a
// held commit also leads into is solid from there on.

// layoutCommit is a commit as the layout sees it.
type layoutCommit struct {
	SHA     string
	Parents []string
}

// edgeKind tells the segments of a row apart.
type edgeKind uint8

const (
	// edgePass is a vertical line through the whole row in lane From (= To).
	edgePass edgeKind = iota
	// edgeIn runs from the top of the row in lane From into the node (lane To).
	edgeIn
	// edgeOut runs from the node (lane From) to the bottom of the row in lane To.
	edgeOut
)

// graphEdge is a segment drawn inside one row, in lanes. When From == To, edgeIn and edgeOut are straight
// half-height verticals.
type graphEdge struct {
	Kind edgeKind
	From int
	To   int
	// Color is a colour index (see laneColor); negative is neutral (stashes).
	Color int
	// Dashed lines connect virtual nodes (WIP, stashes) and leave commits in no branch.
	Dashed bool
}

// layoutRow is a row of the graph.
type layoutRow struct {
	// Lane is the lane of the commit's node.
	Lane int
	// Color is the colour index of the node (its lane's line).
	Color int
	Edges []graphEdge
}

// graphLayout is the whole graph.
type graphLayout struct {
	Rows []layoutRow
	// MaxLanes is how many lane columns drawing every row needs.
	MaxLanes int
}

// colorForLane is the colour of a line that starts in lane: by column, so stable.
func colorForLane(lane int) int {
	return lane
}

// computeGraph lays out commits; the lines down from the loose ones (in no branch) are dashed.
func computeGraph(commits []layoutCommit, loose map[string]bool) graphLayout {
	var (
		lanes  []string // "" is a free slot
		colors []int
		dashes []bool
	)
	rows := make([]layoutRow, len(commits))
	maxLanes := 0
	grow := func() {
		lanes = append(lanes, "")
		colors = append(colors, 0)
		dashes = append(dashes, false)
	}
	firstFree := func() int {
		for l, s := range lanes {
			if s == "" {
				return l
			}
		}
		return len(lanes)
	}
	for i, c := range commits {
		var edges []graphEdge
		// 1. The node's lane: the first lane expecting this commit, else the first free slot.
		node := -1
		for l, s := range lanes {
			if s == c.SHA {
				node = l
				break
			}
		}
		var nodeColor int
		if node == -1 {
			node = firstFree()
			if node == len(lanes) {
				grow()
			}
			nodeColor = colorForLane(node)
			colors[node] = nodeColor
		} else {
			nodeColor = colors[node]
		}
		// 2. Top half: each lane in use converges into the node or passes through.
		for l, expected := range lanes {
			switch expected {
			case "":
			case c.SHA:
				edges = append(edges, graphEdge{Kind: edgeIn, From: l, To: node, Color: colors[l], Dashed: dashes[l]})
				lanes[l] = ""
			default:
				edges = append(edges, graphEdge{Kind: edgePass, From: l, To: l, Color: colors[l], Dashed: dashes[l]})
			}
		}
		// 3. Bottom half: the parents.
		dashed := loose[c.SHA]
		if len(c.Parents) > 0 {
			lanes[node], colors[node], dashes[node] = c.Parents[0], nodeColor, dashed
			edges = append(edges, graphEdge{Kind: edgeOut, From: node, To: node, Color: nodeColor, Dashed: dashed})
			for p := 1; p < len(c.Parents); p++ {
				parent := c.Parents[p]
				if slices.Contains(c.Parents[:p], parent) {
					continue // a parent given twice (malformed input)
				}
				target := slices.Index(lanes, parent)
				if target == -1 {
					target = firstFree()
					if target == len(lanes) {
						grow()
					}
					lanes[target], colors[target], dashes[target] = parent, colorForLane(target), dashed
				} else if !dashed {
					dashes[target] = false
				}
				edges = append(edges, graphEdge{Kind: edgeOut, From: node, To: target, Color: colors[target], Dashed: dashed})
			}
		}
		maxLanes = max(maxLanes, len(lanes))
		// Trailing free slots go, so they do not widen the graph.
		for len(lanes) > 0 && lanes[len(lanes)-1] == "" {
			lanes, colors, dashes = lanes[:len(lanes)-1], colors[:len(colors)-1], dashes[:len(dashes)-1]
		}
		rows[i] = layoutRow{Lane: node, Color: nodeColor, Edges: edges}
	}
	return graphLayout{Rows: rows, MaxLanes: maxLanes}
}
