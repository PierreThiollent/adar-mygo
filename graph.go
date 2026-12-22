package main

// The commit graph (src/renderer/src/components/graph/CommitGraph.tsx, GraphRow.tsx, GraphCell.tsx): a header of
// columns, then a row per commit (and the WIP and stash rows) with its pills, its lanes, its message, author, date
// and sha. Only the rows in view are made (ui.List).

import (
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/PierreThiollent/adar-mygo/internal/shared"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// graphView is what the graph shows of a repository: its display rows, pills and HEAD.
type graphView struct {
	model    displayModel
	pills    map[string][]pill
	head     string
	graphW   float64
	loose    map[string]bool
	settings graphPreferences
	// wip counts the files of the WIP row, when it shows.
	wip wipTally
}

type graphPreferences struct {
	stashes, remotes, tags bool
	dateFormat             shared.DateFormat
}

func graphPreferencesOf(st shared.AppSettings) graphPreferences {
	return graphPreferences{st.GraphShowStashes, st.GraphShowRemotes, st.GraphShowTags, st.DateFormat}
}

var (
	grHeader = s.Of(s.Direction(s.Horizontal), s.Height(30), s.NoShrink(true), s.Width(s.Fill), s.Align(s.Center), s.Background(tk.Bg0), s.BorderWidth(0, 0, 1, 0), s.BorderColor(tk.Border), s.TextColor(tk.Text3), s.FontSize(fsXS), s.FontWeight(s.Medium), s.LetterSpacing(0.66))
	grRow    = s.Of(s.Direction(s.Horizontal), s.Height(graphRowH), s.Width(s.Fill), s.Align(s.Stretch), s.TextColor(tk.Text0), s.Hover(s.Background(tk.Text0.Alpha(0.045))))
	grCell   = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.MinWidth(0), s.Overflow(s.Clip))
	grMeta   = s.Of(s.FontSize(fsSM), s.TextColor(tk.Text2), s.MaxLines(1), s.Padding(0, 8))
	// grHeaderRule is the thin line between two columns of the header.
	grHeaderRule = s.Of(s.BorderWidth(0, 0, 0, 1), s.BorderColor(tk.Border), s.Height(s.Fill), s.Align(s.Center))
)

// graphFor is the graph view of an open repository, nil until its log is read.
func (a *app) graphFor(path string) *graphView {
	return a.buildGraphView(path, graphPreferencesOf(a.settings.Get()))
}

func (a *app) buildGraphView(path string, st graphPreferences) *graphView {
	commits, ok := a.logs.Get()[path]
	if !ok {
		return nil
	}
	var refs *shared.RefsResult
	if r, ok := a.refs.Get()[path]; ok {
		refs = &r
	}
	loose := looseCommits(commits, refs)
	in := make([]layoutCommit, len(commits))
	for i, c := range commits {
		in[i] = layoutCommit{SHA: c.SHA, Parents: c.Parents}
	}
	head := ""
	var stashes []shared.Stash
	if refs != nil {
		if refs.Head.SHA != nil {
			head = *refs.Head.SHA
		}
		if st.stashes {
			stashes = refs.Stashes
		}
	}
	var status *shared.WorkingStatus
	if st, ok := a.status.Get()[path]; ok {
		status = &st
	}
	// The WIP row shows the working tree's changes, and a merge in progress even without any.
	showWip := hasWorkingChanges(status) || (status != nil && a.repoState(path) == shared.RepoOperationStateMerge)
	model := buildDisplayRows(displayInput{Commits: commits, Layout: computeGraph(in, loose), HeadSHA: head, ShowWip: showWip, Stashes: stashes})
	pills := buildPillMap(refs, pillOptions{Hidden: a.hidden.Get()[path], ShowRemotes: st.remotes, ShowTags: st.tags})
	return &graphView{model: model, wip: wipCounts(status), pills: pills, head: head, graphW: autoGraphWidth(model.MaxLanes, autoWidth{Available: math.Inf(1)}), loose: loose, settings: st}
}

// pullBadgeRow locates a rendered badge. Prefer the actual request head when both
// a local branch and its remote have a badge, otherwise use their order in the graph.
func pullBadgeRow(v *graphView, index pullIndex, number int) string {
	best, bestPosition := "", len(v.model.Rows)
	for sha, pills := range v.pills {
		i, visible := v.model.Index[sha]
		if !visible {
			continue
		}
		if pr := pullForPills(index, pills); pr != nil && pr.Number == number {
			if shared.SameCommit(sha, pr.HeadSha) {
				return sha
			}
			if i < bestPosition {
				best, bestPosition = sha, i
			}
		}
	}
	return best
}

// graph shows the active repository's commit graph.
func (a *app) graph() {
	// Appearance settings only repaint the themed colors, not the commit layout.
	prefs := ui.NewMemo(func() graphPreferences { return graphPreferencesOf(a.settings.Get()) })
	view := ui.NewMemoFunc(func() *graphView {
		t, _ := a.activeTab()
		return a.buildGraphView(t.Path, prefs.Get())
	}, func(x, y *graphView) bool { return x == y })
	// The left panel draws the branches in the colours the graph gives them.
	ui.Watch(view.Get, func(v, _ *graphView) {
		if v != nil {
			refs := a.refs.Peek()[a.active.Peek()]
			a.tipColors.Set(branchTipColors(v.model.Rows, &refs))
		}
	})
	search := newGraphSearch()
	ui.Watch(func() string { return a.active.Get() }, func(_, _ string) {
		search.reset()
		a.searchOpen.Set(false)
	})
	found := ui.NewMemoFunc(search.matches, func(x, y map[string]bool) bool { return false })
	cols := a.graphColumns(view)
	ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Background(tk.Bg0)).Children(func() {
		ui.Show(a.searchOpen.Get, func() {
			a.searchBar(search, func() {
				search.reset()
				a.searchOpen.Set(false)
			})
		})
		ui.Row().Style(grHeader).ContextMenu(func(m *ui.Menu) {
			t, _ := a.activeTab()
			fillMenu(m, a.graphMenus().headerMenu(t.Path, func() { a.columns.Set(defaultWidths) }))
		}).Children(func() {
			a.columnHeader("BRANCH / TAG", columnRefs, cols)
			a.columnHeader("GRAPH", columnGraph, cols)
			ui.Row().Style(s.Grow(1), s.MinWidth(120), grHeaderRule).Children(func() {
				ui.Text("COMMIT MESSAGE").Style(s.Padding(0, 8), s.MaxLines(1))
			})
			a.columnHeader("AUTHOR", columnAuthor, cols)
			a.columnHeader("DATE", columnDate, cols)
			a.columnHeader("SHA", columnSHA, cols)
		})
		rows := ui.NewMemoFunc(func() []*displayRow {
			if v := view.Get(); v != nil {
				return v.model.Rows
			}
			return nil
		}, func(x, y []*displayRow) bool { return false })
		ui.Show(func() bool { return view.Get() == nil }, func() {
			ui.Row().Style(s.Grow(1), s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.TextColor(tk.Text3)).Children(func() {
				ui.Spinner().Style(s.Width(18), s.Height(18))
			})
		}, func() {
			// A request keeps its details selection, with a separate graph cursor on its badge.
			type graphSelection struct {
				repo, key string
				sel       selection
			}
			projected := ui.NewMemo(func() graphSelection {
				t, _ := a.activeTab()
				sel := a.selected.Get()[t.Path]
				key := selectionKey(sel)
				if sel.Kind == selectPull {
					if v := view.Get(); v != nil {
						index, _ := a.pullIndexFor(t.Path)
						key = pullBadgeRow(v, index, sel.Number)
					}
				}
				return graphSelection{t.Path, key, sel}
			})
			chosen := ui.NewSignal(ui.Untrack(projected.Get).key)
			// Cmd-click and Shift-click pick several commits, for the menu acting on them all.
			picked := ui.NewSet[string]()
			// reveal is the commit to scroll to once the graph has it; "" for none.
			reveal := ""
			ui.Watch(projected.Get, func(next, old graphSelection) {
				// A row chosen in the list is on screen already.
				if next.key != "" && (next.repo != old.repo || next.key != chosen.Peek()) {
					reveal = next.key
				} else {
					reveal = ""
				}
				chosen.Set(next.key)
				if next.key == "" {
					picked.Clear()
				} else if next.repo != old.repo || next.sel.Kind == selectPull || !picked.PeekHas(next.key) {
					picked.Replace(next.key)
				}
			})
			ui.Watch(chosen.Get, func(key, _ string) {
				current, v := projected.Peek(), view.Peek()
				if v == nil || key == current.key {
					return
				}
				if i, ok := v.model.Index[key]; ok {
					a.selectRow(current.repo, rowSelection(v.model.Rows[i]))
				}
			})
			list := ui.List(rows, func(r *displayRow) string { return r.Key }, func(r *displayRow, _ ui.ListRow) {
				a.graphRow(r, view, chosen, picked, found, search, cols)
			}).SelectMany(picked).Select(chosen).SelectionColor(tk.AccentSoft).SelectionTextColor(tk.Text0).RowHeight(graphRowH).
				// Scrolling near the end of what is loaded reads the next page.
				NearEnd(100).EndReached(func(int) {
				t, _ := a.activeTab()
				a.loadMore(t.Path)
			}).
				OnWidth(cols.room.Set).
				Label("Commits").Style(s.Grow(1), s.Width(s.Fill))
			// The commit of a branch may be far below, or in a page not read yet: pages are read until it shows.
			follow := func() {
				v := view.Peek()
				if reveal == "" || v == nil {
					return
				}
				if i, ok := v.model.Index[reveal]; ok {
					reveal = ""
					if first, last := list.Visible(); i <= first || i >= last-1 {
						list.ScrollTo(i, s.Center)
					}
					return
				}
				next := projected.Peek()
				switch {
				case next.sel.Kind != selectCommit:
					reveal = ""
				case a.more[next.repo]:
					a.loadMore(next.repo)
				case !a.loadingMore[next.repo]:
					reveal = ""
					a.toast("Commit " + short(next.sel.SHA) + " is not in the graph: its branch may be hidden.")
				}
			}
			ui.Watch(projected.Get, func(graphSelection, graphSelection) { follow() })
			ui.Watch(view.Get, func(*graphView, *graphView) { follow() })
			// The left panel asks again for a branch already selected, which may be out of view.
			ui.Watch(a.revealed.Get, func(int, int) {
				reveal = projected.Peek().key
				follow()
			})
			// The graph comes back from another view, or shows for the first time, on what is selected.
			reveal = ui.Untrack(projected.Get).key
			follow()
		})
	})
}

// graphRow is a row of the graph.
func (a *app) graphRow(r *displayRow, view ui.Reader[*graphView], chosen ui.Reader[string], picked *ui.Set[string], found ui.Reader[map[string]bool], search *graphSearch, cols *graphCols) {
	v := ui.Untrack(view.Get)
	if v == nil {
		return
	}
	t, _ := ui.Untrack(func() openTab { t, _ := a.activeTab(); return t }), false
	isSelected := func() bool { return chosen.Get() == r.Key }
	pills := []pill(nil)
	if r.Kind == rowCommit {
		pills = v.pills[r.Commit.SHA]
	}
	loose := r.Kind == rowCommit && v.loose[r.Commit.SHA]
	ui.Row().Style(s.Dynamic(func() s.Attr {
		// While searching, the commits not found are dimmed and the one stepped to is framed.
		if m := found.Get(); m != nil {
			switch {
			case r.Kind != rowCommit || !m[r.Commit.SHA]:
				return s.Of(grRow, s.Opacity(0.45))
			case search.results.Get()[min(search.index.Get(), len(search.results.Get())-1)] == r.Commit.SHA:
				return s.Of(grRow, s.BorderWidth(1), s.BorderColor(tk.Accent))
			}
		}
		if isSelected() {
			return s.Of(grRow, s.Background(tk.AccentSoft), s.BorderWidth(1, 0, 1, 0), s.BorderColor(tk.AccentLine), s.Hover(s.Background(tk.Accent.Alpha(0.12))))
		}
		// With a pull request in the detail panel, a tinted WIP row looks like a second selection.
		if r.Kind == rowWip && a.selected.Get()[t.Path].Kind != selectPull {
			return s.Of(grRow, s.Background(laneColor(r.Color).Alpha(0.07)))
		}
		return grRow
	})).ContextMenu(func(m *ui.Menu) { fillMenu(m, a.rowMenu(t.Path, r, pills, pickedCommits(v.model, picked.PeekKeys()))) }).Children(func() {
		// Branches and tags.
		ui.Row().Style(grCell, cols.width(columnRefs), s.NoShrink(true), s.PaddingLeft(6), s.Gap(4)).Children(func() {
			a.graphRefLabels(t.Path, pills, r.Color, func() float64 { return cols.widthOf(columnRefs) })
		})
		// The lanes.
		// What a Draw paints is not clipped by its box: lanes past the column's width would cross the message. The
		// selected row's node stays in view, pinned to the column's edge, when its lane is past it.
		lanes := ui.Box().Style(cols.width(columnGraph), s.NoShrink(true), s.Height(s.Fill), s.Overflow(s.Clip)).Draw(func(p *ui.Painter, rect ui.Rect) {
			pinW := 0.0
			if ui.Untrack(isSelected) {
				pinW = float64(rect.W)
			}
			p.Clip(rect, 0, func() { drawGraphCell(p, rect, r, v.head, len(pills) > 0, pinW) })
		})
		ui.Watch(isSelected, func(bool, bool) { lanes.Repaint() })
		// The message.
		ui.Row().Style(grCell, s.Grow(1), s.MinWidth(120), s.Gap(8), s.Padding(0, 10, 0, 4)).Children(func() {
			switch r.Kind {
			case rowWip:
				ui.Text("// WIP").Style(s.Font(fontMono), s.FontSize(fsSM), s.FontWeight(s.Medium), s.TextColor(laneInk(r.Color)), s.MaxLines(1))
				wipCounters(v.wip)
			case rowStash:
				ui.Text(r.Stash.Ref).Style(s.Font(fontMono), s.FontSize(11), s.TextColor(tk.Text3), s.NoShrink(true))
				ui.Text(r.Stash.Message).Style(s.Italic(true), s.TextColor(tk.Text2), s.MaxLines(1))
			default:
				look := s.Of(s.MaxLines(1))
				switch {
				case r.Commit.SHA == v.head:
					look = s.Of(look, s.FontWeight(s.Medium))
				case r.IsMerge:
					look = s.Of(look, s.TextColor(tk.Text2))
				}
				if loose {
					look = s.Of(look, s.Opacity(0.6))
				}
				ui.Text(r.Commit.Subject).Style(look)
			}
		})
		cols.cell(columnAuthor, s.Of(s.Gap(7), s.PaddingLeft(8)), func() {
			if r.Kind == rowCommit {
				a.commitAvatar(t.Path, r.Commit.AuthorName, r.Commit.AuthorEmail, r.Commit.SHA, 18)
				ui.Text(r.Commit.AuthorName).Style(s.FontSize(fsSM), s.TextColor(tk.Text2), s.MaxLines(1))
			}
		})
		cols.cell(columnDate, s.Of(), func() {
			if r.Kind == rowCommit {
				ui.Text(commitDate(r.Commit.AuthorDate, v.settings.dateFormat)).Style(grMeta, s.TextColor(tk.Text3))
			}
		})
		cols.cell(columnSHA, s.Of(), func() {
			if r.Kind == rowCommit {
				ui.Text(r.Commit.ShortSHA).Style(grMeta, s.Font(fontMono), s.FontSize(11.5), s.TextColor(tk.Text3))
			}
		})
	})
}

// commitDate is a commit's date as the settings ask: "3 hours ago" or "Oct 19, 2026, 11:24".
func commitDate(ts int64, format shared.DateFormat) string {
	if format == shared.DateAbsolute {
		return absoluteTime(ts)
	}
	return relativeTime(ts, time.Now().Unix())
}

// refPill is a ref's label: in its lane's colour, solid for the checked-out branch; tags in bone.
func refPill(p pill, lane int) ui.Element {
	line, ink := laneColor(lane), laneInk(lane)
	look := s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.Height(20), s.Padding(0, 7, 0, 6), s.Radius(radiusSM), s.BorderWidth(1), refLabelFont, s.MinWidth(0), s.Shrink(1))
	iconName := "monitor"
	switch {
	case p.Kind == pillTag:
		look = s.Of(look, s.BorderColor(tk.RefTag.Alpha(0.32)), s.Background(tk.RefTag.Alpha(0.09)), s.TextColor(tk.RefTag))
		iconName = "tag"
	case p.IsHead && p.Kind == pillBranch:
		look = s.Of(look, s.BorderColor(line), s.Background(line), s.TextColor(tk.OnLane), s.FontWeight(s.Semibold))
		iconName = "check"
	case p.Kind == pillRemote:
		look = s.Of(look, s.BorderColor(line.Alpha(0.4)), s.Background(line.Alpha(0.08)), s.TextColor(ink))
		iconName = "cloud"
	case p.Kind == pillDetached || p.Kind == pillWorktree:
		look = s.Of(look, s.BorderStyle(s.Dashed), s.BorderColor(line.Alpha(0.6)), s.Background(line.Alpha(0.14)), s.TextColor(ink))
		iconName = "circle-dot"
	default:
		look = s.Of(look, s.BorderColor(line.Alpha(0.4)), s.Background(line.Alpha(0.14)), s.TextColor(ink))
	}
	return ui.Row().Style(look).Tooltip(pillTitle(p)).Children(func() {
		ui.Icon(icon(iconName)).Style(s.Width(12), s.Height(12), s.NoShrink(true))
		if len(p.Remotes) > 0 {
			ui.Icon(icon("cloud")).Style(s.Width(12), s.Height(12), s.NoShrink(true))
		}
		ui.Text(pillText(p)).Style(s.MaxLines(1))
	})
}

// avatar is an author's initials on a disc in a lane colour stable for their email.
func avatar(name, email string, size float64) {
	lane := laneForString(strings.ToLower(email))
	ui.Row().Style(s.Width(size), s.Height(size), s.NoShrink(true), s.Radius(size/2), s.Align(s.Center), s.Justify(s.Center), s.Background(laneColor(lane).Alpha(0.22)), s.TextColor(laneInk(lane)), s.FontSize(size*0.42), s.FontWeight(s.Semibold)).Children(func() {
		ui.Text(initials(name))
	})
}

// initials are a name's first letters: two for one word, the first and last words' otherwise.
func initials(name string) string {
	if i := strings.IndexAny(name, "<>@"); i >= 0 {
		name = name[:i]
	}
	parts := strings.FieldsFunc(strings.TrimSpace(name), func(r rune) bool { return r == ' ' || r == '.' || r == '_' || r == '-' || r == '\t' })
	switch len(parts) {
	case 0:
		return "?"
	case 1:
		r := []rune(parts[0])
		return strings.ToUpper(string(r[:min(2, len(r))]))
	}
	first, last := []rune(parts[0]), []rune(parts[len(parts)-1])
	return strings.ToUpper(string(first[0]) + string(last[0]))
}

// drawGraphCell paints a row's lanes and its node: rings for commits, a dot for merges, HEAD filled with a halo,
// the WIP node dashed, stashes as small squares; a line from the pills to the node.
func drawGraphCell(p *ui.Painter, rect ui.Rect, r *displayRow, head string, connector bool, pinW float64) {
	h := float64(rect.H)
	x0, y0 := float64(rect.X), float64(rect.Y)
	colorFor := func(index int) s.Color {
		if index < 0 {
			return tk.Text3
		}
		return laneColor(index)
	}
	// Straight lines first, so lane changes paint over them.
	for _, pass := range []bool{true, false} {
		for _, e := range r.Edges {
			if (e.Kind == edgePass) != pass {
				continue
			}
			path := edgeGeometry(e, h, x0, y0)
			if e.Dashed {
				path.Cap(ui.ButtCap).Dash(0, 4, 4)
			}
			p.StrokePath(path, 2, colorFor(e.Color))
		}
	}
	nx, pinned := pinnedNodeX(r.Lane, pinW)
	if !pinned {
		nx = laneX(r.Lane)
	}
	cx, cy := float32(x0+nx), float32(y0+h/2)
	color := colorFor(r.Color)
	if pinned {
		// A ring of the background, then one of the lane, around the node set apart from its lane.
		var ring ui.Path
		ring.Circle(cx, cy, float32(nodeR+3))
		p.FillPath(&ring, color.Alpha(0.55))
		var gap ui.Path
		gap.Circle(cx, cy, float32(nodeR+1.5))
		p.FillPath(&gap, tk.Bg0)
	}
	if connector {
		var line ui.Path
		line.MoveTo(rect.X, cy).LineTo(cx-float32(nodeR), cy)
		p.StrokePath(&line, 1, color.Alpha(0.6))
	}
	switch r.Kind {
	case rowWip:
		var ring ui.Path
		ring.Circle(cx, cy, float32(ringR))
		p.FillPath(&ring, tk.Bg0)
		p.StrokePath(ring.Cap(ui.ButtCap).Dash(0, 2.4, 2.4), 2, color)
	case rowStash:
		p.Fill(ui.Rect{X: cx - 5, Y: cy - 5, W: 10, H: 10}, tk.Bg0, 2)
		p.StrokeDashed(ui.Rect{X: cx - 5, Y: cy - 5, W: 10, H: 10}, tk.RefStash, 2, 1.5)
	default:
		var node ui.Path
		switch {
		case r.Commit.SHA == head:
			var halo ui.Path
			halo.Circle(cx, cy, float32(haloR))
			p.FillPath(&halo, color.Alpha(0.18))
			node.Circle(cx, cy, float32(nodeR))
			p.FillPath(&node, color)
		case r.IsMerge:
			node.Circle(cx, cy, float32(mergeR))
			p.FillPath(&node, color)
		default:
			node.Circle(cx, cy, float32(ringR))
			p.FillPath(&node, tk.Bg0)
			p.StrokePath(&node, 2, color)
		}
	}
}

// edgeGeometry is an edge's path in a row h high at (x0, y0): lane changes turn with rounded corners that meet
// the node horizontally (edgePath's shapes).
func edgeGeometry(e graphEdge, h, x0, y0 float64) *ui.Path {
	mid := h / 2
	xf, xt := x0+laneX(e.From), x0+laneX(e.To)
	dir, rad := 1.0, min(mid, abs(xt-xf))
	if xt < xf {
		dir = -1
	}
	f := func(v float64) float32 { return float32(v) }
	path := &ui.Path{}
	switch {
	case e.Kind == edgePass:
		path.MoveTo(f(xf), f(y0)).LineTo(f(xf), f(y0+h))
	case e.Kind == edgeIn && e.From == e.To:
		path.MoveTo(f(xf), f(y0)).LineTo(f(xf), f(y0+mid))
	case e.Kind == edgeIn:
		path.MoveTo(f(xf), f(y0)).LineTo(f(xf), f(y0+mid-rad)).QuadTo(f(xf), f(y0+mid), f(xf+dir*rad), f(y0+mid)).LineTo(f(xt), f(y0+mid))
	case e.From == e.To:
		path.MoveTo(f(xf), f(y0+mid)).LineTo(f(xf), f(y0+h))
	default:
		path.MoveTo(f(xf), f(y0+mid)).LineTo(f(xt-dir*rad), f(y0+mid)).QuadTo(f(xt), f(y0+mid), f(xt), f(y0+mid+rad)).LineTo(f(xt), f(y0+h))
	}
	return path
}

func abs(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}

// graphRevisions are the revisions the graph shows: the soloed ref alone, else every ref not hidden; nil for
// all of them (--all).
func graphRevisions(refs *shared.RefsResult, hidden map[string]bool, solo string, showRemotes bool) []string {
	if solo != "" {
		return []string{solo}
	}
	if refs == nil || (len(hidden) == 0 && showRemotes) {
		return nil
	}
	var revs []string
	add := func(list []shared.Ref) {
		for _, r := range list {
			if !r.IsSymbolic && !hidden[r.FullName] {
				revs = append(revs, r.FullName)
			}
		}
	}
	add(refs.Branches)
	if showRemotes {
		add(refs.Remotes)
	}
	add(refs.Tags)
	if refs.Head.SHA != nil && refs.Head.Detached {
		revs = append(revs, "HEAD")
	}
	if len(revs) == 0 {
		return []string{"HEAD"}
	}
	return revs
}

// rowMenu is the context menu of a row of the graph; picked are the commits chosen, for the menu of several.
func (a *app) rowMenu(repo string, r *displayRow, pills []pill, picked []string) []menuItem {
	menus := a.graphMenus()
	if r.Kind == rowCommit && len(picked) > 1 && slices.Contains(picked, r.Commit.SHA) {
		return menus.multiCommitMenu(repo, picked)
	}
	switch r.Kind {
	case rowStash:
		return menus.stashMenu(repo, *r.Stash)
	case rowWip:
		return menus.wipMenu(repo)
	}
	return menus.commitMenu(repo, *r.Commit, pills)
}

// wipCounters are the WIP row's files by kind.
func wipCounters(w wipTally) {
	ui.Row().Style(s.Gap(8), s.NoShrink(true), s.Align(s.Center)).Children(func() {
		count := func(n int, name string, color s.Color) {
			if n == 0 {
				return
			}
			ui.Row().Style(s.Gap(2), s.Align(s.Center), s.TextColor(color), s.FontSize(fsXS), s.FontWeight(s.Semibold)).Children(func() {
				ui.Icon(icon(name)).Style(s.Width(11), s.Height(11))
				ui.Text(strconv.Itoa(n))
			})
		}
		count(w.Conflicts, "triangle-alert", tk.FileConflict)
		count(w.Modified, "pencil", tk.FileModified)
		count(w.Added, "plus", tk.FileAdded)
		count(w.Deleted, "minus", tk.FileDeleted)
	})
}

// repoState is the operation an open repository is in the middle of.
func (a *app) repoState(path string) shared.RepoOperationState {
	for _, t := range a.tabs.Get() {
		if t.Path == path {
			return t.Info.State
		}
	}
	return shared.RepoOperationStateNone
}

// pickedCommits are the hashes of the commits among the rows chosen.
func pickedCommits(m displayModel, keys []string) []string {
	var shas []string
	for _, k := range keys {
		if i, ok := m.Index[k]; ok && m.Rows[i].Kind == rowCommit {
			shas = append(shas, m.Rows[i].Commit.SHA)
		}
	}
	return shas
}
