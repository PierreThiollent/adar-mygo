package main

import (
	"testing"

	"github.com/PierreThiollent/adar-mygo/internal/shared"
)

// TestSameScopeSameTarget covers sameScope / sameTarget.
func TestSameScopeSameTarget(t *testing.T) {
	t.Run("compares kind and revision, and path for sameTarget", func(t *testing.T) {
		x := shared.DiffTarget{Kind: "commit", SHA: "x", Path: "a.ts"}
		other := shared.DiffTarget{Kind: "commit", SHA: "x", Path: "b.ts"}
		eq(t, "path", sameScope(x, other), true)
		eq(t, "sha", sameScope(x, shared.DiffTarget{Kind: "commit", SHA: "y", Path: "a.ts"}), false)
		eq(t, "kind", sameScope(x, shared.DiffTarget{Kind: "staged", Path: "a.ts"}), false)
		eq(t, "rename", sameTarget(&x, &shared.DiffTarget{Kind: "commit", SHA: "x", Path: "a.ts", OldPath: "old.ts"}), true)
		eq(t, "different", sameTarget(&x, &other), false)
		eq(t, "nil", sameTarget(nil, &x), false)
	})
	t.Run("handles every target kind", func(t *testing.T) {
		u := shared.DiffTarget{Kind: "unstaged", Path: "a"}
		eq(t, "unstaged", sameScope(u, shared.DiffTarget{Kind: "unstaged", Path: "b"}), true)
		eq(t, "staged", sameScope(shared.DiffTarget{Kind: "staged", Path: "a"}, u), false)
		c := shared.DiffTarget{Kind: "compare", From: "a", To: "b", Path: "p"}
		eq(t, "compare", sameScope(c, shared.DiffTarget{Kind: "compare", From: "a", To: "b", Path: "q"}), true)
		eq(t, "reverse", sameScope(c, shared.DiffTarget{Kind: "compare", From: "b", To: "a", Path: "p"}), false)
		eq(t, "stash", sameScope(shared.DiffTarget{Kind: "stash", Index: new(0), Path: "p"}, shared.DiffTarget{Kind: "stash", Index: new(1), Path: "p"}), false)
	})
	t.Run("activePathIn returns the open path only for the same list", func(t *testing.T) {
		sample := shared.DiffTarget{Kind: "stash", Index: new(2)}
		eq(t, "active", activePathIn(&shared.DiffTarget{Kind: "stash", Index: new(2), Path: "x"}, sample), "x")
		eq(t, "other", activePathIn(&shared.DiffTarget{Kind: "stash", Index: new(0), Path: "x"}, sample), "")
		eq(t, "none", activePathIn(nil, sample), "")
	})
}

// TestSumStatsUniquePathCount covers sumStats / uniquePathCount.
func TestSumStatsUniquePathCount(t *testing.T) {
	t.Run("counts each path once across lists", func(t *testing.T) {
		eq(t, "unique", uniquePathCount([]shared.FileChange{{Path: "a"}, {Path: "b"}}, []shared.FileChange{{Path: "a"}}, nil), 2)
		eq(t, "empty", uniquePathCount(), 0)
	})
}

// TestMakeTargetBlameRev covers makeTarget / blameRev.
func TestMakeTargetBlameRev(t *testing.T) {
	t.Run("builds diff targets for each scope", func(t *testing.T) {
		c := changeScope{kind: "commit", sha: "s"}
		eq(t, "commit", makeTarget(c, shared.FileChange{Path: "a"}), shared.DiffTarget{Kind: "commit", SHA: "s", Path: "a"})
		eq(t, "rename", makeTarget(c, shared.FileChange{Path: "b", OldPath: "a"}), shared.DiffTarget{Kind: "commit", SHA: "s", Path: "b", OldPath: "a"})
		eq(t, "compare", makeTarget(changeScope{kind: "compare", from: "x", to: "y"}, shared.FileChange{Path: "a"}), shared.DiffTarget{Kind: "compare", From: "x", To: "y", Path: "a"})
		eq(t, "stash", makeTarget(changeScope{kind: "stash", index: 1, sha: "s", baseSHA: "b"}, shared.FileChange{Path: "a", OldPath: "z"}), shared.DiffTarget{Kind: "stash", Index: new(1), Path: "a"})
	})
}

// TestWithRenameSources covers withRenameSources.
func TestWithRenameSources(t *testing.T) {
	t.Run("adds the original path of selected renames", func(t *testing.T) {
		files := []shared.FileChange{{Path: "src/new.ts", OldPath: "src/old.ts", Status: "renamed"}, {Path: "src/copy.ts", OldPath: "src/orig.ts", Status: "copied"}, {Path: "README.md", Status: "modified"}}
		eq(t, "paths", withRenameSources([]string{"src/new.ts", "README.md"}, files), []string{"src/new.ts", "README.md", "src/old.ts"})
	})
	t.Run("leaves copies and unrelated entries alone, without duplicates", func(t *testing.T) {
		files := []shared.FileChange{{Path: "src/new.ts", OldPath: "src/old.ts", Status: "renamed"}, {Path: "src/copy.ts", OldPath: "src/orig.ts", Status: "copied"}, {Path: "README.md", Status: "modified"}}
		eq(t, "paths", withRenameSources([]string{"src/copy.ts"}, files), []string{"src/copy.ts"})
		eq(t, "paths", withRenameSources([]string{"src/new.ts", "src/old.ts"}, files), []string{"src/new.ts", "src/old.ts"})
		eq(t, "paths", withRenameSources([]string{"README.md"}, files), []string{"README.md"})
	})
}
