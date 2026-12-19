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

// HunkLineNumber is the old and new line number of one line of a hunk (the TS inline { old; new }); nil on the side
// the line is not on.
type HunkLineNumber struct {
	Old *int `json:"old"`
	New *int `json:"new"`
}

// RemappedSelection is a selection re-expressed on a fresh diff (the TS inline result of remapSelection); Complete
// is false when some selected change no longer exists there.
type RemappedSelection struct {
	Selection []HunkSelection `json:"selection"`
	Complete  bool            `json:"complete"`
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
	// not ported
	return PatchApplyOptions{}
}

// SupportsPartialPatch reports whether some lines of this diff can be staged, unstaged or discarded alone.
func SupportsPartialPatch(diff FileDiff, mode PatchMode) bool {
	// not ported
	return false
}

// IsChange reports whether a diff line is an addition or a deletion.
func IsChange(line DiffLine) bool {
	// not ported
	return false
}

// HunkLineNumbers returns each line's number on the old and the new side (nil where it has none), from the header.
func HunkLineNumbers(hunk DiffHunk) []HunkLineNumber {
	// not ported
	return nil
}

// ChangeKey names a changed line by its type, number and content, to find it again in another diff of the file.
func ChangeKey(typ DiffLineType, lineNo *int, content string) string {
	// not ported
	return ""
}

// SelectedChangeKeys returns the keys of the changed lines a selection holds.
func SelectedChangeKeys(diff FileDiff, selection []HunkSelection) map[string]bool {
	// not ported
	return nil
}

// RemapSelection maps a selection made on one diff of a file (say with full context) onto another (the -U3 diff
// a patch is built from); Complete is false when a selected line is not in the other.
func RemapSelection(from FileDiff, selection []HunkSelection, to FileDiff) RemappedSelection {
	// not ported
	return RemappedSelection{}
}

// BuildPartialPatch builds the patch that stages, unstages or discards the selected lines only (a selection with
// nil LineIndexes takes its whole hunk); ok is false when nothing would change or the diff is not supported.
func BuildPartialPatch(diff FileDiff, selection []HunkSelection, mode PatchMode) (string, bool) {
	// not ported
	return "", false
}

// QuotePath quotes a path as git does in patches: C-style, in double quotes, when it holds a quote, a backslash or
// a control character.
func QuotePath(path string) string {
	// not ported
	return ""
}
