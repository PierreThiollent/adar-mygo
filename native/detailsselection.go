package main

import (
	"slices"
)

// pathSelection stores selected paths and an optional range anchor.
type pathSelection struct {
	paths  []string
	anchor string
}

// clickModifiers combine additive selection and range extension.
type clickModifiers struct{ toggle, extend bool }

// applyClick applies a click in display order.
func applyClick(order []string, sel *pathSelection, path string, mods clickModifiers) *pathSelection {
	if sel == nil {
		sel = &pathSelection{}
	}
	if mods.extend && sel.anchor != "" {
		a, b := slices.Index(order, sel.anchor), slices.Index(order, path)
		if a >= 0 && b >= 0 {
			span := order[min(a, b) : max(a, b)+1]
			if !mods.toggle {
				return &pathSelection{slices.Clone(span), sel.anchor}
			}
			paths := slices.Clone(sel.paths)
			for _, v := range span {
				if !slices.Contains(sel.paths, v) {
					paths = append(paths, v)
				}
			}
			return &pathSelection{paths, sel.anchor}
		}
	}
	if !mods.toggle {
		return &pathSelection{[]string{path}, path}
	}
	paths := slices.Clone(sel.paths)
	if i := slices.Index(paths, path); i >= 0 {
		paths = slices.Delete(paths, i, i+1)
		if len(paths) == 0 {
			path = ""
		}
	} else {
		paths = append(paths, path)
	}
	return &pathSelection{paths, path}
}

// pruneSelection drops missing paths without replacing unchanged selections.
func pruneSelection(sel *pathSelection, existing map[string]bool) *pathSelection {
	if sel == nil {
		return nil
	}
	paths := slices.DeleteFunc(slices.Clone(sel.paths), func(s string) bool { return !existing[s] })
	a := sel.anchor
	if len(paths) == len(sel.paths) && (a == "" || existing[a]) {
		return sel
	}
	if !existing[a] {
		a = ""
		if len(paths) > 0 {
			a = paths[len(paths)-1]
		}
	}
	return &pathSelection{paths, a}
}

// targetsOf resolves the paths affected by an action.
func targetsOf(sel *pathSelection, path string, order []string) []string {
	if sel == nil || !slices.Contains(sel.paths, path) {
		return []string{path}
	}
	if order == nil {
		return slices.Clone(sel.paths)
	}
	set := map[string]bool{}
	for _, p := range sel.paths {
		set[p] = true
	}
	return slices.DeleteFunc(slices.Clone(order), func(p string) bool { return !set[p] })
}

// selectAll selects the whole list and anchors its first entry.
func selectAll(order []string) *pathSelection {
	s := &pathSelection{paths: slices.Clone(order)}
	if len(order) > 0 {
		s.anchor = order[0]
	}
	return s
}
