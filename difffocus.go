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
// Yes when nothing in particular has the focus; no when the user is in a text field, already in the diff, or in a
// list, tree, panel or dialog that keeps the keyboard.
func shouldTakeFocus(active *diffFocus) bool {
	if active == nil || active.control == "" || active.control == "body" || active.control == "html" {
		return true
	}
	if active.insideDiff {
		return false
	}
	switch active.control {
	case "input", "textarea", "select":
		return false
	}
	if active.editable {
		return false
	}
	return !(active.listbox || active.tree || active.grid || active.dialog || active.backdrop || active.details || active.leftPanel || active.rightPanel)
}
