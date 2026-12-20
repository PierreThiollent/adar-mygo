package main

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

func hexSHA(n int) string { return fmt.Sprintf("%040x", n) }

// commitPage is commits from..to-1.
func commitPage(from, to int) []shared.Commit {
	out := []shared.Commit{}
	for i := from; i < to; i++ {
		out = append(out, shared.Commit{SHA: hexSHA(i)})
	}
	return out
}

// fakeLoop is the UI thread and its timers, run by hand: background work and what comes back wait in a queue until
// flush, timers until advance.
type fakeLoop struct {
	queue  []func()
	now    time.Duration
	timers []*fakeTimer
}

type fakeTimer struct {
	at      time.Duration
	f       func()
	stopped bool
}

func (l *fakeLoop) run(work func() bool, done func(bool)) {
	l.queue = append(l.queue, func() {
		ok := work()
		l.queue = append(l.queue, func() { done(ok) })
	})
}

func (l *fakeLoop) after(d time.Duration, f func()) func() {
	t := &fakeTimer{at: l.now + d, f: f}
	l.timers = append(l.timers, t)
	return func() { t.stopped = true }
}

// flush runs what waits in the queue, until it is empty.
func (l *fakeLoop) flush() {
	for len(l.queue) > 0 {
		f := l.queue[0]
		l.queue = l.queue[1:]
		f()
	}
}

// advance moves the clock by d, firing the timers due.
func (l *fakeLoop) advance(d time.Duration) {
	l.now += d
	for {
		i := slices.IndexFunc(l.timers, func(t *fakeTimer) bool { return !t.stopped && t.at <= l.now })
		if i < 0 {
			return
		}
		t := l.timers[i]
		l.timers = slices.Delete(l.timers, i, i+1)
		t.f()
	}
}

// revealHarness is a tab whose history has total commits, paged in pageSize at a time.
type revealHarness struct {
	tab      *revealTab
	loop     *fakeLoop
	revealer *commitRevealer
	total    int
	pageSize int
	// ensure is what EnsureCommitLoaded does; once, when set, replaces it for the next call only.
	ensure, once func(sha string) bool
	ensured      int
	notFound     []string
	failed       []string
}

func (h *revealHarness) loadPage() {
	n := len(h.tab.Commits)
	next := min(h.total, n+h.pageSize)
	h.tab.Commits = append(h.tab.Commits, commitPage(n, next)...)
	h.tab.HasMore = next < h.total
}

// storeEnsure pages like the store's ensureCommitLoaded: until found, the end, or no progress.
func (h *revealHarness) storeEnsure(target string) bool {
	for range 50 {
		if commitLoaded(h.tab.Commits, target) {
			return true
		}
		if !h.tab.HasMore {
			return false
		}
		before := len(h.tab.Commits)
		h.loadPage()
		if len(h.tab.Commits) <= before {
			return false
		}
	}
	return false
}

func newRevealHarness(total, loaded int, target string) *revealHarness {
	h := &revealHarness{
		tab:      &revealTab{Selection: selection{Kind: selectCommit, SHA: target}, Commits: commitPage(0, loaded), HasMore: loaded < total},
		loop:     &fakeLoop{},
		total:    total,
		pageSize: 10,
	}
	h.ensure = h.storeEnsure
	h.revealer = newCommitRevealer(h.deps(func() *revealTab { return h.tab }))
	return h
}

func (h *revealHarness) deps(tab func() *revealTab) revealDeps {
	return revealDeps{
		Tab: tab,
		EnsureCommitLoaded: func(sha string) bool {
			h.ensured++
			if f := h.once; f != nil {
				h.once = nil
				return f(sha)
			}
			return h.ensure(sha)
		},
		Run:        h.loop.run,
		After:      h.loop.after,
		OnNotFound: func(sha string) { h.notFound = append(h.notFound, sha) },
		OnFailed:   func(sha string) { h.failed = append(h.failed, sha) },
		RetryDelay: 250 * time.Millisecond,
		MaxRetries: 3,
	}
}

// quiet checks nothing was reported.
func (h *revealHarness) quiet(t *testing.T) {
	t.Helper()
	if len(h.notFound) > 0 || len(h.failed) > 0 {
		t.Errorf("reported not found %v, failed %v", h.notFound, h.failed)
	}
}

func TestCommitLoaded(t *testing.T) {
	t.Run("matches full shas and prefixes of at least 4 characters", func(t *testing.T) {
		commits := []shared.Commit{{SHA: "abcdef0123"}}
		for _, c := range []struct {
			sha  string
			want bool
		}{{"abcdef0123", true}, {"abcd", true}, {"abc", false}, {"ffff", false}} {
			if got := commitLoaded(commits, c.sha); got != c.want {
				t.Errorf("commitLoaded(%q) = %v", c.sha, got)
			}
		}
	})
}

func TestCommitRevealer(t *testing.T) {
	t.Run("pages a far commit in without any toast", func(t *testing.T) {
		h := newRevealHarness(100, 10, hexSHA(73))
		h.revealer.Start(hexSHA(73))
		eq(t, "revealing", h.revealer.SHA(), hexSHA(73))
		h.loop.flush()
		eq(t, "loaded", commitLoaded(h.tab.Commits, hexSHA(73)), true)
		h.quiet(t)
		// Still pending until the graph finds the row and cancels.
		eq(t, "still revealing", h.revealer.SHA(), hexSHA(73))
		h.revealer.Cancel()
		eq(t, "cancelled", h.revealer.SHA(), "")
	})

	t.Run("reports \"not shown\" only after paging reached the end of the history", func(t *testing.T) {
		h := newRevealHarness(30, 10, hexSHA(999))
		h.revealer.Start(hexSHA(999))
		h.loop.flush()
		eq(t, "has more", h.tab.HasMore, false)
		eq(t, "not found", h.notFound, []string{hexSHA(999)})
		eq(t, "revealing", h.revealer.SHA(), "")
	})

	t.Run("reports at once when everything is loaded and the commit is not there", func(t *testing.T) {
		h := newRevealHarness(10, 10, hexSHA(999))
		h.revealer.Start(hexSHA(999))
		eq(t, "ensured", h.ensured, 0)
		eq(t, "not found", len(h.notFound), 1)
	})

	t.Run("waits for an in-flight refresh instead of reporting (refresh keeps a far selection)", func(t *testing.T) {
		h := newRevealHarness(100, 10, hexSHA(50))
		h.tab.LoadingLog = true
		h.revealer.Start(hexSHA(50))
		eq(t, "ensured", h.ensured, 0)
		// The refresh replaced the page (same length) and finished; there is still more.
		h.tab.Commits = commitPage(0, 10)
		h.tab.LoadingLog = false
		h.revealer.Resume()
		h.loop.flush()
		eq(t, "loaded", commitLoaded(h.tab.Commits, hexSHA(50)), true)
		h.quiet(t)
	})

	t.Run("does not report when paging was interrupted by a refresh; resumes once it settles", func(t *testing.T) {
		h := newRevealHarness(100, 10, hexSHA(80))
		// First call: a refresh starts while paging and the page result is dropped.
		h.once = func(string) bool {
			h.tab.LoadingLog = true
			return false
		}
		h.revealer.Start(hexSHA(80))
		h.loop.flush()
		h.quiet(t)
		eq(t, "revealing", h.revealer.SHA(), hexSHA(80))
		// No retry timer while the refresh is in flight.
		h.loop.advance(5 * time.Second)
		h.loop.flush()
		eq(t, "ensured", h.ensured, 1)
		h.tab.LoadingLog = false
		h.revealer.Resume()
		h.loop.flush()
		eq(t, "loaded", commitLoaded(h.tab.Commits, hexSHA(80)), true)
		h.quiet(t)
	})

	t.Run("waits while another page load is in flight (shared loadMore)", func(t *testing.T) {
		h := newRevealHarness(100, 10, hexSHA(15))
		h.tab.LoadingMore = true
		h.revealer.Start(hexSHA(15))
		eq(t, "ensured", h.ensured, 0)
		// The page in flight lands and brings the commit with it.
		h.loadPage()
		h.tab.LoadingMore = false
		h.revealer.Resume()
		eq(t, "ensured after", h.ensured, 0)
		h.quiet(t)
		eq(t, "revealing", h.revealer.SHA(), hexSHA(15))
	})

	t.Run("retries pages that make no progress, then gives up with a failure (not \"not shown\")", func(t *testing.T) {
		h := newRevealHarness(100, 10, hexSHA(80))
		h.ensure = func(string) bool { return false } // every page load fails
		h.revealer.Start(hexSHA(80))
		h.loop.flush()
		for range 3 {
			h.loop.advance(250 * time.Millisecond)
			h.loop.flush()
		}
		eq(t, "ensured", h.ensured, 4)
		eq(t, "failed", len(h.failed), 1)
		eq(t, "not found", len(h.notFound), 0)
		eq(t, "revealing", h.revealer.SHA(), "")
	})

	t.Run("keeps going while paging makes progress (store page limit)", func(t *testing.T) {
		h := newRevealHarness(200, 10, hexSHA(190))
		// The store stops after 2 pages per call even though more history remains.
		h.ensure = func(target string) bool {
			for range 2 {
				if commitLoaded(h.tab.Commits, target) {
					return true
				}
				h.loadPage()
			}
			return commitLoaded(h.tab.Commits, target)
		}
		h.revealer.Start(hexSHA(190))
		for range 12 {
			h.loop.flush()
			h.loop.advance(250 * time.Millisecond)
		}
		eq(t, "loaded", commitLoaded(h.tab.Commits, hexSHA(190)), true)
		h.quiet(t)
	})

	t.Run("stops silently when the selection changes or it is cancelled mid-paging", func(t *testing.T) {
		h := newRevealHarness(30, 10, hexSHA(999))
		h.revealer.Start(hexSHA(999))
		h.tab.Selection = selection{Kind: selectCommit, SHA: hexSHA(5)}
		h.loop.flush()
		h.quiet(t)
		eq(t, "revealing", h.revealer.SHA(), "")

		c := newRevealHarness(30, 10, hexSHA(999))
		c.revealer.Start(hexSHA(999))
		c.revealer.Cancel()
		c.loop.flush()
		c.quiet(t)
	})

	t.Run("does not start a second paging run for the same commit", func(t *testing.T) {
		h := newRevealHarness(100, 10, hexSHA(60))
		h.revealer.Start(hexSHA(60))
		h.revealer.Start(hexSHA(60))
		h.revealer.Resume()
		h.loop.flush()
		eq(t, "ensured", h.ensured, 1)
	})

	t.Run("switches to a newly selected commit", func(t *testing.T) {
		h := newRevealHarness(100, 10, hexSHA(40))
		h.revealer.Start(hexSHA(40))
		h.tab.Selection = selection{Kind: selectCommit, SHA: hexSHA(90)}
		h.revealer.Start(hexSHA(90))
		eq(t, "revealing", h.revealer.SHA(), hexSHA(90))
		h.loop.flush()
		eq(t, "loaded", commitLoaded(h.tab.Commits, hexSHA(90)), true)
		h.quiet(t)
	})

	t.Run("stops when the tab is closed", func(t *testing.T) {
		h := newRevealHarness(100, 10, hexSHA(40))
		r := newCommitRevealer(h.deps(func() *revealTab { return nil }))
		r.Start(hexSHA(40))
		eq(t, "revealing", r.SHA(), "")
		h.loop.flush()
		eq(t, "ensured", h.ensured, 0)
		h.quiet(t)
	})
}
