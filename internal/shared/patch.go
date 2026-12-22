package shared

// Partial patches for line / hunk level staging, unstaging and discarding (the same model as git gui / GitHub
// Desktop).
//
// Modes and the diff they are built from:
//   - stage: unstaged diff (index → worktree), applied with git apply --cached.
//   - unstage: staged diff (HEAD → index), applied with git apply --cached --reverse.
//   - discard: unstaged diff (index → worktree), applied with git apply --reverse.
//
// Selected +/- lines are the ones applied; a hunk entry without line indexes selects every change of that hunk.
// Forward (stage): unselected '+' lines are dropped and unselected '-' lines become context, so the old side (the
// index) is preserved exactly. Reverse (unstage, discard): unselected '+' lines become context and unselected '-'
// lines are dropped, so the new side (what the reverse apply matches against) is preserved exactly.

import (
	"fmt"
	"regexp"
	"strings"
)

// PatchMode is what a partial patch does.
type PatchMode string

// The partial patch modes.
const (
	PatchModeStage   PatchMode = "stage"   // PatchModeStage stages the selected changes.
	PatchModeUnstage PatchMode = "unstage" // PatchModeUnstage unstages the selected changes.
	PatchModeDiscard PatchMode = "discard" // PatchModeDiscard discards the selected changes.
)

// HunkSelection is the lines chosen in one hunk.
type HunkSelection struct {
	HunkIndex int `json:"hunkIndex"`
	// LineIndexes are indexes into the hunk's lines; context lines are ignored. nil (TS: omitted) selects the whole
	// hunk, while an empty non-nil slice selects nothing: no omitempty, so a nil slice is written as null, which the
	// TS side also reads as the whole hunk.
	LineIndexes []int `json:"lineIndexes"`
}

// PatchApplyOptions are the options of api.applyPatch matching a mode (the TS inline { cached?; reverse? }).
type PatchApplyOptions struct {
	Cached  bool `json:"cached,omitempty"`
	Reverse bool `json:"reverse,omitempty"`
}

// patchOutLine is one line of a partial patch being built (the TS private OutLine).
type patchOutLine struct {
	typ       DiffLineType
	content   string
	noNewline bool
}

// patchNoNewline is git's marker after a line without a trailing newline.
const patchNoNewline = "\\ No newline at end of file"

// patchCEscapes is how git C-quotes these characters in a path.
var patchCEscapes = map[rune]string{
	'\a': "\\a",
	'\b': "\\b",
	'\t': "\\t",
	'\n': "\\n",
	'\v': "\\v",
	'\f': "\\f",
	'\r': "\\r",
	'"':  "\\\"",
	'\\': "\\\\",
}

// PatchApplyOptionsOf returns how git apply takes a patch of this mode: --cached for the index, --reverse to undo.
func PatchApplyOptionsOf(mode PatchMode) PatchApplyOptions {
	switch mode {
	case PatchModeStage:
		return PatchApplyOptions{Cached: true}
	case PatchModeUnstage:
		return PatchApplyOptions{Cached: true, Reverse: true}
	}
	return PatchApplyOptions{Reverse: true}
}

// SupportsPartialPatch reports whether some lines of this diff can be staged, unstaged or discarded alone.
func SupportsPartialPatch(diff FileDiff, mode PatchMode) bool {
	if diff.Binary || diff.TooLarge || diff.EncodingLossy || len(diff.Hunks) == 0 {
		return false
	}
	switch diff.Status {
	case FileStatusModified, FileStatusRenamed:
		return true
	case FileStatusCopied:
		// A forward copy patch would be applied as a rename (removing the source).
		return mode != PatchModeStage
	}
	return false
}

// IsChange reports whether a diff line is an addition or a deletion.
func IsChange(line DiffLine) bool { return line.Type == DiffLineAdd || line.Type == DiffLineDel }

// normaliseSelection merges the selection's entries by hunk; a nil set is the whole hunk. Hunks out of range
// are left out.
func normaliseSelection(diff FileDiff, selection []HunkSelection) map[int]map[int]bool {
	out := map[int]map[int]bool{}
	for _, s := range selection {
		if s.HunkIndex < 0 || s.HunkIndex >= len(diff.Hunks) {
			continue
		}
		prev, seen := out[s.HunkIndex]
		switch {
		case s.LineIndexes == nil:
			out[s.HunkIndex] = nil
			continue
		case seen && prev == nil:
			continue
		case prev == nil:
			prev = map[int]bool{}
		}
		for _, i := range s.LineIndexes {
			prev[i] = true
		}
		out[s.HunkIndex] = prev
	}
	return out
}

// BuildPartialPatch builds the patch that stages, unstages or discards the selected lines only (a selection with
// nil LineIndexes takes its whole hunk); ok is false when nothing would change or the diff is not supported.
func BuildPartialPatch(diff FileDiff, selection []HunkSelection, mode PatchMode) (string, bool) {
	if !SupportsPartialPatch(diff, mode) {
		return "", false
	}
	chosen := normaliseSelection(diff, selection)
	if len(chosen) == 0 {
		return "", false
	}
	reverse := mode != PatchModeStage
	var body []string
	// The lines the target side gained over the anchor side in the hunks written so far. The anchor side is
	// the one kept exactly: the old one to stage, the new one otherwise.
	delta := 0
	for hunkIndex, hunk := range diff.Hunks {
		sel, ok := chosen[hunkIndex]
		if !ok {
			continue
		}
		var out []patchOutLine
		changes := 0
		for i, line := range hunk.Lines {
			content := line.Content
			// The backend strips the "\r" of CRLF lines and flags them: put it back byte for byte.
			if line.CRLF {
				content += "\r"
			}
			switch {
			case line.Type == DiffLineContext:
				out = append(out, patchOutLine{DiffLineContext, content, line.NoNewline})
			case sel == nil || sel[i]:
				out = append(out, patchOutLine{line.Type, content, line.NoNewline})
				changes++
			case reverse && line.Type == DiffLineAdd, !reverse && line.Type == DiffLineDel:
				// An unselected change stays on the anchor side, as context.
				out = append(out, patchOutLine{DiffLineContext, content, line.NoNewline})
			}
		}
		if changes == 0 {
			continue
		}
		lines := fixMissingNewlines(out)
		oldCount, newCount := 0, 0
		for _, l := range lines {
			if l.typ != DiffLineAdd {
				oldCount++
			}
			if l.typ != DiffLineDel {
				newCount++
			}
		}
		// The anchor side's lines before this hunk (an empty side's start is the line before, as unified diffs
		// write it).
		anchorStart, anchorOrig, anchorCount, targetCount := hunk.OldStart, hunk.OldLines, oldCount, newCount
		if reverse {
			anchorStart, anchorOrig, anchorCount, targetCount = hunk.NewStart, hunk.NewLines, newCount, oldCount
		}
		anchorBefore := anchorStart
		if anchorOrig > 0 {
			anchorBefore--
		}
		targetBefore := max(0, anchorBefore+delta)
		aStart, tStart := anchorBefore, targetBefore
		if anchorCount > 0 {
			aStart++
		}
		if targetCount > 0 {
			tStart++
		}
		delta += targetCount - anchorCount
		oldStart, newStart := aStart, tStart
		if reverse {
			oldStart, newStart = tStart, aStart
		}
		body = append(body, fmt.Sprintf("@@ -%d,%d +%d,%d @@%s", oldStart, oldCount, newStart, newCount, hunkSection(hunk.Header)))
		for _, l := range lines {
			mark := " "
			switch l.typ {
			case DiffLineAdd:
				mark = "+"
			case DiffLineDel:
				mark = "-"
			}
			body = append(body, mark+l.content)
			if l.noNewline {
				body = append(body, patchNoNewline)
			}
		}
	}
	if len(body) == 0 {
		return "", false
	}
	// Reverse-applying "a/old → b/new" would undo the rename or copy too: reverse patches name the new path only.
	newPath, oldPath := diff.Path, diff.Path
	if !reverse && diff.OldPath != "" {
		oldPath = diff.OldPath
	}
	header := []string{
		"diff --git " + QuotePath("a/"+oldPath) + " " + QuotePath("b/"+newPath),
		"--- " + QuotePath("a/"+oldPath) + tabIfSpace(oldPath),
		"+++ " + QuotePath("b/"+newPath) + tabIfSpace(newPath),
	}
	return strings.Join(append(header, body...), "\n") + "\n", true
}

// fixMissingNewlines gives a newline to a line without one that a partial selection left before other lines:
// only the last line of a side may lack it. A context line splits into '-' (as it was) and '+' (with its
// newline); a change only loses its marker.
func fixMissingNewlines(lines []patchOutLine) []patchOutLine {
	lastOld, lastNew := -1, -1
	for i, l := range lines {
		if l.typ != DiffLineAdd {
			lastOld = i
		}
		if l.typ != DiffLineDel {
			lastNew = i
		}
	}
	misplaced := false
	for i, l := range lines {
		if l.noNewline && ((l.typ != DiffLineAdd && i != lastOld) || (l.typ != DiffLineDel && i != lastNew)) {
			misplaced = true
		}
	}
	if !misplaced {
		return lines
	}
	var out []patchOutLine
	for i, l := range lines {
		switch {
		case !l.noNewline:
			out = append(out, l)
		case l.typ == DiffLineDel:
			out = append(out, patchOutLine{l.typ, l.content, i == lastOld})
		case l.typ == DiffLineAdd:
			out = append(out, patchOutLine{l.typ, l.content, i == lastNew})
		case i == lastOld && i == lastNew:
			out = append(out, l)
		default:
			out = append(out, patchOutLine{DiffLineDel, l.content, i == lastOld}, patchOutLine{DiffLineAdd, l.content, i == lastNew})
		}
	}
	return out
}

// hunkSectionPattern reads what follows the closing "@@" of a hunk's header, usually " funcName".
var hunkSectionPattern = regexp.MustCompile(`^@@ -\d+(?:,\d+)? \+\d+(?:,\d+)? @@(.*)$`)

func hunkSection(header string) string {
	if m := hunkSectionPattern.FindStringSubmatch(header); m != nil {
		return m[1]
	}
	return ""
}

// tabIfSpace is the TAB git writes after a name with spaces on --- and +++ lines (for GNU patch).
func tabIfSpace(path string) string {
	if strings.Contains(path, " ") {
		return "\t"
	}
	return ""
}

// QuotePath quotes a path as git does in patches: C-style, in double quotes, when it holds a quote, a backslash or
// a control character.
func QuotePath(path string) string {
	if !strings.ContainsFunc(path, func(r rune) bool { return r < 0x20 || r == 0x7f || r == '"' || r == '\\' }) {
		return path
	}
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range path {
		switch esc, ok := patchCEscapes[r]; {
		case ok:
			b.WriteString(esc)
		case r < 0x20 || r == 0x7f:
			fmt.Fprintf(&b, "\\%03o", r)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}
