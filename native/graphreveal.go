package main

// Revealing a selected commit not loaded yet (picked in the left panel or by search far down a big history): page
// history in until it is loaded (the graph then scrolls to it), and report it as not shown only when paging truly
// reached the end of the history without finding it.

import (
	"strings"
	"time"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// revealTab is what the revealer reads of a tab.
type revealTab struct {
	Selection selection
	Commits   []shared.Commit
	HasMore   bool
	// LoadingLog and LoadingMore say a refresh or a page load is in flight.
	LoadingLog  bool
	LoadingMore bool
}

// revealDeps is what a revealer works with.
type revealDeps struct {
	// Tab is the tab as it is now, nil once it is closed.
	Tab func() *revealTab
	// EnsureCommitLoaded pages history in (the store's) and reports whether the commit is loaded; it blocks, so
	// Run runs it.
	EnsureCommitLoaded func(sha string) bool
	// Run runs work in the background and done with its result back on the UI thread (MyGo: a goroutine, then
	// c.Post).
	Run func(work func() bool, done func(bool))
	// After calls f on the UI thread after d; stop cancels it.
	After func(d time.Duration, f func()) (stop func())
	// OnNotFound: paging reached the end of the history without the commit (a hidden or filtered branch).
	OnNotFound func(sha string)
	// OnFailed: paging kept failing before the end of the history.
	OnFailed func(sha string)
	// RetryDelay is the wait before retrying a page load that made no progress (250ms when 0).
	RetryDelay time.Duration
	// MaxRetries is how many retries without progress before giving up (3 when 0).
	MaxRetries int
}

// commitRevealer pages a selected commit in. Its methods run on the UI thread.
type commitRevealer struct {
	deps    revealDeps
	pending *pendingReveal
	stop    func()
}

// A fresh request has a distinct identity even if the same SHA is selected again.
type pendingReveal struct {
	sha      string
	running  bool
	attempts int
}

// newCommitRevealer is a revealer that does nothing until started.
func newCommitRevealer(deps revealDeps) *commitRevealer {
	if deps.RetryDelay == 0 {
		deps.RetryDelay = 250 * time.Millisecond
	}
	if deps.MaxRetries == 0 {
		deps.MaxRetries = 3
	}
	return &commitRevealer{deps: deps}
}

// commitLoaded reports whether sha is among commits, by full sha or a prefix of at least 4 characters (the store's
// matching).
func commitLoaded(commits []shared.Commit, sha string) bool {
	for _, c := range commits {
		if c.SHA == sha || len(sha) >= 4 && strings.HasPrefix(c.SHA, sha) {
			return true
		}
	}
	return false
}

// SHA is the commit being revealed, "" when none.
func (r *commitRevealer) SHA() string {
	if r.pending == nil {
		return ""
	}
	return r.pending.sha
}

// Start reveals sha, the commit selected; a reveal of the same sha in flight goes on.
func (r *commitRevealer) Start(sha string) {
	if r.pending == nil || r.pending.sha != sha {
		r.pending = &pendingReveal{sha: sha}
	}
	r.clearTimer()
	r.Resume()
}

// Resume tries again once a refresh or page load settled; it does nothing when idle or already paging.
func (r *commitRevealer) Resume() {
	p := r.pending
	if p == nil || p.running || r.stop != nil {
		return
	}
	tab := r.current(p)
	if tab == nil || !r.canPage(p, tab) {
		return
	}
	before := len(tab.Commits)
	p.running = true
	r.deps.Run(func() bool {
		return r.deps.EnsureCommitLoaded(p.sha)
	}, func(found bool) {
		p.running = false
		if p != r.pending {
			return
		}
		tab := r.current(p)
		if found || tab == nil || !r.canPage(p, tab) {
			return
		}
		r.retry(p, len(tab.Commits) > before)
	})
}

// Cancel stops: the commit was found, the selection changed or the graph is gone.
func (r *commitRevealer) Cancel() {
	r.clearTimer()
	r.pending = nil
}

func (r *commitRevealer) clearTimer() {
	if r.stop != nil {
		r.stop()
		r.stop = nil
	}
}

func (r *commitRevealer) current(p *pendingReveal) *revealTab {
	tab := r.deps.Tab()
	if tab == nil || tab.Selection.Kind != selectCommit || tab.Selection.SHA != p.sha {
		r.pending = nil
		return nil
	}
	return tab
}

func (r *commitRevealer) canPage(p *pendingReveal, tab *revealTab) bool {
	if tab.LoadingLog || tab.LoadingMore || commitLoaded(tab.Commits, p.sha) {
		return false
	}
	if !tab.HasMore {
		r.pending = nil
		r.deps.OnNotFound(p.sha)
		return false
	}
	return true
}

// Reaching the store's page limit is not a failure if history grew.
func (r *commitRevealer) retry(p *pendingReveal, progressed bool) {
	if progressed {
		p.attempts = 0
	} else {
		p.attempts++
	}
	if p.attempts > r.deps.MaxRetries {
		r.pending = nil
		r.deps.OnFailed(p.sha)
		return
	}
	r.stop = r.deps.After(r.deps.RetryDelay, func() {
		if p == r.pending {
			r.stop = nil
			r.Resume()
		}
	})
}
