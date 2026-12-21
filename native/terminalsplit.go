package main

import (
	"slices"
	"strconv"
	"sync/atomic"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// splitBackend starts or ends a terminal without depending on the terminal widget.
type splitBackend interface {
	TerminalOpen(shared.TerminalOpen) (shared.TerminalInfo, error)
	TerminalClose(string) error
}

// terminalWorkspace holds the terminal strip of one owner.
type terminalWorkspace struct {
	tabs   []terminalTab
	active string
}

// terminalChoice remembers where to start and which pane to return to.
type terminalChoice struct{ cwd, from string }

// terminalSplits models the workspace. MyGo signals will publish changes via c.Post
// and focusChoice will focus the first launcher button after layout.
type terminalSplits struct {
	backend     splitBackend
	focusChoice func(string)
	settings    shared.AppSettings
	infos       map[string]shared.TerminalInfo
	workspaces  map[string]terminalWorkspace
	focus       string
	choices     map[string]terminalChoice
}

var termTabSeq atomic.Int64

// newTabID is a new terminal tab's id.
func newTabID() string { return "term-tab-" + strconv.FormatInt(termTabSeq.Add(1), 10) }

// activeTermTab is an owner's tab in front, nil when it has none.
func activeTermTab(ws terminalWorkspace) *terminalTab {
	for i := range ws.tabs {
		if ws.tabs[i].id == ws.active {
			return &ws.tabs[i]
		}
	}
	if len(ws.tabs) > 0 {
		return &ws.tabs[0]
	}
	return nil
}

// giveKeyboard puts the keyboard in a pane: a choice's first button takes it.
func (s *terminalSplits) giveKeyboard(id string) {
	s.focus = id
	if isChoice(id) && s.focusChoice != nil {
		s.focusChoice(id)
	}
}

// locate is the owner and tab a pane is in.
func (s *terminalSplits) locate(id string) (owner string, tab int, ok bool) {
	for o, ws := range s.workspaces {
		for i, t := range ws.tabs {
			if hasPane(t.tree, id) {
				return o, i, true
			}
		}
	}
	return "", 0, false
}

// focusTerminal brings a pane's tab to the front with the pane focused in it.
func (s *terminalSplits) focusTerminal(id string) {
	owner, i, ok := s.locate(id)
	if !ok {
		return
	}
	ws := s.workspaces[owner]
	ws.tabs = slices.Clone(ws.tabs)
	ws.tabs[i].focused = id
	ws.active = ws.tabs[i].id
	s.workspaces[owner] = ws
}

// currentTerminal is the focused pane of an owner's tab in front, "" for none.
func (s *terminalSplits) currentTerminal(owner string) string {
	if t := activeTermTab(s.workspaces[owner]); t != nil {
		return t.focused
	}
	return ""
}

// dropPane takes a pane out of its tab; a tab left empty goes.
func (s *terminalSplits) dropPane(id string) {
	owner, i, ok := s.locate(id)
	if !ok {
		return
	}
	ws := s.workspaces[owner]
	ws.tabs = slices.Clone(ws.tabs)
	tab := ws.tabs[i]
	if tree := removePane(tab.tree, id); tree != nil {
		tab.tree = tree
		if tab.focused == id {
			tab.focused = panesOf(tree)[0]
		}
		ws.tabs[i] = tab
	} else {
		ws.tabs = slices.Delete(ws.tabs, i, i+1)
		if ws.active == tab.id && len(ws.tabs) > 0 {
			ws.active = ws.tabs[max(0, i-1)].id
		}
	}
	s.workspaces[owner] = ws
}

// dropChoice forgets a choice.
func (s *terminalSplits) dropChoice(id string) {
	delete(s.choices, id)
	if s.focus == id {
		s.focus = ""
	}
}

// offerSplit offers a launcher next to the focused pane (row: to its right, column: below it), in the folder its
// neighbour works in; nothing starts until the user says what. Nothing happens with nothing to split yet.
func (s *terminalSplits) offerSplit(owner, cwd string, dir paneAxis) string {
	ws, ok := s.workspaces[owner]
	tab := activeTermTab(ws)
	if !ok || tab == nil {
		return ""
	}
	id := newChoiceID()
	folder := cwd
	if info, ok := s.infos[tab.focused]; ok && info.Cwd != "" {
		folder = info.Cwd
	} else if c, ok := s.choices[tab.focused]; ok && c.cwd != "" {
		folder = c.cwd
	}
	s.choices[id] = terminalChoice{cwd: folder, from: tab.focused}
	ws.tabs = slices.Clone(ws.tabs)
	for i := range ws.tabs {
		if ws.tabs[i].id == tab.id {
			ws.tabs[i].tree = splitPane(ws.tabs[i].tree, ws.tabs[i].focused, id, dir)
			ws.tabs[i].focused = id
			ws.tabs[i].zoomed = false
		}
	}
	s.workspaces[owner] = ws
	s.giveKeyboard(id)
	return id
}

// offerTab offers a launcher in a new tab, in the owner's folder; nothing happens with no tab yet.
func (s *terminalSplits) offerTab(owner, cwd string) string {
	ws, ok := s.workspaces[owner]
	tab := activeTermTab(ws)
	if !ok || tab == nil {
		return ""
	}
	id := newChoiceID()
	s.choices[id] = terminalChoice{cwd: cwd, from: tab.focused}
	added := terminalTab{id: newTabID(), tree: pane(id), focused: id}
	ws.tabs = append(slices.Clone(ws.tabs), added)
	ws.active = added.id
	s.workspaces[owner] = ws
	s.giveKeyboard(id)
	return id
}

// openTerminal starts the selected program (the shell for "") and places its pane: in the choice's place when it is
// still there, else in a tab of its own.
func (s *terminalSplits) openTerminal(owner, cwd, launcher, into string) (string, error) {
	if c, ok := s.choices[into]; into != "" && ok && c.cwd != "" {
		cwd = c.cwd
	}
	if launcher == "" {
		launcher = shared.ShellLauncher
	}
	info, err := s.backend.TerminalOpen(shared.TerminalOpen{Owner: owner, Cwd: cwd, Cols: 80, Rows: 24, Launcher: launcher})
	if err != nil {
		return "", err
	}
	if s.infos == nil {
		s.infos = map[string]shared.TerminalInfo{}
	}
	s.infos[info.ID] = info
	ws := s.workspaces[owner]
	ws.tabs = slices.Clone(ws.tabs)
	placed := false
	if into != "" {
		for i := range ws.tabs {
			if hasPane(ws.tabs[i].tree, into) {
				ws.tabs[i].tree = replacePane(ws.tabs[i].tree, into, info.ID)
				if ws.tabs[i].focused == into {
					ws.tabs[i].focused = info.ID
				}
				placed = true
				break
			}
		}
	}
	if !placed {
		added := terminalTab{id: newTabID(), tree: pane(info.ID), focused: info.ID}
		ws.tabs = append(ws.tabs, added)
		ws.active = added.id
	}
	if s.workspaces == nil {
		s.workspaces = map[string]terminalWorkspace{}
	}
	s.workspaces[owner] = ws
	if into != "" {
		s.dropChoice(into)
	}
	s.giveKeyboard(info.ID)
	return info.ID, nil
}

// closeTerminal dismisses a choice or closes a live terminal. A choice closed with nothing chosen gives the keyboard
// back to the pane it was split or opened from (a tab of its own goes with it), else to the pane in front.
func (s *terminalSplits) closeTerminal(id string) (bool, error) {
	if isChoice(id) {
		owner, _, located := s.locate(id)
		from := s.choices[id].from
		had := s.focus == id
		s.dropPane(id)
		s.dropChoice(id)
		if located && had {
			next := ""
			if o, _, ok := s.locate(from); from != "" && ok && o == owner {
				next = from
			} else {
				next = s.currentTerminal(owner)
			}
			if next != "" {
				s.focusTerminal(next)
			}
		}
		return true, nil
	}
	if err := s.backend.TerminalClose(id); err != nil {
		return false, err
	}
	owner, _, _ := s.locate(id)
	s.dropPane(id)
	if at := s.currentTerminal(owner); at != "" {
		s.giveKeyboard(at)
	}
	return true, nil
}
