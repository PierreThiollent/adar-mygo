package main

import (
	"math"
	"testing"
)

var inf = math.Inf(1)

func TestGeometry(t *testing.T) {
	t.Run("places lanes on integer x coordinates", func(t *testing.T) {
		for l := range 20 {
			if x := laneX(l); x != math.Trunc(x) {
				t.Errorf("laneX(%d) = %v", l, x)
			}
		}
		if d := laneX(1) - laneX(0); d != laneW {
			t.Errorf("lanes %v apart", d)
		}
	})

	t.Run("computes widths", func(t *testing.T) {
		if w := graphContentWidth(3); w <= 3*laneW {
			t.Errorf("graphContentWidth(3) = %v", w)
		}
		for _, c := range []struct {
			lanes int
			opts  autoWidth
			want  float64
		}{
			{0, autoWidth{Available: inf}, 64},
			// Unmeasured panel: fixed fallback cap.
			{500, autoWidth{Available: inf}, 360},
			// Fits the lanes up to the cap.
			{17, autoWidth{Cap: 500, Available: inf}, graphContentWidth(17)},
			{17, autoWidth{Cap: 200, Available: inf}, 200},
			// Limited by the space left for the graph, but keeps ~7 lanes and the must-show lanes.
			{17, autoWidth{Cap: 500, Available: 200}, 200},
			{3, autoWidth{Available: 1000}, graphContentWidth(3)},
			{3, autoWidth{Available: 10}, graphContentWidth(3)},
			{17, autoWidth{Cap: 500, Available: 10}, 140},
			{17, autoWidth{Cap: 500, Available: 10, MustShow: 12}, graphContentWidth(12)},
			// Must-show lanes never push past the cap (the selected node is pinned instead).
			{40, autoWidth{Cap: 360, Available: 10, MustShow: 30}, 360},
		} {
			if got := autoGraphWidth(c.lanes, c.opts); got != c.want {
				t.Errorf("autoGraphWidth(%d, %+v) = %v, want %v", c.lanes, c.opts, got, c.want)
			}
		}
	})

	t.Run("counts the lanes a column can show", func(t *testing.T) {
		for n := 1; n < 40; n++ {
			if got := lanesFitting(graphContentWidth(n)); got != n {
				t.Errorf("lanesFitting(graphContentWidth(%d)) = %d", n, got)
			}
			if got := lanesFitting(graphContentWidth(n) - laneW); got != n-1 {
				t.Errorf("lanesFitting(graphContentWidth(%d) - laneW) = %d", n, got)
			}
		}
		eq(t, "lanesFitting(0)", lanesFitting(0), 0)
		eq(t, "one node", lanesFitting(laneX(0)+nodeR), 1)
		eq(t, "one node less a pixel", lanesFitting(laneX(0)+nodeR-1), 0)
		eq(t, "hidden of 17", hiddenLanes(17, graphContentWidth(17)), 0)
		eq(t, "hidden of 17 in 11", hiddenLanes(17, graphContentWidth(11)), 6)
		eq(t, "hidden of 3", hiddenLanes(3, 1000), 0)
	})

	t.Run("fits the lanes in view on request without ever shrinking the column", func(t *testing.T) {
		for _, c := range []struct {
			lanes                 int
			current, inner, refsW float64
			want                  float64
		}{
			// Plenty of room: exactly the lanes.
			{17, 140, 1200, 170, graphContentWidth(17)},
			// Cramped: bounded by the room (messages keep their minimum)…
			{17, 100, 448, 170, 448 - 170 - 120},
			// …but never narrower than the column already is.
			{17, 200, 448, 170, 200},
			{3, 200, 1200, 170, 200},
			// Unmeasured panel: just the lanes.
			{5, 40, inf, 170, graphContentWidth(5)},
		} {
			if got := fitGraphWidth(c.lanes, c.current, c.inner, c.refsW); got != c.want {
				t.Errorf("fitGraphWidth(%d, %v, %v, %v) = %v, want %v", c.lanes, c.current, c.inner, c.refsW, got, c.want)
			}
		}
	})

	t.Run("pins a clipped node to the column edge", func(t *testing.T) {
		if _, ok := pinnedNodeX(2, 0); ok {
			t.Error("pinned in an unmeasured column")
		}
		if _, ok := pinnedNodeX(2, graphContentWidth(3)); ok {
			t.Error("pinned a node that fits")
		}
		w := graphContentWidth(5)
		x, ok := pinnedNodeX(10, w)
		if !ok || x+nodeR > w || x <= laneX(3) {
			t.Errorf("pinnedNodeX(10, %v) = %v, %v", w, x, ok)
		}
		// A very narrow column still keeps the whole node inside.
		if x, ok := pinnedNodeX(10, 12); !ok || x != nodeR {
			t.Errorf("pinnedNodeX(10, 12) = %v, %v", x, ok)
		}
	})

}
