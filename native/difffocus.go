package main

// diffFocus records the active control and its containing roles. MyGo focus
// signals will supply these properties rather than querying a DOM.
type diffFocus struct {
	control                               string
	editable, insideDiff                  bool
	listbox, tree, grid, dialog, backdrop bool
	details, leftPanel, rightPanel        bool
}

// shouldTakeFocus reports whether opening a diff may move keyboard focus.
func shouldTakeFocus(active *diffFocus) bool {
	// not ported
	return false
}
