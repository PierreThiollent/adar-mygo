package main

import (
	"cmp"
	"math"
	"slices"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// changeScope identifies the revisions behind a read-only list of changes.
type changeScope struct {
	kind                   shared.DiffTargetKind
	sha, baseSHA, from, to string
	index                  int
}

// statBlockCounts describes the coloured and neutral blocks in a diff summary.
type statBlockCounts struct{ add, del, neutral int }

// changeStats totals the changed lines across files.
type changeStats struct{ additions, deletions int }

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

// orderPair places the older revision first.
func orderPair(commits []shared.Commit, a, b string) [2]string {
	pa, pb := graphPosition(commits, a), graphPosition(commits, b)
	if pa == pb || pa > pb {
		return [2]string{a, b}
	}
	return [2]string{b, a}
}

// graphPosition is a commit's place in the graph, newest first; past the end when it is not loaded.
func graphPosition(commits []shared.Commit, sha string) int {
	if i := slices.IndexFunc(commits, func(c shared.Commit) bool { return c.SHA == sha }); i >= 0 {
		return i
	}
	return math.MaxInt
}

// detailsOldestFirst orders hashes including those absent from the loaded graph.
func detailsOldestFirst(commits []shared.Commit, shas []string) []string {
	out := slices.Clone(shas)
	slices.SortStableFunc(out, func(x, y string) int { return cmp.Compare(graphPosition(commits, y), graphPosition(commits, x)) })
	return out
}

// statBlocks allocates a fixed number of diff blocks.
func statBlocks(additions, deletions, blocks int) statBlockCounts {
	a, d := max(0, additions), max(0, deletions)
	total := a + d
	if total == 0 {
		return statBlockCounts{neutral: blocks}
	}
	// Fewer filled blocks for tiny changes, so the bar tells the size as well as the ratio.
	filled := min(blocks, max(1, int(math.Ceil(math.Log10(float64(total+1))*float64(blocks)/3))))
	add := int(math.Round(float64(a) / float64(total) * float64(filled)))
	if a > 0 && add == 0 {
		add = 1
	}
	if d > 0 && add == filled {
		add = filled - 1
	}
	add = min(add, filled)
	return statBlockCounts{add: add, del: filled - add, neutral: blocks - filled}
}

// sumStats totals known line counts.
func sumStats(files []shared.FileChange) changeStats {
	var out changeStats
	for _, f := range files {
		out.additions += deref(f.Additions)
		out.deletions += deref(f.Deletions)
	}
	return out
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

// blameRev chooses the revision that contains the file.
func blameRev(scope changeScope, status shared.FileStatusCode) string {
	deleted := status == shared.FileStatusDeleted
	switch scope.kind {
	case shared.DiffCompare:
		if deleted {
			return scope.from
		}
		return scope.to
	case shared.DiffStash:
		if deleted {
			return scope.baseSHA
		}
		return scope.sha
	}
	if deleted {
		return scope.sha + "^"
	}
	return scope.sha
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
