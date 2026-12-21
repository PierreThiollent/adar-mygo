package main

// A file's history and its blame, shown in the centre in place of the graph
// (src/renderer/src/components/diff/FileHistoryView.tsx and BlameView.tsx).

import (
	"maps"
	"path"
	"strconv"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// fileView is a file's history, or its blame, in the centre of a repository's tab.
type fileView struct {
	Blame bool
	Path  string
	// Rev is the revision blamed, "" for the working tree.
	Rev string
}

// openFileHistory shows the commits that changed a file, following its renames.
func (a *app) openFileHistory(repo, file string) { a.openFileView(repo, fileView{Path: file}) }

// openBlame shows who last changed each line of a file at rev ("" for the working tree).
func (a *app) openBlame(repo, file, rev string) {
	a.openFileView(repo, fileView{Blame: true, Path: file, Rev: rev})
}

// openFileView puts a file's history or blame in the centre, in place of the graph or a diff.
func (a *app) openFileView(repo string, v fileView) {
	a.closeDiff(repo)
	a.closeFiles(repo)
	a.closeReflog(repo)
	m := maps.Clone(a.fileViews.Peek())
	m[repo] = &v
	a.fileViews.Set(m)
}

// closeFileView puts the graph back in the centre.
func (a *app) closeFileView(repo string) {
	if a.fileViews.Peek()[repo] == nil {
		return
	}
	m := maps.Clone(a.fileViews.Peek())
	delete(m, repo)
	a.fileViews.Set(m)
}

// showCommit closes the centre's view and selects a commit in the graph.
func (a *app) showCommit(repo, sha string) {
	a.closeReflog(repo)
	a.closeFileView(repo)
	a.closeDiff(repo)
	a.selectRow(repo, selection{Kind: selectCommit, SHA: sha})
}

// showWorkingTree closes the centre's view and selects the WIP node.
func (a *app) showWorkingTree(repo string) {
	a.closeReflog(repo)
	a.closeFileView(repo)
	a.closeDiff(repo)
	a.selectRow(repo, selection{Kind: selectWip})
}

// blameRevOf is the revision holding a file of a diff: the commit after the change, or before it for a deletion.
func blameRevOf(target shared.DiffTarget, status shared.FileStatusCode) string {
	deleted := status == shared.FileStatusDeleted
	switch target.Kind {
	case shared.DiffCommit:
		if deleted {
			return target.SHA + "^"
		}
		return target.SHA
	case shared.DiffCompare:
		if deleted {
			return target.From
		}
		return target.To
	case shared.DiffStash:
		rev := "stash@{" + strconv.Itoa(deref(target.Index)) + "}"
		if deleted {
			return rev + "^"
		}
		return rev
	}
	return ""
}

var (
	viewTitlebar = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.Height(36), s.NoShrink(true), s.Width(s.Fill), s.Padding(0, 6, 0, 12), s.Background(tk.Bg2), s.BorderWidth(0, 0, 1, 0), s.BorderColor(tk.Border))
	viewPill     = s.Of(s.Padding(1, 8), s.Radius(10), s.Background(tk.Bg3), s.TextColor(tk.Text1), s.FontSize(fsXS), s.MaxLines(1), s.Shrink(1), s.MinWidth(0))
	ghostButton  = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(5), s.Height(24), s.Padding(0, 8), s.Radius(radius), s.FontSize(fsSM), s.TextColor(tk.Text1), s.Cursor(s.CursorPointer), s.Hover(s.Background(tk.Bg3), s.TextColor(tk.Text0)), s.Disabled(s.Opacity(0.45), s.Cursor(s.CursorDefault)))
)

// viewTitle is the start of a file view's title bar: its icon, its name and the file's path.
func viewTitle(name, label, file string) {
	ui.Icon(icon(name)).Style(s.Width(15), s.Height(15), s.NoShrink(true), s.TextColor(tk.Text2))
	ui.Text(label).Style(s.FontWeight(s.Semibold), s.TextColor(tk.Text1), s.FontSize(fsMD), s.NoShrink(true))
	pathLabel(file)
}

// pathLabel is a file's folder, muted, then its name.
func pathLabel(file string) {
	dir, base := path.Split(file)
	ui.Row().Style(s.Align(s.Center), s.MinWidth(40), s.Shrink(1), s.Overflow(s.Clip), s.FontSize(fsMD)).Tooltip(file).Children(func() {
		if dir != "" {
			ui.Text(dir).Style(s.TextColor(tk.Text2), s.MaxLines(1), s.Shrink(1))
		}
		ui.Text(base).Style(s.FontWeight(s.Semibold), s.TextColor(tk.Text0), s.MaxLines(1), s.Shrink(1), s.MinWidth(24))
	})
}

// ghostAction is a quiet button with an icon and a label.
func ghostAction(name, label, tooltip string, disabled bool, onClick func()) {
	ui.ButtonBase().Style(ghostButton).Label(label).Tooltip(tooltip).Disabled(disabled).OnClick(onClick).Children(func() {
		ui.Icon(icon(name)).Style(s.Width(14), s.Height(14))
		ui.Text(label)
	})
}

// statusBadge is a file's status as a letter on a tinted square.
func statusBadge(status shared.FileStatusCode) {
	ui.Text(statusLetters[status]).Style(s.Font(fontMono), s.FontSize(fsXS), s.FontWeight(s.Bold), s.TextColor(statusColor(status)), s.Width(16), s.Height(16), s.Radius(3), s.Background(statusColor(status).Alpha(0.14)), s.TextAlign(s.Center), s.NoShrink(true))
}

// viewMessage fills a view with a message, and an action when there is one.
func viewMessage(name, title, body string, actions func()) {
	ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8), s.Padding(24), s.TextColor(tk.Text2)).Children(func() {
		ui.Icon(icon(name)).Style(s.Width(30), s.Height(30), s.TextColor(tk.Text3))
		ui.Text(title).Style(s.FontSize(fsLG), s.FontWeight(s.Semibold), s.TextColor(tk.Text1))
		if body != "" {
			ui.Text(body).Style(s.FontSize(fsSM), s.TextAlign(s.Center))
		}
		if actions != nil {
			ui.Row().Style(s.Gap(8), s.MarginTop(4)).Children(actions)
		}
	})
}
