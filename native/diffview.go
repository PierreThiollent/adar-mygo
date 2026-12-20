package main

// The diff of a file in the centre, in place of the graph (src/renderer/src/components/diff/DiffView.tsx): its
// status, path and counts, the changes to step through, split or unified, the WIP's file actions, and MyGo's
// editor.DiffView over the file's two versions.

import (
	"fmt"
	"maps"
	"path"
	"slices"
	"strconv"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// loadedDiff is a file's diff and its two versions, read off the window's thread.
type loadedDiff struct {
	diff     shared.FileDiff
	old, new string
	err      error
}

// openDiff shows a file's diff in the centre of a repository's tab.
func (a *app) openDiff(repo string, target shared.DiffTarget) {
	m := maps.Clone(a.center.Peek())
	m[repo] = &target
	a.center.Set(m)
}

// closeDiff puts the graph back in the centre.
func (a *app) closeDiff(repo string) {
	m := maps.Clone(a.center.Peek())
	delete(m, repo)
	a.center.Set(m)
}

// readDiff reads a file's diff, then each side's text.
func (a *app) readDiff(repo string, target shared.DiffTarget) loadedDiff {
	var out loadedDiff
	if out.diff, out.err = a.b.Diff(repo, target, shared.DiffOptions{}); out.err != nil || out.diff.Binary {
		return out
	}
	read := func(src *contentSource) string {
		if src == nil {
			return ""
		}
		fc, err := a.b.FileContent(repo, src.path, src.rev)
		if (err != nil || !fc.Exists) && src.fallbackRev != "" {
			fc, err = a.b.FileContent(repo, src.path, src.fallbackRev)
		}
		if err != nil {
			out.err = err
		}
		if fc.Text == nil {
			return ""
		}
		return *fc.Text
	}
	sources := contentSources(target, out.diff)
	out.old, out.new = read(sources.old), read(sources.new)
	return out
}

var (
	diffBar  = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.Height(40), s.NoShrink(true), s.Width(s.Fill), s.Padding(0, 8, 0, 12), s.Background(tk.Bg1), s.BorderWidth(0, 0, 1, 0), s.BorderColor(tk.Border))
	diffTool = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(5), s.Height(26), s.Padding(0, 9), s.Radius(radius), s.FontSize(fsSM), s.TextColor(tk.Text1), s.Cursor(s.CursorPointer), s.Hover(s.Background(tk.Bg3), s.TextColor(tk.Text0)))
	diffAct  = s.Of(diffTool, s.Background(tk.AccentFill), s.TextColor(tk.AccentText), s.FontWeight(s.Medium), s.Hover(s.Background(tk.AccentHover), s.TextColor(tk.AccentText)))
)

// diffView is the diff of target in repo's tab.
func (a *app) diffView(repo string, target shared.DiffTarget) {
	loaded := ui.NewSignalFunc[*loadedDiff](nil, func(x, y *loadedDiff) bool { return x == y })
	a.run(func() {
		d := a.readDiff(repo, target)
		loaded.Set(&d)
	}, func() {})
	state := &editor.DiffState{Old: editor.NewBuffer(""), New: editor.NewBuffer(""), Font: editor.Font{Family: fontMono, Size: 12.5}}
	mode := ui.NewMemo(func() shared.DiffViewMode { return a.settings.Get().DiffViewMode })
	ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Background(tk.Bg0)).Children(func() {
		a.diffBar(repo, target, loaded, state, mode)
		ui.Dynamic(func() {
			d := loaded.Get()
			switch {
			case d == nil:
				ui.Box().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() { ui.Spinner() })
			case d.err != nil:
				diffNote("triangle-alert", "Could not load the diff", shared.DescribeError(d.err))
			case d.diff.Binary:
				diffNote("file", "Binary file", "Its changes cannot be shown as text.")
			default:
				lang := editor.LanguageFor(target.Path)
				state.Old.SetLanguage(lang)
				state.New.SetLanguage(lang)
				state.Old.Reset(d.old)
				state.New.Reset(d.new)
				if mode.Get() == shared.DiffViewSplit {
					state.Layout = editor.DiffSplit
				} else {
					state.Layout = editor.DiffUnified
				}
				editor.DiffView(state).Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0))
			}
		})
	})
}

// diffBar is the line above a diff: the file, its counts, its changes, the layout, its actions and Close.
func (a *app) diffBar(repo string, target shared.DiffTarget, loaded ui.Reader[*loadedDiff], state *editor.DiffState, mode ui.Reader[shared.DiffViewMode]) {
	ui.Row().Style(diffBar).Children(func() {
		ui.Dynamic(func() {
			status := shared.FileStatusModified
			if d := loaded.Get(); d != nil {
				status = d.diff.Status
			}
			ui.Text(statusLetters[status]).Style(s.Font(fontMono), s.FontSize(fsXS), s.FontWeight(s.Bold), s.TextColor(statusColor(status)), s.Width(16), s.Height(16), s.Radius(3), s.Background(statusColor(status).Alpha(0.14)), s.TextAlign(s.Center), s.NoShrink(true))
		})
		dir, base := path.Split(target.Path)
		ui.Row().Style(s.Align(s.Center), s.MinWidth(0), s.Shrink(1)).Children(func() {
			if dir != "" {
				ui.Text(dir).Style(s.TextColor(tk.Text2), s.MaxLines(1), s.Shrink(1))
			}
			ui.Text(base).Style(s.FontWeight(s.Semibold), s.MaxLines(1), s.NoShrink(true))
		})
		if target.OldPath != "" && target.OldPath != target.Path {
			ui.Text("← "+target.OldPath).Style(s.TextColor(tk.Text3), s.FontSize(fsSM), s.MaxLines(1)).Tooltip("Renamed from " + target.OldPath)
		}
		ui.Text(ui.NewMemo(func() string {
			if d := loaded.Get(); d != nil && !d.diff.Binary {
				return fmt.Sprintf("+%d", d.diff.Additions)
			}
			return ""
		}).Get).Style(s.Font(fontMono), s.FontSize(fsSM), s.TextColor(tk.FileAdded))
		ui.Text(ui.NewMemo(func() string {
			if d := loaded.Get(); d != nil && !d.diff.Binary {
				return fmt.Sprintf("−%d", d.diff.Deletions)
			}
			return ""
		}).Get).Style(s.Font(fontMono), s.FontSize(fsSM), s.TextColor(tk.FileDeleted))
		ui.Text(describeTarget(target)).Style(s.FontSize(fsSM), s.TextColor(tk.Text3), s.MaxLines(1), s.NoShrink(true))
		ui.Box().Style(s.Width(1), s.Height(18), s.Background(tk.Border), s.MarginX(4))
		// The changes of the file, stepped through.
		ui.Row().Style(s.Align(s.Center), s.Gap(2)).Children(func() {
			step := func(by int) {
				i, _ := state.CurrentHunk()
				state.GoToHunk(i + by)
				state.Focus()
			}
			searchButton("chevron-up", "Previous change", func() { step(-1) })
			ui.Text(func() string {
				n := len(state.Hunks())
				if n == 0 {
					return "–"
				}
				if i, inside := state.CurrentHunk(); inside {
					return strconv.Itoa(i+1) + " / " + strconv.Itoa(n)
				}
				return "– / " + strconv.Itoa(n)
			}).Style(s.Font(fontMono), s.FontSize(fsXS), s.TextColor(tk.Text2), s.MinWidth(36), s.TextAlign(s.Center))
			searchButton("chevron-down", "Next change", func() { step(1) })
		})
		modes := []shared.DiffViewMode{shared.DiffViewUnified, shared.DiffViewSplit}
		layout := ui.NewSignal(max(0, slices.Index(modes, mode.Peek())))
		ui.Segmented(layout, "Unified", "Split").OnChange(func() {
			a.update(map[string]any{"diffViewMode": string(modes[layout.Peek()])})
		})
		ui.Box().Style(s.Grow(1))
		switch target.Kind {
		case shared.DiffUnstaged:
			diffAction("trash-2", "Discard File", diffTool, func() { a.discardFiles(repo, []string{target.Path}) })
			diffAction("plus", "Stage File", diffAct, func() { a.stageFiles(repo, []string{target.Path}) })
		case shared.DiffStaged:
			diffAction("minus", "Unstage File", diffTool, func() { a.unstageFiles(repo, []string{target.Path}) })
		}
		searchButton("x", "Close (Esc)", func() { a.closeDiff(repo) })
		ui.Shortcut(0, ui.KeyEscape, func() { a.closeDiff(repo) })
	})
}

// diffAction is a button of the diff's bar.
func diffAction(name, label string, look s.Attr, onClick func()) {
	ui.ButtonBase().Style(look).Label(label).OnClick(onClick).Children(func() {
		ui.Icon(icon(name)).Style(s.Width(14), s.Height(14))
		ui.Text(label)
	})
}

// diffNote fills the diff's body with a message.
func diffNote(name, title, body string) {
	ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8), s.TextColor(tk.Text2)).Children(func() {
		ui.Icon(icon(name)).Style(s.Width(36), s.Height(36), s.TextColor(tk.Text3))
		ui.Text(title).Style(s.FontSize(fsLG), s.FontWeight(s.Semibold), s.TextColor(tk.Text1))
		ui.Text(body).Style(s.FontSize(fsSM))
	})
}
