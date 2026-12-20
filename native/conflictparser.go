package main

import "github.com/PierreThiollent/adar-mygo/native/internal/shared"

// segmentKind distinguishes ordinary text from a conflict.
type segmentKind string

const (
	segmentCommon   segmentKind = "common"
	segmentConflict segmentKind = "conflict"
)

// conflictSegment holds terminated lines, including raw markers for unresolved chunks.
// A nil base distinguishes a two-way conflict from an empty diff3 ancestor.
type conflictSegment struct {
	kind                              segmentKind
	lines                             []string
	index                             int
	ours, base, theirs, raw           []string
	oursLabel, baseLabel, theirsLabel string
}

// conflictSide identifies a version in the two input panes.
type conflictSide string

const (
	sideOurs   conflictSide = "ours"
	sideTheirs conflictSide = "theirs"
)

// chunkChoice orders the selected sides; the zero value leaves the chunk unresolved.
type chunkChoice string

const (
	chooseOurs        chunkChoice = "ours"
	chooseTheirs      chunkChoice = "theirs"
	chooseOursFirst   chunkChoice = "both-ours-first"
	chooseTheirsFirst chunkChoice = "both-theirs-first"
	chooseNeither     chunkChoice = "none"
)

// outputRegion maps a chunk and its source to zero-based output lines.
type outputRegion struct {
	chunk                int
	source               string
	startLine, lineCount int
}

// conflictOutput pairs reconstructed text with its chunk regions.
type conflictOutput struct {
	text    string
	regions []outputRegion
}

// conflictPaneRow represents common text, a chunk line or padding.
type conflictPaneRow struct {
	kind, text         string
	lineNo, chunk      int
	first, last, empty bool
}

// splitLines splits text without discarding terminators.
func splitLines(text string) []string {
	// not ported
	return nil
}

// stripEOL removes a final LF or CRLF.
func stripEOL(line string) string {
	// not ported
	return ""
}

// parseConflicts parses two-way and diff3 markers without losing malformed text.
func parseConflicts(text string) []conflictSegment {
	// not ported
	return nil
}

// countConflicts counts complete chunks.
func countConflicts(segments []conflictSegment) int {
	// not ported
	return 0
}

// countUnresolved counts chunks without a choice.
func countUnresolved(segments []conflictSegment, choices []chunkChoice) int {
	// not ported
	return 0
}

// buildOutput combines chosen versions and untouched text.
func buildOutput(segments []conflictSegment, choices []chunkChoice, eol string) string {
	// not ported
	return ""
}

// buildOutputWithRegions reconstructs text and records chunk locations.
func buildOutputWithRegions(segments []conflictSegment, choices []chunkChoice, eol string) conflictOutput {
	// not ported
	return conflictOutput{}
}

// hasConflictMarkers detects unresolved or stray markers.
func hasConflictMarkers(text string) bool {
	// not ported
	return false
}

// sideChecked checks whether a choice includes a side.
func sideChecked(choice chunkChoice, side conflictSide) bool {
	// not ported
	return false
}

// toggleChoice toggles a side while preserving click order.
func toggleChoice(choice chunkChoice, side conflictSide) chunkChoice {
	// not ported
	return ""
}

// buildPaneRows aligns the two versions with padding.
func buildPaneRows(segments []conflictSegment, side conflictSide) []conflictPaneRow {
	// not ported
	return nil
}

// chunkRowStarts locates the first pane row of each chunk.
func chunkRowStarts(segments []conflictSegment) []int {
	// not ported
	return nil
}

// sideText reconstructs one version of the file.
func sideText(segments []conflictSegment, side conflictSide, eol string) string {
	// not ported
	return ""
}

// maxLineColumns measures the widest line of either side.
func maxLineColumns(segments []conflictSegment) int {
	// not ported
	return 0
}

// needsChooser checks whether resolution requires a whole-file choice.
func needsChooser(kind shared.ConflictKind, binary bool) bool {
	// not ported
	return false
}

// sideExists reports whether the version contains the file.
func sideExists(kind shared.ConflictKind, side conflictSide) bool {
	// not ported
	return false
}

// describeSide describes a side's change.
func describeSide(kind shared.ConflictKind, side conflictSide) string {
	// not ported
	return ""
}

// detectEOL identifies the predominant line ending.
func detectEOL(text string) string {
	// not ported
	return ""
}

// restoreLineEndings restores unchanged terminators after editing.
func restoreLineEndings(text, reference, eol string) string {
	// not ported
	return ""
}

// nextConflictPath finds the next unresolved path with wraparound.
func nextConflictPath(order []string, current string, remaining []string) string {
	// not ported
	return ""
}
