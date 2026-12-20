package main

// The graph's search bar (src/renderer/src/components/graph/GraphSearch.tsx), opened with Cmd+F: typing searches
// the log a moment later, Enter and the arrows step through the commits found, selecting each; Esc closes it.

import (
	"fmt"
	"strings"
	"time"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// searchCap is the most commits a search returns.
const searchCap = 2000

// searchMode is what a search looks at, with its label and placeholder.
type searchMode struct {
	mode               shared.CommitSearchMode
	label, placeholder string
}

var searchModes = []searchMode{
	{shared.CommitSearchMessage, "Message", "Search commit messages"},
	{shared.CommitSearchAuthor, "Author", "Author name or email"},
	{shared.CommitSearchSHA, "SHA", "Commit SHA (prefix)"},
	{shared.CommitSearchContent, "Content", "Changed lines (regex)"},
	{shared.CommitSearchPath, "File path", "Path or glob"},
}

// searchModeOf is the search mode labelled label.
func searchModeOf(label string) searchMode {
	for _, m := range searchModes {
		if m.label == label {
			return m
		}
	}
	return searchModes[0]
}

// graphSearch is the state of the graph's search.
type graphSearch struct {
	query *ui.Signal[string]
	// mode is the label of the mode searched.
	mode *ui.Signal[string]
	// results are the hashes found, newest first, and index the one selected.
	results *ui.Signal[[]string]
	index   *ui.Signal[int]
	loading *ui.Signal[bool]
	// ran is the query and mode last searched, to tell Enter's search from its step.
	ran string
	// cancel stops the search waiting for the typing to pause.
	cancel func()
}

func newGraphSearch() *graphSearch {
	return &graphSearch{
		query:   ui.NewSignal(""),
		mode:    ui.NewSignal(searchModes[0].label),
		results: ui.NewSignalFunc([]string(nil), func(x, y []string) bool { return false }),
		index:   ui.NewSignal(0),
		loading: ui.NewSignal(false),
	}
}

// matches are the commits found, as a set, nil when no search shows.
func (g *graphSearch) matches() map[string]bool {
	results := g.results.Get()
	if len(results) == 0 {
		return nil
	}
	m := make(map[string]bool, len(results))
	for _, sha := range results {
		m[sha] = true
	}
	return m
}

// reset empties the search.
func (g *graphSearch) reset() {
	g.stop()
	g.query.Set("")
	g.results.Set(nil)
	g.index.Set(0)
	g.loading.Set(false)
	g.ran = ""
}

// stop drops the search waiting for the typing to pause.
func (g *graphSearch) stop() {
	if g.cancel != nil {
		g.cancel()
		g.cancel = nil
	}
}

// key names a query and its mode.
func (g *graphSearch) key() string {
	return fmt.Sprint(g.mode.Peek(), "\x00", strings.TrimSpace(g.query.Peek()))
}

// runSearch searches the active repository's log.
func (a *app) runSearch(g *graphSearch) {
	g.stop()
	g.ran = g.key()
	text := strings.TrimSpace(g.query.Peek())
	if text == "" {
		g.results.Set(nil)
		g.index.Set(0)
		g.loading.Set(false)
		return
	}
	t, _ := a.activeTab()
	refs := a.refs.Peek()[t.Path]
	opts := shared.LogOptions{
		MaxCount:  searchCap,
		Search:    &shared.CommitSearch{Text: text, Mode: searchModeOf(g.mode.Peek()).mode},
		Revisions: graphRevisions(&refs, a.hidden.Peek()[t.Path], a.solo.Peek()[t.Path], a.settings.Peek().GraphShowRemotes),
	}
	key := g.ran
	g.loading.Set(true)
	var (
		page shared.CommitPage
		err  error
	)
	a.run(func() { page, err = a.b.Log(t.Path, opts) }, func() {
		// A newer search took over.
		if key != g.key() {
			return
		}
		g.loading.Set(false)
		if err != nil {
			g.results.Set(nil)
			a.toast(shared.DescribeError(err))
			return
		}
		shas := make([]string, len(page.Commits))
		for i, c := range page.Commits {
			shas[i] = c.SHA
		}
		g.results.Set(shas)
		a.stepSearch(g, 0)
	})
}

// stepSearch selects the i-th commit found, wrapping around.
func (a *app) stepSearch(g *graphSearch, i int) {
	results := g.results.Peek()
	n := len(results)
	if n == 0 {
		return
	}
	k := ((i % n) + n) % n
	g.index.Set(k)
	t, _ := a.activeTab()
	a.selectRow(t.Path, selection{Kind: selectCommit, SHA: results[k]})
}

var (
	searchWrap = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Height(40), s.NoShrink(true), s.Width(s.Fill), s.Padding(0, 10), s.Background(tk.Bg1), s.BorderWidth(0, 0, 1, 0), s.BorderColor(tk.Border))
	searchBox  = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.Grow(1), s.MaxWidth(640), s.Height(28), s.Padding(0, 3, 0, 9), s.Background(tk.BgInput), s.BorderWidth(1), s.BorderColor(tk.Border), s.Radius(radius))
	searchIcon = s.Of(s.Width(24), s.Height(22), s.Radius(radius), s.Align(s.Center), s.Justify(s.Center), s.TextColor(tk.Text2), s.Cursor(s.CursorPointer), s.Hover(s.Background(tk.Bg3), s.TextColor(tk.Text0)))
)

// searchBar is the search bar above the graph, closed by close.
func (a *app) searchBar(g *graphSearch, close func()) {
	c := ui.Current()
	schedule := func() {
		g.stop()
		g.cancel = c.After(300*time.Millisecond, func() { a.runSearch(g) })
	}
	ui.Row().Style(searchWrap).Children(func() {
		ui.Row().Style(searchBox).Children(func() {
			ui.Icon(icon("search")).Style(s.Width(14), s.Height(14), s.NoShrink(true), s.TextColor(tk.Text2))
			in := ui.TextInput(g.query).Placeholder(ui.NewMemo(func() string { return searchModeOf(g.mode.Get()).placeholder }).Get).
				OnChange(func() {
					if strings.TrimSpace(g.query.Peek()) == "" {
						a.runSearch(g)
						return
					}
					schedule()
				}).
				OnTextKey(func(k ui.TextKey) bool {
					switch k.Key {
					case ui.KeyEscape:
						close()
					case ui.KeyEnter:
						if g.key() != g.ran {
							a.runSearch(g)
						} else if k.Mods&ui.Shift != 0 {
							a.stepSearch(g, g.index.Peek()-1)
						} else {
							a.stepSearch(g, g.index.Peek()+1)
						}
					case ui.KeyUp:
						a.stepSearch(g, g.index.Peek()-1)
					case ui.KeyDown:
						a.stepSearch(g, g.index.Peek()+1)
					default:
						return false
					}
					return true
				})
			in.Label("Search commits").Style(s.Grow(1), s.MinWidth(60), s.BorderWidth(0), s.Background(s.Transparent), s.Padding(0, 4), s.FontSize(fsMD))
			in.Focus()
			labels := make([]string, len(searchModes))
			for i, m := range searchModes {
				labels[i] = m.label
			}
			ui.Select(g.mode, labels).OnChange(func() {
				if strings.TrimSpace(g.query.Peek()) != "" {
					a.runSearch(g)
				}
			}).Label("Search in").Style(s.Height(22), s.FontSize(fsSM))
			ui.Text(ui.NewMemo(func() string {
				n := len(g.results.Get())
				switch {
				case g.loading.Get():
					return "…"
				case n > 0:
					more := ""
					if n >= searchCap {
						more = "+"
					}
					return fmt.Sprintf("%d of %d%s", min(g.index.Get()+1, n), n, more)
				case strings.TrimSpace(g.query.Get()) != "" && g.ran == g.key():
					return "No results"
				}
				return ""
			}).Get).Style(s.NoShrink(true), s.Padding(0, 6), s.FontSize(fsSM), s.TextColor(tk.Text2), s.Font(fontMono))
			searchButton("chevron-up", "Previous result (Shift+Enter)", func() { a.stepSearch(g, g.index.Peek()-1) })
			searchButton("chevron-down", "Next result (Enter)", func() { a.stepSearch(g, g.index.Peek()+1) })
			searchButton("x", "Close (Esc)", close)
		})
	})
}

// searchButton is a small button of the search bar.
func searchButton(name, label string, onClick func()) {
	ui.ButtonBase().Style(searchIcon).Label(label).Tooltip(label).OnClick(onClick).Children(func() {
		ui.Icon(icon(name)).Style(s.Width(14), s.Height(14))
	})
}
