package main

// A repository's Files view (src/renderer/src/components/editor/FilesView.tsx, FileTree.tsx, EditorPane.tsx): the
// tree of its files on the left and the file being edited beside it, the changes panel still on the right, so a fix
// is typed, saved, seen among the changes and committed without leaving Adar. Escape goes back to the graph; the
// text stays, saved or not.

import (
	"maps"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/PierreThiollent/adar-mygo/internal/shared"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// editFile shows a file of a repository in its Files view, in place of the graph.
func (a *app) editFile(repo, file string) {
	a.closeDiff(repo)
	a.closeFileView(repo)
	a.closeReflog(repo)
	if file != "" {
		a.openDoc(absPath(repo, file), repo)
	}
	m := maps.Clone(a.filesOpen.Peek())
	m[repo] = file
	a.filesOpen.Set(m)
}

// toggleFiles shows or hides a repository's Files view, on the file it was last on.
func (a *app) toggleFiles(repo string) {
	if _, open := a.filesOpen.Peek()[repo]; open {
		a.closeFiles(repo)
		return
	}
	if path, ok := strings.CutPrefix(a.lastFile[repo], "draft:"); ok && a.fileDrafts.isDraft(repo, path) {
		a.editDraft(repo, path)
		return
	}
	a.editFile(repo, a.lastFile[repo])
}

// closeFiles puts the graph back; the file's text stays open.
func (a *app) closeFiles(repo string) {
	m := a.filesOpen.Peek()
	file, ok := m[repo]
	if !ok {
		return
	}
	a.lastFile[repo] = file
	m = maps.Clone(m)
	delete(m, repo)
	a.filesOpen.Set(m)
}

// filesView is a repository's Files view, on file ("" for none chosen yet).
func (a *app) filesView(repo, file string) {
	ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Background(tk.Bg0)).Children(func() {
		ui.Split(a.treeWidth, func() { a.fileTree(repo, file) }, func() {
			if file == "" {
				a.noFileChosen(repo)
				return
			}
			a.editorPane(a.filesDocKey(repo, file), func() { a.closeFiles(repo) })
		}).Collapsed(a.treeHidden.Get).Reset(250).Limits(ui.SplitLimits{FirstMin: 160, FirstMax: 520, SecondMin: 320}).
			Style(s.Grow(1), s.Height(s.Fill), s.Width(s.Fill))
		ui.Shortcut(0, ui.KeyEscape, func() { a.closeFiles(repo) })
	})
}

func (a *app) filesDocKey(repo, file string) string {
	if p, ok := strings.CutPrefix(file, "draft:"); ok && a.fileDrafts.isDraft(repo, p) {
		return p
	}
	return absPath(repo, file)
}

// findInCurrentView keeps a find invocation inside Files, even if a document
// isn't ready or is being previewed. The explicit Find Commit action still opens the graph.
func (a *app) findInCurrentView() {
	if key := a.sheet.Peek(); key != "" {
		findInDocument(a.docs[key])
		return
	}
	if a.showingFiles() {
		repo := a.active.Peek()
		if file := a.filesOpen.Peek()[repo]; file != "" {
			findInDocument(a.docs[a.filesDocKey(repo, file)])
		}
		return
	}
	if repo := a.active.Peek(); repo != "" && a.terminalWantsFind(repo) && a.findInTerminal(repo) {
		return
	}
	a.runCommand("search-commits")
}

func canFindInDocument(d *editorDoc) bool {
	return d != nil && d.phase == docReady && !d.preview
}

func findInDocument(d *editorDoc) {
	if canFindInDocument(d) {
		if cmd, ok := editor.CommandNamed("find"); ok {
			d.state.Run(cmd)
		}
	}
}

// treeButton shows or hides the tree of a Files view.
func (a *app) treeButton() {
	ui.ButtonBase().Style(searchIcon).Label(func() string {
		if a.treeHidden.Get() {
			return "Show the files"
		}
		return "Hide the files"
	}).Tooltip(func() string {
		if a.treeHidden.Get() {
			return "Show the files"
		}
		return "Hide the files"
	}).OnClick(func() { a.treeHidden.Set(!a.treeHidden.Peek()) }).Children(func() {
		ui.Icon(icon("panel-left")).Style(s.Width(15), s.Height(15))
	})
}

// noFileChosen fills a Files view whose file is not chosen yet.
func (a *app) noFileChosen(repo string) {
	ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill)).Children(func() {
		ui.Row().Style(edBar).Children(func() {
			a.treeButton()
			ui.Box().Style(s.Grow(1))
			searchButton("x", "Close (Esc)", func() { a.closeFiles(repo) })
		})
		viewMessage("file-code-2", "Pick a file to edit", "Choose one in the tree, or find it by name with "+shortcutLabel("Mod+P")+". Edit on a diff opens the file here too.", nil)
	})
}

var (
	edBar   = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.Height(44), s.NoShrink(true), s.Width(s.Fill), s.Padding(0, 6, 0, 8), s.Background(tk.Bg2), s.BorderWidth(0, 0, 1, 0), s.BorderColor(tk.Border), s.FontSize(fsMD))
	edBadge = s.Of(s.NoShrink(true), s.Padding(1, 7), s.Radius(99), s.Background(tk.Bg4), s.TextColor(tk.Text1), s.FontSize(fsXS))
	edRow   = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(5), s.Height(26), s.Width(s.Fill), s.Padding(0, 10, 0, 8), s.FontSize(fsMD), s.TextColor(tk.Text1), s.Cursor(s.CursorDefault))
)

// fileTree is the tree of a repository's files, or those found by name.
func (a *app) fileTree(repo, current string) {
	listing := ui.NewSignalFunc[*shared.FileListing](nil, func(x, y *shared.FileListing) bool { return x == y })
	failed := ui.NewSignal("")
	read := func() {
		var l shared.FileListing
		var err error
		a.run(func() { l, err = a.b.ListFiles(repo) }, func() {
			if err != nil {
				failed.Set(shared.DescribeError(err))
				return
			}
			failed.Set("")
			listing.Set(&l)
		})
	}
	read()
	// The drafts are read from disk once more too; an open one keeps its title as typed.
	a.run(func() { a.fileDrafts.loadDrafts(repo, a.isOpenDraft) }, a.docsChanged)
	// The files that come and go with the status: a file made, one deleted.
	first := true
	ui.Watch(func() int { st := a.status.Get()[repo]; return len(st.Unstaged) + len(st.Staged) }, func(int, int) {
		if first {
			first = false
			return
		}
		read()
	})
	query := ui.NewSignal("")
	// The folders above the file shown are open.
	initialOpen := map[string]bool{}
	for _, folder := range foldersAbove(current) {
		initialOpen[folder] = true
	}
	open := ui.NewSignalFunc(initialOpen, maps.Equal[map[string]bool])
	creation := ui.NewSignal((*fileTreeCreation)(nil))
	name, problem := ui.NewSignal(""), ui.NewSignal("")
	busy := ui.NewSignal(false)
	openPath := func(rel string, includeSelf bool) {
		m := maps.Clone(open.Peek())
		for _, folder := range foldersAbove(rel) {
			m[folder] = true
		}
		if includeSelf && rel != "" {
			m[rel] = true
		}
		open.Set(m)
	}
	start := func(dir string, folder bool) {
		if busy.Peek() {
			return
		}
		query.Set("")
		name.Set("")
		problem.Set("")
		openPath(dir, true)
		creation.Set(&fileTreeCreation{dir: dir, folder: folder})
	}
	cancel := func() {
		if !busy.Peek() {
			creation.Set(nil)
		}
	}
	submit := func() {
		c := creation.Peek()
		if c == nil || busy.Peek() {
			return
		}
		typed := strings.TrimRight(strings.TrimSpace(name.Peek()), "/")
		if message := shared.CheckNewPath(typed); message != "" {
			problem.Set(message)
			return
		}
		rel := path.Join(c.dir, typed)
		busy.Set(true)
		var err error
		a.run(func() {
			if c.folder {
				err = a.b.CreateFolder(repo, rel)
			} else {
				err = a.b.CreateFile(repo, rel)
			}
		}, func() {
			busy.Set(false)
			if err != nil {
				problem.Set(shared.DescribeError(err))
				return
			}
			creation.Set(nil)
			openPath(rel, false)
			read()
			a.loadStatus(repo)
			if _, showing := a.filesOpen.Peek()[repo]; showing && !c.folder {
				a.editFile(repo, rel)
			}
		})
	}
	loaded := ui.NewSignalFunc(map[string][]shared.FolderEntry{}, deepEqual[map[string][]shared.FolderEntry])
	loading, unavailable := map[string]bool{}, map[string]bool{}
	loadFolder := func(dir string) {
		if _, ok := loaded.Peek()[dir]; ok || loading[dir] || unavailable[dir] {
			return
		}
		loading[dir] = true
		var entries []shared.FolderEntry
		var err error
		a.run(func() { entries, err = a.b.ListFolder(repo, dir) }, func() {
			delete(loading, dir)
			if err != nil {
				unavailable[dir] = true
				a.toastError(err)
				return
			}
			m := maps.Clone(loaded.Peek())
			m[dir] = entries
			loaded.Set(m)
		})
	}
	root := ui.NewMemoFunc(func() *editorNode {
		if l := listing.Get(); l != nil {
			return buildEditorTree(*l, loaded.Get())
		}
		return nil
	}, func(x, y *editorNode) bool { return x == y })
	// Reopening Files on a nested ignored file opens its ancestors in order.
	// Only expanded folders are read, never the whole ignored tree.
	ui.Effect(func() {
		for _, row := range visibleRows(root.Get(), open.Get()) {
			if row.open && row.node.lazy {
				loadFolder(row.node.path)
			}
		}
	})
	rows := ui.NewMemoFunc(func() []editorShownRow {
		var naming *editorNaming
		if c := creation.Get(); c != nil {
			naming = &editorNaming{dir: c.dir, problem: problem.Get()}
		}
		a.docsRev.Get()
		return shownRows(editorTreeInput{listing: listing.Get(), root: root.Get(), open: open.Get(), query: query.Get(), naming: naming, drafts: a.fileDrafts.draftsOf(repo)})
	}, func(x, y []editorShownRow) bool { return false })
	marks := ui.NewMemoFunc(func() editorChangeMarks {
		st := a.status.Get()[repo]
		return changeMarks(&st)
	}, func(x, y editorChangeMarks) bool { return false })
	choose := func(r editorShownRow) {
		switch r.kind {
		case editorRowNode:
			if r.row.node.kind == editorFolder {
				m := maps.Clone(open.Peek())
				dir := r.row.node.path
				m[dir] = !m[dir]
				if m[dir] {
					delete(unavailable, dir) // Allow a retry after collapsing a folder that failed to load.
				}
				open.Set(m)
				return
			}
			if !r.row.node.special {
				a.editFile(repo, r.row.node.path)
			}
		case editorRowFound:
			a.editFile(repo, r.file.path)
		case editorRowDraft:
			a.editDraft(repo, r.draft.Path)
		}
	}
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(tk.Bg1)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Height(44), s.NoShrink(true), s.Padding(0, 6, 0, 12), s.Background(tk.Bg2), s.BorderWidth(0, 0, 1, 0), s.BorderColor(tk.Border)).Children(func() {
			ui.Icon(icon("search")).Style(s.Width(14), s.Height(14), s.NoShrink(true), s.TextColor(tk.Text3))
			in := ui.TextInput(query).Placeholder("Find a file")
			in.Label("Find a file").Style(s.Grow(1), s.MinWidth(0), s.Height(26), s.BorderWidth(0), s.Background(s.Transparent), s.Padding(0), s.FontSize(fsSM))
			ui.ButtonBase().Label("Create in repository").Tooltip("Create in repository").Style(searchIcon).Menu(func(m *ui.Menu) {
				fillMenu(m, fileCreateItems("", start))
			}).Children(func() { ui.Icon(icon("plus")).Style(s.Width(15), s.Height(15)) })
		})
		ui.Dynamic(func() {
			switch {
			case failed.Get() != "":
				ui.Text(failed.Get()).Style(s.Padding(10, 14), s.FontSize(fsSM), s.TextColor(tk.Danger))
				return
			case listing.Get() == nil:
				ui.Row().Style(s.Padding(10, 14), s.Gap(8), s.Align(s.Center), s.FontSize(fsSM), s.TextColor(tk.Text2)).Children(func() {
					ui.Spinner().Style(s.Width(12), s.Height(12))
					ui.Text("Listing the files…")
				})
				return
			}
		})
		list := ui.List(rows, rowID, func(r editorShownRow, _ ui.ListRow) {
			switch r.kind {
			case editorRowNaming:
				c := ui.Untrack(creation.Get)
				if c == nil {
					return
				}
				title, glyph := "New file path", "file-plus"
				if c.folder {
					title, glyph = "New folder path", "folder-plus"
				}
				ui.Row().Style(edRow, s.PaddingLeft(float64(8+r.depth*14))).Children(func() {
					ui.Icon(icon(glyph)).Style(s.Width(14), s.Height(14), s.NoShrink(true))
					in := ui.TextInput(name).Placeholder(title).OnSubmit(submit).OnChange(func() { problem.Set("") }).OnTextKey(func(k ui.TextKey) bool {
						if k.Key != ui.KeyEscape {
							return false
						}
						cancel()
						return true
					}).ReadOnly(busy.Get)
					in.Label(title).Style(s.Grow(1), s.MinWidth(0), s.Height(22), s.FontSize(fsSM))
					in.Focus()
					searchButton("x", "Cancel creation", cancel)
				})
			case editorRowProblem:
				ui.Text(r.message).Tooltip(r.message).Style(edRow, s.PaddingLeft(float64(8+r.depth*14)), s.TextColor(tk.Danger), s.FontSize(fsXS), s.MaxLines(1))
			default:
				a.treeRow(repo, r, current, marks, choose, start)
			}
		}).RowHeight(26).Label("Files").Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.PaddingTop(4))
		ui.Watch(creation.Get, func(c, _ *fileTreeCreation) {
			if c == nil {
				return
			}
			for i, r := range rows.Peek() {
				if r.kind == editorRowNaming {
					list.ScrollTo(i, 0)
					break
				}
			}
		})
		ui.Show(func() bool { return listing.Get() != nil && len(rows.Get()) == 0 }, func() {
			ui.Text(func() string {
				if strings.TrimSpace(query.Get()) != "" {
					return "No file by that name"
				}
				return "No files here yet"
			}).Style(s.Padding(10, 14), s.FontSize(fsSM), s.TextColor(tk.Text2))
		})
		ui.Show(func() bool { return listing.Get() != nil }, func() {
			ui.Text(func() string {
				l := listing.Get()
				text := pluralize(len(l.Files)+len(l.Ignored), "file", "files")
				if l.Truncated {
					text += " · not all listed"
				}
				return text
			}).Style(s.Height(24), s.NoShrink(true), s.Padding(0, 12), s.Width(s.Fill), s.BorderWidth(1, 0, 0, 0), s.BorderColor(tk.Border), s.FontSize(fsXS), s.TextColor(tk.Text3), s.Align(s.Center), s.MaxLines(1))
		})
	})
}

type fileTreeCreation struct {
	dir    string
	folder bool
}

func fileCreateItems(dir string, start func(string, bool)) []menuItem {
	return []menuItem{
		{Label: "New File…", Icon: "file-plus", OnClick: func() { start(dir, false) }},
		{Label: "New Folder…", Icon: "folder-plus", OnClick: func() { start(dir, true) }},
	}
}

func fileTreeParent(rel string) string {
	if dir := path.Dir(rel); dir != "." {
		return dir
	}
	return ""
}

// treeRow is a row of the tree: a folder, a file, or a file found by name.
func (a *app) treeRow(repo string, r editorShownRow, current string, marks ui.Reader[editorChangeMarks], choose func(editorShownRow), create func(string, bool)) {
	id := rowID(r)
	look := s.Of(edRow, s.Hover(s.Background(tk.Bg3)))
	if id == current {
		look = s.Of(edRow, s.Background(tk.Bg4), s.TextColor(tk.Text0))
	}
	iconLook := s.Of(s.Width(14), s.Height(14), s.NoShrink(true), s.TextColor(tk.Text3))
	if id == current {
		iconLook = s.Of(iconLook, s.TextColor(tk.Accent))
	}
	// The marks follow the status, which the rows outlive.
	mark := func(p string) {
		ui.Dynamic(func() {
			if st, ok := marks.Get().files[p]; ok {
				ui.Box().Style(s.Grow(1))
				ui.Text(statusLetters[st]).Style(s.NoShrink(true), s.MarginStart(6), s.PaddingLeft(6), s.Font(fontMono), s.FontSize(fsXS), s.FontWeight(s.Semibold), s.TextColor(statusColor(st)))
			}
		})
	}
	switch r.kind {
	case editorRowDrafts:
		ui.Row().Style(edRow, s.FontSize(fsXS), s.FontWeight(s.Bold), s.LetterSpacing(0.66), s.TextColor(tk.Text2)).Children(func() {
			ui.Text("DRAFTS").Style(s.Grow(1))
			ui.Text(strconv.Itoa(r.count))
		})
	case editorRowRule:
		ui.Row().Style(s.Height(26), s.Width(s.Fill), s.Align(s.Center)).Children(func() {
			ui.Box().Style(s.Height(1), s.Width(s.Fill), s.Background(tk.Border))
		})
	case editorRowDraft:
		draft := r.draft
		title := cmpOr(draft.Title, "Untitled")
		if current == "draft:"+draft.Path {
			look = s.Of(edRow, s.Background(tk.Bg4), s.TextColor(tk.Text0))
		}
		ui.Row().Style(look).Tooltip(title).OnClick(func() { choose(r) }).ContextMenu(func(m *ui.Menu) { fillMenu(m, a.draftMenu(repo, draft.Path)) }).Children(func() {
			ui.Icon(icon("square-pen")).Style(iconLook)
			ui.Text(title).Style(s.Grow(1), s.MinWidth(0), s.MaxLines(1))
		})
	case editorRowFound:
		cut := strings.LastIndexByte(r.file.path, '/') + 1
		ui.Row().Style(look).Tooltip(r.file.path).OnClick(func() { choose(r) }).ContextMenu(func(m *ui.Menu) {
			fillMenu(m, fileCreateItems(fileTreeParent(r.file.path), create))
		}).Children(func() {
			ui.Icon(icon("file")).Style(iconLook)
			var spans []ui.Span
			for _, seg := range highlightSegments(r.file.path[cut:], shiftIndexes(r.file.indexes, cut)) {
				span := ui.Span{Text: seg.text}
				if seg.match {
					span.Style = s.Of(s.TextColor(tk.Accent), s.FontWeight(s.Semibold))
				}
				spans = append(spans, span)
			}
			ui.RichText(func() { ui.Spans(spans) }).Style(s.Shrink(1), s.MinWidth(0), s.MaxLines(1))
			if cut > 0 {
				ui.Text(r.file.path[:cut-1]).Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.MaxLines(1), s.FontSize(fsSM), s.TextColor(tk.Text3))
			}
			mark(r.file.path)
		})
	case editorRowNode:
		n := r.row.node
		folder := n.kind == editorFolder
		ui.Row().Style(look, s.PaddingLeft(float64(8+r.row.depth*14))).Tooltip(n.path).OnClick(func() { choose(r) }).ContextMenu(func(m *ui.Menu) {
			if n.special || n.lazy {
				return
			}
			dir := n.path
			if !folder {
				dir = fileTreeParent(dir)
			}
			fillMenu(m, fileCreateItems(dir, create))
		}).Children(func() {
			twist := ""
			if folder {
				twist = "chevron-right"
				if r.row.open {
					twist = "chevron-down"
				}
			}
			ui.Box().Style(s.Width(13), s.Height(13), s.NoShrink(true)).Children(func() {
				if twist != "" {
					ui.Icon(icon(twist)).Style(s.Width(13), s.Height(13), s.TextColor(tk.Text3))
				}
			})
			name := "file"
			switch {
			case folder && r.row.open:
				name = "folder-open"
			case folder:
				name = "folder"
			}
			ui.Icon(icon(name)).Style(iconLook)
			ui.Text(n.name).Style(s.Shrink(1), s.MinWidth(0), s.MaxLines(1), s.Dynamic(func() s.Attr {
				if st, ok := marks.Get().files[n.path]; ok && !folder {
					return s.TextColor(statusColor(st))
				}
				if n.ignored || n.special {
					return s.TextColor(tk.Text3)
				}
				return s.Of()
			}))
			if !folder {
				if d := a.docs[absPath(repo, n.path)]; d != nil && n.path == current {
					ui.Dynamic(func() {
						a.docsRev.Get()
						if d.dirty {
							ui.Box().Style(s.Width(7), s.Height(7), s.Radius(4), s.NoShrink(true), s.MarginStart(2), s.Background(tk.Text0)).Tooltip("Not saved")
						}
					})
				}
				mark(n.path)
			} else {
				ui.Dynamic(func() {
					if marks.Get().folders[n.path] {
						ui.Box().Style(s.Grow(1))
						ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.NoShrink(true), s.MarginStart(6), s.Background(tk.FileModified), s.Opacity(0.7)).Tooltip("Holds changes")
					}
				})
			}
		})
	}
}

// shiftIndexes are the indexes from cut on, counted from cut.
func shiftIndexes(indexes []int, cut int) []int {
	var out []int
	for _, i := range indexes {
		if i >= cut {
			out = append(out, i-cut)
		}
	}
	return out
}

// editorPane is one file open to edit: its bar (name, Save, more), what there is to say about it and the editor.
func (a *app) editorPane(key string, onClose func()) {
	d := a.docs[key]
	if d == nil {
		return
	}
	a.bindLongLineWrap(func(value bool) { d.state.SoftWrap = value; d.state.Refresh() })
	c := ui.Current()
	// The file on disk is looked at while it shows, to see what an agent writes meanwhile; the text's changes are
	// followed for the dot that says it is not saved.
	var tick func()
	stopped := false
	tick = func() {
		if stopped {
			return
		}
		if d.draft {
			a.keepSoon(d)
		}
		if m := d.state.Buffer.Modified(); m != d.dirty {
			d.dirty = m
			a.docsChanged()
		}
		c.After(300*time.Millisecond, tick)
	}
	tick()
	var look func()
	look = func() {
		if stopped {
			return
		}
		a.checkDisk(key)
		c.After(1500*time.Millisecond, look)
	}
	c.After(1500*time.Millisecond, look)
	ui.OnCleanup(func() {
		stopped = true
		if d.draft && a.docs[key] == d && d.phase == docReady && !d.state.ReadOnly {
			a.keepDraft(key, nil)
		}
	})
	save := func() {
		if d.draft {
			a.saveDraftAs(d.draftRepo, key)
		} else {
			a.saveDoc(key)
		}
	}
	rev := a.docsRev.Get
	ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Background(tk.Bg0)).Children(func() {
		ui.Row().Style(edBar).Children(func() {
			if d.repo != "" {
				a.treeButton()
			}
			shown := key
			if d.repo != "" {
				shown = strings.TrimPrefix(key, strings.TrimRight(d.repo, "/")+"/")
			} else {
				shown = tildify(key, a.info.Peek().HomeDir)
			}
			dir, base := path.Split(shown)
			ui.Row().Style(s.Align(s.Center), s.MinWidth(0), s.Shrink(1), s.PaddingLeft(4)).Tooltip(key).Children(func() {
				ui.Dynamic(func() {
					rev()
					if d.dirty {
						ui.Box().Style(s.Width(7), s.Height(7), s.Radius(4), s.NoShrink(true), s.MarginEnd(8), s.Background(tk.Text0)).Label("Not saved").Tooltip("Not saved")
					}
				})
				if dir != "" {
					ui.Text(strings.TrimSuffix(dir, "/")).Style(s.Shrink(1), s.MinWidth(0), s.MaxLines(1), s.TextColor(tk.Text2))
					ui.Text("/").Style(s.NoShrink(true), s.TextColor(tk.Text2))
				}
				ui.Text(base).Style(s.NoShrink(true), s.FontWeight(s.Semibold), s.TextColor(tk.Text0), s.MaxLines(1))
			})
			ui.Dynamic(func() {
				rev()
				if time.Since(d.updated) < 2500*time.Millisecond {
					ui.Text("Updated").Style(edBadge, s.Background(tk.AccentSoft), s.TextColor(tk.Accent))
					c.After(2600*time.Millisecond, a.docsChanged)
				}
				if d.readOnly != "" {
					ui.Text("Read only").Style(edBadge)
				}
			})
			ui.Box().Style(s.Grow(1))
			if shared.IsMarkdownPath(key) {
				ui.Show(func() bool { rev(); return d.phase == docReady }, func() {
					ui.Dynamic(func() {
						rev()
						if d.preview {
							ghostAction("square-pen", "Edit", "Back to the text", false, func() {
								d.preview = false
								a.docsChanged()
							})
							return
						}
						ghostAction("eye", "Preview", "Preview: the document as it reads, here", false, func() {
							d.preview = true
							a.docsChanged()
						})
					})
				})
			}
			ui.Dynamic(func() {
				rev()
				if d.phase != docReady || d.readOnly != "" {
					return
				}
				putBack := d.version == "" && d.disk == diskSame
				canSave := d.disk == diskSame && (d.draft || d.dirty || putBack) && !d.saving
				label := "Save"
				if putBack {
					label = "Save again"
				}
				look := s.Of(diffTool)
				if canSave {
					look = s.Of(diffAct)
				}
				ui.ButtonBase().Style(look, s.Disabled(s.Opacity(0.45), s.Cursor(s.CursorDefault))).Label(label).Tooltip("Save (" + shortcutLabel("Mod+S") + ")").Disabled(!canSave).OnClick(save).Children(func() {
					if d.saving {
						ui.Spinner().Style(s.Width(13), s.Height(13))
					} else {
						ui.Icon(icon("save")).Style(s.Width(14), s.Height(14))
					}
					ui.Text(label)
				})
			})
			ui.Show(func() bool { rev(); return canFindInDocument(d) }, func() {
				searchButton("search", "Find in file ("+shortcutLabel("Mod+F")+")", func() { findInDocument(d) })
			})
			ui.ButtonBase().Style(searchIcon).Label("More").Tooltip("More").Menu(func(m *ui.Menu) { fillMenu(m, a.editorMenu(d)) }).Children(func() {
				ui.Icon(icon("ellipsis")).Style(s.Width(15), s.Height(15))
			})
			searchButton("x", "Close (Esc)", onClose)
		})
		ui.Dynamic(func() {
			rev()
			switch d.disk {
			case diskChanged:
				edNotice(true, "triangle-alert", d.name+" changed on disk", " while you were editing it. Saving would write your text over what is there now.", func() {
					smallButton("Reload from disk", "Give up your changes and take the file as it is now", false, func() { a.reloadDoc(key) })
					smallButton("Keep my text", "Keep your text: the next save writes over the file", true, func() { a.keepMine(key) })
				})
			case diskGone:
				edNotice(true, "triangle-alert", d.name+" was deleted", " while it was open here.", func() {
					smallButton("Close it", "", false, onClose)
					smallButton("Keep the text", "Keep the text: saving puts the file back", true, func() { a.keepMine(key) })
				})
			}
			if d.readOnly != "" {
				edNotice(false, "file-warning", "", d.readOnly, nil)
			}
		})
		// Dirty marks and save notifications can arrive during a drag.
		// Only replace the text editor when we leave it.
		editing := ui.NewMemo(func() bool {
			rev()
			return d.phase == docReady && !d.preview
		})
		ui.Dynamic(func() {
			if !editing.Get() {
				rev()
			}
			switch d.phase {
			case docLoading:
				ui.Box().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() { ui.Spinner() })
			case docFailed:
				title := "Adar cannot edit this file"
				if d.missing {
					title = "This file is not there"
				}
				viewMessage("file-warning", title, d.err, func() {
					if d.missing {
						ui.Button("Look again").OnClick(func() { a.reloadDoc(key) })
					} else {
						ui.Button(revealLabel()).OnClick(func() { a.showInFolder(key) })
					}
				})
			default:
				if d.preview {
					a.markdownPreview(d)
					a.editorStatus(d)
					return
				}
				ui.Untrack(func() struct{} {
					editor.View(d.state).Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0))
					ui.Shortcut(ui.Cmd, ui.KeyS, save)
					return struct{}{}
				})
				a.editorStatus(d)
			}
		})
	})
}

// edNotice is what there is to say about a file over its text, with what can be done about it.
func edNotice(warn bool, name, strong, text string, actions func()) {
	bg := tk.Bg1
	ink := tk.Text2
	if warn {
		bg, ink = tk.WarningSoft, tk.Warning
	}
	ui.Row().Style(s.Align(s.Center), s.Gap(10), s.NoShrink(true), s.Width(s.Fill), s.Padding(8, 10, 8, 14), s.Background(bg), s.BorderWidth(0, 0, 1, 0), s.BorderColor(tk.Border), s.FontSize(fsSM), s.TextColor(tk.Text1)).Children(func() {
		ui.Icon(icon(name)).Style(s.Width(15), s.Height(15), s.NoShrink(true), s.TextColor(ink))
		ui.RichText(func() {
			ui.Spans([]ui.Span{{Text: strong, Style: s.Of(s.FontWeight(s.Semibold), s.TextColor(tk.Text0))}, {Text: text}})
		}).Style(s.Grow(1), s.MinWidth(0), s.LineHeight(1.4))
		if actions != nil {
			actions()
		}
	})
}

// editorStatus is the line under the editor: where the caret is.
func (a *app) editorStatus(d *editorDoc) {
	// Track selection in the label alone. Tracking it in the parent Dynamic
	// remounts the editor on pointer down, losing the matching release.
	at := func() string {
		p := d.state.CursorPos()
		sel := len(d.state.SelectedText())
		return positionLabel(p.Line+1, p.Col+1, sel, d.state.Buffer.LineCount())
	}
	ui.Row().Style(s.Align(s.Center), s.Gap(16), s.Height(24), s.NoShrink(true), s.Width(s.Fill), s.Padding(0, 14), s.BorderWidth(1, 0, 0, 0), s.BorderColor(tk.Border), s.Background(tk.Bg1), s.FontSize(fsXS), s.TextColor(tk.Text3)).Children(func() {
		ui.Text(at).Style(s.TextColor(tk.Text2))
		ui.Text(func() string {
			if l := d.state.Buffer.Language(); l != nil {
				return l.Name
			}
			return "Plain text"
		})
		ui.Text(func() string {
			if d.state.Buffer.LineEnding() == "\r\n" {
				return "CRLF"
			}
			return "LF"
		})
	})
}

// editorMenu is the menu of a file open to edit.
func (a *app) editorMenu(d *editorDoc) []menuItem {
	key := d.key
	items := []menuItem{
		{Label: "Find…", Icon: "search", Shortcut: shortcutLabel("Mod+F"), Disabled: !canFindInDocument(d), OnClick: func() { findInDocument(d) }},
		{Label: "Wrap long lines", Icon: "wrap-text", Checked: d.state.SoftWrap, OnClick: func() {
			d.state.SoftWrap = !d.state.SoftWrap
			d.state.Refresh()
		}},
		sep,
		{Label: "Discard my changes…", Icon: "rotate-ccw", Danger: true, Disabled: !d.dirty, OnClick: func() {
			a.confirmAction("Discard your changes to "+d.name+"?", "The file goes back to what is on disk. This cannot be undone.", "Discard changes", true, func() { a.reloadDoc(key) })
		}},
		sep,
	}
	if d.repo != "" {
		rel := strings.TrimPrefix(key, strings.TrimRight(d.repo, "/")+"/")
		repo := d.repo
		items = append(items,
			menuItem{Label: "File history", Icon: "rotate-ccw-clock", OnClick: func() { a.openFileHistory(repo, rel) }},
			menuItem{Label: "Blame", Icon: "scan-text", OnClick: func() { a.openBlame(repo, rel, "") }},
			sep,
			menuItem{Label: revealLabel(), Icon: "folder-open", OnClick: func() { a.showInFolder(key) }},
			sep,
			menuItem{Label: "Copy path", Icon: "copy", OnClick: func() { a.CopyText(rel, "Path copied") }})
	} else {
		items = append(items, menuItem{Label: revealLabel(), Icon: "folder-open", OnClick: func() { a.showInFolder(key) }}, sep)
	}
	return append(items, menuItem{Label: "Copy full path", Icon: "clipboard-copy", OnClick: func() { a.CopyText(key, "Full path copied") }})
}

// fileSheet is a file that is in no open repository, edited over the window.
func (a *app) fileSheet() {
	ui.DialogFor(a.sheet, func(key string, panel ui.Element) {
		if key == "" {
			return
		}
		panel.Label(filepath.Base(key)).Style(s.Width(1100), s.MaxWidth(s.Fill), s.Height(s.Fill), s.Direction(s.Vertical), s.Padding(0), s.Gap(0), s.Overflow(s.Clip), s.Radius(10), s.BorderWidth(1), s.BorderColor(tk.BorderStrong), s.Background(tk.Bg0))
		a.editorPane(key, func() { a.closeSheet(key) })
	})
}

// closeSheet closes the file over the window, asking first when its text was not saved.
func (a *app) closeSheet(key string) {
	d := a.docs[key]
	if d == nil || !d.state.Buffer.Modified() {
		a.sheet.Set("")
		a.closeDoc(key)
		return
	}
	a.confirmAction("Close "+d.name+" without saving?", "Its changes are lost.", "Close without saving", true, func() {
		a.sheet.Set("")
		a.closeDoc(key)
	})
}
