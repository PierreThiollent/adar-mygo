package main

import (
	"reflect"
	"testing"
)

// checkModel compares a renderer result with its expected value.
func checkModel[T any](t *testing.T, got, want T) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %#v, want %#v", got, want)
	}
}

// TestSummarizeList covers summarizeList.
func TestSummarizeList(t *testing.T) {
	t.Run("joins short lists and counts the rest of long ones", func(t *testing.T) {
		for _, tc := range []struct {
			items []string
			max   int
			want  string
		}{
			{nil, 3, ""}, {[]string{"a"}, 3, "a"}, {[]string{"a", "b"}, 3, "a and b"}, {[]string{"a", "b", "c"}, 3, "a, b and c"}, {[]string{"a", "b", "c", "d", "e"}, 3, "a, b, c and 2 more"}, {[]string{"a", "b", "c"}, 2, "a, b and 1 more"},
		} {
			if got := summarizeList(tc.items, tc.max); got != tc.want {
				t.Errorf("summarizeList(%q, %d) = %q, want %q", tc.items, tc.max, got, tc.want)
			}
		}
	})
}
