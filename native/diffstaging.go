package main

import "github.com/PierreThiollent/adar-mygo/native/internal/shared"

// partialUnit distinguishes a whole hunk, a change block and selected lines.
type partialUnit string

const (
	partialHunk  partialUnit = "hunk"
	partialBlock partialUnit = "block"
	partialLines partialUnit = "lines"
)

// discardQuestion supplies the confirmation dialog's text.
type discardQuestion struct{ title, message, confirmLabel string }

// countSelected counts only change lines in the selection.
func countSelected(diff shared.FileDiff, selection []shared.HunkSelection) int {
	// not ported
	return 0
}

// discardPrompt describes a proposed discard without applying it.
func discardPrompt(unit partialUnit, n int, path string) discardQuestion {
	// not ported
	return discardQuestion{}
}

// historyLabel labels an undo entry for a partial change.
func historyLabel(mode shared.PatchMode, unit partialUnit, n int, path string) string {
	// not ported
	return ""
}
