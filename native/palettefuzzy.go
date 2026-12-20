package main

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

// fuzzyMatch scores an ordered subsequence or returns nil.
func fuzzyMatch(query, text string) *fuzzyHit {
	// not ported
	return nil
}

// fuzzyFilter ranks matching items stably before limiting the list.
func fuzzyFilter[T any](items []T, query string, getText func(T) string, limit int) []fuzzyResult[T] {
	// not ported
	return nil
}

// highlightSegments splits the text at highlight boundaries.
func highlightSegments(text string, indexes []int) []highlightSegment {
	// not ported
	return nil
}
