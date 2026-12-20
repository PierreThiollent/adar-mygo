package main

import (
	"testing"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// diffAt checks a model index before inspecting its value.
func diffAt[T any](t *testing.T, items []T, index int) *T {
	t.Helper()
	if index < 0 || index >= len(items) {
		t.Fatalf("missing item %d in %d entries", index, len(items))
	}
	return &items[index]
}

// diffTestHunk constructs a Git hunk from prefixed lines without precomputing line numbers.
func diffTestHunk(header string, oldStart, oldLines, newStart, newLines int, lines ...string) shared.DiffHunk {
	h := shared.DiffHunk{Header: header, OldStart: oldStart, OldLines: oldLines, NewStart: newStart, NewLines: newLines}
	for _, s := range lines {
		var kind shared.DiffLineType = "context"
		switch s[0] {
		case '+':
			kind = "add"
		case '-':
			kind = "del"
		}
		h.Lines = append(h.Lines, shared.DiffLine{Type: kind, Content: s[1:]})
	}
	return h
}

// diffFile wraps hunks in the test file's metadata.
func diffFile(hunks ...shared.DiffHunk) shared.FileDiff {
	return shared.FileDiff{Path: "f.ts", Status: "modified", Hunks: hunks}
}

// modelFileDiff has a replacement and a separate deletion.
func modelFileDiff() shared.FileDiff {
	return diffFile(
		diffTestHunk("@@ -1,4 +1,5 @@ fn", 1, 4, 1, 5, " a", "-b", "-c", "+B", "+C", "+D", " e"),
		diffTestHunk("@@ -20,2 +21,1 @@", 20, 2, 21, 1, " x", "-y"),
	)
}

// fullDiffModel shows three change blocks within a single file.
func fullDiffModel() diffModel {
	return buildDiffModel(diffFile(diffTestHunk("@@ -1,6 +1,7 @@", 1, 6, 1, 7, " a", "-b", "+B", "+B2", " c", " d", "-e", " f", "+g")), false)
}

// TestBuildDiffModel covers buildDiffModel.
func TestBuildDiffModel(t *testing.T) {
	t.Run("builds unified rows with hunk headers", func(t *testing.T) {
		m := buildDiffModel(modelFileDiff(), true)
		want := []diffRow{{kind: "hunk"}}
		for i := range 7 {
			want = append(want, diffRow{kind: "line", lineIndex: i})
		}
		want = append(want, diffRow{kind: "hunk", hunkIndex: 1}, diffRow{kind: "line", hunkIndex: 1}, diffRow{kind: "line", hunkIndex: 1, lineIndex: 1})
		eq(t, "unified", m.unified, want)
	})
	t.Run("aligns split rows: context on both sides, del/add blocks paired with fillers", func(t *testing.T) {
		m := buildDiffModel(modelFileDiff(), true)
		eq(t, "split", m.split, []diffRow{
			{kind: "hunk"},
			{kind: "pair", left: new(0), right: new(0)},
			{kind: "pair", left: new(1), right: new(3)},
			{kind: "pair", left: new(2), right: new(4)},
			{kind: "pair", right: new(5)},
			{kind: "pair", left: new(6), right: new(6)},
			{kind: "hunk", hunkIndex: 1},
			{kind: "pair", hunkIndex: 1, left: new(0), right: new(0)},
			{kind: "pair", hunkIndex: 1, left: new(1)},
		})
	})
	t.Run("pairs deleted and added lines for word diffs", func(t *testing.T) {
		m := buildDiffModel(modelFileDiff(), true)
		eq(t, "pairs", diffAt(t, m.hunks, 0).pair, []int{-1, 3, 4, 1, 2, -1, -1})
		eq(t, "unpaired", diffAt(t, m.hunks, 1).pair, []int{-1, -1})
	})
	t.Run("computes line numbers, side blocks and stats", func(t *testing.T) {
		m := buildDiffModel(modelFileDiff(), true)
		h := diffAt(t, m.hunks, 0)
		eq(t, "number", *diffAt(t, h.numbers, 5), shared.HunkLineNumber{New: new(4)})
		eq(t, "old text", h.oldText, []string{"a", "b", "c", "e"})
		eq(t, "new text", h.newText, []string{"a", "B", "C", "D", "e"})
		eq(t, "old positions", h.oldPos, []int{0, 1, 2, -1, -1, -1, 3})
		eq(t, "new positions", h.newPos, []int{0, -1, -1, 1, 2, 3, 4})
		eq(t, "max", m.maxLineNo, 21)
		eq(t, "changes", m.changeCount, 6)
	})
	t.Run("omits hunk headers for a single-hunk full-file diff", func(t *testing.T) {
		one := diffFile(diffTestHunk("@@ -1,2 +1,2 @@", 1, 2, 1, 2, " a", "-b", "+c"))
		headers := func(d shared.FileDiff) int {
			n := 0
			for _, r := range buildDiffModel(d, false).unified {
				if r.kind == "hunk" {
					n++
				}
			}
			return n
		}
		eq(t, "one", headers(one), 0)
		eq(t, "several", headers(modelFileDiff()), 2)
	})
	t.Run("measures visual width with tabs", func(t *testing.T) {
		eq(t, "plain", visualWidth("abc"), 3)
		eq(t, "tab", visualWidth("\tx"), 5)
		eq(t, "stop", visualWidth("ab\tx"), 5)
		wide := diffFile(diffTestHunk("@@ -1,1 +1,1 @@", 1, 1, 1, 1, "-\t\tlong line", "+short"))
		eq(t, "width", buildDiffModel(wide, true).maxCols, 17)
	})
}

// TestDiffSelectionHelpers covers selection helpers.
func TestDiffSelectionHelpers(t *testing.T) {
	t.Run("round-trips keys and groups them per hunk", func(t *testing.T) {
		h, l := parseLineKey(lineKey(3, 14))
		eq(t, "key", [2]int{h, l}, [2]int{3, 14})
		eq(t, "selection", selectionFromKeys([]string{"1:1", "0:4", "0:1"}), []shared.HunkSelection{{HunkIndex: 0, LineIndexes: []int{1, 4}}, {HunkIndex: 1, LineIndexes: []int{1}}})
	})
	t.Run("returns change keys of rows by side", func(t *testing.T) {
		diff := modelFileDiff()
		m := buildDiffModel(diff, true)
		for _, tc := range []struct {
			rows  []diffRow
			index int
			side  diffSelectSide
			want  string
		}{
			{m.unified, 0, "unified", ""},
			{m.unified, 1, "unified", ""},
			{m.unified, 2, "unified", "0:1"},
			{m.split, 2, "left", "0:1"},
			{m.split, 2, "right", "0:3"},
			{m.split, 4, "left", ""},
			{m.split, 1, "right", ""},
		} {
			eq(t, "key", rowChangeKey(diff, diffAt(t, tc.rows, tc.index), tc.side), tc.want)
		}
	})
	t.Run("collects change keys in a row range, across hunks, on one side", func(t *testing.T) {
		diff := modelFileDiff()
		m := buildDiffModel(diff, true)
		eq(t, "unified", changeKeysInRange(diff, m.unified, 10, 1, "unified"), []string{"0:1", "0:2", "0:3", "0:4", "0:5", "1:1"})
		eq(t, "right", changeKeysInRange(diff, m.split, 1, 8, "right"), []string{"0:3", "0:4", "0:5"})
		eq(t, "left", changeKeysInRange(diff, m.split, 1, 8, "left"), []string{"0:1", "0:2", "1:1"})
	})
	t.Run("lists hunk change keys and drops stale keys", func(t *testing.T) {
		diff := modelFileDiff()
		eq(t, "hunk", hunkChangeKeys(diff, 1), []string{"1:1"})
		eq(t, "valid", validKeys(diff, []string{"0:0", "0:1", "7:1", "1:1"}), []string{"0:1", "1:1"})
	})
	t.Run("remaps a selection onto a reloaded diff", func(t *testing.T) {
		diff := modelFileDiff()
		lines := []string{" a", "-b", "-c", "+B", "+C", "+D", " e", " f"}
		keys := []string{"0:1", "0:5"}
		reloaded := diffFile(diffTestHunk("@@ -0,0 +1,1 @@", 0, 0, 1, 1, "+top"), diffTestHunk("@@ -1,5 +2,6 @@ fn", 1, 5, 2, 6, lines...))
		eq(t, "shifted", remapKeys(diff, keys, reloaded), []string{"1:1"})
		widened := diffFile(diffTestHunk("@@ -1,5 +1,6 @@ fn", 1, 5, 1, 6, lines...))
		eq(t, "wider", remapKeys(diff, keys, widened), keys)
		eq(t, "empty", len(remapKeys(diff, nil, widened)), 0)
	})
	t.Run("labels hunk ranges", func(t *testing.T) {
		diff := modelFileDiff()
		eq(t, "range", hunkRangeLabel(diff, 0), "Lines 1-5")
		eq(t, "single", hunkRangeLabel(diff, 1), "Line 21")
	})
}

// TestChangeBlocks covers change blocks.
func TestChangeBlocks(t *testing.T) {
	t.Run("finds runs of consecutive changes with their first rows in both layouts", func(t *testing.T) {
		m := fullDiffModel()
		eq(t, "blocks", m.blocks, []changeBlock{{0, 1, 3, 1, 1, 1, 2}, {0, 6, 6, 6, 5, 1, 0}, {0, 8, 8, 8, 7, 0, 1}})
		eq(t, "unified", m.unifiedBlock, []int{-1, 0, 0, 0, -1, -1, 1, -1, 2})
		eq(t, "split", m.splitBlock, []int{-1, 0, 0, -1, -1, 1, -1, 2})
		eq(t, "filler", *diffAt(t, m.split, 2), diffRow{kind: "pair", right: new(3)})
	})
	t.Run("accounts for hunk header rows", func(t *testing.T) {
		m := buildDiffModel(modelFileDiff(), true)
		var positions [][3]int
		for _, b := range m.blocks {
			positions = append(positions, [3]int{b.hunkIndex, b.unifiedRow, b.splitRow})
		}
		eq(t, "headers", positions, [][3]int{{0, 2, 2}, {1, 10, 8}})
		eq(t, "header block", *diffAt(t, m.unifiedBlock, 0), -1)
	})
	t.Run("selects exactly the lines of a block", func(t *testing.T) {
		m := fullDiffModel()
		eq(t, "first", blockSelection(diffAt(t, m.blocks, 0)), shared.HunkSelection{HunkIndex: 0, LineIndexes: []int{1, 2, 3}})
		eq(t, "second", blockSelection(diffAt(t, m.blocks, 1)), shared.HunkSelection{HunkIndex: 0, LineIndexes: []int{6}})
	})
	t.Run("labels block ranges on the new side, the old side for pure deletions", func(t *testing.T) {
		m := fullDiffModel()
		for i, want := range []string{"Lines 2-3", "Line 5", "Line 7"} {
			eq(t, "block", blockRangeLabel(m, diffAt(t, m.blocks, i)), want)
		}
	})
}

// TestScrollAnchoring covers scroll anchoring.
func TestScrollAnchoring(t *testing.T) {
	t.Run("reports the line numbers a row shows", func(t *testing.T) {
		m := fullDiffModel()
		hm := buildDiffModel(modelFileDiff(), true)
		for _, tc := range []struct {
			rows []diffRow
			i    int
			want shared.HunkLineNumber
		}{
			{m.unified, 0, shared.HunkLineNumber{Old: new(1), New: new(1)}}, {m.unified, 1, shared.HunkLineNumber{Old: new(2)}}, {m.split, 1, shared.HunkLineNumber{Old: new(2), New: new(2)}}, {m.split, 2, shared.HunkLineNumber{New: new(3)}},
		} {
			eq(t, "line", rowLines(m, diffAt(t, tc.rows, tc.i)), &tc.want)
		}
		eq(t, "header", rowLines(hm, diffAt(t, hm.unified, 0)) == nil, true)
		eq(t, "absent", rowLines(hm, nil) == nil, true)
	})
	t.Run("finds the row at or after an anchor line in another layout", func(t *testing.T) {
		m := fullDiffModel()
		anchor := shared.HunkLineNumber{Old: new(3), New: new(4)}
		eq(t, "unified", anchorRow(m, m.unified, anchor), 4)
		eq(t, "split", anchorRow(m, m.split, anchor), 3)
		eq(t, "deleted", anchorRow(m, m.split, shared.HunkLineNumber{Old: new(5)}), 5)
		eq(t, "past end", anchorRow(m, m.unified, shared.HunkLineNumber{New: new(99)}), 8)
		eq(t, "none", anchorRow(m, m.unified, shared.HunkLineNumber{}), -1)
		hm := buildDiffModel(modelFileDiff(), true)
		eq(t, "next", anchorRow(hm, hm.unified, shared.HunkLineNumber{Old: new(10), New: new(11)}), 9)
	})
}

// TestBlockBarLiftFullFileBlockButtonsInTheGutterLane covers blockBarLift (full-file block buttons in the gutter lane).
func TestBlockBarLiftFullFileBlockButtonsInTheGutterLane(t *testing.T) {
	t.Run("keeps a stack that fits in its block (or spills into the context row below) in place", func(t *testing.T) {
		m := buildDiffModel(diffFile(diffTestHunk("@@ -1,6 +1,6 @@", 1, 6, 1, 6, "-a", "+A", " b", "-c", "-d", " e", "+f")), false)
		eq(t, "middle", blockBarLift(diffAt(t, m.blocks, 1), false, len(m.unified), 2), 0)
		eq(t, "first", blockBarLift(diffAt(t, m.blocks, 0), false, len(m.unified), 2), 0)
		eq(t, "last", blockBarLift(diffAt(t, m.blocks, 2), false, len(m.unified), 1), 0)
	})
	t.Run("lifts a stack that would hang past the last row", func(t *testing.T) {
		m := buildDiffModel(diffFile(diffTestHunk("@@ -1,6 +1,6 @@", 1, 6, 1, 6, "-a", "+A", " b", "-c", "-d", " e", "+f")), false)
		last := diffAt(t, m.blocks, 2)
		eq(t, "last", last.unifiedRow, len(m.unified)-1)
		eq(t, "unified", blockBarLift(last, false, len(m.unified), 2), 1)
		eq(t, "split", blockBarLift(last, true, len(m.split), 2), 1)
	})
	t.Run("counts split rows (paired del/add) rather than lines", func(t *testing.T) {
		m := buildDiffModel(diffFile(diffTestHunk("@@ -1,6 +1,6 @@", 1, 6, 1, 6, "-a", "+A", " b", "-c", "-d", " e", "+f")), false)
		eq(t, "first", blockBarLift(diffAt(t, m.blocks, 0), true, len(m.split), 2), 0)
		tiny := buildDiffModel(diffFile(diffTestHunk("@@ -1,1 +1,1 @@", 1, 1, 1, 1, "-a", "+A")), false)
		first := diffAt(t, tiny.blocks, 0)
		eq(t, "tiny unified", blockBarLift(first, false, len(tiny.unified), 2), 0)
		eq(t, "tiny split", blockBarLift(first, true, len(tiny.split), 2), 0)
	})
}
