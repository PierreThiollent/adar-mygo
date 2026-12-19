package git

import (
	"strings"
	"testing"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

func diffLines(lines ...string) string { return strings.Join(lines, "\n") }

func parseOne(t *testing.T, text string) shared.FileDiff {
	t.Helper()
	files := ParseUnifiedDiff(text, ParseDiffOptions{})
	if len(files) == 0 {
		t.Fatal("no file")
	}
	return files[0]
}

// diffShape checks the fields of a FileDiff a test names.
type diffShape struct {
	path, oldPath        string
	status               shared.FileStatusCode
	additions, deletions int
	oldMode, newMode     string
	binary, isImage      bool
	noHunks              bool
}

func (w diffShape) check(t *testing.T, d shared.FileDiff) {
	t.Helper()
	if d.Path != w.path || d.OldPath != w.oldPath || d.Status != w.status || d.Additions != w.additions || d.Deletions != w.deletions ||
		d.OldMode != w.oldMode || d.NewMode != w.newMode || d.Binary != w.binary || d.IsImage != w.isImage || w.noHunks && len(d.Hunks) != 0 {
		t.Errorf("got %+v\nwant %+v", d, w)
	}
}

func TestParseUnifiedDiff(t *testing.T) {
	t.Run("parses a modification with multiple hunks and omitted counts", func(t *testing.T) {
		d := parseOne(t, diffLines(
			"diff --git a/src/app.ts b/src/app.ts",
			"index 1111111..2222222 100644",
			"--- a/src/app.ts",
			"+++ b/src/app.ts",
			"@@ -1,3 +1,4 @@ function main() {",
			" one",
			"-two",
			"+TWO",
			"+extra",
			" three",
			"@@ -10 +11 @@",
			"-ten",
			"+TEN",
			"",
		))
		diffShape{path: "src/app.ts", status: shared.FileStatusModified, additions: 3, deletions: 2}.check(t, d)
		if len(d.Hunks) != 2 {
			t.Fatalf("%d hunks, want 2", len(d.Hunks))
		}
		h := d.Hunks[0]
		if h.Header != "@@ -1,3 +1,4 @@ function main() {" || h.OldStart != 1 || h.OldLines != 3 || h.NewStart != 1 || h.NewLines != 4 {
			t.Errorf("hunk 0: %+v", h)
		}
		same(t, "lines", h.Lines, []shared.DiffLine{
			{Type: shared.DiffLineContext, Content: "one", OldLine: intp(1), NewLine: intp(1)},
			{Type: shared.DiffLineDel, Content: "two", OldLine: intp(2)},
			{Type: shared.DiffLineAdd, Content: "TWO", NewLine: intp(2)},
			{Type: shared.DiffLineAdd, Content: "extra", NewLine: intp(3)},
			{Type: shared.DiffLineContext, Content: "three", OldLine: intp(3), NewLine: intp(4)},
		})
		h = d.Hunks[1]
		if h.OldStart != 10 || h.OldLines != 1 || h.NewStart != 11 || h.NewLines != 1 {
			t.Errorf("hunk 1: %+v", h)
		}
		same(t, "hunk 1 lines", h.Lines, []shared.DiffLine{
			{Type: shared.DiffLineDel, Content: "ten", OldLine: intp(10)},
			{Type: shared.DiffLineAdd, Content: "TEN", NewLine: intp(11)},
		})
	})

	t.Run("parses renames with spaces (trailing TAB on ---/+++)", func(t *testing.T) {
		d := parseOne(t, diffLines(
			"diff --git a/old name.txt b/new name.txt",
			"similarity index 80%",
			"rename from old name.txt",
			"rename to new name.txt",
			"index 1111111..2222222 100644",
			"--- a/old name.txt\t",
			"+++ b/new name.txt\t",
			"@@ -1,2 +1,2 @@",
			" a",
			"-b",
			"+c",
		))
		diffShape{path: "new name.txt", oldPath: "old name.txt", status: shared.FileStatusRenamed, additions: 1, deletions: 1}.check(t, d)
	})

	t.Run("parses a pure rename without hunks", func(t *testing.T) {
		d := parseOne(t, "diff --git a/a.txt b/b.txt\nsimilarity index 100%\nrename from a.txt\nrename to b.txt\n")
		diffShape{path: "b.txt", oldPath: "a.txt", status: shared.FileStatusRenamed, noHunks: true}.check(t, d)
	})

	t.Run("flags binary files and images", func(t *testing.T) {
		d := parseOne(t, "diff --git a/img.png b/img.png\nindex 1111111..2222222 100644\nBinary files a/img.png and b/img.png differ\n")
		diffShape{path: "img.png", binary: true, isImage: true, status: shared.FileStatusModified, noHunks: true}.check(t, d)
		n := parseOne(t, "diff --git a/bin.dat b/bin.dat\nnew file mode 100644\nindex 0000000..2222222\nBinary files /dev/null and b/bin.dat differ\n")
		diffShape{path: "bin.dat", binary: true, status: shared.FileStatusAdded, newMode: "100644"}.check(t, n)
	})

	t.Run(`handles "\ No newline at end of file" on both sides`, func(t *testing.T) {
		d := parseOne(t, diffLines(
			"diff --git a/f b/f",
			"index 1..2 100644",
			"--- a/f",
			"+++ b/f",
			"@@ -1,2 +1,2 @@",
			" keep",
			"-old",
			"\\ No newline at end of file",
			"+new",
			"\\ No newline at end of file",
			"",
		))
		if len(d.Hunks) == 0 {
			t.Fatal("no hunk")
		}
		lines := d.Hunks[0].Lines
		if len(lines) != 3 {
			t.Fatalf("%d lines, want 3", len(lines))
		}
		if l := lines[1]; l.Type != shared.DiffLineDel || l.Content != "old" || !l.NoNewline {
			t.Errorf("old: %+v", l)
		}
		if l := lines[2]; l.Type != shared.DiffLineAdd || l.Content != "new" || !l.NoNewline {
			t.Errorf("new: %+v", l)
		}
		if lines[0].NoNewline {
			t.Error("the context line lacks a newline")
		}
	})

	t.Run("parses mode-only changes as an empty diff with modes", func(t *testing.T) {
		d := parseOne(t, "diff --git a/script.sh b/script.sh\nold mode 100644\nnew mode 100755\n")
		diffShape{path: "script.sh", status: shared.FileStatusModified, oldMode: "100644", newMode: "100755", noHunks: true}.check(t, d)
	})

	t.Run("parses new and deleted files", func(t *testing.T) {
		files := ParseUnifiedDiff(diffLines(
			"diff --git a/new.txt b/new.txt",
			"new file mode 100644",
			"index 0000000..e69de29",
			"--- /dev/null",
			"+++ b/new.txt",
			"@@ -0,0 +1,2 @@",
			"+a",
			"+b",
			"diff --git a/gone.txt b/gone.txt",
			"deleted file mode 100755",
			"index e69de29..0000000",
			"--- a/gone.txt",
			"+++ /dev/null",
			"@@ -1 +0,0 @@",
			"-x",
			"diff --git a/empty.txt b/empty.txt",
			"new file mode 100644",
			"index 0000000..e69de29",
			"",
		), ParseDiffOptions{})
		if len(files) != 3 {
			t.Fatalf("%d files, want 3", len(files))
		}
		diffShape{path: "new.txt", status: shared.FileStatusAdded, newMode: "100644", additions: 2}.check(t, files[0])
		if len(files[0].Hunks) > 0 {
			var nums []*int
			for _, l := range files[0].Hunks[0].Lines {
				nums = append(nums, l.NewLine)
			}
			same(t, "new lines", nums, []*int{intp(1), intp(2)})
		}
		diffShape{path: "gone.txt", status: shared.FileStatusDeleted, oldMode: "100755", deletions: 1}.check(t, files[1])
		diffShape{path: "empty.txt", status: shared.FileStatusAdded, newMode: "100644", noHunks: true}.check(t, files[2])
	})

	t.Run("removes CR from content but records it (crlf)", func(t *testing.T) {
		d := parseOne(t, diffLines("diff --git a/w.txt b/w.txt", "--- a/w.txt", "+++ b/w.txt", "@@ -1,2 +1,2 @@", " same\r", "-old\r", "+new\r", ""))
		if len(d.Hunks) == 0 {
			t.Fatal("no hunk")
		}
		var contents []string
		for _, l := range d.Hunks[0].Lines {
			contents = append(contents, l.Content)
			if !l.CRLF {
				t.Errorf("%q: no CRLF", l.Content)
			}
		}
		same(t, "contents", contents, []string{"same", "old", "new"})
	})

	type typed struct {
		typ     shared.DiffLineType
		content string
	}
	typesOf := func(h shared.DiffHunk) []typed {
		var out []typed
		for _, l := range h.Lines {
			out = append(out, typed{l.Type, l.Content})
		}
		return out
	}

	t.Run("treats empty lines inside hunks as context (diff.suppressBlankEmpty) and lines starting with --- as content", func(t *testing.T) {
		d := parseOne(t, diffLines("diff --git a/x b/x", "--- a/x", "+++ b/x", "@@ -1,3 +1,3 @@", " a", "", "--- not a header", "+++ neither", ""))
		if len(d.Hunks) == 0 {
			t.Fatal("no hunk")
		}
		same(t, "lines", typesOf(d.Hunks[0]), []typed{
			{shared.DiffLineContext, "a"},
			{shared.DiffLineContext, ""},
			{shared.DiffLineDel, "-- not a header"},
			{shared.DiffLineAdd, "++ neither"},
		})
	})

	t.Run("decodes quoted paths in headers", func(t *testing.T) {
		d := parseOne(t, diffLines(`diff --git "a/tab\there.txt" "b/tab\there.txt"`, "new file mode 100644", "index 0000000..1111111", "--- /dev/null", `+++ "b/tab\there.txt"`, "@@ -0,0 +1 @@", "+x"))
		if d.Path != "tab\there.txt" {
			t.Errorf("path %q", d.Path)
		}
		if o, n := ParseGitHeaderPaths("a/with space.txt b/with space.txt"); o != "with space.txt" || n != "with space.txt" {
			t.Errorf("spaces: %q, %q", o, n)
		}
		if o, n := ParseGitHeaderPaths("a/x b/y"); o != "x" || n != "y" {
			t.Errorf("plain: %q, %q", o, n)
		}
	})

	t.Run("parses combined diffs of unmerged paths", func(t *testing.T) {
		d := parseOne(t, diffLines(
			"diff --cc conflict.txt",
			"index 1111111,2222222..0000000",
			"--- a/conflict.txt",
			"+++ b/conflict.txt",
			"@@@ -1,1 -1,1 +1,5 @@@",
			"++<<<<<<< HEAD",
			" +ours",
			"++=======",
			"+ theirs",
			"++>>>>>>> feature",
			"",
		))
		if d.Status != shared.FileStatusConflicted || d.Path != "conflict.txt" || len(d.Hunks) == 0 {
			t.Fatalf("got %+v", d)
		}
		var contents []string
		for _, l := range d.Hunks[0].Lines {
			contents = append(contents, l.Content)
			if l.Type != shared.DiffLineAdd {
				t.Errorf("%q is %s, want add", l.Content, l.Type)
			}
		}
		same(t, "contents", contents, []string{"<<<<<<< HEAD", "ours", "=======", "theirs", ">>>>>>> feature"})
	})

	t.Run("coalesces delete+add of the same path into a typechange", func(t *testing.T) {
		files := ParseUnifiedDiff(diffLines(
			"diff --git a/link b/link",
			"deleted file mode 100644",
			"index 1..0",
			"--- a/link",
			"+++ /dev/null",
			"@@ -1 +0,0 @@",
			"-content",
			"diff --git a/link b/link",
			"new file mode 120000",
			"index 0..2",
			"--- /dev/null",
			"+++ b/link",
			"@@ -0,0 +1 @@",
			"+target",
			"\\ No newline at end of file",
		), ParseDiffOptions{})
		if len(files) != 1 {
			t.Fatalf("%d files, want 1", len(files))
		}
		diffShape{path: "link", status: shared.FileStatusTypechange, oldMode: "100644", newMode: "120000", additions: 1, deletions: 1}.check(t, files[0])
		if len(files[0].Hunks) != 2 {
			t.Errorf("%d hunks, want 2", len(files[0].Hunks))
		}
		if got := CoalesceTypeChanges(nil); len(got) != 0 {
			t.Errorf("nothing: %+v", got)
		}
	})

	t.Run("countOnly keeps totals but no hunks", func(t *testing.T) {
		files := ParseUnifiedDiff(diffLines("diff --git a/x b/x", "--- a/x", "+++ b/x", "@@ -1,2 +1,2 @@", "-a", "-b", "+c", "+d", ""), ParseDiffOptions{CountOnly: true})
		if len(files) != 1 {
			t.Fatalf("%d files", len(files))
		}
		if d := files[0]; len(d.Hunks) != 0 || d.Additions != 2 || d.Deletions != 2 {
			t.Errorf("got %+v", d)
		}
	})

	t.Run("returns [] for empty output and skips junk before the first header", func(t *testing.T) {
		if got := ParseUnifiedDiff("", ParseDiffOptions{}); len(got) != 0 {
			t.Errorf("empty: %+v", got)
		}
		if d := parseOne(t, shaA+"\ndiff --git a/x b/x\n--- a/x\n+++ b/x\n@@ -1 +1 @@\n-a\n+b\n"); d.Path != "x" {
			t.Errorf("path %q", d.Path)
		}
	})
}

func TestCombinedRawNumstatZ(t *testing.T) {
	t.Run("merges raw statuses with numstat counts, renames and binaries", func(t *testing.T) {
		out := strings.Join([]string{
			"\n:100644 100644 aaa bbb M",
			"src/a.ts",
			":000000 100644 000 ccc A",
			"bin.dat",
			":100644 100644 ddd eee R087",
			"old name.txt",
			"new name.txt",
			":100644 000000 fff 000 D",
			"gone.txt",
			"3\t1\tsrc/a.ts",
			"-\t-\tbin.dat",
			"2\t0\t",
			"old name.txt",
			"new name.txt",
			"0\t5\tgone.txt",
			"",
		}, "\x00")
		same(t, "files", ParseRawNumstatZ(out), []shared.FileChange{
			{Path: "src/a.ts", Status: shared.FileStatusModified, Additions: intp(3), Deletions: intp(1)},
			{Path: "bin.dat", Status: shared.FileStatusAdded, Additions: intp(0), Deletions: intp(0), Binary: true},
			{Path: "new name.txt", OldPath: "old name.txt", Status: shared.FileStatusRenamed, Additions: intp(2), Deletions: intp(0)},
			{Path: "gone.txt", Status: shared.FileStatusDeleted, Additions: intp(0), Deletions: intp(5)},
		})
		if got := ParseRawNumstatZ(""); len(got) != 0 {
			t.Errorf("empty: %+v", got)
		}
	})
}

func TestBatchedTrackingHelpers(t *testing.T) {
	t.Run("parses ahead-behind values and applies them to branches", func(t *testing.T) {
		if len(strings.Split(ForEachRefFormatNoTrack, "%00")) != len(strings.Split(ForEachRefFormat, "%00")) || strings.Contains(ForEachRefFormatNoTrack, "upstream:track") {
			t.Errorf("ForEachRefFormatNoTrack = %q", ForEachRefFormatNoTrack)
		}
		same(t, "values", ParseRefValues("refs/heads/a\x003 1\nrefs/heads/b\x00[gone]\n\n"), map[string]string{"refs/heads/a": "3 1", "refs/heads/b": "[gone]"})
		if got, ok := ParseAheadBehind("3 1"); !ok || got != (TrackInfo{Ahead: 3, Behind: 1}) {
			t.Errorf("3 1: %+v, %v", got, ok)
		}
		if got, ok := ParseAheadBehind(""); ok {
			t.Errorf("empty: %+v", got)
		}
		branch := shared.RefTypeBranch
		branches := []shared.Ref{
			{Name: "a", FullName: "refs/heads/a", Type: branch, SHA: "1", Upstream: "origin/a", Ahead: intp(0), Behind: intp(0)},
			{Name: "b", FullName: "refs/heads/b", Type: branch, SHA: "2", Upstream: "origin/b", Ahead: intp(0), Behind: intp(0)},
			{Name: "c", FullName: "refs/heads/c", Type: branch, SHA: "3"},
		}
		ApplyTracking(branches, map[string]TrackInfo{
			"refs/heads/a": {Ahead: 3, Behind: 1},
			"refs/heads/b": {Gone: true},
			"refs/heads/c": {Ahead: 9, Behind: 9},
		})
		if a := branches[0]; a.Ahead == nil || *a.Ahead != 3 || a.Behind == nil || *a.Behind != 1 || a.UpstreamGone {
			t.Errorf("a: %+v", a)
		}
		if !branches[1].UpstreamGone {
			t.Errorf("b: %+v", branches[1])
		}
		if branches[2].Ahead != nil {
			t.Errorf("c has no upstream but ahead %d", *branches[2].Ahead)
		}
	})
}
