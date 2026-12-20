package main

// The right panel: the selected commit's details (src/renderer/src/components/details/CommitPanel.tsx): its sha
// and parents, message, author, refs and changed files.

import (
	"maps"
	"path"
	"slices"
	"strconv"
	"time"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// statusLetters are the letters of the file statuses.
var statusLetters = map[shared.FileStatusCode]string{
	shared.FileStatusAdded: "A", shared.FileStatusUntracked: "U", shared.FileStatusModified: "M", shared.FileStatusDeleted: "D",
	shared.FileStatusRenamed: "R", shared.FileStatusCopied: "C", shared.FileStatusTypechange: "T", shared.FileStatusConflicted: "!",
}

// statusColor is the colour of a file status.
func statusColor(st shared.FileStatusCode) s.Color {
	switch st {
	case shared.FileStatusAdded, shared.FileStatusUntracked:
		return tk.FileAdded
	case shared.FileStatusDeleted:
		return tk.FileDeleted
	case shared.FileStatusRenamed, shared.FileStatusCopied:
		return tk.FileRenamed
	case shared.FileStatusConflicted:
		return tk.FileConflict
	}
	return tk.FileModified
}

// detailsKey names a commit's details in the cache.
func detailsKey(repo, sha string) string { return repo + "\x00" + sha }

// loadDetails reads a commit's details once.
func (a *app) loadDetails(repo, sha string) {
	key := detailsKey(repo, sha)
	if _, ok := a.details.Peek()[key]; ok {
		return
	}
	var (
		d   shared.CommitDetails
		err error
	)
	a.run(func() { d, err = a.b.CommitDetails(repo, sha) }, func() {
		if err != nil {
			a.toast(shared.DescribeError(err))
			return
		}
		m := maps.Clone(a.details.Peek())
		m[key] = d
		a.details.Set(m)
	})
}

var (
	detPanel  = s.Of(s.Height(s.Fill), s.NoShrink(true), s.Background(tk.Bg1))
	detHeader = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.Height(panelHeadH), s.NoShrink(true), s.Padding(0, 12), s.BorderWidth(0, 0, 1, 0), s.BorderColor(tk.Border), s.FontSize(fsSM))
	detLabel  = s.Of(s.FontSize(fsXS), s.FontWeight(s.Semibold), s.LetterSpacing(0.6), s.TextColor(tk.Text3))
)

// rightPanel shows what is selected in the active repository's graph.
func (a *app) rightPanel() {
	ui.Column().Style(detPanel, s.Width(s.Fill)).Children(func() {
		ui.Dynamic(func() {
			t, ok := a.activeTab()
			if !ok {
				return
			}
			sel := a.selected.Get()[t.Path]
			switch sel.Kind {
			case selectCommit:
				ui.Untrack(func() struct{} { a.commitPanel(t.Path, sel.SHA); return struct{}{} })
			case selectWip:
				ui.Untrack(func() struct{} { a.wipPanel(t.Path); return struct{}{} })
			default:
				// With nothing chosen, the staging area shows while there is something to commit.
				if a.wantsWip(t.Path) {
					ui.Untrack(func() struct{} { a.wipPanel(t.Path); return struct{}{} })
					return
				}
				ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8), s.Padding(24), s.TextColor(tk.Text3), s.FontSize(fsSM)).Children(func() {
					ui.Icon(icon("mouse-pointer-click")).Style(s.Width(28), s.Height(28))
					ui.Text("Select a commit to see its details").Style(s.FontSize(fsMD), s.FontWeight(s.Semibold), s.TextColor(tk.Text1))
					ui.Text("Click a commit in the graph, or the WIP row to stage and commit your changes.").Style(s.TextAlign(s.Center))
				})
			}
		})
	})
}

// commitPanel shows a commit's details.
func (a *app) commitPanel(repo, sha string) {
	a.loadDetails(repo, sha)
	details := func() (shared.CommitDetails, bool) {
		d, ok := a.details.Get()[detailsKey(repo, sha)]
		return d, ok
	}
	commit := func() shared.Commit {
		if d, ok := details(); ok {
			return d.Commit
		}
		for _, c := range a.logs.Get()[repo] {
			if c.SHA == sha {
				return c
			}
		}
		return shared.Commit{SHA: sha}
	}
	c := ui.Untrack(commit)
	lane := ui.Untrack(func() int {
		if v := a.graphFor(repo); v != nil {
			if i, ok := v.model.Index[sha]; ok {
				return v.model.Rows[i].Color
			}
		}
		return 0
	})
	ui.Row().Style(detHeader).Children(func() {
		ui.Box().Style(s.Width(10), s.Height(10), s.Radius(5), s.BorderWidth(2), s.BorderColor(laneColor(lane)), s.NoShrink(true))
		ui.Text("COMMIT").Style(detLabel)
		ui.Text(c.SHA[:min(7, len(c.SHA))]).Style(s.Font(fontMono), s.FontSize(fsSM), s.TextColor(tk.Text1)).Tooltip(c.SHA)
		ui.ButtonBase().Label("Copy full commit SHA").Tooltip("Copy full commit SHA").Style(s.Width(22), s.Height(22), s.Align(s.Center), s.Justify(s.Center), s.Radius(radiusSM), s.TextColor(tk.Text2), s.Hover(s.Background(tk.Bg3))).
			OnClick(func() {
				a.CopyText(c.SHA, "Copied commit SHA")
				a.toast("Commit SHA copied")
			}).Children(func() { ui.Icon(icon("copy")).Style(s.Width(13), s.Height(13)) })
		ui.Box().Style(s.Grow(1))
		switch len(c.Parents) {
		case 0:
			ui.Text("root commit").Style(s.TextColor(tk.Text3))
		default:
			label := "PARENT"
			if len(c.Parents) > 1 {
				label = "PARENTS"
			}
			ui.Text(label).Style(detLabel)
			for _, p := range c.Parents {
				ui.ButtonBase().Label("Go to parent "+p).Tooltip("Go to parent "+p).OnClick(func() { a.selectRow(repo, selection{Kind: selectCommit, SHA: p}) }).
					Style(s.TextColor(tk.Link), s.Hover(s.Underline(true))).Children(func() {
					ui.Text(p[:min(7, len(p))]).Style(s.Font(fontMono), s.FontSize(fsSM))
				})
			}
		}
	})
	ui.Column().Style(s.Gap(12), s.Padding(14, 14, 12, 14), s.BorderWidth(0, 0, 1, 0), s.BorderColor(tk.Border)).Children(func() {
		subject := c.Subject
		if subject == "" {
			subject = "(no commit message)"
		}
		ui.Text(subject).Style(s.FontSize(fsLG), s.FontWeight(s.Medium), s.LineHeight(1.35), s.TextColor(tk.Text0))
		if c.Body != "" {
			ui.Text(c.Body).Style(s.FontSize(fsSM), s.LineHeight(1.5), s.TextColor(tk.Text1), s.MaxLines(8))
		}
		ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
			avatar(c.AuthorName, c.AuthorEmail, 32)
			ui.Column().Style(s.Gap(2), s.MinWidth(0)).Children(func() {
				ui.Row().Style(s.Gap(6), s.Align(s.Baseline)).Children(func() {
					ui.Text(c.AuthorName).Style(s.FontWeight(s.Semibold), s.MaxLines(1))
					ui.Text(c.AuthorEmail).Style(s.FontSize(fsSM), s.TextColor(tk.Text2), s.MaxLines(1))
				})
				ui.Text("authored "+relativeTime(c.AuthorDate, time.Now().Unix())).Style(s.FontSize(fsSM), s.TextColor(tk.Text3)).
					Tooltip(time.Unix(c.AuthorDate, 0).Format("Jan 2, 2006, 15:04"))
			})
		})
		if pills := ui.Untrack(func() []pill {
			if v := a.graphFor(repo); v != nil {
				return v.pills[sha]
			}
			return nil
		}); len(pills) > 0 {
			ui.Row().Style(s.Gap(6), s.Wrap(true)).Children(func() {
				for _, p := range pills {
					refPill(p, lane)
				}
			})
		}
		if c.CommitterName != "" && (c.CommitterName != c.AuthorName || c.CommitterEmail != c.AuthorEmail) {
			ui.Row().Style(s.Gap(6), s.Align(s.Center), s.FontSize(fsSM), s.TextColor(tk.Text2)).Children(func() {
				avatar(c.CommitterName, c.CommitterEmail, 18)
				ui.Text("committed by")
				ui.Text(c.CommitterName).Style(s.FontWeight(s.Semibold), s.TextColor(tk.Text1))
				ui.Text(relativeTime(c.CommitterDate, time.Now().Unix())).Style(s.TextColor(tk.Text3))
			})
		}
	})
	ui.Show(func() bool { _, ok := details(); return ok }, func() {
		d := ui.Untrack(func() shared.CommitDetails { d, _ := details(); return d })
		ui.Row().Style(s.Align(s.Center), s.Gap(10), s.Height(34), s.Padding(0, 14), s.FontSize(fsSM), s.TextColor(tk.Text2)).Children(func() {
			files := strconv.Itoa(len(d.Files)) + " files changed"
			if len(d.Files) == 1 {
				files = "1 file changed"
			}
			ui.Text(files).Style(s.Grow(1))
			ui.Text("+"+strconv.Itoa(d.Additions)).Style(s.Font(fontMono), s.TextColor(tk.FileAdded))
			ui.Text("−"+strconv.Itoa(d.Deletions)).Style(s.Font(fontMono), s.TextColor(tk.FileDeleted))
		})
		a.fileList(repo, changeScope{kind: shared.DiffCommit, sha: sha}, d.Files, "Files changed in this commit")
	}, func() {
		ui.Row().Style(s.Grow(1), s.Justify(s.Center), s.Align(s.Start), s.Padding(20)).Children(func() {
			ui.Spinner().Style(s.Width(16), s.Height(16))
		})
	})
}

// fileRow is a changed file: its status letter, its name and folder, its counts.
func fileRow(f shared.FileChange) {
	ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Height(28), s.Padding(0, 14), s.Width(s.Fill), s.FontSize(fsSM), s.Hover(s.Background(tk.Bg3))).Tooltip(f.Path).Children(func() {
		ui.Text(statusLetters[f.Status]).Style(s.Width(16), s.Height(16), s.NoShrink(true), s.Radius(3), s.TextAlign(s.Center), s.Font(fontMono), s.FontSize(10), s.FontWeight(s.Bold), s.LineHeight(1.6), s.Background(statusColor(f.Status).Alpha(0.16)), s.TextColor(statusColor(f.Status)))
		dir, name := path.Split(f.Path)
		ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Gap(6), s.Align(s.Baseline)).Children(func() {
			ui.Text(name).Style(s.TextColor(tk.Text0), s.MaxLines(1), s.NoShrink(true))
			if dir != "" {
				ui.Text(dir).Style(s.TextColor(tk.Text3), s.MaxLines(1), s.FontSize(fsXS))
			}
		})
		if f.Binary {
			ui.Text("binary").Style(s.FontSize(fsXS), s.TextColor(tk.Text3))
		} else if f.Additions != nil {
			ui.Text("+"+strconv.Itoa(*f.Additions)).Style(s.Font(fontMono), s.FontSize(fsXS), s.TextColor(tk.FileAdded))
			ui.Text("−"+strconv.Itoa(*f.Deletions)).Style(s.Font(fontMono), s.FontSize(fsXS), s.TextColor(tk.FileDeleted))
		}
	})
}

// fileList lists the files of a commit, a comparison or a stash; choosing one shows its diff in the centre.
func (a *app) fileList(repo string, scope changeScope, files []shared.FileChange, label string) {
	sample := makeTarget(scope, shared.FileChange{})
	shown := func() string { return activePathIn(a.center.Get()[repo], sample) }
	chosen := ui.NewSignal(ui.Untrack(shown))
	ui.Watch(shown, func(p, _ string) { chosen.Set(p) })
	ui.Watch(chosen.Get, func(p, _ string) {
		if p == "" || p == ui.Untrack(shown) {
			return
		}
		if i := slices.IndexFunc(files, func(f shared.FileChange) bool { return f.Path == p }); i >= 0 {
			a.openDiff(repo, makeTarget(scope, files[i]))
		}
	})
	ui.List(files, func(f shared.FileChange) string { return f.Path }, func(f shared.FileChange, _ ui.ListRow) {
		ui.Box().Style(s.Width(s.Fill)).ContextMenu(func(m *ui.Menu) {
			fillMenu(m, a.readOnlyFileMenu(repo, f, makeTarget(scope, f)))
		}).Children(func() { fileRow(f) })
	}).Select(chosen).SelectionColor(tk.AccentSoft).SelectionTextColor(tk.Text0).RowHeight(28).Label(label).Style(s.Grow(1), s.Width(s.Fill))
}

// wantsWip says whether a repository's staging area shows by default: it has changes, or a merge waits for
// its commit.
func (a *app) wantsWip(repo string) bool {
	st, ok := a.status.Get()[repo]
	return ok && (hasWorkingChanges(&st) || a.repoState(repo) == shared.RepoOperationStateMerge)
}
