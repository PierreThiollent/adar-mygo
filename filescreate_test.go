package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestCreateFileAndFolderFromFilesTree(t *testing.T) {
	repo := realTempDir(t)
	for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"-c", "user.name=Test", "-c", "user.email=t@example.com", "commit", "-q", "--allow-empty", "-m", "Base"}} {
		if out, err := runTestGit(repo, args...); err != nil {
			t.Fatalf("git %v: %s (%v)", args, out, err)
		}
	}
	a, p := newTestApp(t, map[string]string{"trusted.json": `{"version":1,"repos":[` + quoted(repo) + `]}`})
	p.picked = repo
	tt := ui.NewTester(a.view, 1440, 900)
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatalf("%v; %q", err, tt.Texts())
		}
	}
	menu := func(label string) {
		t.Helper()
		if err := tt.ChooseMenuItem(label); err != nil {
			t.Fatalf("%v; %q", err, tt.Texts())
		}
	}
	enter := func(value string) {
		t.Helper()
		tt.Type(value)
		tt.KeyPress(0, ui.KeyEnter)
		frames(tt, 4)
	}
	click("Open a repository")
	frames(tt, 4)
	a.editFile(repo, "")
	frames(tt, 3)
	click("Create in repository")
	menu("New Folder…")
	frames(tt, 3)
	enter("notes")
	if fi, err := os.Stat(filepath.Join(repo, "notes")); err != nil || !fi.IsDir() || !tt.HasExactText("notes") {
		t.Fatalf("folder should exist and be visible: %v; %q", err, tt.Texts())
	}
	if err := tt.RightClick("notes"); err != nil {
		t.Fatal(err)
	}
	menu("New File…")
	frames(tt, 3)
	enter("../outside.txt")
	if !tt.HasExactText("A name cannot be . or ..") {
		t.Fatalf("missing validation error: %q", tt.Texts())
	}
	tt.KeyPress(ui.Cmd, ui.KeyA)
	enter("todo.txt")
	file := filepath.Join(repo, "notes", "todo.txt")
	if b, err := os.ReadFile(file); err != nil || len(b) != 0 || a.filesOpen.Peek()[repo] != "notes/todo.txt" {
		t.Fatalf("expected to open the empty file: %q, %v, %v; %q", b, err, a.filesOpen.Peek(), tt.Texts())
	}
	if err := os.WriteFile(file, []byte("Keep me"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := tt.RightClick("notes"); err != nil {
		t.Fatal(err)
	}
	menu("New File…")
	frames(tt, 3)
	enter("todo.txt")
	if !tt.HasText("todo.txt is already in notes") {
		t.Fatalf("missing collision message: %q", tt.Texts())
	}
	if b, err := os.ReadFile(file); err != nil || string(b) != "Keep me" {
		t.Fatalf("existing file changed: %q %v", b, err)
	}
	click("Cancel creation")
	frames(tt, 2)
	if _, ok := tt.AccessNamed("New file path"); ok {
		t.Fatal("creation still open after cancel")
	}
}
