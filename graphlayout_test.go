package main

import (
	"fmt"
	"reflect"
	"slices"
	"testing"
	"time"
)

func lc(sha string, parents ...string) layoutCommit { return layoutCommit{SHA: sha, Parents: parents} }

// fmtEdge is an edge in short: "p0" passes lane 0, "i1>0" comes in from 1 to node 0, "o0>2" goes out from 0 to 2.
func fmtEdge(e graphEdge) string {
	switch e.Kind {
	case edgePass:
		return fmt.Sprintf("p%d", e.From)
	case edgeIn:
		return fmt.Sprintf("i%d>%d", e.From, e.To)
	}
	return fmt.Sprintf("o%d>%d", e.From, e.To)
}

// rowEdges is row's edges in short, sorted; nil when the row is missing.
func rowEdges(g graphLayout, row int, keep func(graphEdge) bool) []string {
	if row >= len(g.Rows) {
		return nil
	}
	out := []string{}
	for _, e := range g.Rows[row].Edges {
		if keep == nil || keep(e) {
			out = append(out, fmtEdge(e))
		}
	}
	slices.Sort(out)
	return out
}

func lanesOf(g graphLayout) []int {
	out := []int{}
	for _, r := range g.Rows {
		out = append(out, r.Lane)
	}
	return out
}

func eq(t *testing.T, what string, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s = %v, want %v", what, got, want)
	}
}

// checkContinuity checks the lanes leaving the bottom of a row are exactly those entering the top of the next.
func checkContinuity(t *testing.T, g graphLayout) {
	t.Helper()
	for i := 0; i+1 < len(g.Rows); i++ {
		var bottom, top []int
		for _, e := range g.Rows[i].Edges {
			if e.Kind != edgeIn && !slices.Contains(bottom, e.To) {
				bottom = append(bottom, e.To)
			}
		}
		for _, e := range g.Rows[i+1].Edges {
			if e.Kind != edgeOut && !slices.Contains(top, e.From) {
				top = append(top, e.From)
			}
		}
		slices.Sort(bottom)
		slices.Sort(top)
		if !slices.Equal(top, bottom) {
			t.Errorf("row %d→%d: %v enter, %v leave", i, i+1, top, bottom)
		}
	}
	for _, r := range g.Rows {
		for _, e := range r.Edges {
			if e.From >= g.MaxLanes || e.To >= g.MaxLanes {
				t.Errorf("edge %s past %d lanes", fmtEdge(e), g.MaxLanes)
			}
			if e.Kind == edgeIn && e.To != r.Lane || e.Kind == edgeOut && e.From != r.Lane {
				t.Errorf("edge %s not at the node's lane %d", fmtEdge(e), r.Lane)
			}
		}
	}
}

// synthHistory is a main line with concurrent feature branches merged back, newest first.
func synthHistory(n int, seed int64, maxFeatures int) []layoutCommit {
	s := seed
	rnd := func() float64 {
		// As JavaScript computes it, in doubles.
		s = int64(float64(s)*1103515245+12345) & 0x7fffffff
		return float64(s) / 0x7fffffff
	}
	var created []layoutCommit
	id := 0
	mk := func(parents ...string) string {
		sha := fmt.Sprintf("c%d", id)
		id++
		created = append(created, layoutCommit{SHA: sha, Parents: parents})
		return sha
	}
	main := mk()
	var features []string
	for len(created) < n {
		r := rnd()
		switch {
		case r < 0.3 || len(features) == 0:
			if len(features) < maxFeatures && rnd() < 0.5 {
				features = append(features, mk(main))
			} else {
				main = mk(main)
			}
		case r < 0.8:
			k := int(rnd() * float64(len(features)))
			features[k] = mk(features[k])
		default:
			k := int(rnd() * float64(len(features)))
			main = mk(main, features[k])
			features = slices.Delete(features, k, k+1)
		}
	}
	slices.Reverse(created)
	return created
}

func TestComputeGraph(t *testing.T) {
	t.Run("handles an empty list", func(t *testing.T) {
		g := computeGraph(nil, nil)
		if len(g.Rows) != 0 || g.MaxLanes != 0 {
			t.Errorf("got %+v", g)
		}
	})

	t.Run("lays out a linear history in one lane", func(t *testing.T) {
		g := computeGraph([]layoutCommit{lc("C", "B"), lc("B", "A"), lc("A")}, nil)
		eq(t, "lanes", lanesOf(g), []int{0, 0, 0})
		eq(t, "max lanes", g.MaxLanes, 1)
		eq(t, "row 0", rowEdges(g, 0, nil), []string{"o0>0"})
		eq(t, "row 1", rowEdges(g, 1, nil), []string{"i0>0", "o0>0"})
		eq(t, "row 2", rowEdges(g, 2, nil), []string{"i0>0"})
		checkContinuity(t, g)
	})

	t.Run("draws a branch and its merge", func(t *testing.T) {
		// M merges feature F into main B; both fork from A.
		g := computeGraph([]layoutCommit{lc("M", "B", "F"), lc("F", "A"), lc("B", "A"), lc("A")}, nil)
		eq(t, "lanes", lanesOf(g), []int{0, 1, 0, 0})
		eq(t, "max lanes", g.MaxLanes, 2)
		eq(t, "row 0", rowEdges(g, 0, nil), []string{"o0>0", "o0>1"})
		eq(t, "row 1", rowEdges(g, 1, nil), []string{"i1>1", "o1>1", "p0"})
		eq(t, "row 2", rowEdges(g, 2, nil), []string{"i0>0", "o0>0", "p1"})
		// Fork point: the feature lane converges into A.
		eq(t, "row 3", rowEdges(g, 3, nil), []string{"i0>0", "i1>0"})
		checkContinuity(t, g)
	})

	t.Run("keeps line colours stable along a branch", func(t *testing.T) {
		g := computeGraph([]layoutCommit{lc("M", "B", "F"), lc("F", "F0"), lc("F0", "A"), lc("B", "A"), lc("A")}, nil)
		if len(g.Rows) != 5 {
			t.Fatalf("%d rows", len(g.Rows))
		}
		if g.Rows[1].Color != g.Rows[2].Color || g.Rows[1].Color == g.Rows[0].Color {
			t.Errorf("colours %d %d %d", g.Rows[0].Color, g.Rows[1].Color, g.Rows[2].Color)
		}
		feature := g.Rows[1].Color
		find := func(row int, match func(graphEdge) bool) (graphEdge, bool) {
			for _, e := range g.Rows[row].Edges {
				if match(e) {
					return e, true
				}
			}
			return graphEdge{}, false
		}
		// The merge edge into the feature lane, the pass-through of the feature lane next to B and the converging
		// edge at the fork point keep the feature colour.
		if e, ok := find(0, func(e graphEdge) bool { return e.Kind == edgeOut && e.To == 1 }); !ok || e.Color != feature {
			t.Errorf("merge edge %+v", e)
		}
		if e, ok := find(3, func(e graphEdge) bool { return e.Kind == edgePass }); !ok || e.Color != feature {
			t.Errorf("pass-through %+v", e)
		}
		if e, ok := find(4, func(e graphEdge) bool { return e.Kind == edgeIn && e.From == 1 }); !ok || e.Color != feature {
			t.Errorf("converging edge %+v", e)
		}
		for _, r := range g.Rows {
			for _, e := range r.Edges {
				want := g.Rows[0].Color
				if e.From == 1 {
					want = feature
				}
				if e.Kind == edgePass && e.Color != want {
					t.Errorf("pass %s colour %d, want %d", fmtEdge(e), e.Color, want)
				}
			}
		}
	})

	t.Run("handles octopus merges", func(t *testing.T) {
		g := computeGraph([]layoutCommit{lc("M", "A", "B", "C"), lc("A", "R"), lc("B", "R"), lc("C", "R"), lc("R")}, nil)
		eq(t, "lanes", lanesOf(g), []int{0, 0, 1, 2, 0})
		eq(t, "max lanes", g.MaxLanes, 3)
		eq(t, "row 0", rowEdges(g, 0, nil), []string{"o0>0", "o0>1", "o0>2"})
		eq(t, "row 1", rowEdges(g, 1, nil), []string{"i0>0", "o0>0", "p1", "p2"})
		eq(t, "row 4", rowEdges(g, 4, nil), []string{"i0>0", "i1>0", "i2>0"})
		checkContinuity(t, g)
	})

	t.Run("handles criss-cross merges", func(t *testing.T) {
		g := computeGraph([]layoutCommit{lc("M1", "A1", "B1"), lc("M2", "B1", "A1"), lc("A1", "R"), lc("B1", "R"), lc("R")}, nil)
		eq(t, "lanes", lanesOf(g), []int{0, 2, 0, 1, 0})
		// M2's second parent A1 is already expected by lane 0: merge edge into it, no new lane.
		eq(t, "row 1", rowEdges(g, 1, nil), []string{"o2>0", "o2>2", "p0", "p1"})
		// Two lanes expect B1: they meet at B1.
		eq(t, "row 3", rowEdges(g, 3, nil), []string{"i1>1", "i2>1", "o1>1", "p0"})
		eq(t, "max lanes", g.MaxLanes, 3)
		checkContinuity(t, g)
	})

	t.Run("handles multiple roots and orphan branches", func(t *testing.T) {
		g := computeGraph([]layoutCommit{lc("A", "B"), lc("C", "D"), lc("B"), lc("E", "F"), lc("D"), lc("F")}, nil)
		// E is a new tip after root B freed lane 0: it reuses lane 0.
		eq(t, "lanes", lanesOf(g), []int{0, 1, 0, 0, 1, 0})
		eq(t, "row 2", rowEdges(g, 2, nil), []string{"i0>0", "p1"})
		eq(t, "row 3", rowEdges(g, 3, nil), []string{"o0>0", "p1"})
		eq(t, "row 4", rowEdges(g, 4, nil), []string{"i1>1", "p0"})
		eq(t, "max lanes", g.MaxLanes, 2)
		checkContinuity(t, g)
	})

	t.Run("keeps lanes of parents missing from the list running to the bottom", func(t *testing.T) {
		g := computeGraph([]layoutCommit{lc("A", "B"), lc("B", "Z"), lc("C", "Y")}, nil)
		eq(t, "lanes", lanesOf(g), []int{0, 0, 1})
		// Z is not loaded: lane 0 keeps running past B.
		eq(t, "row 1", rowEdges(g, 1, nil), []string{"i0>0", "o0>0"})
		eq(t, "row 2", rowEdges(g, 2, nil), []string{"o1>1", "p0"})
		checkContinuity(t, g)
	})

	t.Run("reuses freed slots to keep the graph compact", func(t *testing.T) {
		// F1 just ends at M2; F2 starts later and reuses its slot.
		g := computeGraph([]layoutCommit{lc("M3", "M2"), lc("F1", "M2"), lc("M2", "M1"), lc("F2", "M1"), lc("M1")}, nil)
		eq(t, "lanes", lanesOf(g), []int{0, 1, 0, 1, 0})
		eq(t, "max lanes", g.MaxLanes, 2)
		checkContinuity(t, g)
	})

	t.Run("reuses a slot freed in the same row for a merge parent", func(t *testing.T) {
		g := computeGraph([]layoutCommit{lc("C", "M"), lc("T", "M"), lc("M", "A", "B"), lc("A", "R"), lc("B", "R"), lc("R")}, nil)
		eq(t, "lanes", lanesOf(g), []int{0, 1, 0, 0, 1, 0})
		eq(t, "row 2", rowEdges(g, 2, nil), []string{"i0>0", "i1>0", "o0>0", "o0>1"})
		eq(t, "max lanes", g.MaxLanes, 2)
		checkContinuity(t, g)
	})

	t.Run("places a merge parent in the first free slot, left of the node when available", func(t *testing.T) {
		// Lane 0 frees at root R0; later merge M (lane 1) puts its second parent into slot 0.
		g := computeGraph([]layoutCommit{lc("X", "R0"), lc("Y", "M"), lc("R0"), lc("M", "P1", "P2"), lc("P2"), lc("P1")}, nil)
		eq(t, "lanes", lanesOf(g), []int{0, 1, 0, 1, 0, 1})
		eq(t, "row 3", rowEdges(g, 3, nil), []string{"i1>1", "o1>0", "o1>1"})
		checkContinuity(t, g)
	})

	dashed := func(e graphEdge) bool { return e.Dashed }

	t.Run("dashes the lines of loose commits down to their parents", func(t *testing.T) {
		// M (main) merges S, a squash of the old branch; L2 → L1 are the old commits a worktree's HEAD keeps.
		g := computeGraph([]layoutCommit{lc("M", "B", "S"), lc("L2", "L1"), lc("S", "B"), lc("L1", "B"), lc("B")}, map[string]bool{"L2": true, "L1": true})
		eq(t, "lanes", lanesOf(g), []int{0, 2, 1, 2, 0})
		eq(t, "row 0", rowEdges(g, 0, dashed), []string{})
		eq(t, "row 1", rowEdges(g, 1, dashed), []string{"o2>2"})
		eq(t, "row 2", rowEdges(g, 2, dashed), []string{"p2"})
		eq(t, "row 3", rowEdges(g, 3, dashed), []string{"i2>2", "o2>2"})
		// The line from L1 into B is still the loose one's; B's own lines are solid.
		eq(t, "row 4", rowEdges(g, 4, dashed), []string{"i2>0"})
		// Solid edges keep the plain shape.
		if len(g.Rows) > 0 && len(g.Rows[0].Edges) > 0 {
			eq(t, "first edge", g.Rows[0].Edges[0], graphEdge{Kind: edgeOut})
		} else {
			t.Error("no edges")
		}
		checkContinuity(t, g)
		// Without the set nothing is dashed.
		for _, r := range computeGraph([]layoutCommit{lc("L2", "L1"), lc("L1")}, nil).Rows {
			for _, e := range r.Edges {
				if e.Dashed {
					t.Errorf("dashed %s", fmtEdge(e))
				}
			}
		}
	})

	t.Run("draws a lane solid once a held commit also leads into it", func(t *testing.T) {
		// L (loose) and M (held, a merge) both lead to P: L's lane carries on solid below M.
		g := computeGraph([]layoutCommit{lc("L", "P"), lc("M", "A", "P"), lc("A", "P"), lc("P")}, map[string]bool{"L": true})
		eq(t, "lanes", lanesOf(g), []int{0, 1, 1, 0})
		eq(t, "row 0", rowEdges(g, 0, dashed), []string{"o0>0"})
		eq(t, "row 1", rowEdges(g, 1, dashed), []string{"p0"})
		eq(t, "row 2", rowEdges(g, 2, dashed), []string{})
		eq(t, "row 3", rowEdges(g, 3, dashed), []string{})
		checkContinuity(t, g)
	})

	t.Run("ignores duplicated parents", func(t *testing.T) {
		g := computeGraph([]layoutCommit{lc("M", "A", "A"), lc("A")}, nil)
		eq(t, "row 0", rowEdges(g, 0, nil), []string{"o0>0"})
		eq(t, "max lanes", g.MaxLanes, 1)
	})

	t.Run("stays consistent on large synthetic histories", func(t *testing.T) {
		for _, seed := range []int64{1, 7, 99} {
			g := computeGraph(synthHistory(3000, seed, 8), nil)
			checkContinuity(t, g)
			if g.MaxLanes <= 1 || g.MaxLanes >= 40 {
				t.Errorf("seed %d: %d lanes", seed, g.MaxLanes)
			}
		}
	})

	t.Run("lays out 10k commits in about 50ms", func(t *testing.T) {
		commits := synthHistory(10_000, 3, 8)
		computeGraph(commits, nil) // warm-up
		var times []time.Duration
		for range 5 {
			start := time.Now()
			computeGraph(commits, nil)
			times = append(times, time.Since(start))
		}
		slices.Sort(times)
		if times[2] >= 50*time.Millisecond {
			t.Errorf("median %v", times[2])
		}
	})
}
