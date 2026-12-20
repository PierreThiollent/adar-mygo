package main

import (
	"slices"
	"strings"
	"testing"
)

const simpleConflict = "a\n<<<<<<< HEAD\nours 1\nours 2\n=======\ntheirs 1\n>>>>>>> feature/x\nz\n"
const paneConflict = "c1\n<<<<<<< HEAD\no1\no2\no3\n=======\nt1\n>>>>>>> b\nc2\n<<<<<<< HEAD\n=======\nt2\n>>>>>>> b\n"

// firstConflict requires at least one complete conflict block.
func firstConflict(t *testing.T, segs []conflictSegment) conflictSegment {
	t.Helper()
	for _, s := range segs {
		if s.kind == segmentConflict {
			return s
		}
	}
	t.Fatal("missing conflict")
	return conflictSegment{}
}

// paneKinds projects row kinds in display order.
func paneKinds(rows []conflictPaneRow) []string {
	var kinds []string
	for _, r := range rows {
		kinds = append(kinds, r.kind)
	}
	return kinds
}

// paneNumbers represents filler lines by zero.
func paneNumbers(rows []conflictPaneRow) []int {
	var nums []int
	for _, r := range rows {
		nums = append(nums, r.lineNo)
	}
	return nums
}

// TestSplitLinesStripEol covers splitLines / stripEol.
func TestSplitLinesStripEol(t *testing.T) {
	t.Run("keeps terminators and handles a missing final newline", func(t *testing.T) {
		for _, tc := range []struct {
			input string
			want  []string
		}{{"", nil}, {"a", []string{"a"}}, {"a\n", []string{"a\n"}}, {"a\r\nb\nc", []string{"a\r\n", "b\n", "c"}}, {"\n\n", []string{"\n", "\n"}}} {
			if got := splitLines(tc.input); !slices.Equal(got, tc.want) {
				t.Errorf("splitLines(%q) = %q, want %q", tc.input, got, tc.want)
			}
		}
	})
	t.Run("strips LF and CRLF", func(t *testing.T) {
		eq(t, "stripEOL", stripEOL("x\r\n"), "x")
		eq(t, "stripEOL", stripEOL("x\n"), "x")
		eq(t, "stripEOL", stripEOL("x"), "x")
		eq(t, "stripEOL", stripEOL("x\r"), "x\r")
	})
}

// TestParseConflicts covers parseConflicts.
func TestParseConflicts(t *testing.T) {
	t.Run("parses a simple conflict with labels", func(t *testing.T) {
		segs := parseConflicts(simpleConflict)
		if len(segs) != 3 {
			t.Fatalf("segments: %v", segs)
		}
		eq(t, "before", segs[0], conflictSegment{kind: "common", lines: []string{"a\n"}})
		c := segs[1]
		eq(t, "conflict", c.kind == segmentConflict, true)
		eq(t, "index", c.index, 0)
		eq(t, "ours", c.ours, []string{"ours 1\n", "ours 2\n"})
		eq(t, "theirs", c.theirs, []string{"theirs 1\n"})
		eq(t, "base", c.base == nil, true)
		eq(t, "ours label", c.oursLabel, "HEAD")
		eq(t, "theirs label", c.theirsLabel, "feature/x")
		eq(t, "after", segs[2], conflictSegment{kind: "common", lines: []string{"z\n"}})
	})
	t.Run("returns a single common segment when there are no markers", func(t *testing.T) {
		eq(t, "plain", parseConflicts("x\ny\n"), []conflictSegment{{kind: "common", lines: []string{"x\n", "y\n"}}})
		eq(t, "empty", len(parseConflicts("")), 0)
	})
	t.Run("parses diff3 / zdiff3 base sections", func(t *testing.T) {
		input := strings.Join([]string{"<<<<<<< ours", "o", "||||||| merged common ancestors", "b1", "b2", "=======", "t", ">>>>>>> theirs", ""}, "\n")
		segs := parseConflicts(input)
		c := firstConflict(t, segs)
		eq(t, "ours", c.ours, []string{"o\n"})
		eq(t, "base", c.base, []string{"b1\n", "b2\n"})
		eq(t, "base label", c.baseLabel, "merged common ancestors")
		eq(t, "theirs", c.theirs, []string{"t\n"})
	})
	t.Run("preserves CRLF line endings in every section", func(t *testing.T) {
		input := "a\r\n<<<<<<< HEAD\r\no\r\n=======\r\nt\r\n>>>>>>> b\r\nz\r\n"
		segs := parseConflicts(input)
		c := firstConflict(t, segs)
		eq(t, "ours", c.ours, []string{"o\r\n"})
		eq(t, "theirs", c.theirs, []string{"t\r\n"})
		eq(t, "ours label", c.oursLabel, "HEAD")
		eq(t, "theirs label", c.theirsLabel, "b")
		eq(t, "resolved", buildOutput(segs, []chunkChoice{"ours"}, "\n"), "a\r\no\r\nz\r\n")
		eq(t, "raw", buildOutput(segs, []chunkChoice{""}, "\n"), input)
	})
	t.Run("only recognises markers at the start of a line and with exactly 7 chars", func(t *testing.T) {
		input := strings.Join([]string{" <<<<<<< not a marker", "<<<<<<<< eight", "x <<<<<<< y", "========", ""}, "\n")
		segs := parseConflicts(input)
		eq(t, "count", countConflicts(segs), 0)
		eq(t, "segments", len(segs), 1)
	})
	t.Run("accepts markers without labels", func(t *testing.T) {
		c := firstConflict(t, parseConflicts("<<<<<<<\no\n=======\nt\n>>>>>>>\n"))
		eq(t, "ours label", c.oursLabel, "")
		eq(t, "theirs label", c.theirsLabel, "")
		eq(t, "ours", c.ours, []string{"o\n"})
	})
	t.Run("treats unterminated markers as text", func(t *testing.T) {
		input := "a\n<<<<<<< HEAD\no\n=======\nt\n"
		segs := parseConflicts(input)
		eq(t, "count", countConflicts(segs), 0)
		eq(t, "text", segs, []conflictSegment{{kind: "common", lines: splitLines(input)}})
		eq(t, "raw", buildOutput(segs, nil, "\n"), input)
	})
	t.Run("treats an end marker without separator as text", func(t *testing.T) {
		input := "<<<<<<< HEAD\no\n>>>>>>> x\nafter\n"
		segs := parseConflicts(input)
		eq(t, "count", countConflicts(segs), 0)
		eq(t, "raw", buildOutput(segs, nil, "\n"), input)
	})
	t.Run("recovers when a new block starts before the previous one is closed", func(t *testing.T) {
		input := "<<<<<<< A\nbroken\n<<<<<<< HEAD\no\n=======\nt\n>>>>>>> b\n"
		segs := parseConflicts(input)
		eq(t, "count", countConflicts(segs), 1)
		if len(segs) == 0 {
			t.Fatal("missing common text")
		}
		eq(t, "broken", segs[0], conflictSegment{kind: "common", lines: []string{"<<<<<<< A\n", "broken\n"}})
		eq(t, "resolved", buildOutput(segs, []chunkChoice{"theirs"}, "\n"), "<<<<<<< A\nbroken\nt\n")
	})
	t.Run("parses multiple and adjacent chunks", func(t *testing.T) {
		input := strings.Join([]string{"top", "<<<<<<< HEAD", "o1", "=======", "t1", ">>>>>>> b", "<<<<<<< HEAD", "o2", "=======", "t2", ">>>>>>> b", "mid", "<<<<<<< HEAD", "=======", "t3", ">>>>>>> b", ""}, "\n")
		segs := parseConflicts(input)
		var indexes []int
		var kinds []segmentKind
		var conflicts []conflictSegment
		for _, s := range segs {
			kinds = append(kinds, s.kind)
			if s.kind == segmentConflict {
				indexes = append(indexes, s.index)
				conflicts = append(conflicts, s)
			}
		}
		eq(t, "indexes", indexes, []int{0, 1, 2})
		eq(t, "kinds", kinds, []segmentKind{"common", "conflict", "conflict", "common", "conflict"})
		if len(conflicts) < 3 {
			t.Error("missing third chunk")
		} else {
			eq(t, "ours", len(conflicts[2].ours), 0)
			eq(t, "theirs", conflicts[2].theirs, []string{"t3\n"})
		}
		eq(t, "output", buildOutput(segs, []chunkChoice{"ours", "theirs", "both-ours-first"}, "\n"), "top\no1\nt2\nmid\nt3\n")
	})
	t.Run("keeps a missing trailing newline after the last common line", func(t *testing.T) {
		input := "<<<<<<< HEAD\no\n=======\nt\n>>>>>>> b\nend"
		segs := parseConflicts(input)
		eq(t, "output", buildOutput(segs, []chunkChoice{"ours"}, "\n"), "o\nend")
	})
	t.Run("handles a separator line with trailing whitespace", func(t *testing.T) {
		c := firstConflict(t, parseConflicts("<<<<<<< HEAD\no\n=======  \nt\n>>>>>>> b\n"))
		eq(t, "theirs", c.theirs, []string{"t\n"})
	})
}

// TestBuildOutput covers buildOutput.
func TestBuildOutput(t *testing.T) {
	t.Run("builds every choice", func(t *testing.T) {
		segs := parseConflicts(simpleConflict)
		eq(t, "ours", buildOutput(segs, []chunkChoice{"ours"}, "\n"), "a\nours 1\nours 2\nz\n")
		eq(t, "theirs", buildOutput(segs, []chunkChoice{"theirs"}, "\n"), "a\ntheirs 1\nz\n")
		eq(t, "both-ours-first", buildOutput(segs, []chunkChoice{"both-ours-first"}, "\n"), "a\nours 1\nours 2\ntheirs 1\nz\n")
		eq(t, "both-theirs-first", buildOutput(segs, []chunkChoice{"both-theirs-first"}, "\n"), "a\ntheirs 1\nours 1\nours 2\nz\n")
		eq(t, "none", buildOutput(segs, []chunkChoice{"none"}, "\n"), "a\nz\n")
	})
	t.Run("reproduces unresolved chunks verbatim (markers included)", func(t *testing.T) {
		segs := parseConflicts(simpleConflict)
		eq(t, "absent", buildOutput(segs, nil, "\n"), simpleConflict)
		eq(t, "null", buildOutput(segs, []chunkChoice{""}, "\n"), simpleConflict)
	})
	t.Run("reports the output regions of every chunk", func(t *testing.T) {
		segs := parseConflicts(simpleConflict)
		eq(t, "both", buildOutputWithRegions(segs, []chunkChoice{"both-theirs-first"}, "\n").regions, []outputRegion{{0, "theirs", 1, 1}, {0, "ours", 2, 2}})
		eq(t, "unresolved", buildOutputWithRegions(segs, nil, "\n").regions, []outputRegion{{0, "unresolved", 1, 6}})
		eq(t, "none", buildOutputWithRegions(segs, []chunkChoice{"none"}, "\n").regions, []outputRegion{{0, "none", 1, 0}})
	})
	t.Run("does not glue a non-terminated line to the next piece", func(t *testing.T) {
		custom := []conflictSegment{{kind: "common", lines: []string{"a"}}, {kind: "conflict", ours: []string{"o\n"}, theirs: []string{}, raw: []string{}}}
		eq(t, "default", buildOutput(custom, []chunkChoice{"ours"}, "\n"), "a\no\n")
		eq(t, "CRLF", buildOutput(custom, []chunkChoice{"ours"}, "\r\n"), "a\r\no\n")
	})
	t.Run("counts unresolved chunks", func(t *testing.T) {
		many := parseConflicts(simpleConflict + simpleConflict)
		eq(t, "count", countConflicts(many), 2)
		eq(t, "all", countUnresolved(many, nil), 2)
		eq(t, "one", countUnresolved(many, []chunkChoice{"ours"}), 1)
		eq(t, "none", countUnresolved(many, []chunkChoice{"none", "theirs"}), 0)
	})
}

// TestHasConflictMarkers covers hasConflictMarkers.
func TestHasConflictMarkers(t *testing.T) {
	t.Run("detects blocks and stray markers", func(t *testing.T) {
		eq(t, "hasConflictMarkers", hasConflictMarkers(simpleConflict), true)
		eq(t, "hasConflictMarkers", hasConflictMarkers("a\n<<<<<<< HEAD\nb\n"), true)
		eq(t, "hasConflictMarkers", hasConflictMarkers("a\n>>>>>>> x\r\n"), true)
		eq(t, "hasConflictMarkers", hasConflictMarkers("Title\n=======\n"), false)
		eq(t, "hasConflictMarkers", hasConflictMarkers("a <<<<<<< b\n"), false)
		eq(t, "hasConflictMarkers", hasConflictMarkers("<<<<<<<<\n"), false)
		eq(t, "hasConflictMarkers", hasConflictMarkers(""), false)
	})
}

// TestCheckboxChoices covers checkbox choices.
func TestCheckboxChoices(t *testing.T) {
	t.Run("reports checked sides", func(t *testing.T) {
		eq(t, "sideChecked", sideChecked("", "ours"), false)
		eq(t, "sideChecked", sideChecked("none", "theirs"), false)
		eq(t, "sideChecked", sideChecked("ours", "ours"), true)
		eq(t, "sideChecked", sideChecked("ours", "theirs"), false)
		eq(t, "sideChecked", sideChecked("both-theirs-first", "ours"), true)
		eq(t, "sideChecked", sideChecked("both-ours-first", "theirs"), true)
	})
	t.Run("toggles in click order", func(t *testing.T) {
		eq(t, "toggleChoice", toggleChoice("", "ours"), chunkChoice("ours"))
		eq(t, "toggleChoice", toggleChoice("", "theirs"), chunkChoice("theirs"))
		eq(t, "toggleChoice", toggleChoice("none", "theirs"), chunkChoice("theirs"))
		eq(t, "toggleChoice", toggleChoice("ours", "theirs"), chunkChoice("both-ours-first"))
		eq(t, "toggleChoice", toggleChoice("theirs", "ours"), chunkChoice("both-theirs-first"))
		eq(t, "toggleChoice", toggleChoice("ours", "ours"), chunkChoice("none"))
		eq(t, "toggleChoice", toggleChoice("both-ours-first", "ours"), chunkChoice("theirs"))
		eq(t, "toggleChoice", toggleChoice("both-ours-first", "theirs"), chunkChoice("ours"))
		eq(t, "toggleChoice", toggleChoice("both-theirs-first", "theirs"), chunkChoice("ours"))
	})
}

// TestPaneRows covers pane rows.
func TestPaneRows(t *testing.T) {
	t.Run("pads chunks so both sides have the same number of rows", func(t *testing.T) {
		segs := parseConflicts(paneConflict)
		a, b := buildPaneRows(segs, "ours"), buildPaneRows(segs, "theirs")
		eq(t, "equal", len(a), len(b))
		eq(t, "total", len(a), 6)
		eq(t, "ours", paneKinds(a), []string{"common", "chunk", "chunk", "chunk", "common", "filler"})
		eq(t, "theirs", paneKinds(b), []string{"common", "chunk", "filler", "filler", "common", "chunk"})
	})
	t.Run("numbers lines per side and marks first/last/empty rows", func(t *testing.T) {
		segs := parseConflicts(paneConflict)
		a, b := buildPaneRows(segs, "ours"), buildPaneRows(segs, "theirs")
		eq(t, "ours", paneNumbers(a), []int{1, 2, 3, 4, 5, 0})
		eq(t, "theirs", paneNumbers(b), []int{1, 2, 0, 0, 3, 4})
		if len(a) < 6 || len(b) < 3 {
			t.Fatal("missing rows")
		}
		eq(t, "empty", a[5], conflictPaneRow{kind: "filler", chunk: 1, first: true, last: true, empty: true})
		eq(t, "padding", b[2], conflictPaneRow{kind: "filler"})
		r := a[1]
		eq(t, "chunk", r.kind == "chunk" && r.chunk == 0 && r.text == "o1" && r.first && !r.last, true)
	})
	t.Run("computes chunk start rows", func(t *testing.T) {
		eq(t, "starts", chunkRowStarts(parseConflicts(paneConflict)), []int{1, 5})
	})
	t.Run("reconstructs side texts", func(t *testing.T) {
		segs := parseConflicts(paneConflict)
		eq(t, "ours", sideText(segs, "ours", "\n"), "c1\no1\no2\no3\nc2\n")
		eq(t, "theirs", sideText(segs, "theirs", "\n"), "c1\nt1\nc2\nt2\n")
	})
	t.Run("measures the longest line with tabs as 4 columns", func(t *testing.T) {
		eq(t, "maxLineColumns", maxLineColumns(parseConflicts("ab\n\tx\n")), 5)
		eq(t, "maxLineColumns", maxLineColumns(parseConflicts("<<<<<<< a\nlonger line\n=======\nb\n>>>>>>> b\n")), 11)
	})
}

// TestConflictKinds covers conflict kinds.
func TestConflictKinds(t *testing.T) {
	t.Run("knows which kinds need the chooser", func(t *testing.T) {
		eq(t, "needsChooser", needsChooser("both-modified", false), false)
		eq(t, "needsChooser", needsChooser("both-added", false), false)
		eq(t, "needsChooser", needsChooser("both-modified", true), true)
		eq(t, "needsChooser", needsChooser("deleted-by-us", false), true)
		eq(t, "needsChooser", needsChooser("both-deleted", false), true)
	})
	t.Run("knows which sides still have the file", func(t *testing.T) {
		eq(t, "sideExists", sideExists("deleted-by-us", "ours"), false)
		eq(t, "sideExists", sideExists("deleted-by-us", "theirs"), true)
		eq(t, "sideExists", sideExists("deleted-by-them", "theirs"), false)
		eq(t, "sideExists", sideExists("added-by-us", "theirs"), false)
		eq(t, "sideExists", sideExists("added-by-them", "theirs"), true)
		eq(t, "sideExists", sideExists("both-deleted", "ours"), false)
		eq(t, "sideExists", sideExists("both-modified", "ours"), true)
	})
	t.Run("describes what each side did", func(t *testing.T) {
		eq(t, "describeSide", describeSide("deleted-by-them", "ours"), "modified this file")
		eq(t, "describeSide", describeSide("deleted-by-them", "theirs"), "deleted this file")
		eq(t, "describeSide", describeSide("added-by-us", "theirs"), "does not have this file")
	})
}

// TestDetectEol covers detectEol.
func TestDetectEol(t *testing.T) {
	t.Run("picks the dominant line ending", func(t *testing.T) {
		eq(t, "detectEOL", detectEOL("a\r\nb\r\nc\n"), "\r\n")
		eq(t, "detectEOL", detectEOL("a\nb\n"), "\n")
		eq(t, "detectEOL", detectEOL(""), "\n")
	})
}

// TestRestoreLineEndings covers restoreLineEndings.
func TestRestoreLineEndings(t *testing.T) {
	t.Run("puts CRLF back on a CRLF file edited in the textarea (whose value is LF-only)", func(t *testing.T) {
		const file = "one\r\n<<<<<<< HEAD\r\nmine\r\n=======\r\ntheirs\r\n>>>>>>> b\r\nlast\r\n"
		const edited = "one\nmine!\nlast\n"
		eq(t, "restoreLineEndings", restoreLineEndings(edited, file, "\r\n"), "one\r\nmine!\r\nlast\r\n")
		eq(t, "restoreLineEndings", restoreLineEndings("a\nb", file, "\r\n"), "a\r\nb")
	})
	t.Run("keeps the original terminator of untouched lines in a mixed file; new lines get the dominant one", func(t *testing.T) {
		const file = "a\r\nb\nc\r\nd\r\n"
		eq(t, "restoreLineEndings", restoreLineEndings("a\nb\nnew\nc\nd\n", file, "\r\n"), "a\r\nb\nnew\r\nc\r\nd\r\n")
		eq(t, "restoreLineEndings", restoreLineEndings("x\ny\nz\n", "x\ny\r\nz\n", "\n"), "x\ny\r\nz\n")
	})
	t.Run("leaves LF files and lines that still carry CRLF alone", func(t *testing.T) {
		eq(t, "restoreLineEndings", restoreLineEndings("a\nb\n", "a\nb\n", "\n"), "a\nb\n")
		eq(t, "restoreLineEndings", restoreLineEndings("a\r\nb\r\n", "a\r\nb\r\n", "\r\n"), "a\r\nb\r\n")
		eq(t, "restoreLineEndings", restoreLineEndings("", "a\r\n", "\r\n"), "")
	})
}

// TestNextConflictPath covers nextConflictPath.
func TestNextConflictPath(t *testing.T) {
	t.Run("picks the next remaining file after the current one, wrapping around", func(t *testing.T) {
		eq(t, "nextConflictPath", nextConflictPath([]string{"a", "b", "c"}, "b", []string{"a", "c"}), "c")
		eq(t, "nextConflictPath", nextConflictPath([]string{"a", "b", "c"}, "c", []string{"a", "b"}), "a")
		eq(t, "nextConflictPath", nextConflictPath([]string{"a", "b", "c"}, "a", []string{"c"}), "c")
	})
	t.Run("handles unknown current files and new entries", func(t *testing.T) {
		eq(t, "nextConflictPath", nextConflictPath([]string{"a"}, "x", []string{"d", "a"}), "d")
		eq(t, "nextConflictPath", nextConflictPath([]string{"a", "b"}, "b", []string{"b"}), "")
		eq(t, "nextConflictPath", nextConflictPath([]string{}, "b", []string{}), "")
	})
}
