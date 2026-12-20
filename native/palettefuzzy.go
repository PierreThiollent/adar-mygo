package main

// The fuzzy matcher of the command palette and the branch picker (src/renderer/src/components/palette/fuzzy.ts).
// A query matches a text when its characters (case aside, its blanks ignored) appear in order in the text. Among the
// alignments, the one scoring best wins: bonuses at word starts (the text's start, after a separator, camelCase
// humps) and for runs of consecutive characters, small penalties for gaps. Positions are in runes.

import (
	"slices"
	"strings"
	"unicode"
)

// fuzzyHit records a match's rank and highlight positions.
type fuzzyHit struct {
	score   int
	indexes []int
}

// fuzzyResult associates a match with its original item.
type fuzzyResult[T any] struct {
	item T
	fuzzyHit
}

// highlightSegment is a run with a uniform highlight state.
type highlightSegment struct {
	text  string
	match bool
}

const (
	fuzzyNeg            = -1_000_000_000
	gapLeading          = -3
	gapTrailing         = -1
	gapInner            = -10
	bonusConsecutive    = 1000
	bonusStart          = 1000
	bonusSeparator      = 900
	bonusWord           = 800
	bonusCamel          = 700
	bonusDot            = 500
	bonusPrefix         = 3000
	bonusExact          = 6000
	bonusCase           = 2
	maxFuzzyAlignLength = 512
)

func isWordBreak(r rune) bool { return strings.ContainsRune(" -_:([@\t", r) }

// positionBonus is the bonus for matching text[i].
func positionBonus(text []rune, i int) int {
	if i == 0 {
		return bonusStart
	}
	prev := text[i-1]
	switch {
	case prev == '/' || prev == '\\':
		return bonusSeparator
	case isWordBreak(prev):
		return bonusWord
	case prev == '.':
		return bonusDot
	case unicode.IsLower(prev) && unicode.IsUpper(text[i]):
		return bonusCamel
	}
	return 0
}

func withoutBlanks(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, s)
}

// fuzzyMatch scores text against query, nil when it does not match; an empty query matches everything with 0.
func fuzzyMatch(query, text string) *fuzzyHit {
	qRaw := []rune(withoutBlanks(query))
	if len(qRaw) == 0 {
		return &fuzzyHit{}
	}
	q := []rune(strings.ToLower(string(qRaw)))
	orig := []rune(text)
	t := []rune(strings.ToLower(text))
	if len(q) > len(t) || len(t) != len(orig) || len(q) != len(qRaw) {
		// Lower-casing changed the length (rare letters): match the lower-case forms only.
		orig = t
	}
	if len(q) > len(t) {
		return nil
	}
	var indexes []int
	if len(t) > maxFuzzyAlignLength {
		indexes = greedyAlign(q, t)
	} else {
		indexes = dpAlign(q, t, orig)
	}
	if indexes == nil {
		return nil
	}
	score := 0
	for i, j := range indexes {
		if i > 0 && indexes[i-1] == j-1 {
			score += bonusConsecutive
		} else {
			score += positionBonus(orig, j)
		}
		if i == 0 {
			score += j * gapLeading
		} else {
			score += (j - indexes[i-1] - 1) * gapInner
		}
		if i < len(qRaw) && orig[j] == qRaw[i] {
			score += bonusCase
		}
	}
	score += (len(t) - 1 - indexes[len(indexes)-1]) * gapTrailing
	if strings.HasPrefix(string(t), string(q)) {
		score += bonusPrefix
	}
	if string(t) == string(q) {
		score += bonusExact
	}
	return &fuzzyHit{score: score, indexes: indexes}
}

// dpAlign is the best alignment, by dynamic programming.
func dpAlign(q, t, original []rune) []int {
	n, m := len(q), len(t)
	D := make([][]int, n)
	M := make([][]int, n)
	bonus := make([]int, m)
	for j := range m {
		bonus[j] = positionBonus(original, j)
	}
	for i := range n {
		Di, Mi := make([]int, m), make([]int, m)
		gap := gapInner
		if i == n-1 {
			gap = gapTrailing
		}
		prev := fuzzyNeg
		for j := range m {
			Di[j] = fuzzyNeg
			if q[i] == t[j] {
				s := fuzzyNeg
				if i == 0 {
					s = j*gapLeading + bonus[j]
				} else if j > 0 {
					if M[i-1][j-1] > fuzzyNeg {
						s = M[i-1][j-1] + bonus[j]
					}
					if D[i-1][j-1] > fuzzyNeg {
						s = max(s, D[i-1][j-1]+bonusConsecutive)
					}
				}
				Di[j] = s
				if prev > fuzzyNeg {
					prev = max(s, prev+gap)
				} else {
					prev = s
				}
			} else if prev > fuzzyNeg {
				prev += gap
			}
			Mi[j] = prev
		}
		D[i], M[i] = Di, Mi
	}
	if M[n-1][m-1] <= fuzzyNeg {
		return nil
	}
	out := make([]int, n)
	for i := range out {
		out[i] = -1
	}
	matchRequired := false
	j := m - 1
	for i := n - 1; i >= 0; i-- {
		for ; j >= 0; j-- {
			d := D[i][j]
			if d > fuzzyNeg && (matchRequired || d == M[i][j]) {
				matchRequired = i > 0 && j > 0 && D[i-1][j-1] > fuzzyNeg && d == D[i-1][j-1]+bonusConsecutive
				out[i] = j
				j--
				break
			}
		}
	}
	if slices.Contains(out, -1) {
		return nil
	}
	return out
}

// greedyAlign aligns left to right, for very long texts.
func greedyAlign(q, t []rune) []int {
	var out []int
	j := 0
	for _, c := range q {
		k := slices.Index(t[j:], c)
		if k < 0 {
			return nil
		}
		out = append(out, j+k)
		j += k + 1
	}
	return out
}

// fuzzyFilter keeps the items that match, best first (ties keep their order), at most limit (no limit when 0 or
// less).
func fuzzyFilter[T any](items []T, query string, getText func(T) string, limit int) []fuzzyResult[T] {
	if limit <= 0 {
		limit = len(items)
	}
	out := []fuzzyResult[T]{}
	if withoutBlanks(query) == "" {
		for _, it := range items[:min(limit, len(items))] {
			out = append(out, fuzzyResult[T]{item: it})
		}
		return out
	}
	for _, it := range items {
		if m := fuzzyMatch(query, getText(it)); m != nil {
			out = append(out, fuzzyResult[T]{item: it, fuzzyHit: *m})
		}
	}
	slices.SortStableFunc(out, func(a, b fuzzyResult[T]) int { return b.score - a.score })
	return out[:min(limit, len(out))]
}

// highlightSegments splits text into matched and unmatched runs (indexes in runes).
func highlightSegments(text string, indexes []int) []highlightSegment {
	if text == "" {
		return nil
	}
	if len(indexes) == 0 {
		return []highlightSegment{{text, false}}
	}
	var out []highlightSegment
	var cur []rune
	rs := []rune(text)
	curMatch := slices.Contains(indexes, 0)
	for i, r := range rs {
		m := slices.Contains(indexes, i)
		if m != curMatch && len(cur) > 0 {
			out = append(out, highlightSegment{string(cur), curMatch})
			cur = nil
		}
		curMatch = m
		cur = append(cur, r)
	}
	if len(cur) > 0 {
		out = append(out, highlightSegment{string(cur), curMatch})
	}
	return out
}
