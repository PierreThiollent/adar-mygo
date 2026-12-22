package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// editorEdit inserts text at offset.
func editorEdit(offset int, text string) editor.Edit {
	return editor.Edit{Start: offset, End: offset, Text: text}
}

func TestTheFilesView(t *testing.T) {
	t.Run("edits a file of the repository, saves it with Mod+S, and follows what something else writes", func(t *testing.T) {
		repo := realTempDir(t)
		file := filepath.Join(repo, "src", "notes.md")
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte("# Notes\n"), 0o644); err != nil {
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
		a.editFile(repo, "src/notes.md")
		for range 3 {
			tt.Frame()
		}
		for _, text := range []string{"src", "notes.md", "Save"} {
			if !tt.HasText(text) {
				t.Errorf("no %q in %q", text, tt.Texts())
			}
		}
		d := a.docs[file]
		if d == nil || d.phase != docReady || d.state.Buffer.String() != "# Notes\n" {
			t.Fatalf("doc %+v", d)
		}
		d.state.Buffer.Edit(editorEdit(len("# Notes\n"), "More.\n"))
		a.update(map[string]any{"wrapLongLines": true})
		tt.Frame()
		if !d.state.SoftWrap || d.state.Buffer.String() != "# Notes\nMore.\n" || !d.state.Buffer.Modified() {
			t.Fatal("wrapping the editor must preserve unsaved changes")
		}
		tt.Advance(400 * time.Millisecond)
		tt.Frame()
		shot(t, tt, "files")
		if !d.dirty {
			t.Error("not marked as not saved")
		}
		a.saveDoc(file)
		tt.Frame()
		if got, _ := os.ReadFile(file); string(got) != "# Notes\nMore.\n" {
			t.Errorf("saved %q", got)
		}
		if d.dirty || d.state.Buffer.Modified() {
			t.Error("still not saved after saving")
		}
		// Something else writes the file: the text, saved, follows it.
		if err := os.WriteFile(file, []byte("# Notes\nRewritten by an agent.\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		a.checkDisk(file)
		tt.Frame()
		if got := d.state.Buffer.String(); got != "# Notes\nRewritten by an agent.\n" {
			t.Errorf("text %q after the file changed", got)
		}
		// With changes of its own, it says so instead.
		d.state.Buffer.Edit(editorEdit(0, "x"))
		if err := os.WriteFile(file, []byte("again\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		a.checkDisk(file)
		tt.Frame()
		if d.disk != diskChanged || !tt.HasText("Keep my text") {
			t.Errorf("disk %q, texts %q", d.disk, tt.Texts())
		}
		shot(t, tt, "files-changed")
		tt.KeyPress(0, ui.KeyEscape)
		tt.Frame()
		if _, open := a.filesOpen.Peek()[repo]; open {
			t.Error("the Files view stays after Escape")
		}
	})
}
