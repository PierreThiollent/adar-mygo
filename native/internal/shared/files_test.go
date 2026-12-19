package shared

import (
	"reflect"
	"regexp"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestFilesAdarEdits(t *testing.T) {
	t.Run("never takes Git’s own files for one", func(t *testing.T) {
		for _, p := range []string{".git", ".git/config", "/repo/.git/hooks/pre-commit", `C:\repo\.git\config`, "a/.GIT/b", "sub/.git", "/repo/GIT~1/config", "/repo/.git./config", "/repo/.git /x"} {
			if !IsGitInternal(p) {
				t.Errorf("IsGitInternal(%q) = false, want true", p)
			}
		}
		for _, p := range []string{".gitignore", ".github/workflows/ci.yml", "src/git/runner.ts", ".gitattributes", "a.git", "my.git/config", ".gitmodules", "..", ""} {
			if IsGitInternal(p) {
				t.Errorf("IsGitInternal(%q) = true, want false", p)
			}
		}
	})

	t.Run("reads the content of a version, whenever the file was looked at", func(t *testing.T) {
		// The TS null and undefined are "" here.
		for in, want := range map[string]string{"abc.12.1700000000000": "abc", "abc": "abc", "": ""} {
			if got := ContentOf(in); got != want {
				t.Errorf("ContentOf(%q) = %q, want %q", in, got, want)
			}
		}
	})

	t.Run("finds the line endings an editor would not keep", func(t *testing.T) {
		for in, want := range map[string]bool{"a\r\nb\r\n": false, "a\nb": false, "a\rb": true, "a\r\nb\r": true} {
			if got := HasLoneCarriageReturn(in); got != want {
				t.Errorf("HasLoneCarriageReturn(%q) = %v, want %v", in, got, want)
			}
		}
	})

	t.Run("names a file by the end of its path", func(t *testing.T) {
		for in, want := range map[string]string{"/a/b/c.ts": "c.ts", `C:\a\b.txt`: "b.txt", ".env": ".env", "/a/b/": "b"} {
			if got := BaseName(in); got != want {
				t.Errorf("BaseName(%q) = %q, want %q", in, got, want)
			}
		}
	})

	t.Run("splits a path from the line and column a program writes after it", func(t *testing.T) {
		at := func(p string, line, column int) PathPosition {
			return PathPosition{Path: p, FilePosition: FilePosition{Line: line, Column: column}}
		}
		for in, want := range map[string]PathPosition{
			"src/a.ts:12:3":  at("src/a.ts", 12, 3),
			"src/a.ts:12":    at("src/a.ts", 12, 0),
			"src/a.ts(12,3)": at("src/a.ts", 12, 3),
			"src/a.ts(12)":   at("src/a.ts", 12, 0),
			"src/a.ts":       at("src/a.ts", 0, 0),
			"src/a.ts:0":     at("src/a.ts:0", 0, 0),
			":12":            at(":12", 0, 0),
			// A Windows drive is no line.
			`C:\a\b.ts`:   at(`C:\a\b.ts`, 0, 0),
			`C:\a\b.ts:7`: at(`C:\a\b.ts`, 7, 0),
		} {
			if got := SplitPosition(in); got != want {
				t.Errorf("SplitPosition(%q) = %+v, want %+v", in, got, want)
			}
		}
	})

	t.Run("takes the full paths a command line starts Adar with", func(t *testing.T) {
		for _, c := range []struct{ argv, want []string }{
			{[]string{"/opt/Adar/adar", "--no-sandbox", "/home/me/plan.txt", "relative.txt", "--open-repo=/x/y.txt", "/home/me/plan.txt", "/home/me/code"}, []string{"/home/me/plan.txt", "/home/me/code"}},
			{[]string{`C:\Adar\Adar.exe`, `C:\docs\plan.json`, `\\server\share\a.ts`}, []string{`C:\docs\plan.json`, `\\server\share\a.ts`}},
			{[]string{"adar", "file:///home/me/my%20plan.md", "file://server/share/a.md", "file:///home/me/a.txt"}, []string{"/home/me/my plan.md", "/home/me/a.txt"}},
			// The program itself is never one, nor is what has a NUL in it.
			{[]string{"/tmp/odd.txt"}, nil},
			{[]string{"adar", "/tmp/a\x00b", "file:///tmp/a%00b"}, nil},
		} {
			if got := ParsePathArgs(c.argv); len(got)+len(c.want) > 0 && !reflect.DeepEqual(got, c.want) {
				t.Errorf("ParsePathArgs(%q) = %q, want %q", c.argv, got, c.want)
			}
		}
	})
}

func TestADraft(t *testing.T) {
	t.Run("is named by its first line with something on it", func(t *testing.T) {
		for in, want := range map[string]string{
			"Check the rate rounding\n- with Ane":  "Check the rate rounding",
			"\n\r\n   \n\t  TODO tomorrow  \nmore": "TODO tomorrow",
			"":                                     "",
			" \n\n\t":                              "",
			"old Mac\rsecond":                      "old Mac",
		} {
			if got := DraftTitle(in); got != want {
				t.Errorf("DraftTitle(%q) = %q, want %q", in, got, want)
			}
		}
	})

	t.Run("has a name that is short and holds nothing that would not show", func(t *testing.T) {
		// TS counts UTF-16 units: 80 there is 80 characters here, the … included.
		long := DraftTitle(strings.Repeat("x", 300))
		if n := utf8.RuneCountInString(long); n != 80 || !strings.HasSuffix(long, "…") {
			t.Errorf("a long title: %q (%d characters), want 80 ending with …", long, n)
		}
		// Control characters and the marks that turn text around are no part of a name.
		if got := DraftTitle("a\x07b\u202ec\x1b[31m"); got != "a b c [31m" {
			t.Errorf("got %q, want %q", got, "a b c [31m")
		}
		if got := DraftTitle("\u200f\u2066"); got != "" {
			t.Errorf("got %q, want empty", got)
		}
	})

	t.Run("offers a file name made of its own", func(t *testing.T) {
		for in, want := range map[string]string{
			"Check the rate rounding with Ane":     "Check the rate rounding with Ane.txt",
			"":                                     "untitled.txt",
			"curl -s localhost:4321/api/rooms?x=1": "curl -s localhost 4321 api rooms x=1.txt",
			"../../etc/passwd":                     "etc passwd.txt",
			"--force":                              "force.txt",
			"...":                                  "untitled.txt",
			"notes.":                               "notes.txt",
		} {
			if got := DraftFileName(in); got != want {
				t.Errorf("DraftFileName(%q) = %q, want %q", in, got, want)
			}
		}
		if got := DraftFileName(DraftTitle(strings.Repeat("y", 300))); got == "" || utf8.RuneCountInString(got) > 64 {
			t.Errorf("a long title's file name: %q, want at most 64 characters", got)
		}
	})
}

func TestTheNameOfANewFileOrFolder(t *testing.T) {
	t.Run("may be a name, or a path of folders to it", func(t *testing.T) {
		for _, name := range []string{"todo.md", " todo.md ", "notes/todo.md", "a/b/c/d.ts", ".env.local", "with space.txt", "~backup", "archivo-ñ.txt", "src/lib/", ".gitignore", ".github/workflows/ci.yml"} {
			if got := CheckNewPath(name); got != "" {
				t.Errorf("CheckNewPath(%q) = %q, want accepted", name, got)
			}
		}
	})

	t.Run("says why what was typed will not do", func(t *testing.T) {
		for _, c := range []struct{ in, want string }{
			{"", `^Type a name$`},
			{"   ", `^Type a name$`},
			{`a\b`, `with /`},
			{"/etc/passwd", `full path`},
			{`C:\x`, `.`},
			{"C:/x", `full path`},
			{"~/x", `full path`},
			{"..", `\. or \.\.`},
			{"a/../b", `\. or \.\.`},
			{"./a", `\. or \.\.`},
			{"a//b", `no name`},
			{"a/ /b", `no name`},
			{"a\nb", `control`},
			{"tab\there", `control`},
			{".git", `Git`},
			// A name that some file systems would read as .git, with a character that does not show.
			{".g\u200cit/hooks/pre-commit", `do not show`},
			{"a\u202etxt.exe", `do not show`},
			{"a\ufeffx", `do not show`},
			{".git/hooks/pre-commit", `Git`},
			{"sub/.GIT/config", `Git`},
			{strings.Repeat("x", 256), `too long`},
			{strings.Repeat("ñ", 128), `too long`},
			{strings.Repeat("a/", 32) + "a", `too many`},
		} {
			if got := CheckNewPath(c.in); !regexp.MustCompile(c.want).MatchString(got) {
				t.Errorf("CheckNewPath(%q) = %q, want it to match %s", c.in, got, c.want)
			}
		}
	})
}
