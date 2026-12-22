package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestFilesExpandIgnoredFoldersOnDemand(t *testing.T) {
	repo := realTempDir(t)
	files := map[string]string{
		".gitignore":                "/vendor/\n",
		"vendor/first.txt":          "first\n",
		"vendor/package/nested.txt": "nested\n",
	}
	for rel, text := range files {
		file := filepath.Join(repo, rel)
		if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"add", ".gitignore"}, {"-c", "user.name=Test", "-c", "user.email=t@example.com", "commit", "-qm", "Base"}} {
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
		frames(tt, 4)
	}
	click("Open a repository")
	a.editFile(repo, "")
	frames(tt, 4)
	if !tt.HasExactText("vendor") || tt.HasExactText("first.txt") {
		t.Fatalf("folder should start collapsed, %q", tt.Texts())
	}
	click("vendor")
	if !tt.HasExactText("first.txt") || !tt.HasExactText("package") || tt.HasExactText("nested.txt") {
		t.Fatalf("only direct children should be shown, %q", tt.Texts())
	}
	click("package")
	if !tt.HasExactText("nested.txt") {
		t.Fatalf("ignored child not shown, %q", tt.Texts())
	}
	click("nested.txt")
	if got := a.filesOpen.Peek()[repo]; got != "vendor/package/nested.txt" {
		t.Fatalf("selected path = %q", got)
	}
	if d := a.docs[filepath.Join(repo, "vendor/package/nested.txt")]; d == nil || d.state.Buffer.String() != "nested\n" {
		t.Fatal("ignored file contents missing from the editor")
	}
	a.closeFiles(repo)
	frames(tt, 3)
	a.toggleFiles(repo)
	frames(tt, 4)
	if !tt.HasExactText("first.txt") || !tt.HasExactText("nested.txt") {
		t.Fatalf("reopened Files should reveal the file and its parents, %q", tt.Texts())
	}
}
