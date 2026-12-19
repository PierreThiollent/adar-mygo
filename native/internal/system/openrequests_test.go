package system

import (
	"path/filepath"
	"slices"
	"testing"
)

// openRequests.test.ts. The Electron window's pauses while a page loads have no counterpart in native UI: a request
// waits only until the window takes them, and again once the window is gone.

func TestOpenRequests(t *testing.T) {
	abs := func(p string) string { a, _ := filepath.Abs(p); return a }

	t.Run("queues requests until the window asks, then pushes them; pausing queues again", func(t *testing.T) {
		var q OpenRequests
		q.Request("/a")
		q.Request("/a") // duplicates collapse while queued
		q.Request("/b/../c")
		var pushed []string
		push := func(p string) { pushed = append(pushed, p) }
		if got := q.Take(push); !slices.Equal(got, []string{abs("/a"), abs("/c")}) {
			t.Errorf("taken %q", got)
		}
		q.Request("/d")
		if !slices.Equal(pushed, []string{abs("/d")}) {
			t.Errorf("pushed %q", pushed)
		}
		q.Pause()
		q.Request("/e")
		if !slices.Equal(pushed, []string{abs("/d")}) {
			t.Errorf("pushed while paused %q", pushed)
		}
		if got := q.Take(push); !slices.Equal(got, []string{abs("/e")}) {
			t.Errorf("taken %q", got)
		}
		q.Request("   ")
		if !slices.Equal(pushed, []string{abs("/d")}) {
			t.Errorf("a blank request: %q", pushed)
		}
	})
}
