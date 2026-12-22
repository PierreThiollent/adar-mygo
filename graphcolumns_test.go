package main

import (
	"math"
	"testing"
)

func ip(v int) *int         { return &v }
func fp(v float64) *float64 { return &v }

func TestColumnWidths(t *testing.T) {
	t.Run("sanitizes persisted data", func(t *testing.T) {
		eq(t, "null", sanitizeWidths(nil), defaultWidths)
		eq(t, "junk", sanitizeWidths("junk"), defaultWidths)
		w := sanitizeWidths(map[string]any{"refs": 9999.0, "graph": 120.0, "author": "x", "date": math.NaN(), "sha": 10.0})
		eq(t, "refs", w.Refs, 520)
		if w.Graph == nil || *w.Graph != 120 {
			t.Errorf("graph %v", w.Graph)
		}
		eq(t, "author", w.Author, defaultWidths.Author)
		eq(t, "date", w.Date, defaultWidths.Date)
		eq(t, "sha", w.SHA, 52)
		if g := sanitizeWidths(map[string]any{"graph": nil}).Graph; g != nil {
			t.Errorf("graph %d", *g)
		}
	})

	t.Run("sets and resets widths", func(t *testing.T) {
		eq(t, "refs", setWidth(defaultWidths, columnRefs, fp(200.4)).Refs, 200)
		fixed := defaultWidths
		fixed.Graph = ip(100)
		if g := setWidth(fixed, columnGraph, nil).Graph; g != nil {
			t.Errorf("graph %d", *g)
		}
		wide := defaultWidths
		wide.Author = 300
		eq(t, "author", setWidth(wide, columnAuthor, nil).Author, defaultWidths.Author)
	})

	t.Run("drops optional columns (SHA, then date, then author) when they do not fit", func(t *testing.T) {
		all := shownColumns{Author: true, Date: true, SHA: true}
		w := defaultWidths
		eq(t, "plenty", fitColumns(all, w, 10_000), all)
		eq(t, "no SHA", fitColumns(all, w, w.Author+w.Date), shownColumns{Author: true, Date: true})
		eq(t, "author only", fitColumns(all, w, w.Author), shownColumns{Author: true})
		eq(t, "none", fitColumns(all, w, 0), shownColumns{})
		// Disabled columns stay disabled and free room for the others.
		eq(t, "date off", fitColumns(shownColumns{Author: true, SHA: true}, w, w.Author+w.SHA), shownColumns{Author: true, SHA: true})
	})
}
