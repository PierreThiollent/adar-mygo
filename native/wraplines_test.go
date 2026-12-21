package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

func TestWrapLongLinesInDiff(t *testing.T) {
	repo := realTempDir(t)
	file := filepath.Join(repo, "file.txt")
	write := func(content string) {
		t.Helper()
		if err := os.WriteFile(file, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	git := func(args ...string) {
		t.Helper()
		if out, err := runTestGit(repo, append([]string{"-c", "user.name=Test", "-c", "user.email=t@example.com"}, args...)...); err != nil {
			t.Fatalf("git %v: %s (%v)", args, out, err)
		}
	}
	git("init", "-q", "-b", "main")
	write("short line\nnext line\n")
	git("add", "file.txt")
	git("commit", "-qm", "Base")
	original := strings.Repeat("a long line ", 60) + "\nnext line\n"
	write(original)
	a, _ := newTestApp(t, map[string]string{
		"trusted.json":  `{"version":1,"repos":["` + repo + `"]}`,
		"settings.json": `{"diffViewMode":"split"}`,
	})
	var state *editor.DiffState
	tt := ui.NewTester(func() {
		a.diffPane(repo, shared.DiffTarget{Kind: shared.DiffUnstaged, Path: "file.txt"}, func(p diffParts) { state = p.state })
	}, 640, 480)
	frames(tt, 5)
	if state == nil || state.New.String() != original || state.Layout != editor.DiffSplit || state.Wrap {
		t.Fatal("expected an unwrapped split diff")
	}
	before := state.LineTop(editor.DiffNew, 1)
	a.update(map[string]any{"wrapLongLines": true})
	frames(tt, 5)
	after := state.LineTop(editor.DiffNew, 1)
	if !state.Wrap || after <= before || after != state.LineTop(editor.DiffOld, 1) || state.New.String() != original {
		t.Fatalf("expected wrapping and matching context line positions without text changes: before %v, new %v, old %v", before, after, state.LineTop(editor.DiffOld, 1))
	}
}
