package main

// Where a diff's changes are, along its scroll bar: green for lines added, red for lines removed, both side by side for
// lines changed, as in the Electron version. MyGo marks no change that only removes lines.

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

const (
	// diffMarkW is the width of a mark: it covers MyGo's own, and leaves the thumb in view beside it.
	diffMarkW = 6
	// diffTrackW is the width of the editor's scroll bar.
	diffTrackW = 10
	// diffMarkMinH is the height of the shortest mark.
	diffMarkMinH = 3
)

// diffMark is a change's place along the scroll bar, its top and height as fractions of the whole diff.
type diffMark struct {
	top, height float64
	adds, dels  bool
}

// diffMarks places the changes of a diff as last laid out: none when it fits in its view.
func diffMarks(state *editor.DiffState) []diffMark {
	total := state.LineTop(editor.DiffNew, state.New.LineCount())
	if total <= state.ViewportHeight()+1 {
		return nil
	}
	hunks := state.Hunks()
	marks := make([]diffMark, 0, len(hunks))
	for _, h := range hunks {
		m := diffMark{adds: h.NewEnd > h.NewStart, dels: h.OldEnd > h.OldStart}
		// Lines removed are above those that replace them, or beside them; the line after the change ends both.
		top := state.LineTop(editor.DiffNew, h.NewStart)
		if m.dels {
			top = state.LineTop(editor.DiffOld, h.OldStart)
		}
		m.top = top / total
		m.height = (state.LineTop(editor.DiffNew, h.NewEnd) - top) / total
		marks = append(marks, m)
	}
	return marks
}

// markedDiff is the diff of state with its changes marked along the scroll bar. The marks let the pointer through: a
// press on one goes to its change, as anywhere on the bar.
func markedDiff(state *editor.DiffState) {
	ui.Box().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Direction(s.Vertical)).Children(func() {
		editor.DiffView(state).Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0))
		marks := ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Bottom(0), s.Right(0), s.Width(diffTrackW)).PassThrough(true).Draw(func(p *ui.Painter, r ui.Rect) {
			for _, m := range diffMarks(state) {
				at := ui.Rect{X: r.X, Y: r.Y + float32(m.top)*r.H, W: diffMarkW, H: max(float32(m.height)*r.H, diffMarkMinH)}
				at.Y = min(at.Y, r.Y+r.H-at.H)
				color := tk.FileAdded
				if m.dels {
					color = tk.FileDeleted
				}
				p.Fill(at, color, 0)
				if m.adds && m.dels {
					at.X, at.W = at.X+diffMarkW/2, diffMarkW/2
					p.Fill(at, tk.FileAdded, 0)
				}
			}
		})
		state.OnView = func() { marks.Repaint() }
		ui.Effect(func() {
			_ = state.Hunks()
			marks.Repaint()
		})
	})
}
