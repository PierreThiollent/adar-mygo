package main

import (
	"testing"

	"github.com/PierreThiollent/adar-mygo/internal/shared"
)

// diffUnstaged builds a working tree comparison.
func diffUnstaged(path string) shared.DiffTarget {
	return shared.DiffTarget{Kind: "unstaged", Path: path}
}

// diffWorking creates a working status with the given unstaged paths.
func diffWorking(paths ...string) *shared.WorkingStatus {
	return &shared.WorkingStatus{Unstaged: changedFiles(paths...), Branch: strp("main")}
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
