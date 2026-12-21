package main

// The merge-conflict tool in place of the graph (src/renderer/src/components/conflicts/ConflictView.tsx,
// MergePane.tsx and ConflictChooser.tsx): A (ours) and B (theirs) side by side with a box per conflict, the output
// they make, edited by hand when needed, then saved and staged. A file that cannot be merged line by line (binary,
// deleted on one side, a link…) is resolved by choosing a whole side.

import (
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	cfHeader  = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.Height(38), s.Padding(0, 12), s.Width(s.Fill), s.NoShrink(true), s.BorderWidth(0, 0, 1, 0), s.BorderColor(tk.Border), s.Background(tk.Bg1))
	cfToolbar = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.MinHeight(36), s.Padding(4, 12), s.Width(s.Fill), s.NoShrink(true), s.BorderWidth(0, 0, 1, 0), s.BorderColor(tk.Border), s.FontSize(fsSM))
	cfKind    = s.Of(s.Padding(1, 7), s.Radius(8), s.FontSize(fsXS), s.FontWeight(s.Semibold), s.Background(tk.FileConflict.Alpha(0.14)), s.TextColor(tk.FileConflict))
	cfLine    = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Height(20), s.Width(s.Fill), s.Font(fontMono), s.FontSize(fsSM))
	cfLineNo  = s.Of(s.Width(40), s.NoShrink(true), s.TextAlign(s.End), s.Padding(0, 8, 0, 0), s.TextColor(tk.Text3))
	cfSegBtn  = s.Of(s.Height(24), s.Padding(0, 9), s.Align(s.Center), s.Justify(s.Center), s.FontSize(fsSM), s.FontWeight(s.Medium), s.Radius(radiusSM), s.TextColor(tk.Text1), s.Hover(s.Background(tk.Bg3)))
)

// sideColors are the tints of A's and B's conflict lines.
var sideColors = map[conflictSide]s.Color{sideOurs: tk.Info, sideTheirs: tk.Accent}

// OpenConflict shows the conflict tool on a conflicted file, in place of the graph.
func (a *app) OpenConflict(repo, file string) {
	m := maps.Clone(a.conflictOpen.Peek())
	m[repo] = file
	a.conflictOpen.Set(m)
}

// closeConflict puts the graph back.
func (a *app) closeConflict(repo string) {
	m := maps.Clone(a.conflictOpen.Peek())
	delete(m, repo)
	a.conflictOpen.Set(m)
}

// conflictedPaths are the repository's conflicted files, in the order the staging area lists them.
func (a *app) conflictedPaths(repo string) []string {
	var out []string
	for _, c := range a.status.Get()[repo].Conflicted {
		out = append(out, c.Path)
	}
	return out
}

// afterResolve opens the next conflicted file once file is resolved, or the graph when none is left.
func (a *app) afterResolve(repo, file string, order []string) {
	a.loadStatus(repo, func() {
		remaining := a.conflictedPaths(repo)
		if next := nextConflictPath(order, file, remaining); next != "" {
			a.OpenConflict(repo, next)
			return
		}
		a.closeConflict(repo)
		a.selectRow(repo, selection{Kind: selectWip})
		a.toast("All conflicts resolved: Continue when you are ready")
	})
	a.refresh(repo)
}

// resolveConflict resolves a file with res, then moves on to the next one.
func (a *app) resolveConflict(repo, file string, res shared.ConflictResolution, done string) {
	order := ui.Untrack(func() []string { return a.conflictedPaths(repo) })
	var err error
	a.run(func() { err = a.b.ResolveConflict(repo, file, res) }, func() {
		if err != nil {
			a.toast(shared.DescribeError(err))
			return
		}
		a.toast(done)
		a.afterResolve(repo, file, order)
	})
}

// conflictView is the conflict tool on the file conflictOpen names for repo.
func (a *app) conflictView(repo, file string) {
	versions := ui.NewSignal[*shared.ConflictVersions](nil)
	failure := ui.NewSignal("")
	reload := ui.NewSignal(0)
	ui.Effect(func() {
		reload.Get()
		var v shared.ConflictVersions
		var err error
		a.run(func() { v, err = a.b.ConflictVersions(repo, file) }, func() {
			if err != nil {
				failure.Set(shared.DescribeError(err))
				return
			}
			failure.Set("")
			versions.Set(&v)
		})
	})
	files := func() []string { return a.conflictedPaths(repo) }
	goFile := func(step int) {
		list := files()
		if len(list) == 0 {
			return
		}
		i := slices.Index(list, file)
		a.OpenConflict(repo, list[((i+step)%len(list)+len(list))%len(list)])
	}
	ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
		ui.Row().Style(cfHeader).Children(func() {
			ui.Icon(icon("triangle-alert")).Style(s.Width(15), s.Height(15), s.TextColor(tk.FileConflict), s.NoShrink(true))
			ui.Row().Style(s.Shrink(1), s.MinWidth(0), s.Gap(0)).Children(func() {
				if dir := path.Dir(file); dir != "." {
					ui.Text(dir+"/").Style(s.TextColor(tk.Text2), s.MaxLines(1), s.Shrink(1))
				}
				ui.Text(path.Base(file)).Style(s.FontWeight(s.Semibold), s.NoShrink(true))
			})
			ui.Show(func() bool { return versions.Get() != nil }, func() {
				ui.Text(func() string { return conflictKindLabel[versions.Get().Kind] }).Style(cfKind)
				ui.Show(func() bool { return versions.Get().Binary }, func() {
					ui.Text(func() string {
						switch v := versions.Get(); {
						case v.Symlink:
							return "Symbolic link"
						case v.NonUTF8:
							return "Not UTF-8"
						}
						return "Binary"
					}).Style(cfKind, s.Background(tk.Bg4), s.TextColor(tk.Text2))
				})
			})
			ui.Box().Style(s.Grow(1))
			ui.Text(func() string {
				list := files()
				if i := slices.Index(list, file); i >= 0 {
					return "Conflicted file " + strconv.Itoa(i+1) + " of " + strconv.Itoa(len(list))
				}
				return pluralize(len(list), "conflicted file", "conflicted files")
			}).Style(s.FontSize(fsSM), s.TextColor(tk.Text2))
			iconButton := func(label, name string, run func()) {
				ui.ButtonBase().Label(label).Tooltip(label).Style(remotesAction).OnClick(run).Children(func() { ui.Icon(icon(name)).Style(s.Width(15), s.Height(15)) })
			}
			iconButton("Previous conflicted file", "chevron-left", func() { goFile(-1) })
			iconButton("Next conflicted file", "chevron-right", func() { goFile(1) })
			iconButton("Reload from disk", "refresh-cw", func() { reload.Set(reload.Peek() + 1) })
			iconButton("Close", "x", func() { a.closeConflict(repo) })
		})
		ui.Show(func() bool { return failure.Get() != "" }, func() {
			ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
				ui.Text("Could not load the conflict").Style(s.FontWeight(s.Semibold))
				ui.Text(failure).Style(s.TextColor(tk.Text2))
				ui.Row().Style(s.Gap(8)).Children(func() {
					ui.Button("Retry").OnClick(func() { reload.Set(reload.Peek() + 1) })
					ui.Button("Back to graph").OnClick(func() { a.closeConflict(repo) })
				})
			})
		})
		ui.Show(func() bool { return failure.Get() == "" && versions.Get() == nil }, func() {
			ui.Box().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() { ui.Spinner() })
		})
		ui.Dynamic(func() {
			v := versions.Get()
			if v == nil {
				return
			}
			if needsChooser(v.Kind, v.Binary) {
				a.conflictChooser(repo, file, *v)
				return
			}
			a.mergeEditor(repo, file, *v)
		})
	})
}

// conflictChooser resolves a file that cannot be merged line by line, with a whole side or by deleting it.
func (a *app) conflictChooser(repo, file string, v shared.ConflictVersions) {
	oursExists, theirsExists := sideExists(v.Kind, sideOurs) && v.Ours != nil, sideExists(v.Kind, sideTheirs) && v.Theirs != nil
	title, sub := "This file cannot be merged line by line", "Choose the version to keep."
	switch {
	case v.Symlink:
		title, sub = "A symbolic link is in conflict", "Choose which side's link to keep: editing it as text would turn it into a regular file."
	case v.NonUTF8:
		title, sub = "This file is not UTF-8 text", "Choose a whole side: editing it here would replace the bytes Adar cannot read."
	case v.Binary:
		title, sub = "This file is binary", "Choose the version to keep."
	case !oursExists || !theirsExists:
		title, sub = "One side deleted this file", "Keep the other side's version, or delete it."
	}
	ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
		ui.Column().Style(s.Gap(14), s.Padding(24), s.MaxWidth(640), s.Width(s.Fill)).Children(func() {
			ui.Column().Style(s.Gap(4)).Children(func() {
				ui.Text(title).Style(s.FontSize(fsLG), s.FontWeight(s.Semibold))
				ui.Text(sub).Style(s.TextColor(tk.Text2))
			})
			ui.Row().Style(s.Gap(10), s.Width(s.Fill)).Children(func() {
				for _, side := range []conflictSide{sideOurs, sideTheirs} {
					letter, label := "A", v.OursLabel
					if side == sideTheirs {
						letter, label = "B", v.TheirsLabel
					}
					ui.Column().Style(cleanupGroupBox, s.Grow(1), s.Basis(0), s.Padding(10, 12), s.Gap(4)).Children(func() {
						ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
							ui.Text(letter).Style(credTag, s.Background(sideColors[side].Alpha(0.16)), s.TextColor(sideColors[side]))
							ui.Text(label).Style(s.FontWeight(s.Semibold), s.MaxLines(1))
						})
						ui.Text(describeSide(v.Kind, side)).Style(s.FontSize(fsSM), s.TextColor(tk.Text2))
					})
				}
			})
			option := func(title, detail, iconName string, enabled bool, danger bool, res shared.ConflictResolution) {
				look := s.Of(cleanupGroupBox, s.Direction(s.Horizontal), s.Gap(12), s.Padding(12), s.Align(s.Center), s.Cursor(s.CursorPointer), s.Hover(s.Background(tk.Bg3)))
				if !enabled {
					look = s.Of(look, s.Opacity(0.5), s.Cursor(s.CursorDefault))
				}
				ui.ButtonBase().Label(title).Style(look).Disabled(!enabled).OnClick(func() {
					a.resolveConflict(repo, file, res, "Resolved "+path.Base(file))
				}).Children(func() {
					color := tk.Text1
					if danger {
						color = tk.Danger
					}
					ui.Icon(icon(iconName)).Style(s.Width(18), s.Height(18), s.TextColor(color), s.NoShrink(true))
					ui.Column().Style(s.Gap(2), s.Grow(1), s.Align(s.Start)).Children(func() {
						ui.Text(title).Style(s.FontWeight(s.Semibold))
						ui.Text(detail).Style(s.FontSize(fsSM), s.TextColor(tk.Text2))
					})
				})
			}
			oursDetail, theirsDetail := "Use the file as it is on "+v.OursLabel+".", "Use the file as it is on "+v.TheirsLabel+"."
			if !oursExists {
				oursDetail = v.OursLabel + " deleted this file — use \"Delete file\" to accept that."
			}
			if !theirsExists {
				theirsDetail = v.TheirsLabel + " deleted this file — use \"Delete file\" to accept that."
			}
			option("Keep A's version", oursDetail, "file-check-corner", oursExists, false, shared.ConflictResolution{Kind: shared.ResolveOurs})
			option("Keep B's version", theirsDetail, "file-check-corner", theirsExists, false, shared.ConflictResolution{Kind: shared.ResolveTheirs})
			option("Delete file", "Remove the file from the result.", "trash", true, oursExists || theirsExists, shared.ConflictResolution{Kind: shared.ResolveDelete})
			if v.Kind == shared.ConflictBothDeleted && v.Base != nil && !v.Binary {
				option("Restore common ancestor", "Keep the file with the content it had before both branches deleted it.", "rotate-ccw", true, false, shared.ConflictResolution{Kind: shared.ResolveContent, Content: *v.Base})
			}
		})
	})
}

// mergeEditor is the line-by-line merge: the conflicts of the working copy, A and B side by side, and the output.
func (a *app) mergeEditor(repo, file string, v shared.ConflictVersions) {
	merged := ""
	switch {
	case v.Merged != nil:
		merged = *v.Merged
	case v.Ours != nil:
		merged = *v.Ours // the working copy is gone: the output starts from A's
	}
	segments := parseConflicts(merged)
	count := countConflicts(segments)
	eol := detectEOL(merged)
	choices := ui.NewSignalFunc(make([]chunkChoice, count), slices.Equal[[]chunkChoice])
	current := ui.NewSignal(0)
	built := func() string { return buildOutput(segments, choices.Get(), eol) }
	output := ui.NewSignal(ui.Untrack(built))
	// manual: the output was edited by hand, and the boxes no longer change it.
	manual := ui.NewMemo(func() bool { return output.Get() != buildOutput(segments, ui.Untrack(choices.Get), eol) })
	ui.WatchFunc(choices.Get, func(c, _ []chunkChoice) {
		if !manual.Peek() {
			output.Set(buildOutput(segments, c, eol))
		}
	}, slices.Equal[[]chunkChoice])
	setChoice := func(chunk int, c chunkChoice) {
		next := slices.Clone(choices.Peek())
		if chunk < len(next) {
			next[chunk] = c
		}
		output.Set(buildOutput(segments, next, eol))
		choices.Set(next)
		current.Set(chunk)
	}
	takeAll := func(c chunkChoice) {
		next := make([]chunkChoice, count)
		for i := range next {
			next[i] = c
		}
		output.Set(buildOutput(segments, next, eol))
		choices.Set(next)
	}
	saving := ui.NewSignal(false)
	save := func() {
		if saving.Peek() {
			return
		}
		text := restoreLineEndings(output.Peek(), merged, eol)
		res := shared.ConflictResolution{Kind: shared.ResolveContent, Content: text, Expected: v.Merged, ExpectedAbsent: v.Merged == nil}
		run := func() {
			saving.Set(true)
			a.resolveConflict(repo, file, res, "Resolved "+path.Base(file))
		}
		if hasConflictMarkers(text) {
			a.confirmAction("Conflicts remain", "The output still contains conflict markers. Save it as it is and mark the file resolved?", "Save anyway", true, run)
			return
		}
		run()
	}
	ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
		ui.Row().Style(cfToolbar).Children(func() {
			if count == 0 {
				ui.Icon(icon("info")).Style(s.Width(14), s.Height(14), s.TextColor(tk.Info))
				note := "No conflict markers found — the file may already have been fixed in an editor. Review the output, then mark it resolved."
				if v.Merged == nil {
					note = "The working copy of this file is missing — the output starts from A’s version."
				}
				ui.Text(note).Style(s.TextColor(tk.Text1), s.Shrink(1))
				return
			}
			ui.Button("Take all from A").Tooltip("Take every conflict from A (" + v.OursLabel + ")").OnClick(func() { takeAll(chooseOurs) })
			ui.Button("Take all from B").Tooltip("Take every conflict from B (" + v.TheirsLabel + ")").OnClick(func() { takeAll(chooseTheirs) })
			ui.Box().Style(s.Width(1), s.Height(18), s.Background(tk.Border))
			ui.ButtonBase().Label("Previous conflict").Tooltip("Previous conflict").Style(remotesAction).Disabled(func() bool { return current.Get() <= 0 }).
				OnClick(func() { current.Set(max(0, current.Peek()-1)) }).Children(func() { ui.Icon(icon("arrow-up")).Style(s.Width(14), s.Height(14)) })
			ui.Text(func() string { return "Conflict " + strconv.Itoa(current.Get()+1) + " of " + strconv.Itoa(count) }).Style(s.TextColor(tk.Text1))
			ui.ButtonBase().Label("Next conflict").Tooltip("Next conflict").Style(remotesAction).Disabled(func() bool { return current.Get() >= count-1 }).
				OnClick(func() { current.Set(min(count-1, current.Peek()+1)) }).Children(func() { ui.Icon(icon("arrow-down")).Style(s.Width(14), s.Height(14)) })
			ui.Row().Style(s.Gap(2), s.Padding(2), s.Radius(radius), s.Background(tk.Bg2)).Children(func() {
				for _, b := range []struct {
					c            chunkChoice
					label, title string
				}{
					{chooseOurs, "A", "Take A (" + v.OursLabel + ") for this conflict"},
					{chooseTheirs, "B", "Take B (" + v.TheirsLabel + ") for this conflict"},
					{chooseOursFirst, "A+B", "Take both, A first"},
					{chooseTheirsFirst, "B+A", "Take both, B first"},
					{chooseNeither, "None", "Take neither side"},
				} {
					ui.ButtonBase().Label(b.title).Tooltip(b.title).Style(cfSegBtn, s.Dynamic(func() s.Attr {
						if choiceAt(choices.Get(), current.Get()) == b.c {
							return s.Of(s.Background(tk.AccentSoft), s.TextColor(tk.Text0))
						}
						return s.Of()
					})).OnClick(func() { setChoice(current.Peek(), b.c) }).Children(func() { ui.Text(b.label) })
				}
			})
			ui.Box().Style(s.Grow(1))
			ui.Text(func() string {
				if manual.Get() {
					return "Output edited"
				}
				return strconv.Itoa(count-countUnresolved(segments, choices.Get())) + " of " + strconv.Itoa(count) + " resolved"
			}).Style(s.TextColor(tk.Text2), s.FontWeight(s.Medium))
		})
		ui.Row().Style(s.Grow(1), s.Basis(0), s.MinHeight(120), s.Width(s.Fill)).Children(func() {
			a.mergePane(segments, sideOurs, "A", v.OursLabel, choices, current, setChoice, func() {
				a.resolveConflict(repo, file, shared.ConflictResolution{Kind: shared.ResolveOurs}, "Resolved "+path.Base(file)+" with A")
			})
			ui.Box().Style(s.Width(1), s.Height(s.Fill), s.Background(tk.Border))
			a.mergePane(segments, sideTheirs, "B", v.TheirsLabel, choices, current, setChoice, func() {
				a.resolveConflict(repo, file, shared.ConflictResolution{Kind: shared.ResolveTheirs}, "Resolved "+path.Base(file)+" with B")
			})
		})
		ui.Column().Style(s.Grow(1), s.Basis(0), s.MinHeight(120), s.Width(s.Fill), s.BorderWidth(1, 0, 0, 0), s.BorderColor(tk.BorderStrong)).Children(func() {
			ui.Row().Style(cfToolbar).Children(func() {
				ui.Text("Output").Style(s.FontWeight(s.Semibold))
				ui.Text(func() string {
					switch {
					case manual.Get():
						return "Edited manually — A/B selections no longer update the output."
					case count == 0:
						return ""
					}
					if n := countUnresolved(segments, choices.Get()); n > 0 {
						return pluralize(n, "unresolved conflict", "unresolved conflicts") + " — shown with markers"
					}
					return "All conflicts resolved"
				}).Style(s.TextColor(tk.Text2), s.Shrink(1), s.MaxLines(1))
				ui.Show(manual.Get, func() {
					ui.ButtonBase().Label("Reset output").Style(cleanupLink).OnClick(func() { output.Set(buildOutput(segments, choices.Peek(), eol)) }).Children(func() { ui.Text("Reset output") })
				})
				ui.Box().Style(s.Grow(1))
				ui.Text(func() string {
					if eol == "\r\n" {
						return "CRLF"
					}
					return "LF"
				}).Style(s.Font(fontMono), s.FontSize(fsXS), s.TextColor(tk.Text3))
				ui.PrimaryButton("Save and mark resolved").Tooltip("Save the output to " + path.Base(file) + " and stage it").Disabled(saving.Get).OnClick(save)
			})
			ui.TextArea(output).Label("Merged output").Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Font(fontMono), s.FontSize(fsSM), s.Padding(8, 12), s.Background(tk.BgInput))
		})
	})
}

// mergePane is one side of the merge: its lines, its conflicts tinted, a box on the first line of each.
func (a *app) mergePane(segments []conflictSegment, side conflictSide, letter, label string, choices ui.Reader[[]chunkChoice], current ui.Reader[int], setChoice func(int, chunkChoice), useWhole func()) {
	rows := buildPaneRows(segments, side)
	color := sideColors[side]
	ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Height(s.Fill)).Children(func() {
		ui.Row().Style(cfToolbar, s.MinHeight(32)).Children(func() {
			ui.Text(letter).Style(credTag, s.Background(color.Alpha(0.16)), s.TextColor(color))
			ui.Text(label).Style(s.FontWeight(s.Semibold), s.MaxLines(1), s.Shrink(1))
			ui.Box().Style(s.Grow(1))
			ui.Button("Use " + letter + " entirely").Tooltip("Resolve with the whole file from " + label).OnClick(useWhole)
		})
		ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Padding(4, 0)).Children(func() {
				for _, r := range rows {
					a.mergeRow(r, side, letter, color, choices, current, setChoice)
				}
			})
		})
	})
}

// mergeRow is a line of a side: common text, a line of a conflict (with its box on the first one), or padding.
func (a *app) mergeRow(r conflictPaneRow, side conflictSide, letter string, color s.Color, choices ui.Reader[[]chunkChoice], current ui.Reader[int], setChoice func(int, chunkChoice)) {
	if r.kind == "common" {
		ui.Row().Style(cfLine, s.TextColor(tk.Text2)).Children(func() {
			ui.Text(strconv.Itoa(r.lineNo)).Style(cfLineNo)
			ui.Text(strings.ReplaceAll(r.text, "\t", "    ")).Style(s.MaxLines(1), s.Shrink(1))
		})
		return
	}
	chunk := r.chunk
	look := s.Dynamic(func() s.Attr {
		picked := sideChecked(choiceAt(choices.Get(), chunk), side)
		bg := color.Alpha(0.07)
		if picked {
			bg = color.Alpha(0.2)
		}
		if r.kind == "filler" {
			bg = tk.Bg2
		}
		look := s.Of(s.Background(bg))
		if current.Get() == chunk {
			look = s.Of(look, s.BorderWidth(0, 0, 0, 2), s.BorderColor(color))
		}
		return look
	})
	ui.Row().Style(cfLine, look).Children(func() {
		if r.kind == "filler" {
			ui.Box().Style(s.Width(40), s.NoShrink(true))
		} else {
			ui.Text(strconv.Itoa(r.lineNo)).Style(cfLineNo)
		}
		if r.first {
			checked := ui.NewSignal(sideChecked(choiceAt(ui.Untrack(choices.Get), chunk), side))
			ui.Watch(func() bool { return sideChecked(choiceAt(choices.Get(), chunk), side) }, func(v, _ bool) { checked.Set(v) })
			ui.Checkbox(checked, "").Label("Take conflict " + strconv.Itoa(chunk+1) + " from " + letter).OnChange(func() {
				setChoice(chunk, toggleChoice(choiceAt(choices.Peek(), chunk), side))
			})
		} else {
			ui.Box().Style(s.Width(16), s.NoShrink(true))
		}
		ui.Text(strings.ReplaceAll(r.text, "\t", "    ")).Style(s.MaxLines(1), s.Shrink(1), s.Padding(0, 0, 0, 6), s.TextColor(tk.Text0))
	})
}
