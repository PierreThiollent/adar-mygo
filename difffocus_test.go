package main

import "testing"

// TestShouldTakeFocus covers shouldTakeFocus.
func TestShouldTakeFocus(t *testing.T) {
	t.Run("takes the focus when nothing in particular has it", func(t *testing.T) {
		eq(t, "no focus", shouldTakeFocus(nil), true)
		eq(t, "unknown", shouldTakeFocus(&diffFocus{}), true)
		for _, control := range []string{"body", "html"} {
			eq(t, control, shouldTakeFocus(&diffFocus{control: control}), true)
		}
	})
	t.Run("leaves the focus in the right panel file list so arrow keys keep walking the files", func(t *testing.T) {
		eq(t, "file list", shouldTakeFocus(&diffFocus{control: "div", listbox: true, details: true, rightPanel: true}), false)
	})
	t.Run("leaves the focus in the left panel tree, the graph and dialogs", func(t *testing.T) {
		for _, focus := range []diffFocus{{control: "div", tree: true, leftPanel: true}, {control: "div", grid: true}, {control: "button", dialog: true, backdrop: true}, {control: "button", rightPanel: true}} {
			eq(t, focus.control, shouldTakeFocus(&focus), false)
		}
	})
	t.Run("never steals the focus from a text field", func(t *testing.T) {
		for _, focus := range []diffFocus{{control: "input"}, {control: "textarea"}, {control: "select"}, {control: "div", editable: true}} {
			eq(t, focus.control, shouldTakeFocus(&focus), false)
		}
	})
	t.Run("takes the focus from other places (e.g. a toolbar button)", func(t *testing.T) {
		eq(t, "toolbar", shouldTakeFocus(&diffFocus{control: "button"}), true)
	})
	t.Run("does nothing when the focus is already inside the diff", func(t *testing.T) {
		eq(t, "inside", shouldTakeFocus(&diffFocus{control: "div", insideDiff: true}), false)
		eq(t, "outside", shouldTakeFocus(&diffFocus{control: "button"}), true)
	})
}
