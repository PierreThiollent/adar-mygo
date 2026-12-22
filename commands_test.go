package main

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/PierreThiollent/adar-mygo/internal/shared"

	"github.com/egoist/mygo/ui"
)

func TestCommands(t *testing.T) {
	t.Run("every item of the menu bar runs a command", func(t *testing.T) {
		a, _ := newTestApp(t, nil)
		for _, goos := range []string{"darwin", "linux", "windows"} {
			for _, sec := range appMenuSections(goos) {
				for _, e := range sec.entries {
					if e.id == "" {
						continue
					}
					c, ok := a.commandByID(e.id)
					if !ok {
						t.Errorf("%s: no command %q", sec.label, e.id)
						continue
					}
					// Undo and Redo leave Mod+Z to the Edit menu's, which undoes typing; the window takes it otherwise.
					if e.shortcut != "" && e.shortcut != c.shortcut {
						t.Errorf("%s: the menu writes %q for %s, the command %q", sec.label, e.shortcut, e.id, c.shortcut)
					}
				}
			}
		}
	})
	t.Run("reads each shortcut, and writes it as each system does", func(t *testing.T) {
		a, _ := newTestApp(t, nil)
		for _, c := range a.commands() {
			if c.shortcut == "" {
				continue
			}
			if _, _, ok := parseShortcut(c.shortcut); !ok {
				t.Errorf("%s: cannot read %q", c.id, c.shortcut)
			}
		}
		eq(t, "mac", shortcutLabelOn("Mod+Shift+S", "darwin"), "⌘⇧S")
		eq(t, "mac arrows", shortcutLabelOn("Mod+Shift+Down", "darwin"), "⌘⇧↓")
		eq(t, "windows", shortcutLabelOn("Mod+Shift+S", "windows"), "Ctrl+Shift+S")
		eq(t, "accelerator", accelerator("Mod+Alt+N"), "CmdOrCtrl+Alt+N")
	})
	t.Run("zooms through Electron's steps", func(t *testing.T) {
		a, _ := newTestApp(t, nil)
		a.zoomStep(1)
		eq(t, "in", a.settings.Peek().Zoom, 1.1)
		a.zoomStep(1)
		eq(t, "in again", a.settings.Peek().Zoom, 1.25)
		a.setZoom(1)
		a.zoomStep(-1)
		eq(t, "out", a.settings.Peek().Zoom, 0.9)
	})
}

func TestCommandPalette(t *testing.T) {
	t.Run("finds a file and opens it in Files", func(t *testing.T) {
		repo := actionRepo(t)
		if err := os.WriteFile(filepath.Join(repo, "notes.txt"), []byte("Notes"), 0644); err != nil {
			t.Fatal(err)
		}
		a := actionApp(t, repo)
		tt := ui.NewTester(a.view, 1440, 900)
		tt.Frame()
		tt.KeyPress(ui.Cmd, ui.KeyP)
		tt.Frame()
		tt.Type("notes.tx")
		tt.Frame()
		if !tt.HasText("notes.txt") {
			t.Fatalf("missing file: %q", tt.Texts())
		}
		tt.KeyPress(0, ui.KeyEnter)
		tt.Frame()
		if a.filesOpen.Peek()[repo] != "notes.txt" || a.paletteOpen.Peek() {
			t.Fatal("file not opened")
		}
	})
	t.Run("puts five prefixes before commands unless searching by path", func(t *testing.T) {
		a := new(app)
		listing := &shared.FileListing{}
		for i := range 25 {
			listing.Files = append(listing.Files, fmt.Sprintf("src/push%d.ts", i))
		}
		entries := []paletteEntry{{label: "Push", id: "cmd:push"}, {label: "src/push", id: "cmd:path"}}
		hits := a.paletteResults(entries, "push", "repo", listing)
		if len(hits) != 22 || hits[5].item.id != "cmd:push" {
			t.Fatalf("prefix order: %v", hits)
		}
		hits = a.paletteResults(entries, "src/push", "repo", listing)
		if len(hits) != 21 || hits[20].item.id != "cmd:path" || hits[0].item.detail != "src" {
			t.Fatalf("path order: %v", hits)
		}
	})
	t.Run("opens with Mod+P, finds a command by its name and runs it", func(t *testing.T) {
		repo := realTempDir(t)
		for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"-c", "user.name=A", "-c", "user.email=a@x", "commit", "-q", "--allow-empty", "-m", "first"}, {"branch", "feature"}} {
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
		tt.KeyPress(ui.Cmd, ui.KeyP)
		tt.Frame()
		shot(t, tt, "palette")
		for _, text := range []string{"REMOTE", "Fetch All", "Pull (rebase)", "navigate"} {
			if !tt.HasText(text) {
				t.Errorf("no %q in %q", text, tt.Texts())
			}
		}
		tt.Type("toggle left")
		tt.Frame()
		shot(t, tt, "palette-query")
		if !tt.HasText("View") {
			t.Errorf("no group shown for a query in %q", tt.Texts())
		}
		tt.KeyPress(0, ui.KeyEnter)
		tt.Frame()
		if !a.leftHidden.Peek() || a.paletteOpen.Peek() {
			t.Errorf("left hidden %v, palette open %v", a.leftHidden.Peek(), a.paletteOpen.Peek())
		}
		// The command run comes first next time, and the branches are found by name.
		tt.KeyPress(ui.Cmd, ui.KeyP)
		tt.Frame()
		if !tt.HasText("RECENTLY USED") {
			t.Errorf("no recent commands in %q", tt.Texts())
		}
		tt.Type("feature")
		tt.Frame()
		tt.KeyPress(0, ui.KeyEnter)
		for range 3 {
			tt.Frame()
		}
		if b := a.currentBranch(repo); b != "feature" {
			t.Errorf("on %q after checking out feature", b)
		}
	})
}
