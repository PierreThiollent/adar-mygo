package main

import (
	"testing"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
	"github.com/egoist/mygo/ui/editor"
)

func TestHunkSelection(t *testing.T) {
	// One change replacing line 2, then an addition after line 9.
	diff := shared.FileDiff{Hunks: []shared.DiffHunk{
		{Lines: []shared.DiffLine{
			{Type: shared.DiffLineContext, OldLine: new(1), NewLine: new(1)},
			{Type: shared.DiffLineDel, OldLine: new(2)},
			{Type: shared.DiffLineAdd, NewLine: new(2)},
			{Type: shared.DiffLineContext, OldLine: new(3), NewLine: new(3)},
		}},
		{Lines: []shared.DiffLine{
			{Type: shared.DiffLineContext, OldLine: new(9), NewLine: new(9)},
			{Type: shared.DiffLineAdd, NewLine: new(10)},
		}},
	}}
	t.Run("an addition takes the deletion above it", func(t *testing.T) {
		eq(t, "new 2", hunkSelection(diff, editor.DiffLineRange{Side: editor.DiffNew, Start: 1, End: 1}),
			[]shared.HunkSelection{{HunkIndex: 0, LineIndexes: []int{1, 2}}})
	})
	t.Run("a deletion alone", func(t *testing.T) {
		eq(t, "old 2", hunkSelection(diff, editor.DiffLineRange{Side: editor.DiffOld, Start: 1, End: 1}),
			[]shared.HunkSelection{{HunkIndex: 0, LineIndexes: []int{1}}})
	})
	t.Run("a range across hunks, context left out", func(t *testing.T) {
		eq(t, "new 1-10", hunkSelection(diff, editor.DiffLineRange{Side: editor.DiffNew, Start: 0, End: 9}),
			[]shared.HunkSelection{{HunkIndex: 0, LineIndexes: []int{1, 2}}, {HunkIndex: 1, LineIndexes: []int{1}}})
	})
	t.Run("no change in the range", func(t *testing.T) {
		eq(t, "context", len(hunkSelection(diff, editor.DiffLineRange{Side: editor.DiffNew, Start: 2, End: 7})), 0)
	})
}
