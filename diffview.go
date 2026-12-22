package main

// The diff of a file in the centre, in place of the graph (src/renderer/src/components/diff/DiffView.tsx): its
// status, path and counts, the changes to step through, split or unified, the WIP's file actions, and MyGo's
// editor.DiffView over the file's two versions.

import (
	"maps"
	"path"
	"strconv"

	"github.com/PierreThiollent/adar-mygo/internal/shared"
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
	a.closeFileView(repo)
	a.closeFiles(repo)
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

// diffParts are what a diff's bars work with: the diff read, the editor's state and the layout chosen.
type diffParts struct {
	loaded ui.Reader[*loadedDiff]
	state  *editor.DiffState
	mode   ui.Reader[shared.DiffViewMode]
}

// diffView is the diff of target in repo's tab.
func (a *app) diffView(repo string, target shared.DiffTarget) {
	a.diffPane(repo, target, func(p diffParts) { a.diffBar(repo, target, p) })
}

// diffPane reads target's diff and shows it under header.
func (a *app) diffPane(repo string, target shared.DiffTarget, header func(diffParts)) {
	loaded := ui.NewSignalFunc[*loadedDiff](nil, func(x, y *loadedDiff) bool { return x == y })
	read := func() {
		var d loadedDiff
		a.run(func() { d = a.readDiff(repo, target) }, func() { loaded.Set(&d) })
	}
	read()
	state := &editor.DiffState{Old: editor.NewBuffer(""), New: editor.NewBuffer(""), Font: editor.Font{Family: fontMono, Size: 12.5}}
	// The working tree's diffs stage, unstage or discard the lines chosen by their numbers.
	lines := ui.NewSignal(editor.DiffLineRange{})
	chosen := ui.NewSignal(false)
	staging := target.Kind == shared.DiffUnstaged || target.Kind == shared.DiffStaged
	if staging {
		// The working tree's diff follows its status: read again after each stage, unstage or discard.
		first := true
		ui.Effect(func() {
			_ = a.status.Get()[repo]
			if first {
				first = false
				return
			}
			read()
		})
		state.LineSelection = true
		state.OnLineSelection = func(r editor.DiffLineRange) {
			lines.Set(r)
			_, ok := state.SelectedLines()
			chosen.Set(ok)
		}
	}
	mode := ui.NewMemo(func() shared.DiffViewMode { return a.settings.Get().DiffViewMode })
	a.bindLongLineWrap(func(value bool) { state.Wrap = value; state.Refresh() })
	// A wrapping toggle should not reset the hunks expanded by the user.
	type diffOptions struct {
		full, whitespace bool
		context          int
	}
	opts := ui.NewMemo(func() diffOptions {
		st := a.settings.Get()
		return diffOptions{st.DiffFullFile, st.DiffIgnoreWhitespace, st.DiffContextLines}
	})
	ui.Effect(func() {
		st := opts.Get()
		state.ExpandUnchanged = st.full
		state.IgnoreWhitespace = st.whitespace
		state.ContextLines = st.context
		ui.Untrack(func() struct{} {
			state.Refresh()
			if st.full {
				state.ExpandAll()
			} else {
				state.CollapseAll()
			}
			return struct{}{}
		})
	})
	ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Background(tk.Bg0)).Children(func() {
		header(diffParts{loaded: loaded, state: state, mode: mode})
		ui.Dynamic(func() {
			d := loaded.Get()
			switch {
			case d == nil:
				ui.Box().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() { ui.Spinner() })
			case d.err != nil:
				diffNote("triangle-alert", "Could not load the diff", shared.DescribeError(d.err))
			case d.diff.Binary && d.diff.IsImage:
				a.imageDiff(repo, target, d.diff)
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
				markedDiff(state)
				if staging && shared.SupportsPartialPatch(d.diff, patchModeOf(target.Kind)) {
					a.lineBar(repo, target, d.diff, state, lines, chosen)
				}
			}
		})
	})
}

// patchModeOf is what a partial patch of a target's lines does by default: stage the unstaged, unstage the staged.
func patchModeOf(kind shared.DiffTargetKind) shared.PatchMode {
	if kind == shared.DiffStaged {
		return shared.PatchModeUnstage
	}
	return shared.PatchModeStage
}

// lineBar is the bar under a working tree's diff while lines are chosen: how many, and what to do with them.
func (a *app) lineBar(repo string, target shared.DiffTarget, diff shared.FileDiff, state *editor.DiffState, lines *ui.Signal[editor.DiffLineRange], chosen *ui.Signal[bool]) {
	picked := ui.NewMemoFunc(func() []shared.HunkSelection {
		if !chosen.Get() {
			return nil
		}
		return hunkSelection(diff, lines.Get())
	}, func(x, y []shared.HunkSelection) bool { return false })
	count := func() int {
		n := 0
		for _, h := range picked.Get() {
			n += len(h.LineIndexes)
		}
		return n
	}
	clear := func() {
		state.SetSelectedLines(editor.DiffLineRange{}, false)
		chosen.Set(false)
	}
	apply := func(mode shared.PatchMode) {
		patch, ok := shared.BuildPartialPatch(diff, picked.Peek(), mode)
		if !ok {
			return
		}
		clear()
		a.changeIndex(repo, func() error { return a.b.ApplyPatch(repo, patch, shared.PatchApplyOptionsOf(mode)) })
	}
	ui.Show(func() bool { return count() > 0 }, func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Height(40), s.NoShrink(true), s.Width(s.Fill), s.Padding(0, 10, 0, 14), s.Background(tk.Bg1), s.BorderWidth(1, 0, 0, 0), s.BorderColor(tk.Border)).Children(func() {
			ui.Text(func() string {
				n := count()
				return strconv.Itoa(n) + " line" + plural(n) + " selected"
			}).Style(s.FontSize(fsSM), s.FontWeight(s.Medium), s.Grow(1))
			if target.Kind == shared.DiffUnstaged {
				diffAction("trash", "Discard Lines", diffTool, always, func() { apply(shared.PatchModeDiscard) })
				diffAction("plus", "Stage Lines", diffAct, always, func() { apply(shared.PatchModeStage) })
			} else {
				diffAction("minus", "Unstage Lines", diffAct, always, func() { apply(shared.PatchModeUnstage) })
			}
			searchButton("x", "Clear selection", clear)
		})
	})
}

// hunkSelection is the changed lines a range of a side holds, with the other side's changes between them in
// the same hunk: the deletions above the additions of a change chosen in a unified diff.
func hunkSelection(diff shared.FileDiff, r editor.DiffLineRange) []shared.HunkSelection {
	var out []shared.HunkSelection
	for hi, h := range diff.Hunks {
		first, last := -1, -1
		for i, l := range h.Lines {
			n := l.NewLine
			if r.Side == editor.DiffOld {
				n = l.OldLine
			}
			if !shared.IsChange(l) || n == nil || *n-1 < r.Start || *n-1 > r.End {
				continue
			}
			if (r.Side == editor.DiffNew) != (l.Type == shared.DiffLineAdd) {
				continue
			}
			if first < 0 {
				first = i
			}
			last = i
		}
		if first < 0 {
			continue
		}
		// A deletion right above the first addition chosen belongs to the same change.
		for first > 0 && r.Side == editor.DiffNew && h.Lines[first-1].Type == shared.DiffLineDel {
			first--
		}
		var idx []int
		for i := first; i <= last; i++ {
			if shared.IsChange(h.Lines[i]) {
				idx = append(idx, i)
			}
		}
		out = append(out, shared.HunkSelection{HunkIndex: hi, LineIndexes: idx})
	}
	return out
}

// diffBar is the line above a diff: the file, its counts, its changes, the layout, its actions and Close.
func (a *app) diffBar(repo string, target shared.DiffTarget, p diffParts) {
	loaded := p.loaded
	bar := ui.Row().Style(diffBar)
	fit := ui.NewMemo(func() diffFit { return fitDiffBar(bar.Size().Get().Width) })
	bar.Children(func() {
		ui.Dynamic(func() {
			status := shared.FileStatusModified
			if d := loaded.Get(); d != nil {
				status = d.diff.Status
			}
			statusBadge(status)
		})
		dir, base := path.Split(target.Path)
		ui.Row().Style(s.Align(s.Center), s.MinWidth(40), s.Shrink(1), s.Overflow(s.Clip)).Tooltip(target.Path).Children(func() {
			if dir != "" {
				ui.Text(dir).Style(s.TextColor(tk.Text2), s.MaxLines(1), s.Shrink(1000), s.MinWidth(0))
			}
			// The folder gives way first, then the name.
			ui.Text(base).Style(s.FontWeight(s.Semibold), s.MaxLines(1), s.NoShrink(true), s.MaxWidth(s.Percent(100)))
		})
		if target.OldPath != "" && target.OldPath != target.Path {
			ui.Show(func() bool { return !fit.Get().noCount }, func() {
				ui.Text("← "+target.OldPath).Style(s.TextColor(tk.Text3), s.FontSize(fsSM), s.MaxLines(1), s.Shrink(100), s.MinWidth(0)).Tooltip("Renamed from " + target.OldPath)
			})
		}
		ui.Dynamic(func() {
			if d := loaded.Get(); d != nil && !d.diff.Binary && !fit.Get().noStats {
				diffStats(d.diff.Additions, d.diff.Deletions)
			}
		})
		ui.Show(func() bool { return !fit.Get().noTarget }, func() {
			ui.Text(describeTarget(target)).Style(s.FontSize(fsSM), s.TextColor(tk.Text3), s.MaxLines(1), s.Shrink(100), s.MinWidth(0))
		})
		ui.Show(func() bool { return !fit.Get().noDiscardLabel }, func() {
			ui.Box().Style(s.Width(1), s.Height(18), s.NoShrink(true), s.Background(tk.Border), s.MarginX(4))
		})
		a.diffOptions(repo, target, p, fit)
		ui.Box().Style(s.Grow(1))
		switch target.Kind {
		case shared.DiffUnstaged:
			diffAction("trash", "Discard File", diffTool, func() bool { return !fit.Get().noDiscardLabel }, func() { a.discardFiles(repo, []string{target.Path}) })
			diffAction("plus", "Stage File", diffAct, func() bool { return !fit.Get().noActLabel }, func() { a.stageFiles(repo, []string{target.Path}) })
		case shared.DiffStaged:
			diffAction("minus", "Unstage File", diffTool, func() bool { return !fit.Get().noActLabel }, func() { a.unstageFiles(repo, []string{target.Path}) })
		}
		searchButton("x", "Close (Esc)", func() { a.closeDiff(repo) })
		ui.Shortcut(0, ui.KeyEscape, func() { a.closeDiff(repo) })
	})
}

// always is the condition of what always shows.
func always() bool { return true }

// diffAction is a button of the diff's bar, its icon alone unless labelled.
func diffAction(name, label string, look s.Attr, labelled func() bool, onClick func()) {
	ui.ButtonBase().Style(look, s.NoShrink(true)).Label(label).Tooltip(label).OnClick(onClick).Children(func() {
		ui.Icon(icon(name)).Style(s.Width(14), s.Height(14))
		ui.Show(labelled, func() { ui.Text(label) })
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

// contextChoices are the context lines a diff can keep around its changes.
var contextChoices = []int{3, 5, 10, 25}

// diffMoreItems are the diff's less used options: whitespace, context, the file's path; after the layout's when folded.
func (a *app) diffMoreItems(repo string, target shared.DiffTarget, folded bool) []menuItem {
	st := a.settings.Peek()
	var context []menuItem
	for _, n := range contextChoices {
		context = append(context, menuItem{Label: strconv.Itoa(n) + " lines", Checked: st.DiffContextLines == n, OnClick: func() { a.update(map[string]any{"diffContextLines": n}) }})
	}
	contextLabel := "Context lines"
	if st.DiffFullFile {
		contextLabel = "Context lines (not used in full file)"
	}
	var items []menuItem
	if folded {
		items = a.diffLayoutItems()
	}
	items = append(items, []menuItem{
		{Label: "Ignore whitespace", Icon: "space", Checked: st.DiffIgnoreWhitespace, OnClick: func() { a.update(map[string]any{"diffIgnoreWhitespace": !st.DiffIgnoreWhitespace}) }},
		{Label: contextLabel, Icon: "list-ordered", Disabled: st.DiffFullFile, Submenu: context},
		sep,
	}...)
	return append(items, a.pathItems(repo, []string{target.Path})...)
}

// diffOptions are the options of a diff's text: its changes stepped through, its layout, the whole file and the rest,
// but for what fit leaves out.
func (a *app) diffOptions(repo string, target shared.DiffTarget, p diffParts, fit ui.Reader[diffFit]) {
	loaded, state, mode := p.loaded, p.state, p.mode
	textual := func() bool { d := loaded.Get(); return d != nil && d.err == nil && !d.diff.Binary }
	ui.Show(textual, func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8), s.NoShrink(true)).Children(func() {
			// The changes of the file, stepped through.
			ui.Row().Style(s.Align(s.Center), s.Gap(2)).Children(func() {
				step := func(by int) {
					i, _ := state.CurrentHunk()
					state.GoToHunk(i + by)
					state.Focus()
				}
				searchButton("chevron-up", "Previous change", func() { step(-1) })
				ui.Show(func() bool { return !fit.Get().noCount }, func() {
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
				})
				searchButton("chevron-down", "Next change", func() { step(1) })
			})
			ui.Show(func() bool { return !fit.Get().folded }, func() {
				a.diffLayoutSwitch(mode, fit)
				ui.ButtonBase().Style(diffTool, s.Dynamic(func() s.Attr {
					if a.settings.Get().DiffFullFile {
						return s.Of(s.Background(tk.AccentSoft), s.TextColor(tk.Text0))
					}
					return s.Of()
				})).Label("Full file").Tooltip("Show the whole file").OnClick(func() {
					a.update(map[string]any{"diffFullFile": !a.settings.Peek().DiffFullFile})
				}).Children(func() {
					ui.Icon(func() *ui.SVG {
						if a.settings.Get().DiffFullFile {
							return icon("fold-vertical")
						}
						return icon("unfold-vertical")
					}).Style(s.Width(13), s.Height(13))
					ui.Show(func() bool { return !fit.Get().noFullLabel }, func() { ui.Text("Full file") })
				})
			})
			ui.ButtonBase().Style(searchIcon).Label("More options").Tooltip("More options").Menu(func(m *ui.Menu) {
				fillMenu(m, a.diffMoreItems(repo, target, fit.Peek().folded))
			}).Children(func() { ui.Icon(icon("ellipsis")).Style(s.Width(16), s.Height(16)) })
		})
	})
}
