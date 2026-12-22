package shared

import (
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// ── Fixture helpers (hand-written diffs, independent of the backend parser) ──

var patchHeader = regexp.MustCompile(`^@@ -(\d+)(?:,(\d+))? \+(\d+)(?:,(\d+))? @@`)

// patchHunk makes a hunk from a header and rows prefixed with ' ', '+', '-'; a "\" row marks the previous line as
// lacking a newline. Like the backend parser, a trailing "\r" is removed from the content and recorded as CRLF.
func patchHunk(header string, rows ...string) DiffHunk {
	m := patchHeader.FindStringSubmatch(header)
	if m == nil {
		panic("bad header " + header)
	}
	num := func(s string, def int) int {
		if s == "" {
			return def
		}
		n, _ := strconv.Atoi(s)
		return n
	}
	oldStart, oldLines, newStart, newLines := num(m[1], 0), num(m[2], 1), num(m[3], 0), num(m[4], 1)
	o, n := oldStart, newStart
	if oldLines == 0 {
		o++
	}
	if newLines == 0 {
		n++
	}
	at := func(v *int) *int { x := *v; *v++; return &x }
	var lines []DiffLine
	for _, row := range rows {
		if row == "\\" {
			lines[len(lines)-1].NoNewline = true
			continue
		}
		content, crlf := strings.CutSuffix(row[1:], "\r")
		l := DiffLine{Content: content, CRLF: crlf}
		if row[0] == '+' {
			l.Type, l.NewLine = DiffLineAdd, at(&n)
		} else if row[0] == '-' {
			l.Type, l.OldLine = DiffLineDel, at(&o)
		} else {
			l.Type, l.OldLine, l.NewLine = DiffLineContext, at(&o), at(&n)
		}
		lines = append(lines, l)
	}
	return DiffHunk{Header: header, OldStart: oldStart, OldLines: oldLines, NewStart: newStart, NewLines: newLines, Lines: lines}
}

func patchFile(path string, hunks ...DiffHunk) FileDiff {
	d := FileDiff{Path: path, Status: FileStatusModified, Hunks: hunks}
	for _, hk := range hunks {
		for _, l := range hk.Lines {
			if l.Type == DiffLineAdd {
				d.Additions++
			} else if l.Type == DiffLineDel {
				d.Deletions++
			}
		}
	}
	return d
}

func patchSel(hunk int, lines ...int) HunkSelection {
	if lines == nil {
		lines = []int{}
	}
	return HunkSelection{HunkIndex: hunk, LineIndexes: lines}
}

// patchWhole selects a whole hunk.
func patchWhole(hunk int) HunkSelection { return HunkSelection{HunkIndex: hunk} }

func patchBody(t *testing.T, p string, ok bool) string {
	t.Helper()
	if !ok {
		t.Fatal("no patch")
	}
	lines := strings.Split(p, "\n")
	for i, l := range lines {
		if strings.HasPrefix(l, "@@") {
			return strings.Join(lines[i:], "\n")
		}
	}
	return ""
}

// patchWant is the patch body expected, its lines joined, ending with a newline.
func patchWant(lines ...string) string { return strings.Join(lines, "\n") + "\n" }

func patchExpect(t *testing.T, diff FileDiff, sel []HunkSelection, mode PatchMode, want ...string) {
	t.Helper()
	p, ok := BuildPartialPatch(diff, sel, mode)
	if got := patchBody(t, p, ok); got != patchWant(want...) {
		t.Errorf("%s %v:\ngot  %q\nwant %q", mode, sel, got, patchWant(want...))
	}
}

func patchSels(s ...HunkSelection) []HunkSelection { return s }

// ── String-level tests ──────────────────────────────────────────────────────

func TestBuildPartialPatchStrings(t *testing.T) {
	simple := patchFile("a.txt", patchHunk("@@ -1,3 +1,3 @@", " a", "-b", "+B", " c"))

	t.Run("stages a single added line: the unselected deletion becomes context", func(t *testing.T) {
		p, ok := BuildPartialPatch(simple, patchSels(patchSel(0, 2)), PatchModeStage)
		if want := patchWant("diff --git a/a.txt b/a.txt", "--- a/a.txt", "+++ b/a.txt", "@@ -1,3 +1,4 @@", " a", " b", "+B", " c"); !ok || p != want {
			t.Errorf("got %q, %v; want %q", p, ok, want)
		}
	})

	t.Run("stages a single deleted line: the unselected addition is dropped", func(t *testing.T) {
		patchExpect(t, simple, patchSels(patchSel(0, 1)), PatchModeStage, "@@ -1,3 +1,2 @@", " a", "-b", " c")
	})

	t.Run("unstages / discards with reverse semantics: unselected additions become context", func(t *testing.T) {
		for _, mode := range []PatchMode{PatchModeUnstage, PatchModeDiscard} {
			patchExpect(t, simple, patchSels(patchSel(0, 1)), mode, "@@ -1,4 +1,3 @@", " a", "-b", " B", " c")
			patchExpect(t, simple, patchSels(patchSel(0, 2)), mode, "@@ -1,2 +1,3 @@", " a", "+B", " c")
		}
	})

	t.Run("a whole-hunk selection reproduces the hunk", func(t *testing.T) {
		patchExpect(t, simple, patchSels(patchWhole(0)), PatchModeStage, "@@ -1,3 +1,3 @@", " a", "-b", "+B", " c")
	})

	t.Run("returns null when nothing (or only context) is selected, or the selection is out of range", func(t *testing.T) {
		for _, c := range []struct {
			sel  []HunkSelection
			mode PatchMode
		}{
			{nil, PatchModeStage},
			{patchSels(patchSel(0)), PatchModeStage},
			{patchSels(patchSel(0, 0, 3)), PatchModeUnstage},
			{patchSels(patchWhole(5)), PatchModeStage},
		} {
			if p, ok := BuildPartialPatch(simple, c.sel, c.mode); ok {
				t.Errorf("%v: got %q, want none", c.sel, p)
			}
		}
	})

	multi := patchFile("m.txt",
		patchHunk("@@ -1,3 +1,5 @@ first", " a", "+x", "+y", " b", " c"),
		patchHunk("@@ -10,4 +12,3 @@ second", " j", "-k", " l", " m"),
		patchHunk("@@ -20,3 +21,3 @@ third", " t", "-u", "+U", " v"),
		patchHunk("@@ -30,3 +31,4 @@ fourth", " D", "+E", " F", " G"),
	)

	t.Run("recomputes new starts for later hunks when staging (old side preserved)", func(t *testing.T) {
		sel := patchSels(
			patchSel(0, 1), // +x only (y dropped) → delta +1
			patchWhole(1),  // -k → delta 0
			// hunk 2 has nothing selected → dropped
			patchSel(3, 1),
		)
		patchExpect(t, multi, sel, PatchModeStage,
			"@@ -1,3 +1,4 @@ first", " a", "+x", " b", " c",
			"@@ -10,4 +11,3 @@ second", " j", "-k", " l", " m",
			"@@ -30,3 +30,4 @@ fourth", " D", "+E", " F", " G")
	})

	t.Run("recomputes old starts for later hunks with reverse modes (new side preserved)", func(t *testing.T) {
		sel := patchSels(
			patchSel(0, 2), // +y only: x stays as context → old count 4
			patchSel(2, 1), // -u only: U context
			patchWhole(3),
		)
		patchExpect(t, multi, sel, PatchModeUnstage,
			"@@ -1,4 +1,5 @@ first", " a", " x", "+y", " b", " c",
			// hunk 1 dropped: old side equals new side there.
			"@@ -20,4 +21,3 @@ third", " t", "-u", " U", " v",
			"@@ -31,3 +31,4 @@ fourth", " D", "+E", " F", " G")
	})

	t.Run("merges duplicate selection entries for the same hunk", func(t *testing.T) {
		a, _ := BuildPartialPatch(multi, patchSels(patchSel(0, 1), patchSel(0, 2)), PatchModeStage)
		whole, _ := BuildPartialPatch(multi, patchSels(patchWhole(0)), PatchModeStage)
		b, _ := BuildPartialPatch(multi, patchSels(patchSel(0, 1), patchWhole(0)), PatchModeStage)
		if a == "" || a != whole || b != a {
			t.Errorf("a %q\nwhole %q\nb %q", a, whole, b)
		}
	})

	t.Run("handles insertion hunks with an empty old side", func(t *testing.T) {
		d := patchFile("e.txt", patchHunk("@@ -0,0 +1,2 @@", "+one", "+two"), patchHunk("@@ -5,2 +7,3 @@", " x", "+y", " z"))
		patchExpect(t, d, patchSels(patchSel(0, 0), patchWhole(1)), PatchModeStage, "@@ -0,0 +1,1 @@", "+one", "@@ -5,2 +6,3 @@", " x", "+y", " z")
		// Reverse: dropping a whole-deletion hunk side.
		del := patchFile("e.txt", patchHunk("@@ -1,2 +0,0 @@", "-one", "-two"), patchHunk("@@ -9,2 +7,3 @@", " x", "+y", " z"))
		patchExpect(t, del, patchSels(patchSel(0, 1), patchWhole(1)), PatchModeDiscard, "@@ -1,1 +0,0 @@", "-two", "@@ -8,2 +7,3 @@", " x", "+y", " z")
	})

	const noNL = "\\ No newline at end of file"

	t.Run("no newline at end of file", func(t *testing.T) {
		// old "a\nb\nc" (no newline) → new "a\nB\nc\n"
		oldLacks := patchFile("n.txt", patchHunk("@@ -1,3 +1,3 @@", " a", "-b", "-c", "\\", "+B", "+c"))

		t.Run("keeps the marker on the old side when the last line stays last", func(t *testing.T) {
			patchExpect(t, oldLacks, patchSels(patchSel(0, 2, 4)), PatchModeStage, "@@ -1,3 +1,3 @@", " a", " b", "-c", noNL, "+c")
		})
		t.Run("splits a context line that lacks a newline when lines are appended after it", func(t *testing.T) {
			patchExpect(t, oldLacks, patchSels(patchSel(0, 3)), PatchModeStage, "@@ -1,3 +1,4 @@", " a", " b", "-c", noNL, "+c", "+B")
		})
		t.Run("drops the marker of a removed line that is no longer last (reverse)", func(t *testing.T) {
			// Discarding "-c/+c" while keeping +B: c must keep a newline because B follows it.
			patchExpect(t, oldLacks, patchSels(patchSel(0, 2, 4)), PatchModeDiscard, "@@ -1,3 +1,3 @@", " a", "-c", " B", "+c")
		})

		// old "a\nb\n" → new "a\nb\nc" (no newline)
		newLacks := patchFile("n.txt", patchHunk("@@ -1,2 +1,3 @@", " a", " b", "+c", "\\"))
		t.Run("keeps the marker on an added last line", func(t *testing.T) {
			for _, mode := range []PatchMode{PatchModeStage, PatchModeDiscard} {
				patchExpect(t, newLacks, patchSels(patchWhole(0)), mode, "@@ -1,2 +1,3 @@", " a", " b", "+c", noNL)
			}
		})

		// both sides lack a newline and the last line changes: "p\nq" → "p\nr"
		both := patchFile("n.txt", patchHunk("@@ -1,2 +1,2 @@", " p", "-q", "\\", "+r", "\\"))
		t.Run("handles both sides lacking a newline", func(t *testing.T) {
			patchExpect(t, both, patchSels(patchSel(0, 2)), PatchModeStage, "@@ -1,2 +1,3 @@", " p", "-q", noNL, "+q", "+r", noNL)
			patchExpect(t, both, patchSels(patchSel(0, 1)), PatchModeStage, "@@ -1,2 +1,1 @@", " p", "-q", noNL)
			patchExpect(t, both, patchSels(patchSel(0, 1)), PatchModeUnstage, "@@ -1,3 +1,2 @@", " p", "-q", " r", noNL)
		})

		t.Run("keeps the marker after an unchanged last context line", func(t *testing.T) {
			ctx := patchFile("n.txt", patchHunk("@@ -1,3 +1,3 @@", " 1", "-2", "+TWO", " 3", "\\"))
			patchExpect(t, ctx, patchSels(patchSel(0, 2)), PatchModeStage, "@@ -1,3 +1,4 @@", " 1", " 2", "+TWO", " 3", noNL)
		})
	})

	t.Run("CRLF line endings", func(t *testing.T) {
		// The parser strips "\r" from content and flags the line; patches must put it back byte for byte.
		crlf := patchFile("w.txt", patchHunk("@@ -1,3 +1,3 @@", " a\r", "-b\r", "+B\r", " c\r"))

		t.Run(`re-adds "\r" to context, selected and unselected lines`, func(t *testing.T) {
			patchExpect(t, crlf, patchSels(patchSel(0, 2)), PatchModeStage, "@@ -1,3 +1,4 @@", " a\r", " b\r", "+B\r", " c\r")
			patchExpect(t, crlf, patchSels(patchSel(0, 1)), PatchModeDiscard, "@@ -1,4 +1,3 @@", " a\r", "-b\r", " B\r", " c\r")
		})

		t.Run("keeps mixed endings per line (a line-ending-only change)", func(t *testing.T) {
			// "b\r\n" → "b\n": same content, only the flag differs.
			mixed := patchFile("m.txt", patchHunk("@@ -1,3 +1,3 @@", " a", "-b\r", "+b", " c\r"))
			patchExpect(t, mixed, patchSels(patchWhole(0)), PatchModeStage, "@@ -1,3 +1,3 @@", " a", "-b\r", "+b", " c\r")
			patchExpect(t, mixed, patchSels(patchSel(0, 2)), PatchModeStage, "@@ -1,3 +1,4 @@", " a", " b\r", "+b", " c\r")
		})

		t.Run("handles a CRLF last line without a final newline", func(t *testing.T) {
			last := patchFile("n.txt", patchHunk("@@ -1,2 +1,2 @@", " x\r", "-y\r", "\\", "+Y\r", "\\"))
			patchExpect(t, last, patchSels(patchSel(0, 2)), PatchModeStage, "@@ -1,2 +1,3 @@", " x\r", "-y\r", noNL, "+y\r", "+Y\r", noNL)
		})
	})

	head := func(t *testing.T, d FileDiff, mode PatchMode, n int) []string {
		t.Helper()
		p, ok := BuildPartialPatch(d, patchSels(patchWhole(0)), mode)
		if !ok {
			t.Fatalf("no %s patch", mode)
		}
		return strings.SplitN(p, "\n", n+1)[:n]
	}

	t.Run("keeps old/new paths for a staged rename, but targets the new path when reversing", func(t *testing.T) {
		d := patchFile("dir/new.txt", patchHunk("@@ -1,3 +1,3 @@", " a", "-b", "+B", " c"))
		d.Status, d.OldPath = FileStatusRenamed, "dir/old.txt"
		if got, want := head(t, d, PatchModeStage, 3), []string{"diff --git a/dir/old.txt b/dir/new.txt", "--- a/dir/old.txt", "+++ b/dir/new.txt"}; !reflect.DeepEqual(got, want) {
			t.Errorf("stage: %q", got)
		}
		if got, want := head(t, d, PatchModeUnstage, 3), []string{"diff --git a/dir/new.txt b/dir/new.txt", "--- a/dir/new.txt", "+++ b/dir/new.txt"}; !reflect.DeepEqual(got, want) {
			t.Errorf("unstage: %q", got)
		}
	})

	t.Run("C-quotes special paths and appends a tab after names with spaces", func(t *testing.T) {
		for in, want := range map[string]string{
			"plain/file.txt":  "plain/file.txt",
			"a/tab\there":     `"a/tab\there"`,
			"a/q\"uote\\back": `"a/q\"uote\\back"`,
			"a/nl\nx\x01":     `"a/nl\nx\001"`,
			"a/ünï cødé":      "a/ünï cødé",
		} {
			if got := QuotePath(in); got != want {
				t.Errorf("QuotePath(%q) = %s, want %s", in, got, want)
			}
		}
		spaced := patchFile("my file.txt", patchHunk("@@ -1,1 +1,1 @@", "-a", "+b"))
		if got, want := head(t, spaced, PatchModeStage, 3), []string{"diff --git a/my file.txt b/my file.txt", "--- a/my file.txt\t", "+++ b/my file.txt\t"}; !reflect.DeepEqual(got, want) {
			t.Errorf("spaces: %q", got)
		}
		quoted := patchFile("we\"ird", patchHunk("@@ -1,1 +1,1 @@", "-a", "+b"))
		if got, want := head(t, quoted, PatchModeStage, 1)[0], `diff --git "a/we\"ird" "b/we\"ird"`; got != want {
			t.Errorf("a quote: %s", got)
		}
	})

	t.Run("refuses unsupported diffs", func(t *testing.T) {
		base := patchHunk("@@ -0,0 +1,1 @@", "+x")
		refused := func(d FileDiff) {
			t.Helper()
			if p, ok := BuildPartialPatch(d, patchSels(patchWhole(0)), PatchModeStage); ok {
				t.Errorf("%+v: got %q", d, p)
			}
		}
		for _, status := range []FileStatusCode{FileStatusAdded, FileStatusUntracked, FileStatusDeleted, FileStatusConflicted, FileStatusTypechange} {
			d := patchFile("x", base)
			d.Status = status
			refused(d)
		}
		binary := patchFile("x", base)
		binary.Binary = true
		refused(binary)
		large := patchFile("x")
		large.TooLarge = true
		refused(large)
		copied := patchFile("x", base)
		copied.Status = FileStatusCopied
		if SupportsPartialPatch(copied, PatchModeStage) || !SupportsPartialPatch(copied, PatchModeUnstage) {
			t.Error("a copy is staged whole, and unstaged by lines")
		}
	})

	t.Run("refuses diffs whose text was not valid UTF-8 (a patch would write U+FFFD over the original bytes)", func(t *testing.T) {
		const replacement = "\xef\xbf\xbd"
		lossy := patchFile("latin1.properties", patchHunk("@@ -1,1 +1,2 @@", " a", "+caf"+replacement))
		lossy.EncodingLossy = true
		for _, mode := range []PatchMode{PatchModeStage, PatchModeUnstage, PatchModeDiscard} {
			if SupportsPartialPatch(lossy, mode) {
				t.Errorf("%s: supported", mode)
			}
			if p, ok := BuildPartialPatch(lossy, patchSels(patchWhole(0)), mode); ok {
				t.Errorf("%s: got %q", mode, p)
			}
		}
		// The same diff without the flag (a genuine U+FFFD in UTF-8 text) still works.
		lossy.EncodingLossy = false
		if p, _ := BuildPartialPatch(lossy, patchSels(patchWhole(0)), PatchModeStage); !strings.Contains(p, "+caf"+replacement) {
			t.Errorf("got %q", p)
		}
	})

	t.Run("maps apply options per mode", func(t *testing.T) {
		for mode, want := range map[PatchMode]PatchApplyOptions{
			PatchModeStage:   {Cached: true},
			PatchModeUnstage: {Cached: true, Reverse: true},
			PatchModeDiscard: {Reverse: true},
		} {
			if got := PatchApplyOptionsOf(mode); got != want {
				t.Errorf("%s: %+v, want %+v", mode, got, want)
			}
		}
	})
}

func TestHunkLineNumbersAndRemapSelection(t *testing.T) {
	n := func(v int) *int { return &v }

	t.Run("derives line numbers from the header", func(t *testing.T) {
		got := HunkLineNumbers(patchHunk("@@ -4,3 +4,3 @@", " a", "-b", "+B", " c"))
		want := []HunkLineNumber{{Old: n(4), New: n(4)}, {Old: n(5)}, {New: n(5)}, {Old: n(6), New: n(6)}}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("got %v, want %v", got, want)
		}
		if got := HunkLineNumbers(patchHunk("@@ -0,0 +1,1 @@", "+x")); !reflect.DeepEqual(got, []HunkLineNumber{{New: n(1)}}) {
			t.Errorf("an insertion: %v", got)
		}
	})

	t.Run("maps a selection between diffs with different context", func(t *testing.T) {
		narrow := patchFile("f", patchHunk("@@ -5,1 +5,1 @@", "-e", "+E"), patchHunk("@@ -9,0 +10,1 @@", "+new"))
		wide := patchFile("f", patchHunk("@@ -2,11 +2,12 @@", " b", " c", " d", "-e", "+E", " f", " g", " h", " i", "+new", " j", " k", " l"))
		got := RemapSelection(narrow, patchSels(patchSel(0, 1), patchWhole(1)), wide)
		if want := (RemappedSelection{Selection: patchSels(patchSel(0, 4, 9)), Complete: true}); !reflect.DeepEqual(got, want) {
			t.Errorf("got %+v, want %+v", got, want)
		}
	})

	t.Run("reports an incomplete mapping when a selected line changed", func(t *testing.T) {
		a := patchFile("f", patchHunk("@@ -1,1 +1,1 @@", "-x", "+y"))
		b := patchFile("f", patchHunk("@@ -1,1 +1,1 @@", "-x", "+z"))
		got := RemapSelection(a, patchSels(patchWhole(0)), b)
		if want := (RemappedSelection{Selection: patchSels(patchSel(0, 0))}); !reflect.DeepEqual(got, want) {
			t.Errorf("got %+v, want %+v", got, want)
		}
	})
}
