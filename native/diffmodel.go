package main

import "github.com/PierreThiollent/adar-mygo/native/internal/shared"

// diffRowKind distinguishes a hunk separator, unified line or split pair.
type diffRowKind string

const (
	diffHeader diffRowKind = "hunk"
	diffSingle diffRowKind = "line"
	diffPair   diffRowKind = "pair"
)

// diffRow refers to Git patch indexes. A nil side is padding, not a file line.
type diffRow struct {
	kind                 diffRowKind
	hunkIndex, lineIndex int
	left, right          *int
}

// diffSelectSide chooses the patch lines affected by a gesture.
type diffSelectSide string

const (
	diffUnified diffSelectSide = "unified"
	diffLeft    diffSelectSide = "left"
	diffRight   diffSelectSide = "right"
)

// diffHunkModel indexes a shared.DiffHunk without copying the patch lines.
type diffHunkModel struct {
	numbers              []shared.HunkLineNumber
	pair, oldPos, newPos []int
	oldText, newText     []string
	changes              int
}

// changeBlock ties inclusive patch indexes to both layouts for partial staging.
// It is not editor.DiffHunk, which holds two half-open buffer ranges.
type changeBlock struct{ hunkIndex, start, end, unifiedRow, splitRow, dels, adds int }

// diffModel maps Git selections to displayed rows. DiffView owns text display;
// Adar retains shared.FileDiff for patch identity, CRLF and missing final newlines.
type diffModel struct {
	hunks                           []diffHunkModel
	unified, split                  []diffRow
	blocks                          []changeBlock
	unifiedBlock, splitBlock        []int
	maxCols, maxLineNo, changeCount int
}

// buildDiffModel indexes patch hunks and their selectable lines.
func buildDiffModel(diff shared.FileDiff, hunkHeaders bool) diffModel {
	// not ported
	return diffModel{}
}

// visualWidth measures columns at four-column tab stops.
func visualWidth(text string) int {
	// not ported
	return 0
}

// lineKey identifies a line in a patch.
func lineKey(hunkIndex, lineIndex int) string {
	// not ported
	return ""
}

// parseLineKey decodes the patch indexes.
func parseLineKey(key string) (hunkIndex, lineIndex int) {
	// not ported
	return 0, 0
}

// selectionFromKeys groups ordered line selections by hunk.
func selectionFromKeys(keys []string) []shared.HunkSelection {
	// not ported
	return nil
}

// rowChangeKey finds a changed line on the requested side.
func rowChangeKey(diff shared.FileDiff, row *diffRow, side diffSelectSide) string {
	// not ported
	return ""
}

// changeKeysInRange collects changes in a row range.
func changeKeysInRange(diff shared.FileDiff, rows []diffRow, from, to int, side diffSelectSide) []string {
	// not ported
	return nil
}

// hunkChangeKeys lists changed lines in a hunk.
func hunkChangeKeys(diff shared.FileDiff, index int) []string {
	// not ported
	return nil
}

// validKeys drops keys that no longer name changes.
func validKeys(diff shared.FileDiff, keys []string) []string {
	// not ported
	return nil
}

// remapKeys maps selected changes onto a refreshed patch.
func remapKeys(from shared.FileDiff, keys []string, to shared.FileDiff) []string {
	// not ported
	return nil
}

// hunkRangeLabel labels the line range of a hunk.
func hunkRangeLabel(diff shared.FileDiff, index int) string {
	// not ported
	return ""
}

// blockSelection selects the exact lines in a change block.
func blockSelection(block *changeBlock) shared.HunkSelection {
	// not ported
	return shared.HunkSelection{}
}

// blockRangeLabel labels the affected lines on the appropriate side.
func blockRangeLabel(model diffModel, block *changeBlock) string {
	// not ported
	return ""
}

// rowLines returns the old and new line numbers of a row.
func rowLines(model diffModel, row *diffRow) *shared.HunkLineNumber {
	// not ported
	return nil
}

// anchorRow locates an anchor in another layout.
func anchorRow(model diffModel, rows []diffRow, anchor shared.HunkLineNumber) int {
	// not ported
	return 0
}

// blockBarLift keeps gutter actions inside the last row.
func blockBarLift(block *changeBlock, split bool, rowCount, buttons int) int {
	// not ported
	return 0
}
