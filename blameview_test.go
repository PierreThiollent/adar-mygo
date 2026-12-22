package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestBlameScrollsSideways(t *testing.T) {
	eq(t, "columns", codeColumns("\ta日本é"), 4+1+4+1)
	// The width of the code is Geist Mono's.
	if err := registerFonts(); err != nil {
		t.Fatal(err)
	}
	a, tt, repo, _, _ := newNoticeApp(t)
	long := "\tx := \"" + strings.Repeat("a long line ", 20) + "END\""
	if err := os.WriteFile(filepath.Join(repo, "a.go"), []byte("package main\n\nfunc main() {\n"+long+"\n\t_ = x\n}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := runTestGit(repo, "add", "."); err != nil {
		t.Fatal(err)
	}
	if _, err := runTestGit(repo, "-c", "user.name=Ada", "-c", "user.email=ada@x", "commit", "-q", "-m", "Write a.go"); err != nil {
		t.Fatal(err)
	}
	a.openBlame(repo, "a.go", "")
	for range 4 {
		tt.Frame()
	}
	shot(t, tt, "blame-start")
	commit, ok := tt.Find("Write a.go")
	code, found := tt.Find("package main")
	if !ok || !found {
		t.Fatalf("no blame in %q", tt.Texts())
	}
	tt.Scroll(ui.Point{X: code.X + 40, Y: code.Y + 5}, 5000, 0)
	for range 3 {
		tt.Frame()
	}
	shot(t, tt, "blame-end")
	if commit.H < 5 || code.H < 5 {
		t.Errorf("the lines have no room: %+v, %+v", commit, code)
	}
	if now, _ := tt.Find("Write a.go"); int(now.X) != int(commit.X) {
		t.Errorf("the commit moved from %v to %v", commit.X, now.X)
	}
	// Its end is in view, not cut, with a margin after it.
	w := float32(codeColumns(long)) * blameColumnW
	if end, ok := tt.Find(expandTabs(long)); !ok || end.X+blameCodeLeft+w > 1060-blameCodeRight || end.X+blameCodeLeft+w < 1020 {
		t.Errorf("the long line ends at %v (%v)", end.X+blameCodeLeft+w, ok)
	}
	if now, _ := tt.Find("package main"); now.X >= code.X {
		t.Errorf("the code stayed at %v", now.X)
	}
}
