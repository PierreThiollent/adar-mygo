package main

// The history of one file (src/renderer/src/components/diff/FileHistoryView.tsx): the commits that changed it,
// following its renames, on the left, and its diff in the commit chosen on the right.

import (
	"cmp"
	"slices"
	"strconv"

	"github.com/PierreThiollent/adar-mygo/internal/shared"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// historyMax is how many commits a file's history reads.
const historyMax = 2000

// fileHistory is a file's history as read: its commits and, for each, the file's path and status in it.
type fileHistory struct {
	commits []shared.Commit
	paths   map[string]shared.FileChange
	err     error
}

// readFileHistory reads a file's commits, then its path in each, which renames change (as best it can).
func (a *app) readFileHistory(repo, file string) fileHistory {
	var h fileHistory
	if h.commits, h.err = a.b.FileHistory(repo, file, shared.FileHistoryOptions{MaxCount: historyMax}); h.err != nil {
		return h
	}
	if res, err := a.b.RunGit(repo, followLogArgs(file, historyMax)); err == nil && res.Code == 0 {
		h.paths = parseFollowLog(res.Stdout)
	}
	return h
}

// historyDiffTarget is the diff of the file in one commit of its history, under the name it had there.
func historyDiffTarget(sha, file string, paths map[string]shared.FileChange) shared.DiffTarget {
	t := shared.DiffTarget{Kind: shared.DiffCommit, SHA: sha, Path: file}
	if p, ok := paths[sha]; ok {
		t.Path, t.OldPath = p.Path, p.OldPath
	}
	return t
}

// historyCount is the size of a history, as its title bar says it.
func historyCount(n int) string {
	if n >= historyMax {
		return strconv.Itoa(historyMax) + "+ commits"
	}
	return pluralize(n, "commit", "commits")
}

// headOf is the commit an open repository's HEAD points at, "" when unborn.
func (a *app) headOf(repo string) string {
	for _, t := range a.tabs.Get() {
		if t.Path == repo && t.Info.Head.SHA != nil {
			return *t.Info.Head.SHA
		}
	}
	return ""
}

// fileHistoryView is a file's history in place of the graph.
func (a *app) fileHistoryView(repo, file string) {
	history := ui.NewSignalFunc[*fileHistory](nil, func(x, y *fileHistory) bool { return x == y })
	chosen := ui.NewSignal("")
	read := func() {
		var h fileHistory
		a.run(func() { h = a.readFileHistory(repo, file) }, func() {
			history.Set(&h)
			if !slices.ContainsFunc(h.commits, func(c shared.Commit) bool { return c.SHA == chosen.Peek() }) {
				first := ""
				if len(h.commits) > 0 {
					first = h.commits[0].SHA
				}
				chosen.Set(first)
			}
		})
	}
	// Reading it again after each new commit (a commit, a pull, a checkout…).
	ui.Watch(func() string { return a.headOf(repo) }, func(string, string) { read() })
	ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Background(tk.Bg0)).Children(func() {
		ui.Row().Style(viewTitlebar).Children(func() {
			viewTitle("history", "File History", file)
			ui.Dynamic(func() {
				if h := history.Get(); h != nil && h.err == nil {
					ui.Text(historyCount(len(h.commits))).Style(viewPill)
				}
			})
			ui.Box().Style(s.Grow(1), s.MinWidth(4))
			ghostAction("scan-text", "Blame", "Blame the working tree version", false, func() { a.openBlame(repo, file, "") })
			searchButton("external-link", "Open in editor", func() { a.openInEditor(absPath(repo, file)) })
			searchButton("x", "Close (Esc)", func() { a.closeFileView(repo) })
			ui.Shortcut(0, ui.KeyEscape, func() { a.closeFileView(repo) })
		})
		ui.Split(a.historyWidth, func() {
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(tk.Bg1)).Children(func() {
				ui.Dynamic(func() {
					h := history.Get()
					switch {
					case h == nil:
						ui.Box().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() { ui.Spinner() })
					case h.err != nil:
						viewMessage("triangle-alert", "Could not load the history", shared.DescribeError(h.err), func() {
							ui.Button("Retry").OnClick(read)
						})
					case len(h.commits) == 0:
						viewMessage("history", "No history", "This file has not been committed yet.", nil)
					default:
						a.historyList(repo, file, h, chosen)
					}
				})
			})
		}, func() {
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinWidth(0)).Children(func() {
				ui.Dynamic(func() {
					h, sha := history.Get(), chosen.Get()
					if h == nil || h.err != nil || len(h.commits) == 0 {
						return
					}
					i := slices.IndexFunc(h.commits, func(c shared.Commit) bool { return c.SHA == sha })
					if i < 0 {
						viewMessage("git-commit-horizontal", "Select a commit", "", nil)
						return
					}
					c := h.commits[i]
					a.historyDiff(repo, c, historyDiffTarget(c.SHA, file, h.paths), h.paths[c.SHA])
				})
			})
		}).Reset(340).Limits(ui.SplitLimits{FirstMin: 220, FirstMax: 700, SecondMin: 320}).
			Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill))
	})
}

// historyList is the commits of a file's history; Enter or a double click shows one in the graph.
func (a *app) historyList(repo, file string, h *fileHistory, chosen *ui.Signal[string]) {
	format := a.settings.Peek().DateFormat
	ui.List(h.commits, func(c shared.Commit) string { return c.SHA }, func(c shared.Commit, _ ui.ListRow) {
		change, known := h.paths[c.SHA]
		ui.Row().Style(s.Align(s.Center), s.Gap(10), s.Height(48), s.Width(s.Fill), s.Padding(0, 10, 0, 0), s.BorderWidth(0, 0, 1, 0), s.BorderColor(tk.Border)).
			Tooltip(cmp.Or(c.Subject, "(no message)") + "\n" + c.AuthorName + " <" + c.AuthorEmail + ">\n" + absoluteTime(c.AuthorDate)).
			ContextMenu(func(m *ui.Menu) { fillMenu(m, a.historyMenu(repo, file, c, h.paths)) }).
			Children(func() {
				// The chosen commit's bar.
				ui.Box().Style(s.Width(3), s.Height(s.Fill), s.NoShrink(true), s.Dynamic(func() s.Attr {
					if chosen.Get() == c.SHA {
						return s.Background(tk.Accent)
					}
					return s.Of()
				}))
				avatar(c.AuthorName, c.AuthorEmail, 26)
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
					ui.Text(cmp.Or(c.Subject, "(no message)")).Style(s.TextColor(tk.Text0), s.FontSize(fsMD), s.MaxLines(1))
					ui.Row().Style(s.Align(s.Center), s.Gap(4), s.MinWidth(0), s.FontSize(fsXS), s.TextColor(tk.Text2)).Children(func() {
						ui.Text(c.AuthorName).Style(s.TextColor(tk.Text1), s.MaxLines(1), s.Shrink(1))
						ui.Text("·").Style(s.TextColor(tk.Text3))
						ui.Text(commitDate(c.AuthorDate, format)).Style(s.NoShrink(true), s.MaxLines(1))
					})
				})
				ui.Column().Style(s.NoShrink(true), s.Align(s.End), s.Gap(4)).Children(func() {
					ui.Text(cmp.Or(c.ShortSHA, shortRev(c.SHA))).Style(s.Font(fontMono), s.FontSize(11), s.TextColor(tk.Text2))
					if known && change.Status != shared.FileStatusModified {
						statusBadge(change.Status)
					}
				})
			})
	}).Select(chosen).SelectionColor(tk.Bg4).SelectionTextColor(tk.Text0).RowHeight(48).
		OnActivate(func(c shared.Commit) { a.showCommit(repo, c.SHA) }).
		Label("Commits").Style(s.Grow(1), s.Width(s.Fill))
}

// historyMenu is the menu of a commit of a file's history.
func (a *app) historyMenu(repo, file string, c shared.Commit, paths map[string]shared.FileChange) []menuItem {
	target := historyDiffTarget(c.SHA, file, paths)
	return []menuItem{
		{Label: "Show commit in graph", Icon: "git-commit-horizontal", OnClick: func() { a.showCommit(repo, c.SHA) }},
		{Label: "Blame at this commit", Icon: "scan-text", Disabled: paths[c.SHA].Status == shared.FileStatusDeleted, OnClick: func() { a.openBlame(repo, target.Path, c.SHA) }},
		{Label: "Open diff", Icon: "history", OnClick: func() { a.openDiff(repo, target) }},
		sep,
		{Label: "Copy commit SHA", Icon: "copy", OnClick: func() { a.CopyText(c.SHA, "Commit SHA copied") }},
	}
}

// historyDiff is the file's diff in one commit of its history, under the commit and the diff's options.
func (a *app) historyDiff(repo string, c shared.Commit, target shared.DiffTarget, change shared.FileChange) {
	format := a.settings.Peek().DateFormat
	a.diffPane(repo, target, func(p diffParts) {
		ui.Row().Style(s.Align(s.Center), s.Gap(10), s.Padding(8, 12), s.Width(s.Fill), s.NoShrink(true), s.Background(tk.Bg2)).Children(func() {
			avatar(c.AuthorName, c.AuthorEmail, 28)
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
				ui.Text(cmp.Or(c.Subject, "(no message)")).Style(s.FontWeight(s.Semibold), s.TextColor(tk.Text0), s.MaxLines(1)).Tooltip(c.Subject)
				ui.Row().Style(s.Align(s.Center), s.Gap(4), s.MinWidth(0), s.FontSize(fsXS), s.TextColor(tk.Text2)).Children(func() {
					ui.Text(c.AuthorName).Style(s.TextColor(tk.Text1), s.MaxLines(1), s.Shrink(1))
					ui.Text("·").Style(s.TextColor(tk.Text3))
					ui.Text(commitDate(c.AuthorDate, format)).Style(s.NoShrink(true)).Tooltip(absoluteTime(c.AuthorDate))
					ui.Text("·").Style(s.TextColor(tk.Text3))
					sha := cmp.Or(c.ShortSHA, shortRev(c.SHA))
					ui.ButtonBase().Style(s.Font(fontMono), s.FontSize(11), s.TextColor(tk.Link), s.Cursor(s.CursorPointer), s.Hover(s.Underline(true))).
						Label(sha).Tooltip("Show commit in graph").OnClick(func() { a.showCommit(repo, c.SHA) }).Children(func() { ui.Text(sha) })
					if change.OldPath != "" {
						ui.Text("·").Style(s.TextColor(tk.Text3))
						ui.Text("renamed from "+change.OldPath).Style(s.FontSize(fsSM), s.MaxLines(1), s.Shrink(1))
					}
				})
			})
			ui.Dynamic(func() {
				if d := p.loaded.Get(); d != nil && d.err == nil && !d.diff.Binary {
					diffStats(d.diff.Additions, d.diff.Deletions)
				}
			})
		})
		bar := ui.Row().Style(s.Align(s.Center), s.Wrap(true), s.Gap(4), s.MinHeight(34), s.Padding(3, 8), s.Width(s.Fill), s.NoShrink(true), s.Background(tk.Bg1), s.BorderWidth(1, 0, 1, 0), s.BorderColor(tk.Border))
		fit := ui.NewMemo(func() diffFit { return fitHistoryBar(bar.Size().Get().Width) })
		bar.Children(func() {
			a.diffOptions(repo, target, p, fit)
			ui.Box().Style(s.Width(1), s.Height(18), s.Background(tk.Border), s.MarginX(4))
			ghostAction("git-commit-horizontal", "View Commit", "Show this commit in the graph", false, func() { a.showCommit(repo, c.SHA) })
			deleted := change.Status == shared.FileStatusDeleted
			ui.Dynamic(func() {
				gone := deleted
				if d := p.loaded.Get(); d != nil && d.diff.Status == shared.FileStatusDeleted {
					gone = true
				}
				ghostAction("scan-text", "Blame", "Blame the file at this commit", gone, func() { a.openBlame(repo, target.Path, c.SHA) })
			})
		})
	})
}

// diffStats are a diff's added and removed lines.
func diffStats(additions, deletions int) {
	ui.Row().Style(s.Gap(6), s.NoShrink(true), s.Font(fontMono), s.FontSize(fsSM)).Children(func() {
		ui.Text("+" + strconv.Itoa(additions)).Style(s.TextColor(tk.FileAdded))
		ui.Text("−" + strconv.Itoa(deletions)).Style(s.TextColor(tk.FileDeleted))
	})
}
