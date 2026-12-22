package main

import (
	"slices"

	"github.com/PierreThiollent/adar-mygo/internal/shared"
)

// changeScope identifies the revisions behind a read-only list of changes.
type changeScope struct {
	kind                   shared.DiffTargetKind
	sha, baseSHA, from, to string
	index                  int
}

// sameScope compares target kinds and revisions.
func sameScope(a, b shared.DiffTarget) bool {
	if a.Kind != b.Kind {
		return false
	}
	switch a.Kind {
	case shared.DiffCommit:
		return a.SHA == b.SHA
	case shared.DiffCompare:
		return a.From == b.From && a.To == b.To
	case shared.DiffStash:
		return deref(a.Index) == deref(b.Index)
	}
	return true
}

// sameTarget compares scope and current path.
func sameTarget(a, b *shared.DiffTarget) bool {
	return a != nil && b != nil && a.Path == b.Path && sameScope(*a, *b)
}

// activePathIn returns the open path within a matching scope.
func activePathIn(current *shared.DiffTarget, sample shared.DiffTarget) string {
	if current == nil || !sameScope(*current, sample) {
		return ""
	}
	return current.Path
}

// uniquePathCount counts distinct paths across lists.
func uniquePathCount(lists ...[]shared.FileChange) int {
	seen := map[string]bool{}
	for _, list := range lists {
		for _, f := range list {
			seen[f.Path] = true
		}
	}
	return len(seen)
}

// makeTarget constructs a diff target for a listed file.
func makeTarget(scope changeScope, file shared.FileChange) shared.DiffTarget {
	switch scope.kind {
	case shared.DiffCompare:
		return shared.DiffTarget{Kind: shared.DiffCompare, From: scope.from, To: scope.to, Path: file.Path, OldPath: file.OldPath}
	case shared.DiffStash:
		index := scope.index
		return shared.DiffTarget{Kind: shared.DiffStash, Index: &index, Path: file.Path}
	}
	return shared.DiffTarget{Kind: shared.DiffCommit, SHA: scope.sha, Path: file.Path, OldPath: file.OldPath}
}

// withRenameSources includes original paths for selected renames.
func withRenameSources(paths []string, files []shared.FileChange) []string {
	wanted := map[string]bool{}
	for _, p := range paths {
		wanted[p] = true
	}
	out := slices.Clone(paths)
	for _, f := range files {
		if f.Status == shared.FileStatusRenamed && f.OldPath != "" && wanted[f.Path] && !wanted[f.OldPath] {
			wanted[f.OldPath] = true
			out = append(out, f.OldPath)
		}
	}
	return out
}
