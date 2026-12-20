package main

// The merge-conflict tool's pure logic (src/renderer/src/components/conflicts/conflictParser.ts): text with git's
// conflict markers parsed into segments, the merged output built from each chunk's choice, and the rows of the
// side-by-side panes. Lines keep their terminator ("\n" or "\r\n"; the last may have none), so that the file is
// rebuilt with its line endings and its final newline, or lack of one, exactly.

import (
	"regexp"
	"slices"
	"strings"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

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

// splitLines splits text without discarding terminators; "" has no line.
func splitLines(text string) []string {
	var out []string
	for text != "" {
		i := strings.IndexByte(text, '\n')
		if i < 0 {
			out = append(out, text)
			break
		}
		out = append(out, text[:i+1])
		text = text[i+1:]
	}
	return out
}

// stripEOL removes a final LF or CRLF.
func stripEOL(line string) string {
	if s, ok := strings.CutSuffix(line, "\r\n"); ok {
		return s
	}
	return strings.TrimSuffix(line, "\n")
}

// markerLabel is the text after a 7-character marker of ch; ok is false when the line is no such marker.
func markerLabel(line string, ch byte) (string, bool) {
	body := stripEOL(line)
	marker := strings.Repeat(string(ch), 7)
	if !strings.HasPrefix(body, marker) {
		return "", false
	}
	rest := body[7:]
	if rest == "" {
		return "", true
	}
	// Exactly 7 marker characters followed by a space (git writes "<<<<<<< label").
	if rest[0] != ' ' && rest[0] != '\t' {
		return "", false
	}
	return strings.TrimSpace(rest[1:]), true
}

func isSeparator(line string) bool {
	body := stripEOL(line)
	return strings.HasPrefix(body, "=======") && strings.TrimSpace(body[7:]) == ""
}

// parseConflicts parses two-way and diff3 markers without losing malformed text: markers start a line and are
// exactly 7 characters long, a block not closed is kept as text, and adjacent text lines make one segment.
func parseConflicts(text string) []conflictSegment {
	var segments []conflictSegment
	pushCommon := func(lines []string) {
		if len(lines) == 0 {
			return
		}
		if n := len(segments); n > 0 && segments[n-1].kind == segmentCommon {
			segments[n-1].lines = append(segments[n-1].lines, lines...)
			return
		}
		segments = append(segments, conflictSegment{kind: segmentCommon, lines: slices.Clone(lines)})
	}
	type pendingBlock struct {
		section                 string
		ours, base, theirs, raw []string
		hasBase                 bool
		oursLabel, baseLabel    string
	}
	var pending *pendingBlock
	index := 0
	start := func(line, label string) *pendingBlock {
		return &pendingBlock{section: "ours", oursLabel: label, raw: []string{line}, ours: []string{}, theirs: []string{}}
	}
	for _, line := range splitLines(text) {
		if pending == nil {
			if label, ok := markerLabel(line, '<'); ok {
				pending = start(line, label)
			} else {
				pushCommon([]string{line})
			}
			continue
		}
		if label, ok := markerLabel(line, '<'); ok {
			// A block starts before the one before it closed: that one is malformed, kept as text.
			pushCommon(pending.raw)
			pending = start(line, label)
			continue
		}
		_, isEnd := markerLabel(line, '>')
		switch pending.section {
		case "ours":
			if label, ok := markerLabel(line, '|'); ok {
				pending.section, pending.hasBase, pending.baseLabel, pending.base = "base", true, label, []string{}
				pending.raw = append(pending.raw, line)
				continue
			}
			fallthrough
		case "base":
			switch {
			case isSeparator(line):
				pending.section = "theirs"
				pending.raw = append(pending.raw, line)
			case isEnd:
				// An end marker without a separator: malformed.
				pushCommon(append(pending.raw, line))
				pending = nil
			case pending.section == "ours":
				pending.ours = append(pending.ours, line)
				pending.raw = append(pending.raw, line)
			default:
				pending.base = append(pending.base, line)
				pending.raw = append(pending.raw, line)
			}
		default: // theirs
			if label, ok := markerLabel(line, '>'); ok {
				seg := conflictSegment{kind: segmentConflict, index: index, ours: pending.ours, theirs: pending.theirs, oursLabel: pending.oursLabel, theirsLabel: label, raw: append(pending.raw, line)}
				if pending.hasBase {
					seg.base, seg.baseLabel = pending.base, pending.baseLabel
				}
				index++
				segments = append(segments, seg)
				pending = nil
				continue
			}
			pending.theirs = append(pending.theirs, line)
			pending.raw = append(pending.raw, line)
		}
	}
	if pending != nil {
		pushCommon(pending.raw) // never closed: text
	}
	return segments
}

// countConflicts counts complete chunks.
func countConflicts(segments []conflictSegment) int {
	n := 0
	for _, s := range segments {
		if s.kind == segmentConflict {
			n++
		}
	}
	return n
}

// choiceAt is a chunk's choice, "" (unresolved) when none was made.
func choiceAt(choices []chunkChoice, i int) chunkChoice {
	if i < len(choices) {
		return choices[i]
	}
	return ""
}

// countUnresolved counts chunks without a choice.
func countUnresolved(segments []conflictSegment, choices []chunkChoice) int {
	n := 0
	for _, s := range segments {
		if s.kind == segmentConflict && choiceAt(choices, s.index) == "" {
			n++
		}
	}
	return n
}

var strayMarkerRe = regexp.MustCompile(`(?m)^(<{7}|>{7})([ \t].*)?\r?$`)

// hasConflictMarkers detects unresolved or stray markers.
func hasConflictMarkers(text string) bool {
	return strayMarkerRe.MatchString(text) || countConflicts(parseConflicts(text)) > 0
}

// chunkPart is the lines a chunk gives the output for a choice, and where they come from.
type chunkPart struct {
	source string
	lines  []string
}

// chunkLines are the lines a chunk gives for a choice; an unresolved one keeps its markers.
func chunkLines(seg conflictSegment, choice chunkChoice) []chunkPart {
	switch choice {
	case chooseOurs:
		return []chunkPart{{"ours", seg.ours}}
	case chooseTheirs:
		return []chunkPart{{"theirs", seg.theirs}}
	case chooseOursFirst:
		return []chunkPart{{"ours", seg.ours}, {"theirs", seg.theirs}}
	case chooseTheirsFirst:
		return []chunkPart{{"theirs", seg.theirs}, {"ours", seg.ours}}
	case chooseNeither:
		return []chunkPart{{"none", nil}}
	}
	return []chunkPart{{"unresolved", seg.raw}}
}

// joinPieces joins the pieces of an output, so that a piece whose last line has no terminator ("no newline at
// end of file") is not glued to the next one: eol, the file's main line ending, goes between them.
func joinPieces(pieces [][]string, eol string) string {
	var b strings.Builder
	open := false
	for _, lines := range pieces {
		for _, line := range lines {
			if open {
				b.WriteString(eol)
			}
			b.WriteString(line)
			open = !strings.HasSuffix(line, "\n")
		}
	}
	return b.String()
}

// buildOutput combines chosen versions and untouched text; unresolved chunks keep their markers.
func buildOutput(segments []conflictSegment, choices []chunkChoice, eol string) string {
	return buildOutputWithRegions(segments, choices, eol).text
}

// buildOutputWithRegions reconstructs text and records chunk locations.
func buildOutputWithRegions(segments []conflictSegment, choices []chunkChoice, eol string) conflictOutput {
	if eol == "" {
		eol = "\n"
	}
	var pieces [][]string
	var regions []outputRegion
	line := 0
	for _, seg := range segments {
		if seg.kind == segmentCommon {
			pieces = append(pieces, seg.lines)
			line += len(seg.lines)
			continue
		}
		for _, part := range chunkLines(seg, choiceAt(choices, seg.index)) {
			regions = append(regions, outputRegion{chunk: seg.index, source: part.source, startLine: line, lineCount: len(part.lines)})
			pieces = append(pieces, part.lines)
			line += len(part.lines)
		}
	}
	return conflictOutput{text: joinPieces(pieces, eol), regions: regions}
}

// sideChecked checks whether a choice includes a side.
func sideChecked(choice chunkChoice, side conflictSide) bool {
	switch choice {
	case "", chooseNeither:
		return false
	case chooseOurs, chooseTheirs:
		return string(choice) == string(side)
	}
	return true
}

// toggleChoice toggles a side's box: the second side checked goes after the first (the order of the clicks makes
// the order of "both"), and unchecking the last one takes neither.
func toggleChoice(choice chunkChoice, side conflictSide) chunkChoice {
	other := sideTheirs
	if side == sideTheirs {
		other = sideOurs
	}
	checked, otherChecked := sideChecked(choice, side), sideChecked(choice, other)
	switch {
	case checked && otherChecked:
		return chunkChoice(other)
	case checked:
		return chooseNeither
	case otherChecked && other == sideOurs:
		return chooseOursFirst
	case otherChecked:
		return chooseTheirsFirst
	}
	return chunkChoice(side)
}

// sideLines is a conflict's lines on one side.
func (s conflictSegment) sideLines(side conflictSide) []string {
	if side == sideOurs {
		return s.ours
	}
	return s.theirs
}

// buildPaneRows aligns the two versions with padding: both sides have as many rows (a chunk takes its taller
// side's, at least one), so that the panes scroll together.
func buildPaneRows(segments []conflictSegment, side conflictSide) []conflictPaneRow {
	var rows []conflictPaneRow
	lineNo := 1
	for _, seg := range segments {
		if seg.kind == segmentCommon {
			for _, l := range seg.lines {
				rows = append(rows, conflictPaneRow{kind: "common", text: stripEOL(l), lineNo: lineNo})
				lineNo++
			}
			continue
		}
		mine := seg.sideLines(side)
		height := max(len(seg.ours), len(seg.theirs), 1)
		for i := range height {
			first, last := i == 0, i == height-1
			if i < len(mine) {
				rows = append(rows, conflictPaneRow{kind: "chunk", chunk: seg.index, text: stripEOL(mine[i]), lineNo: lineNo, first: first, last: last})
				lineNo++
			} else {
				rows = append(rows, conflictPaneRow{kind: "filler", chunk: seg.index, first: first, last: last, empty: len(mine) == 0})
			}
		}
	}
	return rows
}

// chunkRowStarts locates the first pane row of each chunk.
func chunkRowStarts(segments []conflictSegment) []int {
	var starts []int
	row := 0
	for _, seg := range segments {
		if seg.kind == segmentCommon {
			row += len(seg.lines)
			continue
		}
		for len(starts) <= seg.index {
			starts = append(starts, 0)
		}
		starts[seg.index] = row
		row += max(len(seg.ours), len(seg.theirs), 1)
	}
	return starts
}

// sideText reconstructs one version of the file.
func sideText(segments []conflictSegment, side conflictSide, eol string) string {
	if eol == "" {
		eol = "\n"
	}
	var pieces [][]string
	for _, seg := range segments {
		if seg.kind == segmentCommon {
			pieces = append(pieces, seg.lines)
		} else {
			pieces = append(pieces, seg.sideLines(side))
		}
	}
	return joinPieces(pieces, eol)
}

// maxLineColumns measures the widest line of either side, a tab counting 4 columns.
func maxLineColumns(segments []conflictSegment) int {
	widest := 0
	measure := func(lines []string) {
		for _, l := range lines {
			cols := 0
			for _, r := range stripEOL(l) {
				if r == '\t' {
					cols += 4
				} else {
					cols++
				}
			}
			widest = max(widest, cols)
		}
	}
	for _, seg := range segments {
		if seg.kind == segmentCommon {
			measure(seg.lines)
		} else {
			measure(seg.ours)
			measure(seg.theirs)
		}
	}
	return widest
}

// needsChooser checks whether resolution requires a whole-file choice.
func needsChooser(kind shared.ConflictKind, binary bool) bool {
	return binary || kind != shared.ConflictBothModified && kind != shared.ConflictBothAdded
}

// sideExists reports whether the version contains the file.
func sideExists(kind shared.ConflictKind, side conflictSide) bool {
	switch kind {
	case shared.ConflictBothDeleted:
		return false
	case shared.ConflictDeletedByUs, shared.ConflictAddedByThem:
		return side == sideTheirs
	case shared.ConflictDeletedByThem, shared.ConflictAddedByUs:
		return side == sideOurs
	}
	return true
}

// describeSide describes a side's change.
func describeSide(kind shared.ConflictKind, side conflictSide) string {
	switch kind {
	case shared.ConflictBothModified:
		return "modified this file"
	case shared.ConflictBothAdded:
		return "added this file"
	case shared.ConflictBothDeleted:
		return "deleted this file"
	case shared.ConflictDeletedByUs, shared.ConflictDeletedByThem:
		if (kind == shared.ConflictDeletedByUs) == (side == sideOurs) {
			return "deleted this file"
		}
		return "modified this file"
	case shared.ConflictAddedByUs, shared.ConflictAddedByThem:
		if (kind == shared.ConflictAddedByUs) == (side == sideOurs) {
			return "added this file"
		}
		return "does not have this file"
	}
	return ""
}

// conflictKindLabel names a kind of conflict.
var conflictKindLabel = map[shared.ConflictKind]string{
	shared.ConflictBothModified:  "Both modified",
	shared.ConflictBothAdded:     "Both added",
	shared.ConflictBothDeleted:   "Both deleted",
	shared.ConflictAddedByUs:     "Added by A",
	shared.ConflictAddedByThem:   "Added by B",
	shared.ConflictDeletedByUs:   "Deleted by A",
	shared.ConflictDeletedByThem: "Deleted by B",
}

// detectEOL identifies the predominant line ending: "\r\n" when most terminated lines use it.
func detectEOL(text string) string {
	crlf, lf := 0, 0
	for i := 0; i < len(text); i++ {
		if text[i] != '\n' {
			continue
		}
		if i > 0 && text[i-1] == '\r' {
			crlf++
		} else {
			lf++
		}
	}
	if crlf > lf {
		return "\r\n"
	}
	return "\n"
}

// restoreLineEndings puts the file's line endings back on text edited in a field that uses "\n": a line that is
// also in reference (the file as it was read) gets the ending it had there, so that untouched lines of a mixed file
// keep theirs, and new or edited lines get eol. Lines still ending in "\r\n" are kept as they are.
func restoreLineEndings(text, reference, eol string) string {
	if eol == "\n" && !strings.Contains(reference, "\r\n") {
		return text // a pure LF file
	}
	type ends struct {
		list []string
		next int
	}
	known := map[string]*ends{}
	for _, line := range splitLines(reference) {
		if !strings.HasSuffix(line, "\n") {
			continue
		}
		end := "\n"
		if strings.HasSuffix(line, "\r\n") {
			end = "\r\n"
		}
		body := line[:len(line)-len(end)]
		if k, ok := known[body]; ok {
			k.list = append(k.list, end)
		} else {
			known[body] = &ends{list: []string{end}}
		}
	}
	var b strings.Builder
	for _, line := range splitLines(text) {
		if !strings.HasSuffix(line, "\n") || strings.HasSuffix(line, "\r\n") {
			b.WriteString(line)
			continue
		}
		body := line[:len(line)-1]
		b.WriteString(body)
		if k, ok := known[body]; ok && k.next < len(k.list) {
			b.WriteString(k.list[k.next])
			k.next++
		} else {
			b.WriteString(eol)
		}
	}
	return b.String()
}

// nextConflictPath is the file to open once current is resolved: the first one left after it in order, wrapping
// around; "" when none is left.
func nextConflictPath(order []string, current string, remaining []string) string {
	left := map[string]bool{}
	for _, p := range remaining {
		if p != current {
			left[p] = true
		}
	}
	if len(left) == 0 {
		return ""
	}
	if idx := slices.Index(order, current); idx >= 0 {
		for k := 1; k <= len(order); k++ {
			if p := order[(idx+k)%len(order)]; left[p] {
				return p
			}
		}
	}
	for _, p := range remaining {
		if left[p] {
			return p
		}
	}
	return ""
}
