package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

// historyRepo is a repository where a.go was written, renamed to b.go, then changed.
func historyRepo(t *testing.T) string {
	t.Helper()
	repo := realTempDir(t)
	git := func(args ...string) {
		t.Helper()
		if _, err := runTestGit(repo, append([]string{"-c", "user.name=Ada", "-c", "user.email=ada@x"}, args...)...); err != nil {
			t.Fatal(err)
		}
	}
	write := func(name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(repo, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	git("init", "-q", "-b", "main")
	write("a.go", "package main\n\nfunc main() {\n\tprintln(\"one\")\n}\n")
	git("add", ".")
	git("commit", "-q", "-m", "Write a.go")
	git("mv", "a.go", "b.go")
	git("commit", "-q", "-m", "Rename a.go to b.go")
	write("b.go", "package main\n\nfunc main() {\n\tprintln(\"one\")\n\tprintln(\"two\")\n}\n")
	git("commit", "-q", "-am", "Say two")
	write("b.go", "package main\n\nfunc main() {\n\tprintln(\"one\")\n\tprintln(\"two\")\n\tprintln(\"three\")\n}\n")
	return repo
}

func TestFileHistoryAndBlame(t *testing.T) {
	t.Run("lists a file's commits across its rename, with the diff of the one chosen, then blames it", func(t *testing.T) {
		repo := historyRepo(t)
		a, p := newTestApp(t, map[string]string{"trusted.json": `{"version":1,"repos":[` + quoted(repo) + `]}`})
		p.picked = repo
		tt := ui.NewTester(a.view, 1440, 900)
		if err := tt.Click("Open a repository"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		a.openFileHistory(repo, "b.go")
		for range 4 {
			tt.Frame()
		}
		shot(t, tt, "history")
		for _, text := range []string{"File History", "3 commits", "Say two", "Rename a.go to b.go", "Write a.go", "View Commit"} {
			if !tt.HasText(text) {
				t.Errorf("no %q in %q", text, tt.Texts())
			}
		}
		if err := tt.Click("Rename a.go to b.go"); err != nil {
			t.Fatal(err)
		}
		for range 4 {
			tt.Frame()
		}
		shot(t, tt, "history-rename")
		if !tt.HasText("renamed from a.go") {
			t.Errorf("no rename in %q", tt.Texts())
		}
		if err := tt.Click("Blame"); err != nil {
			t.Fatal(err)
		}
		for range 4 {
			tt.Frame()
		}
		shot(t, tt, "blame")
		for _, text := range []string{"Working tree", "Uncommitted changes", "Write a.go", "Say two"} {
			if !tt.HasText(text) {
				t.Errorf("no %q in %q", text, tt.Texts())
			}
		}
		tt.KeyPress(0, ui.KeyEscape)
		tt.Frame()
		if v := a.fileViews.Peek()[repo]; v != nil {
			t.Errorf("still showing %+v after Escape", *v)
		}
	})
}
