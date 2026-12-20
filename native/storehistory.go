package main

import (
	"errors"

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
	undoStack, redoStack []historyEntry
	busy                 bool
}

// pushHistory records a completed action and invalidates redo.
func (h *repoHistory) pushHistory(entry historyEntry) {
	// not ported
}

// undo reverses the latest action if HEAD still matches and the tab is idle.
func (h *repoHistory) undo() (bool, error) {
	// not ported
	return false, nil
}

// redo reapplies the latest undone action from its recorded HEAD.
func (h *repoHistory) redo() (bool, error) {
	// not ported
	return false, nil
}
