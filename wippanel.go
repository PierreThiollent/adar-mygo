package main

// The staging area (src/renderer/src/components/details/WipPanel.tsx and CommitComposer.tsx): the working tree's
// conflicted, unstaged and staged files, staged and unstaged a file, a selection or all at once, their diffs, and
// the commit composer at the bottom.

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/PierreThiollent/adar-mygo/internal/shared"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	wipSection = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.Height(30), s.NoShrink(true), s.Padding(0, 10, 0, 12), s.Width(s.Fill), s.FontSize(fsXS), s.FontWeight(s.Semibold), s.LetterSpacing(0.4), s.TextColor(tk.Text2), s.Background(tk.Bg2), s.BorderWidth(1, 0, 1, 0), s.BorderColor(tk.Border))
	wipBulk    = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(3), s.Height(20), s.Padding(0, 7), s.Radius(radiusSM), s.FontSize(fsXS), s.FontWeight(s.Semibold), s.Cursor(s.CursorPointer))
	wipRowBtn  = s.Of(s.Height(20), s.NoShrink(true), s.Padding(0, 7), s.Radius(radiusSM), s.FontSize(fsXS), s.FontWeight(s.Medium), s.Cursor(s.CursorPointer), s.Background(tk.Bg3), s.TextColor(tk.Text1), s.Hover(s.Background(tk.AccentFill), s.TextColor(tk.AccentText)))
	wipInput   = s.Of(s.Width(s.Fill), s.Padding(6, 8), s.Radius(radius), s.BorderWidth(1), s.BorderColor(tk.BorderStrong), s.Background(tk.BgInput), s.FontSize(fsMD))
)

// wipPanel is the staging area of a repository.
func (a *app) wipPanel(repo string) {
	status := ui.NewMemoFunc(func() *shared.WorkingStatus {
		if st, ok := a.status.Get()[repo]; ok {
			return &st
		}
		return nil
	}, func(x, y *shared.WorkingStatus) bool { return false })
	lists := ui.NewMemoFunc(func() [3][]shared.FileChange {
		st := status.Get()
		if st == nil {
			return [3][]shared.FileChange{}
		}
		// A conflicted file shows among the conflicts only.
		conflicted := map[string]bool{}
		var conflicts []shared.FileChange
		for _, c := range st.Conflicted {
			conflicted[c.Path] = true
			conflicts = append(conflicts, shared.FileChange{Path: c.Path, Status: shared.FileStatusConflicted})
		}
		keep := func(files []shared.FileChange) []shared.FileChange {
			return slices.DeleteFunc(slices.Clone(files), func(f shared.FileChange) bool { return conflicted[f.Path] })
		}
		return [3][]shared.FileChange{conflicts, keep(st.Unstaged), keep(st.Staged)}
	}, func(x, y [3][]shared.FileChange) bool { return false })
	ui.Row().Style(detHeader).Children(func() {
		ui.Icon(icon("file-pen")).Style(s.Width(14), s.Height(14), s.TextColor(tk.Text2))
		ui.Text(func() string {
			l := lists.Get()
			n := uniquePathCount(l[0], l[1], l[2])
			branch := "detached HEAD"
			if st := status.Get(); st != nil && st.Branch != nil {
				branch = *st.Branch
			}
			if n == 1 {
				return "1 file change on " + branch
			}
			return strconv.Itoa(n) + " file changes on " + branch
		}).Style(s.FontSize(fsSM), s.FontWeight(s.Semibold), s.MaxLines(1), s.Grow(1))
		a.fileViewToggle()
		searchButton("archive", "Stash all changes", func() { a.Stash(repo, false) })
		searchButton("trash", "Discard all unstaged changes", func() {
			a.changeIndex(repo, func() error { return a.b.DiscardAll(repo) })
		})
	})
	ui.Show(func() bool { return status.Get() != nil }, func() {
		ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
			ui.Show(func() bool { return len(lists.Get()[0]) > 0 }, func() {
				a.wipSection(repo, "Conflicted Files", "", func() []shared.FileChange { return lists.Get()[0] })
			})
			a.wipSection(repo, "Unstaged Files", shared.DiffUnstaged, func() []shared.FileChange { return lists.Get()[1] })
			a.wipSection(repo, "Staged Files", shared.DiffStaged, func() []shared.FileChange { return lists.Get()[2] })
			ui.Show(func() bool { l := lists.Get(); return len(l[0])+len(l[1])+len(l[2]) == 0 }, func() {
				ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(6), s.TextColor(tk.Text2)).Children(func() {
					ui.Icon(icon("circle-check")).Style(s.Width(22), s.Height(22))
					ui.Text("No changes").Style(s.FontWeight(s.Semibold), s.TextColor(tk.Text1))
					ui.Text("Your working tree is clean.").Style(s.FontSize(fsSM))
				})
			})
		})
		a.composer(repo, lists)
	}, func() {
		ui.Row().Style(s.Grow(1), s.Justify(s.Center), s.Padding(20)).Children(func() { ui.Spinner() })
	})
}

// wipSection is a section of the staging area: its title, count and bulk action, then its files. kind is
// "" for the conflicts, which are resolved with feature 5.
func (a *app) wipSection(repo, title string, kind shared.DiffTargetKind, files func() []shared.FileChange) {
	open := ui.NewSignal(true)
	ui.Row().Style(wipSection).Children(func() {
		ui.ButtonBase().Label(title).Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Start), s.Gap(6), s.Grow(1)).OnClick(func() { open.Set(!open.Peek()) }).Children(func() {
			ui.Icon(func() *ui.SVG {
				if open.Get() {
					return icon("chevron-down")
				}
				return icon("chevron-right")
			}).Style(s.Width(12), s.Height(12))
			if kind == "" {
				ui.Icon(icon("triangle-alert")).Style(s.Width(12), s.Height(12), s.TextColor(tk.FileConflict))
			}
			ui.Text(upper(title))
			ui.Text(func() string { return strconv.Itoa(len(files())) }).Style(s.Font(fontMono), s.TextColor(tk.Text3))
		})
		switch kind {
		case shared.DiffUnstaged:
			ui.Show(func() bool { return len(files()) > 0 }, func() {
				ui.ButtonBase().Label("Stage all changes").Style(wipBulk, s.Background(tk.FileAdded.Alpha(0.14)), s.TextColor(tk.FileAdded)).OnClick(func() {
					a.changeIndex(repo, func() error { return a.b.StageAll(repo) })
				}).Children(func() {
					ui.Icon(icon("plus")).Style(s.Width(11), s.Height(11))
					ui.Text("Stage all")
				})
			})
		case shared.DiffStaged:
			ui.Show(func() bool { return len(files()) > 0 }, func() {
				ui.ButtonBase().Label("Unstage all changes").Style(wipBulk, s.Background(tk.FileDeleted.Alpha(0.14)), s.TextColor(tk.FileDeleted)).OnClick(func() {
					a.changeIndex(repo, func() error { return a.b.UnstageAll(repo) })
				}).Children(func() {
					ui.Icon(icon("minus")).Style(s.Width(11), s.Height(11))
					ui.Text("Unstage all")
				})
			})
		}
	})
	ui.Show(func() bool { return open.Get() && len(files()) > 0 }, func() {
		a.wipFiles(repo, kind, files)
	})
}

// wipFiles lists a section's files: a click shows a file's diff, Cmd-click and Shift-click pick several,
// Enter or a double click stages or unstages them.
func (a *app) wipFiles(repo string, kind shared.DiffTargetKind, files func() []shared.FileChange) {
	shown := func() string {
		if t := a.center.Get()[repo]; t != nil && t.Kind == kind {
			return fileKey(t.Path)
		}
		return ""
	}
	chosen := ui.NewSignal(ui.Untrack(shown))
	picked := ui.NewSet[string]()
	// The file whose diff shows is the one chosen.
	ui.Watch(shown, func(k, _ string) {
		chosen.Set(k)
		if k != "" && !picked.PeekHas(k) {
			picked.Replace(k)
		}
	})
	ui.Watch(chosen.Get, func(k, _ string) {
		if p, ok := strings.CutPrefix(k, "f:"); ok && k != ui.Untrack(shown) && kind != "" {
			a.openDiff(repo, shared.DiffTarget{Kind: kind, Path: p})
		}
	})
	apply := func(paths []string) {
		paths = withRenameSources(paths, ui.Untrack(files))
		if kind == shared.DiffUnstaged {
			a.stageFiles(repo, paths)
		} else if kind == shared.DiffStaged {
			a.unstageFiles(repo, paths)
		}
	}
	// The files the keys act on: those picked when the file is one of them, else the file alone.
	targets := func(p string) []string {
		keys := picked.PeekKeys()
		if !slices.Contains(keys, fileKey(p)) {
			return []string{p}
		}
		var paths []string
		for _, k := range keys {
			if p, ok := strings.CutPrefix(k, "f:"); ok {
				paths = append(paths, p)
			}
		}
		return paths
	}
	collapsed := ui.NewSignalFunc(map[string]bool{}, deepEqual[map[string]bool])
	rows := ui.NewMemoFunc(func() []detailsRow { return buildRows(files(), a.fileView.Get(), collapsed.Get()) }, func(x, y []detailsRow) bool {
		return slices.EqualFunc(x, y, func(a, b detailsRow) bool { return a == b })
	})
	ui.List(rows, func(r detailsRow) string { return r.key }, func(r detailsRow, _ ui.ListRow) {
		if r.kind == detailsDir {
			var actions func()
			if label := folderAction(kind); label != "" {
				actions = func() {
					ui.ButtonBase().Label(label).Style(wipRowBtn).OnClick(func() {
						var paths []string
						for _, f := range filesUnder(ui.Untrack(files), r.path) {
							paths = append(paths, f.Path)
						}
						apply(paths)
					}).Children(func() { ui.Text(label) })
				}
			}
			dirRow(r, func() { toggleKey(collapsed, r.path) }, actions)
			return
		}
		f := r.file
		ui.Box().Style(s.Width(s.Fill)).ContextMenu(func(m *ui.Menu) {
			if kind == "" {
				fillMenu(m, a.conflictMenu(repo, f.Path))
				return
			}
			fillMenu(m, a.wipFileMenu(repo, kind, f, targets(f.Path)))
		}).Children(func() { a.wipRow(repo, kind, f, r.depth, func() { apply(targets(f.Path)) }) })
	}).SelectMany(picked).Select(chosen).SelectionColor(tk.AccentSoft).SelectionTextColor(tk.Text0).
		OnActivate(func(r detailsRow) {
			if r.kind == detailsFile {
				apply(targets(r.file.Path))
			}
		}).
		RowHeight(28).Label(string(kind)+" files").
		Style(s.Width(s.Fill), s.MinHeight(28), s.Shrink(1), s.Dynamic(func() s.Attr { return s.Height(float64(min(len(rows.Get()), 12) * 28)) }))
}

// wipRow is a file of the staging area, with its actions on hover.
func (a *app) wipRow(repo string, kind shared.DiffTargetKind, f shared.FileChange, depth int, apply func()) {
	hover := ui.NewSignal(false)
	ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Height(28), s.Padding(0, 10, 0, rowIndent(depth)), s.Width(s.Fill), s.FontSize(fsSM)).OnHover(hover.Set).Tooltip(f.Path).Children(func() {
		fileName(f, ui.Untrack(a.fileView.Get) == detailsTree)
		ui.Show(hover.Get, func() {
			switch kind {
			case shared.DiffUnstaged:
				ui.ButtonBase().Label("Discard changes to "+f.Path).Tooltip("Discard changes").Style(s.Width(20), s.Height(20), s.NoShrink(true), s.Radius(radiusSM), s.Align(s.Center), s.Justify(s.Center), s.TextColor(tk.Text2), s.Hover(s.Background(tk.FileDeleted.Alpha(0.16)), s.TextColor(tk.FileDeleted))).OnClick(func() {
					a.discardFiles(repo, []string{f.Path})
				}).Children(func() { ui.Icon(icon("undo-2")).Style(s.Width(12), s.Height(12)) })
				ui.ButtonBase().Label("Stage File").Style(wipRowBtn).OnClick(apply).Children(func() { ui.Text("Stage File") })
			case shared.DiffStaged:
				ui.ButtonBase().Label("Unstage File").Style(wipRowBtn).OnClick(apply).Children(func() { ui.Text("Unstage File") })
			default:
				ui.ButtonBase().Label("Resolve").Style(wipRowBtn).OnClick(func() { a.OpenConflict(repo, f.Path) }).Children(func() { ui.Text("Resolve") })
			}
		})
	})
}

// composer is the commit composer under the staging area.
func (a *app) composer(repo string, lists ui.Reader[[3][]shared.FileChange]) {
	draft := ui.Untrack(func() commitDraft { return a.drafts.Get()[repo] })
	summary, description, amend := ui.NewSignal(draft.summary), ui.NewSignal(draft.description), ui.NewSignal(draft.amend)
	ui.Watch(func() commitDraft { return commitDraft{messageParts{summary.Get(), description.Get()}, amend.Get()} }, func(d, _ commitDraft) {
		m := maps.Clone(a.drafts.Peek())
		m[repo] = d
		a.drafts.Set(m)
	})
	a.watchMergeMessage(repo)
	// A draft changed elsewhere (an undone commit gives its message back, a merge prefills its own) shows here.
	ui.Watch(func() commitDraft { return a.drafts.Get()[repo] }, func(d, _ commitDraft) {
		summary.Set(d.summary)
		description.Set(d.description)
		amend.Set(d.amend)
	})
	busy := ui.NewSignal(false)
	counts := func() (conflicted, unstaged, staged int) {
		l := lists.Get()
		return len(l[0]), len(l[1]), len(l[2])
	}
	ui.Column().Style(s.NoShrink(true), s.Width(s.Fill), s.Gap(8), s.Padding(12), s.BorderWidth(1, 0, 0, 0), s.BorderColor(tk.Border), s.Background(tk.Bg1)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text(func() string {
				if amend.Get() {
					return "Amend commit"
				}
				return "Commit"
			}).Style(s.FontWeight(s.Semibold), s.Grow(1))
			ui.Checkbox(amend, "Amend previous commit").OnChange(func() {
				if !amend.Peek() || summary.Peek() != "" || description.Peek() != "" {
					return
				}
				// Amending starts from the last commit's message.
				var msg string
				a.run(func() { msg, _ = a.b.HeadMessage(repo) }, func() {
					if amend.Peek() && summary.Peek() == "" && description.Peek() == "" {
						parts := splitMessage(msg)
						summary.Set(parts.summary)
						description.Set(parts.description)
					}
				})
			}).Style(s.FontSize(fsSM))
		})
		ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
			ui.TextInput(summary).Placeholder("Summary").Label("Commit summary").Style(wipInput, s.Grow(1))
			ui.Text(func() string { return strconv.Itoa(summarySoftLimit - summaryLength(summary.Get())) }).Style(s.Dynamic(func() s.Attr {
				if isSummaryTooLong(summary.Get()) {
					return s.TextColor(tk.Warning)
				}
				return s.TextColor(tk.Text3)
			}), s.Font(fontMono), s.FontSize(fsXS), s.MinWidth(22), s.TextAlign(s.End))
		})
		ui.TextArea(description).Placeholder("Description").Label("Commit description").Style(wipInput, s.MinHeight(64), s.MaxHeight(220))
		commit := func(stageAll bool) {
			l := ui.Untrack(lists.Get)
			conflicted, unstaged, staged := len(l[0]), len(l[1]), len(l[2])
			message := joinMessage(summary.Peek(), description.Peek())
			switch {
			case busy.Peek():
				return
			case conflicted > 0:
				a.toastWarning(fmt.Sprintf("Resolve %d conflicted file%s before committing", conflicted, plural(conflicted)))
				return
			case summary.Peek() == "":
				a.toastWarning("Enter a commit summary first")
				return
			case !stageAll && staged == 0 && !amend.Peek():
				a.toastWarning("Stage files to commit them")
				return
			case stageAll && unstaged == 0 && staged == 0 && !amend.Peek():
				return
			}
			busy.Set(true)
			opts := shared.CommitOptions{Message: message, Amend: amend.Peek()}
			var (
				sha string
				err error
			)
			before := a.headSHA(repo)
			a.run(func() {
				if stageAll {
					if err = a.b.StageAll(repo); err != nil {
						return
					}
				}
				sha, err = a.b.Commit(repo, opts)
			}, func() {
				busy.Set(false)
				if err != nil {
					a.toastError(err)
					return
				}
				a.recordCommit(repo, sha, opts, before)
				summary.Set("")
				description.Set("")
				amend.Set(false)
				a.closeDiff(repo)
				a.loadRefs(repo)
				// Nothing left to stage: show the new commit.
				if unstaged == 0 || stageAll {
					a.selectRow(repo, selection{Kind: selectCommit, SHA: sha})
				}
			})
		}
		ui.Dynamic(func() {
			conflicted, unstaged, staged := counts()
			stageAllFirst := conflicted == 0 && staged == 0 && unstaged > 0 && !amend.Get()
			label := "Commit changes"
			switch {
			case stageAllFirst:
				label = fmt.Sprintf("Stage all & commit (%d file%s)", unstaged, plural(unstaged))
			case amend.Get() && staged > 0:
				label = fmt.Sprintf("Amend previous commit with %d file%s", staged, plural(staged))
			case amend.Get():
				label = "Amend previous commit"
			case staged > 0:
				label = fmt.Sprintf("Commit changes to %d file%s", staged, plural(staged))
			}
			ui.PrimaryButton(label).OnClick(func() { commit(stageAllFirst) }).
				Disabled(func() bool {
					return busy.Get() || summary.Get() == "" || conflicted > 0 || (staged == 0 && unstaged == 0 && !amend.Get())
				}).
				Style(s.Width(s.Fill), s.Height(32))
			hint := ""
			switch {
			case conflicted > 0:
				hint = fmt.Sprintf("Resolve %d conflicted file%s before committing", conflicted, plural(conflicted))
			case stageAllFirst:
				hint = "Nothing is staged: every change will be committed"
			case staged == 0 && !amend.Get():
				hint = "No changes to commit"
			}
			if hint != "" {
				ui.Text(hint).Style(s.FontSize(fsXS), s.TextColor(tk.Text3), s.TextAlign(s.Center), s.Width(s.Fill))
			}
		})
		ui.Shortcut(ui.Cmd, ui.KeyEnter, func() { commit(false) })
		ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyEnter, func() { commit(true) })
		ui.ButtonBase().Label("Author identity").Tooltip("Click to change").Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Start), s.Gap(5), s.Cursor(s.CursorPointer)).OnClick(func() {
			a.identityOpen.Set(&repo)
		}).Children(func() {
			ui.Dynamic(func() {
				id := a.identity.Get()
				if id == nil || id.Name == "" || id.Email == "" {
					ui.Icon(icon("triangle-alert")).Style(s.Width(12), s.Height(12), s.TextColor(tk.Warning))
					ui.Text("Author name/email not set — set identity…").Style(s.FontSize(fsXS), s.TextColor(tk.Warning))
					return
				}
				ui.Icon(icon("user-pen")).Style(s.Width(12), s.Height(12), s.TextColor(tk.Text3))
				ui.Text("Committing as").Style(s.FontSize(fsXS), s.TextColor(tk.Text3))
				ui.Text(id.Name).Style(s.FontSize(fsXS), s.FontWeight(s.Semibold), s.TextColor(tk.Text1))
				ui.Text(id.Email).Style(s.FontSize(fsXS), s.TextColor(tk.Text3), s.MaxLines(1))
			})
		})
	})
}

// plural is "s" for counts other than one.
func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

// folderAction is what a folder's button does to the files under it in a section: "" for the conflicts.
func folderAction(kind shared.DiffTargetKind) string {
	switch kind {
	case shared.DiffUnstaged:
		return "Stage Folder"
	case shared.DiffStaged:
		return "Unstage Folder"
	}
	return ""
}
