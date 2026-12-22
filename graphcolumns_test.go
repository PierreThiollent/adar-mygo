package main

import "testing"

func ip(v int) *int         { return &v }
func fp(v float64) *float64 { return &v }

func TestColumnWidths(t *testing.T) {
	t.Run("keeps the widths kept within their limits", func(t *testing.T) {
		w := columnWidths{Refs: 9999, Graph: ip(12), Author: 130, SHA: 10}.clamped()
		eq(t, "widths", w, columnWidths{Refs: 520, Graph: w.Graph, Author: 130, Date: 60, SHA: 52})
		eq(t, "graph", *w.Graph, 40)
		if g := defaultWidths.clamped().Graph; g != nil {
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
