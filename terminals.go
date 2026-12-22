package main

// The terminals of a repository's tab (src/renderer/src/components/terminal/terminalStore.ts): the backend keeps
// each terminal's program in a pseudo-terminal (internal/terminal); MyGo's terminal plugin draws it, connected to it
// by a termConn. The tabs and panes of each owner are terminalSplits'.

import (
	"io"
	"maps"
	"slices"
	"sync"

	"github.com/PierreThiollent/adar-mygo/internal/shared"
	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/ui"
)

// termBackend is what a termConn asks of the backend.
type termBackend interface {
	TerminalWrite(id, data string) error
	TerminalResize(id string, cols, rows int) error
	TerminalAck(id string, chars int) error
}

// termConn connects a terminal view to a terminal of the backend: what the view reads is the terminal's output
// (what it printed before, then each EventTerminalData), what is typed goes to TerminalWrite, its size to
// TerminalResize. What the view took is acknowledged, so that the backend holds a program back only while its
// output is not drawn.
type termConn struct {
	id     string
	b      termBackend
	mu     sync.Mutex
	more   *sync.Cond
	buf    []byte
	closed bool
	// typed is the letter typed last, "" when something else was.
	typed string
}

func newTermConn(id string, b termBackend) *termConn {
	c := &termConn{id: id, b: b}
	c.more = sync.NewCond(&c.mu)
	return c
}

// feed adds output of the terminal for the view to read.
func (c *termConn) feed(data string) {
	c.mu.Lock()
	c.buf = append(c.buf, data...)
	c.mu.Unlock()
	c.more.Broadcast()
}

// Read gives the view the output it has not read yet, waiting for some.
func (c *termConn) Read(p []byte) (int, error) {
	c.mu.Lock()
	for len(c.buf) == 0 && !c.closed {
		c.more.Wait()
	}
	if len(c.buf) == 0 {
		c.mu.Unlock()
		return 0, io.EOF
	}
	n := copy(p, c.buf)
	c.buf = c.buf[n:]
	c.mu.Unlock()
	// The terminal may be gone: then there is nothing to hold back.
	_ = c.b.TerminalAck(c.id, n)
	return n, nil
}

// rest is the output the view has not read yet.
func (c *termConn) rest() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return string(c.buf)
}

// Write sends what was typed to the terminal's program.
func (c *termConn) Write(p []byte) (int, error) {
	c.mu.Lock()
	c.typed = letterOf(string(p))
	c.mu.Unlock()
	if err := c.b.TerminalWrite(c.id, string(p)); err != nil {
		return 0, err
	}
	return len(p), nil
}

// lastTyped is the letter typed last, "" when something else was.
func (c *termConn) lastTyped() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.typed
}

// Resize tells the program the terminal's size, in cells.
func (c *termConn) Resize(cols, rows int) error { return c.b.TerminalResize(c.id, cols, rows) }

// Close ends the reading: the view shows the terminal as it last was.
func (c *termConn) Close() error {
	c.mu.Lock()
	c.closed = true
	c.mu.Unlock()
	c.more.Broadcast()
	return nil
}

// termEntry is a terminal drawn in the window: MyGo's terminal and its connection.
type termEntry struct {
	term *terminal.Terminal
	conn *termConn
	// search is how the find bar's search goes.
	search *ui.Signal[terminal.SearchStatus]
}

// termOf is the drawn terminal of a backend terminal, made the first time it shows: what it printed so far comes
// first.
func (a *app) termOf(id string) (*termEntry, error) {
	if e := a.termObjs[id]; e != nil {
		return e, nil
	}
	att, err := a.b.TerminalAttach(id)
	if err != nil {
		return nil, err
	}
	if err := a.drawTerm(id, att.Replay); err != nil {
		return nil, err
	}
	return a.termObjs[id], nil
}

// drawTerm makes the drawn terminal of a backend terminal, showing first what it shows already.
func (a *app) drawTerm(id, shown string) error {
	conn := newTermConn(id, a.b)
	conn.feed(shown)
	search := ui.NewSignal(terminal.SearchStatus{})
	opts := terminalLookOf(a.settings.Peek()).options()
	opts.Conn = conn
	opts.OnSearch = search.Set
	opts.OpenLink = func(link string) bool { return a.openTerminalLink(id, link) }
	opts.OnDrop = func(paths []string) bool { return a.dropInWSL(id, paths) }
	t, err := terminal.New(opts)
	if err != nil {
		return err
	}
	a.termObjs[id] = &termEntry{term: t, conn: conn, search: search}
	return nil
}

// dropInWSL types the paths of files dropped on a terminal inside WSL as its shell reaches them, and reports whether the
// terminal is one: the others take them as they are.
func (a *app) dropInWSL(id string, paths []string) bool {
	distro, ok := shared.WSLDistroOf(a.terms.infos[id].Cwd)
	e := a.termObjs[id]
	if !onWindows() || !ok || e == nil {
		return false
	}
	text, left := shared.PathsTypedInWSL(distro, paths)
	if text != "" {
		e.term.Paste(text)
	}
	if left > 0 {
		a.toast("Only files and folders that " + distro + " can reach can be dropped on its terminal")
	}
	return true
}

// dropTerm forgets a drawn terminal.
func (a *app) dropTerm(id string) {
	a.closeAccents(id)
	if e := a.termObjs[id]; e != nil {
		_ = e.conn.Close()
		_ = e.term.Close()
		delete(a.termObjs, id)
	}
}

// termsChanged publishes a change of the terminals.
func (a *app) termsChanged() { a.termRev.Set(a.termRev.Peek() + 1) }

// onTerminalEvent follows the terminals: their output, what they say about themselves, their end.
func (a *app) onTerminalEvent(ev shared.AdarEvent) bool {
	switch ev.Type {
	case shared.EventTerminalData:
		if e := a.termObjs[ev.ID]; e != nil {
			e.conn.feed(ev.Data)
		}
	case shared.EventTerminalInfo:
		if ev.Info != nil {
			a.onTerminalInfo(*ev.Info)
		}
	case shared.EventTerminalExit:
		delete(a.terms.infos, ev.ID)
		a.terms.dropPane(ev.ID)
		a.dropTerm(ev.ID)
		a.termsChanged()
	default:
		return false
	}
	return true
}

// openTerminal starts a program (the shell for "") in owner's terminals, in the pane a choice keeps for it ("" for a
// tab of its own).
func (a *app) openTerminal(owner, cwd, launcher, into string) {
	if _, err := a.terms.openTerminal(owner, cwd, launcher, into); err != nil {
		a.toastError(err)
	}
	a.termsChanged()
}

// closeTerminal closes a pane: a choice, or a terminal (its program asked first when it is busy).
func (a *app) closeTerminal(id string) {
	run := func() {
		if _, err := a.terms.closeTerminal(id); err != nil {
			a.toastError(err)
		}
		a.dropTerm(id)
		a.termsChanged()
	}
	question := a.askTerminals(a.terminalInfos([]string{id}), func(busy []shared.TerminalInfo) string {
		return programName(busy[0], "A program") + " is still running in it and will be stopped."
	})
	if question != "" {
		a.confirmAction("Close this terminal?", question, "Close", true, run)
		return
	}
	run()
}

// workspaceEdit changes owner's workspace and publishes it.
func (a *app) workspaceEdit(owner string, f func(*terminalWorkspace)) {
	ws := a.terms.workspaces[owner]
	ws.tabs = slices.Clone(ws.tabs)
	f(&ws)
	a.terms.workspaces[owner] = ws
	a.termsChanged()
}

// selectTermTab brings a tab of the strip to the front.
func (a *app) selectTermTab(owner, id string) {
	a.workspaceEdit(owner, func(ws *terminalWorkspace) { ws.active = id })
	if t := activeTermTab(a.terms.workspaces[owner]); t != nil {
		a.terms.giveKeyboard(t.focused)
	}
}

// closeTermTab closes a tab and every terminal in it.
func (a *app) closeTermTab(owner, id string) {
	ws := a.terms.workspaces[owner]
	i := slices.IndexFunc(ws.tabs, func(t terminalTab) bool { return t.id == id })
	if i < 0 {
		return
	}
	panes := panesOf(ws.tabs[i].tree)
	run := func() {
		for _, p := range panes {
			// A terminal already gone is not there to close.
			_, _ = a.terms.closeTerminal(p)
			a.dropTerm(p)
		}
		a.termsChanged()
	}
	question := a.askTerminals(a.terminalInfos(panes), func(busy []shared.TerminalInfo) string {
		return countIs(len(busy), programName(busy[0], "A program")+" is", "programs are") + " still running in it and will be stopped."
	})
	if question != "" {
		a.confirmAction("Close this terminal tab?", question, "Close", true, run)
		return
	}
	run()
}

// splitTerminal offers what to start beside the focused pane (row: to its right, column: below it).
func (a *app) splitTerminal(owner, cwd string, dir paneAxis) {
	if a.terms.offerSplit(owner, cwd, dir) != "" {
		a.termsChanged()
	}
}

// toggleTermZoom shows the focused pane alone, or every pane again.
func (a *app) toggleTermZoom(owner string) {
	a.workspaceEdit(owner, func(ws *terminalWorkspace) {
		for i := range ws.tabs {
			if t := activeTermTab(*ws); t != nil && ws.tabs[i].id == t.id {
				ws.tabs[i].zoomed = !ws.tabs[i].zoomed
			}
		}
	})
}

// setTermRatio keeps a divider where it was dragged to.
func (a *app) setTermRatio(owner, tabID string, path []int, ratio float64) {
	ws := a.terms.workspaces[owner]
	ws.tabs = slices.Clone(ws.tabs)
	for i := range ws.tabs {
		if ws.tabs[i].id == tabID {
			ws.tabs[i].tree = setRatio(ws.tabs[i].tree, path, ratio)
		}
	}
	// No republish: the split already shows it.
	a.terms.workspaces[owner] = ws
}

// equalizeTerms gives the panes of the tab in front the same room.
func (a *app) equalizeTerms(owner string) {
	a.workspaceEdit(owner, func(ws *terminalWorkspace) {
		if t := activeTermTab(*ws); t != nil {
			for i := range ws.tabs {
				if ws.tabs[i].id == t.id {
					ws.tabs[i].tree = equalize(ws.tabs[i].tree)
				}
			}
		}
	})
}

// focusTermPane gives a pane the keyboard.
func (a *app) focusTermPane(id string) {
	a.terms.focusTerminal(id)
	a.terms.giveKeyboard(id)
	a.termsChanged()
}

// seenTerminal says the user looks at a terminal: what it finished is no news any more.
func (a *app) seenTerminal(id string) {
	if st := a.terms.infos[id].State; st != nil && *st == shared.AgentRunStateFinished {
		// The terminal may be gone.
		_ = a.b.TerminalSeen(id)
	}
}

// terminalView is what a repository's tab shows: the graph, both, or the terminal, all there is in a group's view.
func (a *app) terminalView(repo string) shared.TerminalViewMode {
	if shared.IsGroupOwner(repo) {
		return shared.TerminalViewModeTerminal
	}
	if v, ok := a.settings.Get().TerminalViews[repo]; ok {
		return v
	}
	return shared.TerminalViewModeGraph
}

// setTerminalView sets what a repository's tab shows.
func (a *app) setTerminalView(repo string, v shared.TerminalViewMode) {
	views := maps.Clone(a.settings.Peek().TerminalViews)
	if views == nil {
		views = map[string]shared.TerminalViewMode{}
	}
	views[repo] = v
	a.update(map[string]any{"terminalViews": views})
}

// toggleTerminal goes between the graph and the terminal: from the graph (or both) to the terminal, and back.
func (a *app) toggleTerminal(repo string) {
	if a.terminalView(repo) == shared.TerminalViewModeTerminal {
		a.setTerminalView(repo, shared.TerminalViewModeGraph)
		return
	}
	a.setTerminalView(repo, shared.TerminalViewModeTerminal)
}

// newTerminal starts a shell in a new tab of repo's terminals, showing them.
func (a *app) newTerminal(repo, launcher string) {
	if a.terminalView(repo) == shared.TerminalViewModeGraph {
		a.setTerminalView(repo, shared.TerminalViewModeBoth)
	}
	a.openTerminal(repo, a.terminalFolder(repo), launcher, "")
}
