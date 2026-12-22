package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestFindShortcutUsesTheOpenFileNotTheGraph(t *testing.T) {
	repo := realTempDir(t)
	file := filepath.Join(repo, "notes.txt")
	if err := os.WriteFile(file, []byte("first needle\nsecond needle\n"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"add", "notes.txt"}, {"-c", "user.name=Test", "-c", "user.email=t@example.com", "commit", "-qm", "Base"}} {
		if out, err := runTestGit(repo, args...); err != nil {
			t.Fatalf("git %v: %s (%v)", args, out, err)
		}
	}
	a, p := newTestApp(t, map[string]string{"trusted.json": `{"version":1,"repos":[` + quoted(repo) + `]}`})
	p.picked = repo
	tt := ui.NewTester(a.view, 1440, 900)
	if err := tt.Click("Open a repository"); err != nil {
		t.Fatal(err)
	}
	frames(tt, 4)
	a.editFile(repo, "notes.txt")
	frames(tt, 4)
	if err := tt.Click("Find a file"); err != nil {
		t.Fatal(err)
	}
	mod, key, ok := parseShortcut("Mod+F")
	if !ok {
		t.Fatal("missing find shortcut")
	}
	tt.KeyPress(mod, key)
	frames(tt, 4)
	if a.searchOpen.Peek() || a.filesOpen.Peek()[repo] != "notes.txt" {
		t.Fatal("opening Find should keep Files active")
	}
	tt.KeyPress(mod, ui.KeyA)
	tt.Type("needle")
	frames(tt, 4)
	d := a.docs[file]
	if count, _ := d.state.FindMatches(); count != 2 {
		t.Fatalf("expected two matches in the editor: %d; %q", count, tt.Texts())
	}
	_, first := d.state.FindMatches()
	tt.KeyPress(0, ui.KeyEnter)
	frames(tt, 3)
	if _, next := d.state.FindMatches(); next == first {
		t.Fatalf("Enter should move to the next match, still at %d", next)
	}
	tt.KeyPress(0, ui.KeyEscape)
	frames(tt, 3)
	if a.filesOpen.Peek()[repo] != "notes.txt" {
		t.Fatal("Escape should close Find before it closes Files")
	}
	a.closeFiles(repo)
	frames(tt, 3)
	tt.KeyPress(mod, key)
	frames(tt, 3)
	if !a.searchOpen.Peek() {
		t.Fatal("Find should still open the graph search outside Files")
	}
}
