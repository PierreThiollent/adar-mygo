package main

import "testing"

// checkEmptySelection accepts either an allocated or nil empty path slice.
func checkEmptySelection(t *testing.T, sel *pathSelection) {
	t.Helper()
	if sel == nil || len(sel.paths) != 0 || sel.anchor != "" {
		t.Errorf("want empty selection, got %+v", sel)
	}
}

// TestApplyClick covers applyClick.
func TestApplyClick(t *testing.T) {
	t.Run("plain click selects one path and sets the anchor", func(t *testing.T) {
		order := []string{"a", "b", "c", "d", "e"}
		eq(t, "plain", applyClick(order, &pathSelection{[]string{"a", "b"}, "a"}, "c", clickModifiers{}), &pathSelection{[]string{"c"}, "c"})
	})
	t.Run("toggle adds and removes paths", func(t *testing.T) {
		order := []string{"a", "b", "c", "d", "e"}
		sel := applyClick(order, &pathSelection{}, "b", clickModifiers{})
		toggle := clickModifiers{toggle: true}
		sel = applyClick(order, sel, "d", toggle)
		eq(t, "add", sel, &pathSelection{[]string{"b", "d"}, "d"})
		sel = applyClick(order, sel, "b", toggle)
		eq(t, "remove", sel, &pathSelection{[]string{"d"}, "b"})
		checkEmptySelection(t, applyClick(order, sel, "d", toggle))
	})
	t.Run("range selects from the anchor in display order, both directions", func(t *testing.T) {
		order := []string{"a", "b", "c", "d", "e"}
		sel := applyClick(order, &pathSelection{}, "b", clickModifiers{})
		mods := clickModifiers{extend: true}
		eq(t, "forward", applyClick(order, sel, "d", mods), &pathSelection{[]string{"b", "c", "d"}, "b"})
		eq(t, "back", applyClick(order, sel, "a", mods), &pathSelection{[]string{"a", "b"}, "b"})
	})
	t.Run("range without an anchor behaves like a plain click", func(t *testing.T) {
		order := []string{"a", "b", "c", "d", "e"}
		eq(t, "no anchor", applyClick(order, &pathSelection{}, "c", clickModifiers{extend: true}), &pathSelection{[]string{"c"}, "c"})
	})
	t.Run("toggle+range adds the range to the existing selection", func(t *testing.T) {
		order := []string{"a", "b", "c", "d", "e"}
		eq(t, "extend", applyClick(order, &pathSelection{[]string{"a", "e"}, "b"}, "c", clickModifiers{extend: true, toggle: true}), &pathSelection{[]string{"a", "e", "b", "c"}, "b"})
	})
	t.Run("falls back to a plain click when the anchor vanished", func(t *testing.T) {
		order := []string{"a", "b", "c", "d", "e"}
		eq(t, "gone", applyClick(order, &pathSelection{[]string{"zz"}, "zz"}, "c", clickModifiers{extend: true}), &pathSelection{[]string{"c"}, "c"})
	})
}

// TestPruneSelection covers pruneSelection.
func TestPruneSelection(t *testing.T) {
	t.Run("drops paths that no longer exist and keeps identity when unchanged", func(t *testing.T) {
		order := []string{"a", "b", "c", "d", "e"}
		sel := &pathSelection{[]string{"a", "c"}, "c"}
		existing := map[string]bool{}
		for _, p := range order {
			existing[p] = true
		}
		eq(t, "identity", pruneSelection(sel, existing) == sel, true)
		eq(t, "prune", pruneSelection(sel, map[string]bool{"a": true, "b": true}), &pathSelection{[]string{"a"}, "a"})
		checkEmptySelection(t, pruneSelection(sel, nil))
	})
}

// TestTargetsOf covers targetsOf.
func TestTargetsOf(t *testing.T) {
	t.Run("uses the whole selection when the path is part of it, in display order", func(t *testing.T) {
		order := []string{"a", "b", "c", "d", "e"}
		sel := &pathSelection{[]string{"d", "b"}, "b"}
		eq(t, "display", targetsOf(sel, "b", order), []string{"b", "d"})
		eq(t, "original", targetsOf(sel, "b", nil), []string{"d", "b"})
	})
	t.Run("uses just the path otherwise", func(t *testing.T) {
		order := []string{"a", "b", "c", "d", "e"}
		eq(t, "outside", targetsOf(&pathSelection{[]string{"d", "b"}, "b"}, "a", order), []string{"a"})
	})
}

// TestSelectAll covers selectAll.
func TestSelectAll(t *testing.T) {
	t.Run("selects every path", func(t *testing.T) {
		order := []string{"a", "b", "c", "d", "e"}
		eq(t, "all", selectAll(order), &pathSelection{order, "a"})
		checkEmptySelection(t, selectAll(nil))
	})
}
