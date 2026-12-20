package main

import (
	"testing"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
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

// TestOrderPair covers orderPair.
func TestOrderPair(t *testing.T) {
	t.Run("returns [older, newer] by graph position", func(t *testing.T) {
		commits := []shared.Commit{{SHA: "c3"}, {SHA: "c2"}, {SHA: "c1"}}
		eq(t, "pair", orderPair(commits, "c3", "c1"), [2]string{"c1", "c3"})
		eq(t, "pair", orderPair(commits, "c1", "c3"), [2]string{"c1", "c3"})
		eq(t, "pair", orderPair(commits, "c2", "c3"), [2]string{"c2", "c3"})
	})
	t.Run("treats unknown commits as older and keeps order for ties", func(t *testing.T) {
		commits := []shared.Commit{{SHA: "c3"}, {SHA: "c2"}, {SHA: "c1"}}
		eq(t, "pair", orderPair(commits, "c3", "zz"), [2]string{"zz", "c3"})
		eq(t, "pair", orderPair(commits, "x", "y"), [2]string{"x", "y"})
	})
}

// TestOldestFirst covers oldestFirst.
func TestOldestFirst(t *testing.T) {
	t.Run("sorts by reverse graph order", func(t *testing.T) {
		commits := []shared.Commit{{SHA: "c3"}, {SHA: "c2"}, {SHA: "c1"}}
		eq(t, "order", detailsOldestFirst(commits, []string{"c3", "c1", "c2"}), []string{"c1", "c2", "c3"})
	})
	t.Run("puts unknown shas first (oldest)", func(t *testing.T) {
		commits := []shared.Commit{{SHA: "c3"}, {SHA: "c2"}, {SHA: "c1"}}
		eq(t, "unknown", detailsOldestFirst(commits, []string{"c3", "zz"}), []string{"zz", "c3"})
	})
}

// TestStatBlocks covers statBlocks.
func TestStatBlocks(t *testing.T) {
	t.Run("is all neutral without changes", func(t *testing.T) {
		eq(t, "empty", statBlocks(0, 0, 5), statBlockCounts{neutral: 5})
	})
	t.Run("always totals the block count", func(t *testing.T) {
		for _, pair := range [][2]int{{1, 0}, {0, 1}, {5, 5}, {100, 3}, {3, 1000}, {123456, 654321}} {
			a, d := pair[0], pair[1]
			b := statBlocks(a, d, 5)
			if b.add+b.del+b.neutral != 5 || a > 0 && b.add <= 0 || d > 0 && a+d > 10 && b.del <= 0 {
				t.Errorf("statBlocks(%d,%d) = %+v", a, d, b)
			}
		}
	})
	t.Run("fills more blocks for bigger changes", func(t *testing.T) {
		eq(t, "size", statBlocks(1, 0, 5).neutral > statBlocks(1000, 0, 5).neutral, true)
		eq(t, "add", statBlocks(1000, 0, 5), statBlockCounts{add: 5})
		eq(t, "del", statBlocks(0, 1000, 5), statBlockCounts{del: 5})
	})
}

// TestSumStatsUniquePathCount covers sumStats / uniquePathCount.
func TestSumStatsUniquePathCount(t *testing.T) {
	t.Run("sums additions and deletions, treating missing values as 0", func(t *testing.T) {
		files := []shared.FileChange{{Path: "a", Status: "modified", Additions: new(3), Deletions: new(1)}, {Path: "b", Status: "added"}, {Path: "c", Status: "deleted", Deletions: new(10)}}
		eq(t, "stats", sumStats(files), changeStats{3, 11})
	})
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
	t.Run("blames deleted files on the side that still has them", func(t *testing.T) {
		c := changeScope{kind: "commit", sha: "s"}
		compare := changeScope{kind: "compare", from: "x", to: "y"}
		stash := changeScope{kind: "stash", sha: "s", baseSHA: "b"}
		for _, tc := range []struct {
			scope  changeScope
			status shared.FileStatusCode
			want   string
		}{{c, "modified", "s"}, {c, "deleted", "s^"}, {compare, "added", "y"}, {compare, "deleted", "x"}, {stash, "deleted", "b"}, {stash, "modified", "s"}} {
			eq(t, string(tc.status), blameRev(tc.scope, tc.status), tc.want)
		}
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
