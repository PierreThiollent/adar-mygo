package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestFilesInteraction(t *testing.T) {
	repo := actionRepo(t)
	file := filepath.Join(repo, "long.txt")
	if err := os.WriteFile(file, []byte(strings.Repeat("one long line of text in the editor\n", 500)), 0600); err != nil {
		t.Fatal(err)
	}
	a, p := newTestApp(t, nil)
	p.picked = repo
	tt := ui.NewTester(a.view, 1440, 900)
	if err := tt.Click("Open a repository"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if _, ok := tt.Find("Filter branches"); !ok {
		t.Fatal("missing Git panel before opening Files")
	}
	a.editFile(repo, "long.txt")
	for range 3 {
		tt.Frame()
	}
	if _, ok := tt.Find("Filter branches"); ok {
		t.Error("Git panel still visible beside the file tree")
	}
	if !tt.HasText("long.txt") {
		t.Fatal("file not open")
	}
	a.runCommand("toggle-left-panel")
	tt.Frame()
	if !a.treeHidden.Peek() || a.leftHidden.Peek() {
		t.Fatal("left panel command should only hide the file tree")
	}
	a.runCommand("toggle-left-panel")
	tt.Frame()
	st := a.docs[file].state
	point := ui.Point{X: 650, Y: 310}
	tt.Press(point, 0)
	tt.Release(point)
	tt.Scroll(point, 0, 350)
	tt.Frame()
	if st.ScrollY() <= 0 {
		t.Error("file did not scroll")
	}
	if n := len(st.SelectedText()); n != 0 {
		t.Errorf("scroll selected %d bytes", n)
	}
	tt.Press(point, 0)
	a.docsChanged()
	tt.Frame()
	end := ui.Point{X: 690, Y: 390}
	tt.MoveTo(end)
	tt.Release(end)
	selected := st.SelectedText()
	if selected == "" {
		t.Fatal("normal drag did not select")
	}
	tt.Scroll(point, 0, 250)
	if st.SelectedText() != selected {
		t.Error("scroll changed the existing selection")
	}
	a.closeFiles(repo)
	tt.Frame()
	if _, ok := tt.Find("Filter branches"); !ok {
		t.Error("Git panel did not return")
	}
}
