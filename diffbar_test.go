package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PierreThiollent/adar-mygo/internal/shared"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestFitDiffBar(t *testing.T) {
	eq(t, "not laid out yet", fitDiffBar(0), diffFit{})
	eq(t, "wide", fitDiffBar(1200), diffFit{})
	eq(t, "as in a window of 1200", fitDiffBar(712), diffFit{noTarget: true, noFullLabel: true, noLayoutLabels: true, noDiscardLabel: true})
	eq(t, "very narrow", fitDiffBar(360), diffFit{true, true, true, true, true, true, true, true})
}

func TestDiffBarKeepsOnItsLine(t *testing.T) {
	if err := registerFonts(); err != nil {
		t.Fatal(err)
	}
	a, _, repo, _, _ := newNoticeApp(t)
	name := "GetLatestDapPrecheckHandlerTest.php"
	file := "tests/Unit/Dap/Application/QueryHandler/" + name
	if err := os.MkdirAll(filepath.Join(repo, filepath.Dir(file)), 0o755); err != nil {
		t.Fatal(err)
	}
	put := func(text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(repo, file), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	put("one\ntwo\n")
	if _, err := runTestGit(repo, "add", "."); err != nil {
		t.Fatal(err)
	}
	put("one\n2\nthree\n")
	measure := ui.NewTester(func() { ui.Row().Children(func() { ui.Text(name).Style(s.FontWeight(s.Semibold)) }) }, 1000, 40)
	measure.Frame()
	full, _ := measure.Find(name)
	measure.Close()
	whole := full.W - 1
	for _, kind := range []shared.DiffTargetKind{shared.DiffUnstaged, shared.DiffCompare} {
		target := shared.DiffTarget{Kind: shared.DiffUnstaged, Path: file}
		for width := float32(1200); width >= 340; width -= 20 {
			t.Run(fmt.Sprintf("%s %v", kind, width), func(t *testing.T) {
				tt := ui.NewTester(func() {
					ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Direction(s.Vertical)).Children(func() {
						// Without the file's actions, the bar of a commit's diff.
						a.diffPane(repo, target, func(p diffParts) {
							shown := target
							shown.Kind = kind
							a.diffBar(repo, shown, p)
						})
					})
				}, width, 300)
				defer tt.Close()
				for range 5 {
					tt.Frame()
				}
				if w := int(width); w == 1200 || w == 840 || w == 720 || w == 620 || w == 360 {
					shot(t, tt, fmt.Sprintf("diffbar-%s-%d", kind, w))
				}
				// From left to right, each clear of the one before, the last inside the window.
				end, last := float32(0), ""
				for _, label := range []string{name, "Previous change", "Next change", "Diff layout", "Full file", "More options", "Discard File", "Stage File", "Close (Esc)"} {
					r, ok := tt.Find(label)
					if !ok {
						continue
					}
					if r.X < end {
						t.Errorf("%q starts at %v, under %q, which ends at %v", label, r.X, last, end)
					}
					end, last = r.X+r.W, label
				}
				if last != "Close (Esc)" || end > width {
					t.Errorf("the bar ends with %q at %v", last, end)
				}
				// The name is whole while some of its folder shows.
				dir, _ := tt.Find(filepath.ToSlash(filepath.Dir(file)) + "/")
				if r, _ := tt.Find(name); dir.W > 1 && r.W < whole {
					t.Errorf("the name is cut to %v of %v, beside %v of its folder", r.W, whole, dir.W)
				}
				if r, _ := tt.Find(name); r.W < 24 {
					t.Errorf("the name has %v left", r.W)
				}
			})
		}
	}
}

func TestLongNamesLeaveTheCountsClear(t *testing.T) {
	if err := registerFonts(); err != nil {
		t.Fatal(err)
	}
	for _, tree := range []bool{true, false} {
		name := strings.Repeat("LongName", 8) + ".php"
		tt := ui.NewTester(func() {
			fileRow(shared.FileChange{Path: "src/" + name, Status: shared.FileStatusAdded, Additions: new(19), Deletions: new(0)}, 4, tree)
		}, 300, 40)
		tt.Frame()
		n, ok := tt.Find(name)
		c, found := tt.Find("+19")
		d, _ := tt.Find("−0")
		if !ok || !found || n.X+n.W > c.X || d.X+d.W > 300 {
			t.Errorf("tree %v: the name ends at %v, its counts are at %v to %v", tree, n.X+n.W, c.X, d.X+d.W)
		}
		shot(t, tt, fmt.Sprintf("filerow-%v", tree))
		tt.Close()
	}
}
