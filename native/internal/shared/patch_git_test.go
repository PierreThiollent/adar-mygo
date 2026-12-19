package shared

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// ── Integration: patches must apply with real git ─────────────────────────────

// patchRepo is a temporary repository the patches are applied in.
type patchRepo struct {
	t   *testing.T
	dir string
	cfg string
}

func newPatchRepo(t *testing.T) *patchRepo {
	t.Helper()
	git := os.Getenv("ADAR_TEST_GIT")
	if git == "" {
		git = "git"
	}
	if _, err := exec.LookPath(git); err != nil {
		t.Skip("git is not installed")
	}
	root := t.TempDir()
	r := &patchRepo{t: t, dir: filepath.Join(root, "repo"), cfg: filepath.Join(root, "gitconfig")}
	if err := os.WriteFile(r.cfg, []byte("[user]\n\tname = Adar Test\n\temail = adar@example.com\n[core]\n\tautocrlf = false\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(r.dir, 0o755); err != nil {
		t.Fatal(err)
	}
	r.git("init", "-q", "--template=", "-b", "main")
	return r
}

func (r *patchRepo) run(input string, args ...string) string {
	r.t.Helper()
	git := os.Getenv("ADAR_TEST_GIT")
	if git == "" {
		git = "git"
	}
	cmd := exec.Command(git, args...)
	cmd.Dir = r.dir
	cmd.Stdin = strings.NewReader(input)
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+r.cfg, "GIT_CONFIG_NOSYSTEM=1", "GIT_TERMINAL_PROMPT=0", "LC_ALL=C")
	out, err := cmd.Output()
	if err != nil {
		stderr := ""
		if e, ok := err.(*exec.ExitError); ok {
			stderr = string(e.Stderr)
		}
		r.t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, stderr)
	}
	return string(out)
}

func (r *patchRepo) git(args ...string) string { r.t.Helper(); return r.run("", args...) }

func (r *patchRepo) write(file, content string) {
	r.t.Helper()
	if err := os.WriteFile(filepath.Join(r.dir, file), []byte(content), 0o644); err != nil {
		r.t.Fatal(err)
	}
}

func (r *patchRepo) read(file string) string {
	r.t.Helper()
	b, err := os.ReadFile(filepath.Join(r.dir, file))
	if err != nil {
		r.t.Fatal(err)
	}
	return string(b)
}

func (r *patchRepo) index(file string) string { r.t.Helper(); return r.git("show", ":"+file) }

func (r *patchRepo) commitAll() {
	r.t.Helper()
	r.git("add", "-A")
	r.git("commit", "-q", "-m", "c")
}

// apply applies a generated patch to the index or worktree with the options of the mode.
func (r *patchRepo) apply(patch string, ok bool, mode PatchMode) {
	r.t.Helper()
	if !ok {
		r.t.Fatalf("no %s patch", mode)
	}
	o := PatchApplyOptionsOf(mode)
	args := []string{"apply"}
	if o.Cached {
		args = append(args, "--cached")
	}
	if o.Reverse {
		args = append(args, "--reverse")
	}
	r.run(patch, append(args, "-")...)
}

// build builds the patch of a selection and applies it.
func (r *patchRepo) build(diff FileDiff, sel []HunkSelection, mode PatchMode) {
	r.t.Helper()
	p, ok := BuildPartialPatch(diff, sel, mode)
	r.apply(p, ok, mode)
}

// diffHunks is the hunk text git produces, normalised (explicit counts, no section) to compare with fixtures.
func (r *patchRepo) diffHunks(args ...string) string {
	r.t.Helper()
	out := r.git(append([]string{"diff", "--no-color", "--no-ext-diff", "-U3"}, args...)...)
	lines := strings.Split(out, "\n")
	i := slices.IndexFunc(lines, func(l string) bool { return strings.HasPrefix(l, "@@") })
	if i < 0 {
		return ""
	}
	return patchNormalise(strings.Join(lines[i:], "\n"))
}

func patchNormalise(text string) string {
	lines := strings.Split(text, "\n")
	for i, l := range lines {
		if m := patchHeader.FindStringSubmatch(l); m != nil {
			one := func(s string) string {
				if s == "" {
					return "1"
				}
				return s
			}
			lines[i] = fmt.Sprintf("@@ -%s,%s +%s,%s @@", m[1], one(m[2]), m[3], one(m[4]))
		}
	}
	return strings.Join(lines, "\n")
}

// expectFixtureMatches checks a fixture: the whole-diff patch must equal git's own diff.
func (r *patchRepo) expectFixtureMatches(diff FileDiff, args ...string) {
	r.t.Helper()
	var all []HunkSelection
	for i := range diff.Hunks {
		all = append(all, patchWhole(i))
	}
	p, ok := BuildPartialPatch(diff, all, PatchModeStage)
	if !ok {
		r.t.Fatal("no patch for the whole diff")
	}
	if got, want := patchNormalise(patchBody(r.t, p, ok)), r.diffHunks(args...); got != want {
		r.t.Errorf("fixture differs from git:\nfixture %q\ngit     %q", got, want)
	}
}

// fixture turns git diff output of a single file into a FileDiff through the same compact notation (used where
// the expected diff depends on earlier steps). Only plain text modifications.
func (r *patchRepo) fixture(path string, args ...string) FileDiff {
	r.t.Helper()
	out := r.git(append([]string{"diff", "--no-color", "--no-ext-diff", "-U3"}, args...)...)
	var hunks []DiffHunk
	header := ""
	var rows []string
	flush := func() {
		if header != "" {
			hunks = append(hunks, patchHunk(header, rows...))
		}
	}
	for _, line := range strings.Split(out, "\n") {
		switch {
		case strings.HasPrefix(line, "@@"):
			flush()
			header, rows = line, nil
		case header == "" || line == "":
		case strings.HasPrefix(line, "\\"):
			rows = append(rows, "\\")
		case line[0] == ' ' || line[0] == '+' || line[0] == '-':
			rows = append(rows, line)
		}
	}
	flush()
	return patchFile(path, hunks...)
}

func (r *patchRepo) expectText(what, got, want string) {
	r.t.Helper()
	if got != want {
		r.t.Errorf("%s:\ngot  %q\nwant %q", what, got, want)
	}
}

func patchLines(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = fmt.Sprintf("line %d", i+1)
	}
	return out
}

func patchText(ls ...[]string) string {
	var all []string
	for _, l := range ls {
		all = append(all, l...)
	}
	return strings.Join(all, "\n") + "\n"
}

func TestBuildPartialPatchAppliesWithGit(t *testing.T) {
	base := patchLines(30)
	changed := func() []string {
		l := slices.Clone(base)
		l[1] = "LINE 2"
		l[29] = "line 30!"
		l = slices.Delete(l, 21, 22)               // delete line 22
		l = slices.Insert(l, 12, "new A", "new B") // insert after line 12
		return l
	}()
	is := func(s ...string) []string { return s }
	// multi is the hand-written equivalent of git diff -U3 between base and changed.
	multi := func(path string) FileDiff {
		return patchFile(path,
			patchHunk("@@ -1,5 +1,5 @@", " line 1", "-line 2", "+LINE 2", " line 3", " line 4", " line 5"),
			patchHunk("@@ -10,6 +10,8 @@", " line 10", " line 11", " line 12", "+new A", "+new B", " line 13", " line 14", " line 15"),
			patchHunk("@@ -19,7 +21,6 @@", " line 19", " line 20", " line 21", "-line 22", " line 23", " line 24", " line 25"),
			patchHunk("@@ -27,4 +28,4 @@", " line 27", " line 28", " line 29", "-line 30", "+line 30!"),
		)
	}
	changedRepo := func(t *testing.T) *patchRepo {
		r := newPatchRepo(t)
		r.write("f.txt", patchText(base))
		r.commitAll()
		r.write("f.txt", patchText(changed))
		return r
	}

	t.Run("stages selected lines across several hunks", func(t *testing.T) {
		r := changedRepo(t)
		diff := multi("f.txt")
		r.expectFixtureMatches(diff, "--", "f.txt")
		r.build(diff, patchSels(
			patchSel(1, 4), // + new B
			patchWhole(2),  // - line 22
			patchSel(3, 3), // - line 30 (without + line 30!)
		), PatchModeStage)
		r.expectText("index", r.index("f.txt"), patchText(base[:12], is("new B"), base[12:21], base[22:29]))
		r.expectText("worktree untouched", r.read("f.txt"), patchText(changed))
	})

	t.Run("unstages selected lines (reverse, cached)", func(t *testing.T) {
		r := changedRepo(t)
		r.git("add", "f.txt")
		diff := multi("f.txt")
		r.expectFixtureMatches(diff, "--cached", "--", "f.txt")
		r.build(diff, patchSels(
			patchSel(0, 1), // restore "line 2" (LINE 2 stays)
			patchSel(3, 4), // unstage "+line 30!" (deletion of line 30 stays)
		), PatchModeUnstage)
		r.expectText("index", r.index("f.txt"), patchText(is("line 1", "line 2", "LINE 2"), base[2:12], is("new A", "new B"), base[12:21], base[22:29]))
		r.expectText("worktree", r.read("f.txt"), patchText(changed))
	})

	t.Run("discards selected lines from the working tree (reverse)", func(t *testing.T) {
		r := changedRepo(t)
		r.build(multi("f.txt"), patchSels(
			patchSel(1, 3), // drop "new A"
			patchSel(2, 3), // restore "line 22"
		), PatchModeDiscard)
		r.expectText("worktree", r.read("f.txt"), patchText(is("line 1", "LINE 2"), base[2:12], is("new B"), base[12:29], is("line 30!")))
		r.expectText("index", r.index("f.txt"), patchText(base))
	})

	t.Run("stages every single change individually, one after another", func(t *testing.T) {
		r := changedRepo(t)
		// Apply each change separately: the result must match staging everything.
		diff := multi("f.txt")
		steps := 0
		for len(diff.Hunks) > 0 && steps < 8 {
			// Always pick the first change of the current unstaged diff.
			i := slices.IndexFunc(diff.Hunks[0].Lines, func(l DiffLine) bool { return l.Type != DiffLineContext })
			r.build(diff, patchSels(patchSel(0, i)), PatchModeStage)
			diff = r.fixture("f.txt", "--", "f.txt")
			steps++
		}
		if steps != 7 {
			t.Errorf("%d steps, want 7", steps)
		}
		r.expectText("index", r.index("f.txt"), patchText(changed))
	})

	t.Run("no newline at end of file", func(t *testing.T) {
		t.Run("old side lacks a newline (stage / discard)", func(t *testing.T) {
			r := newPatchRepo(t)
			r.write("n.txt", "a\nb\nc")
			r.commitAll()
			r.write("n.txt", "a\nB\nc\n")
			diff := patchFile("n.txt", patchHunk("@@ -1,3 +1,3 @@", " a", "-b", "-c", "\\", "+B", "+c"))
			r.expectFixtureMatches(diff, "--", "n.txt")

			// Only the newline fix of "c".
			r.build(diff, patchSels(patchSel(0, 2, 4)), PatchModeStage)
			r.expectText("newline fix", r.index("n.txt"), "a\nb\nc\n")
			r.git("reset", "-q")

			// Only "+B": the old last line must gain a newline.
			r.build(diff, patchSels(patchSel(0, 3)), PatchModeStage)
			r.expectText("+B", r.index("n.txt"), "a\nb\nc\nB\n")
			r.git("reset", "-q")

			// "-b" and "+B" only.
			r.build(diff, patchSels(patchSel(0, 1, 3)), PatchModeStage)
			r.expectText("-b +B", r.index("n.txt"), "a\nc\nB\n")
			r.git("reset", "-q")

			// Discard "-c/+c" while keeping "-b/+B".
			r.build(diff, patchSels(patchSel(0, 2, 4)), PatchModeDiscard)
			r.expectText("discard", r.read("n.txt"), "a\nc\nB\n")
		})

		t.Run("new side lacks a newline (stage / discard / unstage)", func(t *testing.T) {
			r := newPatchRepo(t)
			r.write("n.txt", "x\ny\n")
			r.commitAll()
			r.write("n.txt", "x\nY\nz")
			diff := patchFile("n.txt", patchHunk("@@ -1,2 +1,3 @@", " x", "-y", "+Y", "+z", "\\"))
			r.expectFixtureMatches(diff, "--", "n.txt")

			r.build(diff, patchSels(patchSel(0, 3)), PatchModeStage)
			r.expectText("+z", r.index("n.txt"), "x\ny\nz")
			r.git("reset", "-q")

			r.build(diff, patchSels(patchSel(0, 1, 2)), PatchModeStage)
			r.expectText("-y +Y", r.index("n.txt"), "x\nY\n")

			// Now unstage that again from the staged diff (HEAD → index).
			staged := patchFile("n.txt", patchHunk("@@ -1,2 +1,2 @@", " x", "-y", "+Y"))
			r.expectFixtureMatches(staged, "--cached", "--", "n.txt")
			r.build(staged, patchSels(patchSel(0, 2)), PatchModeUnstage)
			r.expectText("unstage +Y", r.index("n.txt"), "x\n")

			// Discard the trailing "z" (without newline) from the worktree only.
			r.build(diff, patchSels(patchSel(0, 3)), PatchModeDiscard)
			r.expectText("discard z", r.read("n.txt"), "x\nY\n")
		})

		t.Run("both sides lack a newline and the last line changes", func(t *testing.T) {
			r := newPatchRepo(t)
			r.write("n.txt", "p\nq")
			r.commitAll()
			r.write("n.txt", "p\nr")
			diff := patchFile("n.txt", patchHunk("@@ -1,2 +1,2 @@", " p", "-q", "\\", "+r", "\\"))
			r.expectFixtureMatches(diff, "--", "n.txt")

			r.build(diff, patchSels(patchSel(0, 2)), PatchModeStage)
			r.expectText("+r", r.index("n.txt"), "p\nq\nr")
			r.git("reset", "-q")
			r.build(diff, patchSels(patchSel(0, 1)), PatchModeStage)
			r.expectText("-q", r.index("n.txt"), "p\n")
			r.git("reset", "-q")
			r.build(diff, patchSels(patchSel(0, 2)), PatchModeDiscard)
			r.expectText("discard +r", r.read("n.txt"), "p\n")
		})

		t.Run("unchanged last line without newline", func(t *testing.T) {
			r := newPatchRepo(t)
			r.write("n.txt", "1\n2\n3\n4\n5")
			r.commitAll()
			r.write("n.txt", "1\nTWO\n3\n4\nFIVE")
			// git merges both changes into a single hunk.
			diff := patchFile("n.txt", patchHunk("@@ -1,5 +1,5 @@", " 1", "-2", "+TWO", " 3", " 4", "-5", "\\", "+FIVE", "\\"))
			r.expectFixtureMatches(diff, "--", "n.txt")
			r.build(diff, patchSels(patchSel(0, 1, 2)), PatchModeStage)
			r.expectText("index", r.index("n.txt"), "1\nTWO\n3\n4\n5")
		})
	})

	t.Run("unstages lines of a staged rename while keeping the rename", func(t *testing.T) {
		r := newPatchRepo(t)
		r.write("old.txt", "a\nb\nc\nd\ne\nf\n")
		r.commitAll()
		r.git("mv", "old.txt", "new.txt")
		r.write("new.txt", "a\nB\nc\nd\nE\nf\n")
		r.git("add", "new.txt")
		diff := patchFile("new.txt", patchHunk("@@ -1,6 +1,6 @@", " a", "-b", "+B", " c", " d", "-e", "+E", " f"))
		diff.Status, diff.OldPath = FileStatusRenamed, "old.txt"
		r.expectFixtureMatches(diff, "--cached", "-M", "--", "old.txt", "new.txt")
		r.build(diff, patchSels(patchSel(0, 1, 2)), PatchModeUnstage)
		r.expectText("index", r.index("new.txt"), "a\nb\nc\nd\nE\nf\n")
		if got := strings.TrimSpace(r.git("diff", "--cached", "-M", "--name-status")); !regexp.MustCompile(`^R\d*\told\.txt\tnew\.txt$`).MatchString(got) {
			t.Errorf("the rename is gone: %q", got)
		}
	})

	t.Run("stages lines of files whose paths need quoting", func(t *testing.T) {
		r := newPatchRepo(t)
		// Windows file names cannot hold a double quote or a tab, and a backslash separates folders there.
		var names []string
		for _, n := range []string{"with space.txt", "quo\"te.txt", "tab\tname.txt", "back\\slash.txt"} {
			if runtime.GOOS != "windows" || !strings.ContainsAny(n, "\"\t\\") {
				names = append(names, n)
			}
		}
		for _, n := range names {
			r.write(n, "one\ntwo\nthree\n")
		}
		r.commitAll()
		for _, n := range names {
			r.write(n, "one\nTWO\nthree\nfour\n")
			diff := patchFile(n, patchHunk("@@ -1,3 +1,4 @@", " one", "-two", "+TWO", " three", "+four"))
			r.build(diff, patchSels(patchSel(0, 4)), PatchModeStage)
			r.expectText(n+" index", r.index(n), "one\ntwo\nthree\nfour\n")
			r.build(diff, patchSels(patchSel(0, 1, 2)), PatchModeDiscard)
			r.expectText(n+" worktree", r.read(n), "one\ntwo\nthree\nfour\n")
		}
	})

	t.Run("CRLF files", func(t *testing.T) {
		t.Run("stages a line-ending-only change and mixed endings without touching other lines", func(t *testing.T) {
			r := newPatchRepo(t)
			r.write("m.txt", "a\r\nb\r\nc\nd\r\n")
			r.commitAll()
			r.write("m.txt", "a\r\nb\nc\nD\r\n")
			diff := r.fixture("m.txt", "--", "m.txt")
			r.expectFixtureMatches(diff, "--", "m.txt")
			idx := func(typ DiffLineType, content string) int {
				return slices.IndexFunc(diff.Hunks[0].Lines, func(l DiffLine) bool { return l.Type == typ && l.Content == content })
			}
			r.build(diff, patchSels(patchSel(0, idx(DiffLineDel, "b"), idx(DiffLineAdd, "b"))), PatchModeStage)
			r.expectText("index", r.index("m.txt"), "a\r\nb\nc\nd\r\n")
			rest := r.fixture("m.txt", "--", "m.txt")
			r.build(rest, patchSels(patchWhole(0)), PatchModeDiscard)
			r.expectText("worktree", r.read("m.txt"), "a\r\nb\nc\nd\r\n")
		})

		t.Run("handles a CRLF file without a final newline", func(t *testing.T) {
			r := newPatchRepo(t)
			r.write("n.txt", "x\r\ny\r\nz\r")
			r.commitAll()
			r.write("n.txt", "x\r\nY\r\nz\r\nw\r")
			diff := r.fixture("n.txt", "--", "n.txt")
			r.expectFixtureMatches(diff, "--", "n.txt")
			// git shows "-y -z +Y +z +w" (z gains a newline). Stage everything but the appended "w".
			all := diff.Hunks[0].Lines
			var pick []int
			for i, l := range all {
				if l.Type != DiffLineContext && !(l.Type == DiffLineAdd && l.Content == "w") {
					pick = append(pick, i)
				}
			}
			z := slices.IndexFunc(all, func(l DiffLine) bool { return l.Type == DiffLineDel && l.Content == "z" })
			if z < 0 || !all[z].CRLF || !all[z].NoNewline {
				t.Errorf("the removed z: %+v", all)
			}
			r.build(diff, patchSels(patchSel(0, pick...)), PatchModeStage)
			r.expectText("index", r.index("n.txt"), "x\r\nY\r\nz\r\n")
			// And discard only the appended "w" from the working tree.
			rest := r.fixture("n.txt", "--", "n.txt")
			r.build(rest, patchSels(patchWhole(0)), PatchModeDiscard)
			r.expectText("worktree", r.read("n.txt"), "x\r\nY\r\nz\r\n")
		})
	})

	t.Run("stages one change block picked on a full-file diff (remapped onto a -U3 diff)", func(t *testing.T) {
		r := changedRepo(t)
		display := r.fixture("f.txt", "-U1000000", "--", "f.txt")
		if len(display.Hunks) != 1 {
			t.Fatalf("%d hunks, want 1", len(display.Hunks))
		}
		// The block "+new A / +new B": consecutive changed lines of the single hunk.
		lines0 := display.Hunks[0].Lines
		start := slices.IndexFunc(lines0, func(l DiffLine) bool { return l.Content == "new A" })
		end := start
		for end+1 < len(lines0) && lines0[end+1].Type != DiffLineContext {
			end++
		}
		var block []int
		for k := start; k <= end; k++ {
			block = append(block, k)
		}
		mapped := RemapSelection(display, patchSels(patchSel(0, block...)), multi("f.txt"))
		if !mapped.Complete {
			t.Fatal("incomplete mapping")
		}
		r.build(multi("f.txt"), mapped.Selection, PatchModeStage)
		r.expectText("index", r.index("f.txt"), patchText(base[:12], is("new A", "new B"), base[12:]))
		// Discarding the block "-line 22" from the full-file view leaves everything else in place.
		full2 := r.fixture("f.txt", "-U1000000", "--", "f.txt")
		i22 := slices.IndexFunc(full2.Hunks[0].Lines, func(l DiffLine) bool { return l.Type == DiffLineDel && l.Content == "line 22" })
		fresh := r.fixture("f.txt", "--", "f.txt")
		m2 := RemapSelection(full2, patchSels(patchSel(0, i22)), fresh)
		if !m2.Complete {
			t.Fatal("incomplete mapping of line 22")
		}
		r.build(fresh, m2.Selection, PatchModeDiscard)
		r.expectText("worktree", r.read("f.txt"), patchText(slices.Insert(slices.Clone(changed), 23, "line 22")))
	})

	t.Run("applies a patch remapped from a zero-context diff onto a full-context diff", func(t *testing.T) {
		r := changedRepo(t)
		display := r.fixture("f.txt", "-U0", "--", "f.txt")
		// Select "+new B" and "-line 30" on the zero-context display.
		var sel []HunkSelection
		for hi, hk := range display.Hunks {
			for i, l := range hk.Lines {
				if l.Type == DiffLineAdd && l.Content == "new B" || l.Type == DiffLineDel && l.Content == "line 30" {
					sel = append(sel, patchSel(hi, i))
				}
			}
		}
		mapped := RemapSelection(display, sel, multi("f.txt"))
		if !mapped.Complete {
			t.Fatal("incomplete mapping")
		}
		r.build(multi("f.txt"), mapped.Selection, PatchModeStage)
		r.expectText("index", r.index("f.txt"), patchText(base[:12], is("new B"), base[12:29]))
	})
}
