package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestTheMarkdownReader(t *testing.T) {
	t.Run("reads a document over the window, with its outline and its source, and follows a link to another", func(t *testing.T) {
		dir := realTempDir(t)
		readme := filepath.Join(dir, "README.md")
		plan := filepath.Join(dir, "PLAN.md")
		must := func(path, text string) {
			t.Helper()
			if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		must(readme, "# Adar\n\nA git client. See [the plan](PLAN.md).\n\n## Install\n\nRun `make`.\n\n## Use\n\n- one\n- two\n")
		must(plan, "# Plan\n\nPort everything.\n")
		a, _ := newTestApp(t, nil)
		tt := ui.NewTester(a.view, 1440, 900)
		tt.Frame()
		a.openMarkdown(readme, "", false)
		for range 4 {
			tt.Frame()
		}
		shot(t, tt, "markdown")
		for _, text := range []string{"README.md", "Preview", "Source", "Install", "A git client. See "} {
			if !tt.HasText(text) {
				t.Errorf("no %q in %q", text, tt.Texts())
			}
		}
		a.openMarkdown(plan, "", true)
		for range 3 {
			tt.Frame()
		}
		if !tt.HasText("Port everything.") {
			t.Errorf("no plan in %q", tt.Texts())
		}
		a.markdownBack()
		tt.Frame()
		if doc := a.mdDoc.Peek(); doc == nil || doc.path != readme {
			t.Errorf("back on %+v", doc)
		}
		tt.KeyPress(0, ui.KeyEscape)
		tt.Frame()
		if a.mdDoc.Peek() != nil {
			t.Error("the document stays after Escape")
		}
	})
}

func TestTheMarkdownPreviewInFiles(t *testing.T) {
	t.Run("shows a Markdown file as it reads in place of its text, following what is typed", func(t *testing.T) {
		repo := realTempDir(t)
		doc := filepath.Join(repo, "README.md")
		if err := os.WriteFile(doc, []byte("# Title\n\nSome text.\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"add", "."}, {"-c", "user.name=A", "-c", "user.email=a@x", "commit", "-q", "-m", "first"}} {
			if _, err := runTestGit(repo, args...); err != nil {
				t.Fatal(err)
			}
		}
		a, p := newTestApp(t, map[string]string{"trusted.json": `{"version":1,"repos":[` + quoted(repo) + `]}`})
		p.picked = repo
		tt := ui.NewTester(a.view, 1440, 900)
		if err := tt.Click("Open a repository"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		a.editFile(repo, "README.md")
		tt.Frame()
		if err := tt.Click("Preview"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if a.mdDoc.Peek() != nil {
			t.Error("the preview opened over the window")
		}
		if !tt.HasText("Some text.") || !tt.HasText("Edit") {
			t.Errorf("no preview in %q", tt.Texts())
		}
		d := a.docs[doc]
		d.state.Buffer.Edit(editorEdit(d.state.Buffer.Len(), "\nTyped later.\n"))
		tt.Advance(400 * time.Millisecond)
		tt.Frame()
		shot(t, tt, "files-preview")
		if !tt.HasText("Typed later.") {
			t.Errorf("the preview did not follow the text: %q", tt.Texts())
		}
	})
}
