package main

import (
	"strings"
	"testing"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// TestPartialStagingHelpers covers partial staging helpers.
func TestPartialStagingHelpers(t *testing.T) {
	t.Run("counts the change lines a selection covers", func(t *testing.T) {
		h := shared.DiffHunk{Header: "@@ -1,3 +1,3 @@", OldStart: 1, OldLines: 3, NewStart: 1, NewLines: 3, Lines: []shared.DiffLine{
			{Type: "context", Content: "a", OldLine: new(1), NewLine: new(1)}, {Type: "del", Content: "b", OldLine: new(2)}, {Type: "add", Content: "B", NewLine: new(2)}, {Type: "context", Content: "c", OldLine: new(3), NewLine: new(3)},
		}}
		diff := shared.FileDiff{Path: "src/a.ts", Status: "modified", Hunks: []shared.DiffHunk{h}, Additions: 1, Deletions: 1}
		eq(t, "hunk", countSelected(diff, []shared.HunkSelection{{HunkIndex: 0}}), 2)
		eq(t, "lines", countSelected(diff, []shared.HunkSelection{{HunkIndex: 0, LineIndexes: []int{0, 2}}}), 1)
		eq(t, "missing", countSelected(diff, []shared.HunkSelection{{HunkIndex: 5}}), 0)
	})
	t.Run("words discard confirmations per unit", func(t *testing.T) {
		for _, tc := range []struct {
			unit         partialUnit
			n            int
			title, label string
		}{
			{"hunk", 2, "Discard this hunk?", "Discard Hunk"}, {"block", 3, "Discard these 3 changed lines?", "Discard Changes"}, {"lines", 1, "Discard 1 selected line?", "Discard Lines"},
		} {
			got := discardPrompt(tc.unit, tc.n, "a.ts")
			eq(t, "title", got.title, tc.title)
			eq(t, "label", got.confirmLabel, tc.label)
		}
		eq(t, "one", discardPrompt("block", 1, "a.ts").title, "Discard this changed line?")
		eq(t, "path", strings.Contains(discardPrompt("lines", 1, "src/a.ts").message, "src/a.ts"), true)
	})
	t.Run("labels undo history entries with the file name", func(t *testing.T) {
		eq(t, "hunk", historyLabel("stage", "hunk", 4, "src/a.ts"), "Stage hunk in a.ts")
		eq(t, "block", historyLabel("unstage", "block", 4, "src/a.ts"), "Unstage change in a.ts")
		eq(t, "one", historyLabel("discard", "lines", 1, "a.ts"), "Discard line in a.ts")
		eq(t, "many", historyLabel("stage", "lines", 3, "dir/b.ts"), "Stage 3 lines in b.ts")
	})
}
