package main

import (
	"slices"
	"strings"
	"testing"
)

// mustFuzzy reports missing matches without dereferencing nil.
func mustFuzzy(t *testing.T, q, text string) fuzzyHit {
	t.Helper()
	m := fuzzyMatch(q, text)
	if m == nil {
		t.Errorf("%q did not match %q", q, text)
		return fuzzyHit{}
	}
	return *m
}

// filteredStrings projects results back to their original labels.
func filteredStrings(items []string, q string, limit int) []string {
	var out []string
	for _, r := range fuzzyFilter(items, q, func(s string) string { return s }, limit) {
		out = append(out, r.item)
	}
	return out
}

// TestFuzzyMatch covers fuzzyMatch.
func TestFuzzyMatch(t *testing.T) {
	t.Run("matches everything with an empty query", func(t *testing.T) {
		for _, q := range []string{"", "   "} {
			m := mustFuzzy(t, q, "Push")
			eq(t, "score", m.score, 0)
			eq(t, "indexes", len(m.indexes), 0)
		}
	})
	t.Run("requires an in-order subsequence", func(t *testing.T) {
		eq(t, "psh", fuzzyMatch("psh", "Push") != nil, true)
		eq(t, "hsp", fuzzyMatch("hsp", "Push") == nil, true)
		eq(t, "pushx", fuzzyMatch("pushx", "Push") == nil, true)
		eq(t, "empty", fuzzyMatch("x", "") == nil, true)
	})
	t.Run("is case-insensitive and ignores whitespace in the query", func(t *testing.T) {
		eq(t, "case", mustFuzzy(t, "PUSH", "push").indexes, []int{0, 1, 2, 3})
		mustFuzzy(t, "co ma", "Checkout main")
	})
	t.Run("returns matched indexes for highlighting", func(t *testing.T) {
		eq(t, "pull", mustFuzzy(t, "pull", "Pull (rebase)").indexes, []int{0, 1, 2, 3})
		eq(t, "reb", mustFuzzy(t, "reb", "Pull (rebase)").indexes, []int{6, 7, 8})
	})
	t.Run("prefers word starts over mid-word matches", func(t *testing.T) {
		eq(t, "fa", mustFuzzy(t, "fa", "Fetch All").indexes, []int{0, 6})
		eq(t, "sb", mustFuzzy(t, "sb", "feature/sub-branch").indexes, []int{8, 12})
	})
	t.Run("prefers camelCase humps", func(t *testing.T) {
		eq(t, "gc", mustFuzzy(t, "gc", "openGitConsole").indexes, []int{4, 7})
	})
	t.Run("prefers contiguous runs", func(t *testing.T) {
		eq(t, "contiguous", mustFuzzy(t, "stash", "Stash Changes").score > mustFuzzy(t, "stash", "Set upstream branch: Ash").score, true)
		eq(t, "main", mustFuzzy(t, "main", "remain main").indexes, []int{7, 8, 9, 10})
	})
	t.Run("ranks prefix and exact matches highest", func(t *testing.T) {
		exact := mustFuzzy(t, "push", "Push")
		prefix := mustFuzzy(t, "push", "Push to origin")
		inner := mustFuzzy(t, "push", "Force Push (with lease)")
		eq(t, "exact", exact.score > prefix.score, true)
		eq(t, "prefix", prefix.score > inner.score, true)
	})
	t.Run("handles long texts with the greedy fallback", func(t *testing.T) {
		eq(t, "needle", mustFuzzy(t, "needle", strings.Repeat("a", 600)+"needle").indexes, []int{600, 601, 602, 603, 604, 605})
	})
	t.Run("produces strictly increasing indexes", func(t *testing.T) {
		idx := mustFuzzy(t, "srcmain", "src/renderer/src/main.tsx").indexes
		for i := 1; i < len(idx); i++ {
			eq(t, "increasing", idx[i] > idx[i-1], true)
		}
		eq(t, "length", len(idx), 7)
	})
}

// TestFuzzyFilter covers fuzzyFilter.
func TestFuzzyFilter(t *testing.T) {
	t.Run("returns items in original order for an empty query (respecting limit)", func(t *testing.T) {
		items := []string{"Fetch All", "Pull", "Push", "Pull (rebase)", "Stash Changes", "Pop Stash"}
		eq(t, "all", filteredStrings(items, "", len(items)), items)
		eq(t, "limit", filteredStrings(items, "", 2), items[:2])
	})
	t.Run("sorts by score and drops non-matches", func(t *testing.T) {
		items := []string{"Fetch All", "Pull", "Push", "Pull (rebase)", "Stash Changes", "Pop Stash"}
		got := filteredStrings(items, "pu", len(items))
		eq(t, "first", got[:min(3, len(got))], []string{"Pull", "Push", "Pull (rebase)"})
		eq(t, "excluded", slices.Contains(got, "Fetch All"), false)
	})
	t.Run("keeps original order on ties", func(t *testing.T) {
		items := []string{"b-one", "a-one"}
		eq(t, "ties", filteredStrings(items, "one", 2), items)
	})
	t.Run("applies the limit after sorting", func(t *testing.T) {
		eq(t, "best", filteredStrings([]string{"xx stash", "Stash"}, "stash", 1), []string{"Stash"})
	})
}

// TestHighlightSegments covers highlightSegments.
func TestHighlightSegments(t *testing.T) {
	t.Run("splits text into matched and unmatched runs", func(t *testing.T) {
		eq(t, "runs", highlightSegments("Pull (rebase)", []int{0, 1, 6}), []highlightSegment{{"Pu", true}, {"ll (", false}, {"r", true}, {"ebase)", false}})
	})
	t.Run("handles no matches and empty text", func(t *testing.T) {
		eq(t, "plain", highlightSegments("abc", nil), []highlightSegment{{"abc", false}})
		eq(t, "empty", len(highlightSegments("", nil)), 0)
	})
	t.Run("handles a match at the end", func(t *testing.T) {
		eq(t, "end", highlightSegments("abc", []int{2}), []highlightSegment{{"ab", false}, {"c", true}})
	})
}
