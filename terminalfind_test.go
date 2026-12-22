package main

import (
	"testing"

	"github.com/egoist/mygo/plugins/terminal"
)

func TestTermFindCount(t *testing.T) {
	for _, c := range []struct {
		st   terminal.SearchStatus
		want string
	}{
		{terminal.SearchStatus{}, ""},
		{terminal.SearchStatus{Text: "x", Searching: true}, "…"},
		{terminal.SearchStatus{Text: "x"}, "No results"},
		{terminal.SearchStatus{Text: "x", Total: 3, Selected: 2}, "2 of 3"},
		{terminal.SearchStatus{Text: "x", Total: 3, Searching: true}, "1 of 3+"},
	} {
		if got := termFindCount(c.st); got != c.want {
			t.Errorf("termFindCount(%+v) = %q, want %q", c.st, got, c.want)
		}
	}
}
