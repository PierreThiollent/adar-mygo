package backend

import (
	"reflect"
	"strings"
	"testing"

	gitpkg "github.com/PierreThiollent/adar-mygo/native/internal/git"
	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// pure.test.ts: the write side's helpers.

func sha40(c string) string { return strings.Repeat(c, 40) }

func todoCommit(c, subject string) shared.Commit {
	return shared.Commit{SHA: sha40(c), ShortSHA: sha40(c)[:7], AuthorName: "A", AuthorEmail: "a@x", CommitterName: "A", CommitterEmail: "a@x", Subject: subject}
}

var todoCommits = []shared.Commit{todoCommit("a", "First"), todoCommit("b", "Second"), todoCommit("c", "Third"), todoCommit("d", "Fourth")}

func todoItem(action shared.RebaseAction, c string, message string) shared.RebaseTodoItem {
	return shared.RebaseTodoItem{Action: action, SHA: sha40(c), Subject: "ignored", Message: message}
}

func errContains(t *testing.T, err error, want string) {
	t.Helper()
	if err == nil || !strings.Contains(strings.ToLower(err.Error()), strings.ToLower(want)) {
		t.Errorf("error %v, want one saying %q", err, want)
	}
}

func TestParseApplyNumstatZ(t *testing.T) {
	t.Run("lists every path, binary entries and rename triples included, without duplicates", func(t *testing.T) {
		for in, want := range map[string][]string{
			"1\t1\tnew name.txt\x001\t0\tplain.txt\x00-\t-\timg.png\x00": {"new name.txt", "plain.txt", "img.png"},
			"3\t1\t\x00a/old\x00b/new\x002\t2\tb/new\x00":                {"a/old", "b/new"},
			"1\t0\twith\ttab\nand newline\x00":                           {"with\ttab\nand newline"},
		} {
			if got := ParseApplyNumstatZ(in); !reflect.DeepEqual(got, want) {
				t.Errorf("ParseApplyNumstatZ(%q) = %q, want %q", in, got, want)
			}
		}
		if got := ParseApplyNumstatZ(""); len(got) != 0 {
			t.Errorf("empty: %q", got)
		}
	})
}

func TestAppendIgnorePattern(t *testing.T) {
	appendTo := func(content *string, p string) string {
		s, ok := AppendIgnorePattern(content, p)
		if !ok {
			return "<duplicate>"
		}
		return s
	}
	t.Run("creates content for a missing file", func(t *testing.T) {
		if got := appendTo(nil, "*.log"); got != "*.log\n" {
			t.Errorf("got %q", got)
		}
	})
	t.Run("appends on a new line when the file lacks a trailing newline", func(t *testing.T) {
		for _, in := range []string{"node_modules", "node_modules\n"} {
			if got := appendTo(strp(in), "*.log"); got != "node_modules\n*.log\n" {
				t.Errorf("%q: %q", in, got)
			}
		}
	})
	t.Run("skips exact duplicates", func(t *testing.T) {
		for _, in := range []string{"a\n*.log\nb\n", "a\r\n*.log\r\n"} {
			if got := appendTo(strp(in), "*.log"); got != "<duplicate>" {
				t.Errorf("%q: %q", in, got)
			}
		}
	})
	t.Run("does not treat a substring as a duplicate", func(t *testing.T) {
		if got := appendTo(strp("*.logs\n"), "*.log"); got != "*.logs\n*.log\n" {
			t.Errorf("got %q", got)
		}
	})
	t.Run("keeps CRLF line endings", func(t *testing.T) {
		if got := appendTo(strp("a\r\nb"), "c"); got != "a\r\nb\r\nc\r\n" {
			t.Errorf("got %q", got)
		}
	})
	t.Run("normalises patterns", func(t *testing.T) {
		if got, ok := NormalizeIgnorePattern("  dist/  "); !ok || got != "dist/" {
			t.Errorf("got %q, %v", got, ok)
		}
		// The TS test also refuses 42: Go's types rule it out.
		for _, bad := range []string{"", "a\nb"} {
			if got, ok := NormalizeIgnorePattern(bad); ok {
				t.Errorf("%q: %q", bad, got)
			}
		}
	})
}

func TestArgumentValidation(t *testing.T) {
	t.Run("rejects option-looking and empty values", func(t *testing.T) {
		_, err := Arg("--upload-pack=x", "ref")
		errContains(t, err, "must not start")
		_, err = Arg("", "ref")
		errContains(t, err, "Missing")
		_, err = Arg("a\nb", "ref")
		errContains(t, err, "control")
		if got, err := Arg("feature/x", "ref"); err != nil || got != "feature/x" {
			t.Errorf("feature/x: %q, %v", got, err)
		}
	})
	t.Run("rejects whitespace in names", func(t *testing.T) {
		_, err := NameArg("a b", "branch name")
		errContains(t, err, "spaces")
	})
	t.Run("rejects paths outside the repo", func(t *testing.T) {
		for _, p := range []string{"../x", "/etc/passwd"} {
			_, err := RepoPaths("/repo", []string{p})
			errContains(t, err, "outside")
		}
		if got, err := RepoPaths("/repo", []string{"a", "a", "b/../c"}); err != nil || !reflect.DeepEqual(got, []string{"a", "b/../c"}) {
			t.Errorf("got %q, %v", got, err)
		}
		for p, want := range map[string]bool{"/repo/a/b": true, "/repository": false, "/repo/..hidden": true, "/": false} {
			if got := IsInside("/repo", p); got != want {
				t.Errorf("IsInside(/repo, %s) = %v", p, got)
			}
		}
		if got, err := RepoPaths("/repo", []string{"..hidden"}); err != nil || !reflect.DeepEqual(got, []string{"..hidden"}) {
			t.Errorf("..hidden: %q, %v", got, err)
		}
	})
	t.Run("splits remote refs using the longest remote name", func(t *testing.T) {
		if r, b, ok := SplitRemoteRef("origin/feature/x", []string{"origin", "up"}); !ok || r != "origin" || b != "feature/x" {
			t.Errorf("origin: %q %q %v", r, b, ok)
		}
		if r, b, ok := SplitRemoteRef("team/a/main", []string{"team", "team/a"}); !ok || r != "team/a" || b != "main" {
			t.Errorf("team/a: %q %q %v", r, b, ok)
		}
		if _, _, ok := SplitRemoteRef("nope/main", []string{"origin"}); ok {
			t.Error("nope/main split")
		}
	})
	t.Run("shell-quotes paths", func(t *testing.T) {
		if got := ShellQuote("/tmp/a b"); got != "'/tmp/a b'" {
			t.Errorf("got %s", got)
		}
		if got := ShellQuote("it's"); got != `'it'\''s'` {
			t.Errorf("got %s", got)
		}
	})
}

func TestParseWriteLog(t *testing.T) {
	t.Run("parses NUL separated records", func(t *testing.T) {
		rec := func(h, p, s, b string) string {
			return strings.Join([]string{h, h[:7], p, "Ann", "ann@x", "100", "Cid", "cid@x", "200", s, b}, "\x00")
		}
		commits := ParseWriteLog(rec(sha40("a"), "", "Root", "") + "\x00" + rec(sha40("b"), sha40("a"), "Child", "Body line\n\nMore\n") + "\x00")
		if len(commits) != 2 {
			t.Fatalf("%d commits", len(commits))
		}
		if c := commits[0]; c.SHA != sha40("a") || len(c.Parents) != 0 || c.Subject != "Root" || c.Body != "" || c.AuthorDate != 100 || c.CommitterDate != 200 {
			t.Errorf("root %+v", c)
		}
		if c := commits[1]; !reflect.DeepEqual(c.Parents, []string{sha40("a")}) || c.Subject != "Child" || c.Body != "Body line\n\nMore" {
			t.Errorf("child %+v", c)
		}
		if n := len(strings.Split(WriteLogFormat, "%x00")); n != 11 {
			t.Errorf("%d fields", n)
		}
	})
}

func TestConflictParsing(t *testing.T) {
	t.Run("maps XY codes and stages", func(t *testing.T) {
		for xy, want := range map[string]shared.ConflictKind{"UU": shared.ConflictBothModified, "DU": shared.ConflictDeletedByUs, "UD": shared.ConflictDeletedByThem} {
			if got, ok := KindFromXY(xy); !ok || got != want {
				t.Errorf("KindFromXY(%s) = %s, %v", xy, got, ok)
			}
		}
		if got, ok := KindFromXY("M."); ok {
			t.Errorf("M. is %s", got)
		}
		set := func(s ...int) map[int]bool {
			m := map[int]bool{}
			for _, x := range s {
				m[x] = true
			}
			return m
		}
		for _, c := range []struct {
			stages map[int]bool
			want   shared.ConflictKind
		}{
			{set(1, 2, 3), shared.ConflictBothModified},
			{set(2, 3), shared.ConflictBothAdded},
			{set(1, 2), shared.ConflictDeletedByThem},
			{set(1, 3), shared.ConflictDeletedByUs},
			{set(1), shared.ConflictBothDeleted},
			{set(3), shared.ConflictAddedByThem},
		} {
			if got := KindFromStages(c.stages); got != c.want {
				t.Errorf("KindFromStages(%v) = %s, want %s", c.stages, got, c.want)
			}
		}
	})
	t.Run("parses ls-files -u and status v2 records with spaces in paths", func(t *testing.T) {
		ls := "100644 " + sha40("a") + " 1\tdir/my file.txt\x00100644 " + sha40("b") + " 2\tdir/my file.txt\x00"
		want := []UnmergedEntry{{Mode: "100644", SHA: sha40("a"), Stage: 1, Path: "dir/my file.txt"}, {Mode: "100644", SHA: sha40("b"), Stage: 2, Path: "dir/my file.txt"}}
		if got := ParseUnmergedEntries(ls); !reflect.DeepEqual(got, want) {
			t.Errorf("ParseUnmergedEntries = %+v", got)
		}
		st := "1 .M N... 100644 100644 100644 " + sha40("a") + " " + sha40("a") + " other\x00u AA N... 000000 100644 100644 100644 " + sha40("0") + " " + sha40("b") + " " + sha40("c") + " dir/my file.txt\x00"
		if xy, ok := UnmergedXY(st, "dir/my file.txt"); !ok || xy != "AA" {
			t.Errorf("UnmergedXY = %q, %v", xy, ok)
		}
		if xy, ok := UnmergedXY(st, "other"); ok {
			t.Errorf("other: %q", xy)
		}
	})
	t.Run("extracts the merged branch from MERGE_MSG", func(t *testing.T) {
		for msg, want := range map[string]string{
			"Merge branch 'feature/x'\n\n# Conflicts:\n":   "feature/x",
			"Merge branch 'x' of github.com:a/b into main": "x",
			"Merge remote-tracking branch 'origin/main'":   "origin/main",
			"Merge tag 'v1.0'":                             "v1.0",
			"Merge commit '" + sha40("e") + "'":            "eeeeeee",
			"Custom message":                               "",
		} {
			if got, ok := MergeSourceFromMessage(msg); got != want || ok != (want != "") {
				t.Errorf("MergeSourceFromMessage(%q) = %q, %v", msg, got, ok)
			}
		}
		for msg, want := range map[string]string{
			"Merge branch 'main' of /tmp/origin.git":             "/tmp/origin.git",
			"Merge branch 'main' of github.com:a/b into feature": "github.com:a/b",
			"Merge branch 'main'":                                "",
		} {
			if got, ok := MergeSourceURL(msg); got != want || ok != (want != "") {
				t.Errorf("MergeSourceURL(%q) = %q, %v", msg, got, ok)
			}
		}
	})
	t.Run("detects binary buffers", func(t *testing.T) {
		if gitpkg.LooksBinary([]byte("text"), 8000) || !gitpkg.LooksBinary([]byte{1, 0, 2}, 8000) || gitpkg.LooksBinary(nil, 8000) {
			t.Error("LooksBinary")
		}
	})
}

func TestResolveTodo(t *testing.T) {
	all := func(actions ...shared.RebaseAction) []shared.RebaseTodoItem {
		var out []shared.RebaseTodoItem
		for i, c := range todoCommits {
			out = append(out, todoItem(actions[i], c.SHA[:1], ""))
		}
		return out
	}
	pick, squash, fixup, drop := shared.RebasePick, shared.RebaseSquash, shared.RebaseFixup, shared.RebaseDrop

	t.Run("resolves short shas and uses trusted subjects", func(t *testing.T) {
		var todo []shared.RebaseTodoItem
		for _, c := range todoCommits {
			todo = append(todo, shared.RebaseTodoItem{Action: pick, SHA: c.SHA[:8], Subject: "evil\nexec rm -rf /"})
		}
		out, err := ResolveTodo(todo, todoCommits)
		must(t, err)
		for i, c := range todoCommits {
			if out[i].SHA != c.SHA {
				t.Errorf("%d: %s", i, out[i].SHA)
			}
		}
		if out[0].Subject != "First" {
			t.Errorf("subject %q", out[0].Subject)
		}
	})
	t.Run("rejects unknown, duplicated and missing commits", func(t *testing.T) {
		_, err := ResolveTodo(append(all(pick, pick, pick, pick), todoItem(pick, "e", "")), todoCommits)
		errContains(t, err, "not one of")
		_, err = ResolveTodo([]shared.RebaseTodoItem{todoItem(pick, "a", ""), todoItem(pick, "a", ""), todoItem(pick, "b", ""), todoItem(pick, "c", "")}, todoCommits)
		errContains(t, err, "more than once")
		_, err = ResolveTodo([]shared.RebaseTodoItem{todoItem(pick, "a", ""), todoItem(pick, "b", "")}, todoCommits)
		errContains(t, err, "out of date")
		_, err = ResolveTodo(nil, todoCommits)
		errContains(t, err, "empty")
	})
	t.Run("rejects invalid actions", func(t *testing.T) {
		todo := all(pick, pick, pick, pick)
		todo[1].Action = "exec"
		_, err := ResolveTodo(todo, todoCommits)
		errContains(t, err, "Invalid rebase action")
	})
	t.Run("rejects a squash/fixup with nothing before it", func(t *testing.T) {
		_, err := ResolveTodo(all(squash, pick, pick, pick), todoCommits)
		errContains(t, err, "no earlier commit")
		_, err = ResolveTodo(all(drop, fixup, pick, pick), todoCommits)
		errContains(t, err, "no earlier commit")
		if _, err := ResolveTodo(all(drop, pick, fixup, squash), todoCommits); err != nil {
			t.Error(err)
		}
	})
	t.Run("allows dropping everything", func(t *testing.T) {
		if out, err := ResolveTodo(all(drop, drop, drop, drop), todoCommits); err != nil || len(out) != 4 {
			t.Errorf("got %d, %v", len(out), err)
		}
	})
}

func TestBuildTodo(t *testing.T) {
	lines := func(steps []TodoStep) []string {
		var out []string
		for _, s := range steps {
			if s.Kind == "line" {
				out = append(out, s.Text)
			} else {
				out = append(out, "AMEND "+strings.ReplaceAll(s.Message, "\n", "\\n"))
			}
		}
		return out
	}
	full := map[string]string{sha40("a"): "First\n\nBody A\n", sha40("b"): "Second\n", sha40("c"): "Third\n\nBody C\n", sha40("d"): "Fourth\n"}
	resolve := func(t *testing.T, items ...shared.RebaseTodoItem) []shared.RebaseTodoItem {
		t.Helper()
		out, err := ResolveTodo(items, todoCommits)
		must(t, err)
		return out
	}
	p, e, d, r, s, f := shared.RebasePick, shared.RebaseEdit, shared.RebaseDrop, shared.RebaseReword, shared.RebaseSquash, shared.RebaseFixup
	amends := func(steps []TodoStep) []TodoStep {
		var out []TodoStep
		for _, s := range steps {
			if s.Kind == "amend" {
				out = append(out, s)
			}
		}
		return out
	}

	t.Run("emits pick/edit/drop lines with subjects", func(t *testing.T) {
		items := resolve(t, todoItem(p, "b", ""), todoItem(e, "a", ""), todoItem(d, "c", ""), todoItem(p, "d", ""))
		want := []string{"pick " + sha40("b") + " Second", "edit " + sha40("a") + " First", "drop " + sha40("c") + " Third", "pick " + sha40("d") + " Fourth"}
		if got := lines(BuildTodo(items, full)); !reflect.DeepEqual(got, want) {
			t.Errorf("got %q", got)
		}
	})
	t.Run("turns reword into pick + amend", func(t *testing.T) {
		items := resolve(t, todoItem(r, "a", "New A\n\nBody"), todoItem(p, "b", ""), todoItem(p, "c", ""), todoItem(p, "d", ""))
		got := lines(BuildTodo(items, full))
		if len(got) < 2 || !reflect.DeepEqual(got[:2], []string{"pick " + sha40("a") + " First", `AMEND New A\n\nBody`}) {
			t.Errorf("got %q", got)
		}
	})
	t.Run("ignores reword without a message", func(t *testing.T) {
		items := resolve(t, todoItem(r, "a", "  "), todoItem(p, "b", ""), todoItem(p, "c", ""), todoItem(p, "d", ""))
		if a := amends(BuildTodo(items, full)); len(a) != 0 {
			t.Errorf("amends %+v", a)
		}
	})
	t.Run("combines squash messages when none is provided", func(t *testing.T) {
		items := resolve(t, todoItem(p, "a", ""), todoItem(s, "b", ""), todoItem(f, "c", ""), todoItem(p, "d", ""))
		if got := MessagesNeeded(items); !reflect.DeepEqual(got, []string{sha40("a"), sha40("b")}) {
			t.Errorf("needed %q", got)
		}
		want := []string{"pick " + sha40("a") + " First", "fixup " + sha40("b") + " Second", "fixup " + sha40("c") + " Third", `AMEND First\n\nBody A\n\nSecond\n`, "pick " + sha40("d") + " Fourth"}
		if got := lines(BuildTodo(items, full)); !reflect.DeepEqual(got, want) {
			t.Errorf("got %q", got)
		}
	})
	t.Run("uses the reword message as the base of a combined message", func(t *testing.T) {
		items := resolve(t, todoItem(r, "a", "Renamed"), todoItem(s, "b", ""), todoItem(p, "c", ""), todoItem(p, "d", ""))
		if got := MessagesNeeded(items); !reflect.DeepEqual(got, []string{sha40("b")}) {
			t.Errorf("needed %q", got)
		}
		if a := amends(BuildTodo(items, full)); len(a) == 0 || a[0] != (TodoStep{Kind: "amend", Message: "Renamed\n\nSecond\n"}) {
			t.Errorf("amends %+v", a)
		}
	})
	t.Run("uses the last provided squash message", func(t *testing.T) {
		items := resolve(t, todoItem(p, "a", ""), todoItem(s, "b", "Msg B"), todoItem(s, "c", "Msg C"), todoItem(p, "d", ""))
		if got := MessagesNeeded(items); len(got) != 0 {
			t.Errorf("needed %q", got)
		}
		if a := amends(BuildTodo(items, full)); !reflect.DeepEqual(a, []TodoStep{{Kind: "amend", Message: "Msg C"}}) {
			t.Errorf("amends %+v", a)
		}
	})
	t.Run("keeps the base message for fixup-only runs", func(t *testing.T) {
		items := resolve(t, todoItem(p, "a", ""), todoItem(f, "b", ""), todoItem(d, "c", ""), todoItem(f, "d", ""))
		want := []string{"pick " + sha40("a") + " First", "fixup " + sha40("b") + " Second", "drop " + sha40("c") + " Third", "fixup " + sha40("d") + " Fourth"}
		if got := lines(BuildTodo(items, full)); !reflect.DeepEqual(got, want) {
			t.Errorf("got %q", got)
		}
	})
	t.Run("applies a reword message after a fixup run", func(t *testing.T) {
		items := resolve(t, todoItem(r, "a", "R"), todoItem(f, "b", ""), todoItem(p, "c", ""), todoItem(p, "d", ""))
		got := lines(BuildTodo(items, full))
		if len(got) < 3 || !reflect.DeepEqual(got[:3], []string{"pick " + sha40("a") + " First", "fixup " + sha40("b") + " Second", "AMEND R"}) {
			t.Errorf("got %q", got)
		}
	})
}
