package main

// pathSelection stores selected paths and an optional range anchor.
type pathSelection struct {
	paths  []string
	anchor string
}

// clickModifiers combine additive selection and range extension.
type clickModifiers struct{ toggle, extend bool }

// applyClick applies a click in display order.
func applyClick(order []string, sel *pathSelection, path string, mods clickModifiers) *pathSelection {
	// not ported
	return nil
}

// pruneSelection drops missing paths without replacing unchanged selections.
func pruneSelection(sel *pathSelection, existing map[string]bool) *pathSelection {
	// not ported
	return nil
}

// targetsOf resolves the paths affected by an action.
func targetsOf(sel *pathSelection, path string, order []string) []string {
	// not ported
	return nil
}

// selectAll selects the whole list and anchors its first entry.
func selectAll(order []string) *pathSelection {
	// not ported
	return nil
}
