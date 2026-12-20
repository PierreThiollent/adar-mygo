package main

import (
	"errors"
	"fmt"
	"sync"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// errStaleHistory identifies an entry whose recorded HEAD no longer matches.
var errStaleHistory = errors.New("repository changed since history entry")

// historyEntry records the two actions and their expected starting positions.
type historyEntry struct {
	label               string
	undo, redo          func() error
	head, headAfterUndo *shared.HeadInfo
}

// repoHistory holds one tab's history. MyGo will publish stack and busy changes
// to the tab's signals via c.Post after repository operations finish.
type repoHistory struct {
	path                 string
	currentHead          func(string) (shared.HeadInfo, error)
	mu                   sync.Mutex
	undoStack, redoStack []historyEntry
	busy                 bool
}

// maxHistory is how many actions a tab can undo.
const maxHistory = 50

// sameHead reports whether two HEADs are the same commit on the same branch.
func sameHead(a, b shared.HeadInfo) bool {
	str := func(p *string) string {
		if p == nil {
			return ""
		}
		return *p
	}
	return str(a.SHA) == str(b.SHA) && str(a.Branch) == str(b.Branch)
}

// pushHistory records a completed action and invalidates redo.
func (h *repoHistory) pushHistory(entry historyEntry) {
	// Where HEAD is right after the action: undo only runs from exactly there.
	if entry.head == nil && h.currentHead != nil {
		if head, err := h.currentHead(h.path); err == nil {
			entry.head = &head
		}
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.undoStack = append(h.undoStack[max(0, len(h.undoStack)-(maxHistory-1)):], entry)
	h.redoStack = nil
}

// canUndo and canRedo report whether there is something to undo or redo.
func (h *repoHistory) canUndo() bool { h.mu.Lock(); defer h.mu.Unlock(); return len(h.undoStack) > 0 }
func (h *repoHistory) canRedo() bool { h.mu.Lock(); defer h.mu.Unlock(); return len(h.redoStack) > 0 }

// step runs the last entry of one stack, from the HEAD it expects, and moves it to the other stack; ok is false
// when there is nothing to do or another undo or redo still runs.
func (h *repoHistory) step(redo bool) (bool, error) {
	h.mu.Lock()
	from := &h.undoStack
	if redo {
		from = &h.redoStack
	}
	if len(*from) == 0 || h.busy {
		h.mu.Unlock()
		return false, nil
	}
	entry := (*from)[len(*from)-1]
	h.busy = true
	h.mu.Unlock()
	defer func() { h.mu.Lock(); h.busy = false; h.mu.Unlock() }()

	expected, run := entry.head, entry.undo
	if redo {
		expected, run = entry.headAfterUndo, entry.redo
	}
	if expected != nil && h.currentHead != nil {
		now, err := h.currentHead(h.path)
		if err != nil {
			return false, err
		}
		if !sameHead(*expected, now) {
			return false, fmt.Errorf("%w: %s", errStaleHistory, entry.label)
		}
	}
	if err := run(); err != nil {
		return false, err
	}
	var after *shared.HeadInfo
	if h.currentHead != nil {
		if now, err := h.currentHead(h.path); err == nil {
			after = &now
		}
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if redo {
		entry.head = after
		h.redoStack = h.redoStack[:len(h.redoStack)-1]
		h.undoStack = append(h.undoStack, entry)
	} else {
		entry.headAfterUndo = after
		h.undoStack = h.undoStack[:len(h.undoStack)-1]
		h.redoStack = append(h.redoStack, entry)
	}
	return true, nil
}

// undo reverses the latest action if HEAD still matches and the tab is idle.
func (h *repoHistory) undo() (bool, error) { return h.step(false) }

// redo reapplies the latest undone action from its recorded HEAD.
func (h *repoHistory) redo() (bool, error) { return h.step(true) }
