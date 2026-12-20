package main

import (
	"testing"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// diffUnstaged builds a working tree comparison.
func diffUnstaged(path string) shared.DiffTarget {
	return shared.DiffTarget{Kind: "unstaged", Path: path}
}

// diffWorking creates a working status with the given unstaged paths.
func diffWorking(paths ...string) *shared.WorkingStatus {
	return &shared.WorkingStatus{Unstaged: changedFiles(paths...), Branch: strp("main")}
}

// diffSiblings supplies the original file order.
func diffSiblings() []shared.DiffTarget {
	return []shared.DiffTarget{diffUnstaged("a"), diffUnstaged("b"), diffUnstaged("c"), diffUnstaged("d")}
}

// TestSameTarget covers sameTarget.
func TestSameTarget(t *testing.T) {
	t.Run("compares kind, path and the revision fields", func(t *testing.T) {
		a, b := diffUnstaged("a"), diffUnstaged("a")
		eq(t, "same", sameTarget(&a, &b), true)
		b.Kind = "staged"
		eq(t, "staged", sameTarget(&a, &b), false)
		eq(t, "revision", sameTarget(&shared.DiffTarget{Kind: "commit", SHA: "abc", Path: "a"}, &shared.DiffTarget{Kind: "commit", SHA: "abd", Path: "a"}), false)
	})
}

// TestViewShowsTarget covers viewShowsTarget.
func TestViewShowsTarget(t *testing.T) {
	t.Run("is true only while the centre view is a diff of that exact target", func(t *testing.T) {
		a := diffUnstaged("a.ts")
		eq(t, "same", viewShowsTarget(&diffCenterView{kind: "diff", target: &a}, a), true)
		b := a
		eq(t, "copy", viewShowsTarget(&diffCenterView{kind: "diff", target: &b}, a), true)
	})
	t.Run("is false once the user moved on (staged copy, another file, the graph, nothing)", func(t *testing.T) {
		a := diffUnstaged("a.ts")
		for _, view := range []*diffCenterView{{kind: "diff", target: &shared.DiffTarget{Kind: "staged", Path: "a.ts"}}, {kind: "diff", target: new(diffUnstaged("b.ts"))}, {kind: "graph"}, {kind: "history", path: "a.ts"}, nil} {
			eq(t, "moved on", viewShowsTarget(view, a), false)
		}
	})
}

// TestStillChanged covers stillChanged.
func TestStillChanged(t *testing.T) {
	t.Run("looks up staged / unstaged targets in the status", func(t *testing.T) {
		st := diffWorking("a")
		st.Staged = changedFiles("b")
		eq(t, "unstaged a", stillChanged(st, diffUnstaged("a")), true)
		eq(t, "unstaged b", stillChanged(st, diffUnstaged("b")), false)
		eq(t, "staged b", stillChanged(st, shared.DiffTarget{Kind: "staged", Path: "b"}), true)
		eq(t, "staged a", stillChanged(st, shared.DiffTarget{Kind: "staged", Path: "a"}), false)
	})
	t.Run("assumes changes when unknown or not a working-tree target", func(t *testing.T) {
		eq(t, "unknown", stillChanged(nil, diffUnstaged("a")), true)
		eq(t, "commit", stillChanged(diffWorking(), shared.DiffTarget{Kind: "commit", SHA: "abc", Path: "a"}), true)
	})
}

// TestNextChangedSibling covers nextChangedSibling.
func TestNextChangedSibling(t *testing.T) {
	t.Run("prefers the next sibling that still has changes", func(t *testing.T) {
		sibs := diffSiblings()
		eq(t, "next", nextChangedSibling(sibs, diffUnstaged("b"), diffWorking("a", "c", "d")), new(diffUnstaged("c")))
		eq(t, "skip", nextChangedSibling(sibs, diffUnstaged("b"), diffWorking("a", "d")), new(diffUnstaged("d")))
	})
	t.Run("falls back to the closest previous one", func(t *testing.T) {
		sibs := diffSiblings()
		eq(t, "previous", nextChangedSibling(sibs, diffUnstaged("d"), diffWorking("a", "b")), new(diffUnstaged("b")))
	})
	t.Run("returns null when nothing is left (back to the graph)", func(t *testing.T) {
		sibs := diffSiblings()
		b := diffUnstaged("b")
		eq(t, "none", nextChangedSibling(sibs, b, diffWorking()) == nil, true)
		eq(t, "missing", nextChangedSibling(nil, b, diffWorking("a")) == nil, true)
		eq(t, "alone", nextChangedSibling([]shared.DiffTarget{b}, b, diffWorking("b")) == nil, true)
	})
	t.Run("searches the whole list when the current file is not among the siblings", func(t *testing.T) {
		sibs := diffSiblings()
		eq(t, "unknown", nextChangedSibling(sibs, diffUnstaged("z"), diffWorking("c")), new(diffUnstaged("c")))
	})
}
