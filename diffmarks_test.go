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
	"github.com/egoist/mygo/ui/editor"
)

func TestDiffMarks(t *testing.T) {
	a, _, repo, _, _ := newNoticeApp(t)
	var old []string
	for i := range 400 {
		old = append(old, fmt.Sprintf("line %d", i))
	}
	// 20 lines removed from the 100th, 20 changed from the 200th, 20 added before the 300th.
	added := strings.Split(strings.TrimSpace(strings.Repeat("added\n", 20)), "\n")
	changed := strings.Split(strings.TrimSpace(strings.Repeat("changed\n", 20)), "\n")
	var now []string
	for _, part := range [][]string{old[:100], old[120:200], changed, old[220:300], added, old[300:]} {
		now = append(now, part...)
	}
	file := filepath.Join(repo, "file.txt")
	put := func(lines []string) {
		t.Helper()
		if err := os.WriteFile(file, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	put(old)
	if _, err := runTestGit(repo, "add", "."); err != nil {
		t.Fatal(err)
	}
	put(now)
	for _, mode := range []shared.DiffViewMode{shared.DiffViewUnified, shared.DiffViewSplit} {
		t.Run(string(mode), func(t *testing.T) {
			a.update(map[string]any{"diffViewMode": string(mode), "diffFullFile": true})
			var state *editor.DiffState
			tt := ui.NewTester(func() {
				ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Direction(s.Vertical)).Children(func() {
					a.diffPane(repo, shared.DiffTarget{Kind: shared.DiffUnstaged, Path: "file.txt"}, func(p diffParts) { state = p.state })
				})
			}, 800, 600)
			defer tt.Close()
			for range 4 {
				tt.Frame()
			}
			shot(t, tt, "diffmarks-"+string(mode))
			// The rows shown: a unified view has the lines removed and those that replace them one above the other.
			rows, changedRows := 440.0, 40.0
			if mode == shared.DiffViewSplit {
				rows, changedRows = 420, 20
			}
			starts := []float64{100, 200, 300 + changedRows - 20}
			heights := []float64{20, changedRows, 20}
			marks := diffMarks(state)
			if len(marks) != 3 {
				t.Fatalf("%d marks, want 3: %+v", len(marks), marks)
			}
			for i, m := range marks {
				if eq(t, "kind", [2]bool{m.adds, m.dels}, [][2]bool{{false, true}, {true, true}, {true, false}}[i]); abs(m.top-starts[i]/rows) > 0.004 || abs(m.height-heights[i]/rows) > 0.004 {
					t.Errorf("mark %d is at %.3f, %.3f high, want %.3f and %.3f", i, m.top, m.height, starts[i]/rows, heights[i]/rows)
				}
			}
			img := tt.Image()
			at := func(m diffMark, x int) [3]uint8 {
				c := img.RGBAAt(img.Rect.Dx()-(diffTrackW-x)*img.Rect.Dx()/800, int((m.top+m.height/2)*float64(img.Rect.Dy())))
				return [3]uint8{c.R, c.G, c.B}
			}
			red, green := at(marks[0], 1), at(marks[2], 1)
			if red == green || at(marks[0], 4) != red || at(marks[2], 4) != green || at(marks[1], 1) != red || at(marks[1], 4) != green {
				t.Errorf("the marks show %v %v, %v %v, %v %v", red, at(marks[0], 4), at(marks[1], 1), at(marks[1], 4), green, at(marks[2], 4))
			}
			// A press on a mark goes to its change.
			tt.ClickAt(ui.Point{X: 800 - diffTrackW + 2, Y: float32((marks[2].top + marks[2].height/2) * 600)})
			tt.Frame()
			top, y := state.LineTop(editor.DiffNew, state.Hunks()[2].NewStart), state.ScrollY()
			if top < y || top > y+state.ViewportHeight() {
				t.Errorf("the change at %v is out of view, %v to %v", top, y, y+state.ViewportHeight())
			}
		})
	}
	t.Run("none when the diff fits in its view", func(t *testing.T) {
		state := &editor.DiffState{Old: editor.NewBuffer("a\nb\n"), New: editor.NewBuffer("a\n"), Layout: editor.DiffUnified}
		tt := ui.NewTester(func() { markedDiff(state) }, 800, 600)
		defer tt.Close()
		tt.Frame()
		if marks := diffMarks(state); len(marks) != 0 {
			t.Errorf("marks %+v", marks)
		}
	})
}
