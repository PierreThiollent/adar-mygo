package main

// Revealing a selected commit not loaded yet (picked in the left panel or by search far down a big history): page
// history in until it is loaded (the graph then scrolls to it), and report it as not shown only when paging truly
// reached the end of the history without finding it.

import (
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
	deps revealDeps
}

// newCommitRevealer is a revealer that does nothing until started.
func newCommitRevealer(deps revealDeps) *commitRevealer {
	return &commitRevealer{deps: deps}
}

// commitLoaded reports whether sha is among commits, by full sha or a prefix of at least 4 characters (the store's
// matching).
func commitLoaded(commits []shared.Commit, sha string) bool {
	// not ported
	return false
}

// SHA is the commit being revealed, "" when none.
func (r *commitRevealer) SHA() string {
	// not ported
	return ""
}

// Start reveals sha, the commit selected; a reveal of the same sha in flight goes on.
func (r *commitRevealer) Start(sha string) {
	// not ported
}

// Resume tries again once a refresh or page load settled; it does nothing when idle or already paging.
func (r *commitRevealer) Resume() {
	// not ported
}

// Cancel stops: the commit was found, the selection changed or the graph is gone.
func (r *commitRevealer) Cancel() {
	// not ported
}
