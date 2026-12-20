package main

import (
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// recordedHead creates an independent snapshot of the original commit.
func recordedHead() *shared.HeadInfo { return &shared.HeadInfo{SHA: new("a1"), Branch: new("main")} }

// historyFixture supplies a single tab with a mutable stand-in for the repository.
func historyFixture() (*repoHistory, *shared.HeadInfo) {
	head := recordedHead()
	return &repoHistory{path: "/repo", currentHead: func(string) (shared.HeadInfo, error) { return *head, nil }}, head
}

// TestUndoRedoHistory covers undo/redo history.
func TestUndoRedoHistory(t *testing.T) {
	t.Run("undoes and redoes from the recorded HEAD", func(t *testing.T) {
		h, head := historyFixture()
		var undos, redos int
		h.pushHistory(historyEntry{label: "Commit", head: recordedHead(), undo: func() error { undos++; head.SHA = new("a0"); return nil }, redo: func() error { redos++; head.SHA = new("a1"); return nil }})
		ok, err := h.undo()
		if err != nil {
			t.Error(err)
		}
		checkModel(t, ok, true)
		checkModel(t, undos, 1)
		ok, err = h.redo()
		if err != nil {
			t.Error(err)
		}
		checkModel(t, ok, true)
		checkModel(t, redos, 1)
	})
	t.Run("refuses a stale entry and keeps the stacks untouched", func(t *testing.T) {
		h, head := historyFixture()
		called := false
		h.pushHistory(historyEntry{label: "Commit X", head: recordedHead(), undo: func() error { called = true; return nil }, redo: func() error { return nil }})
		head.SHA = new("b9")
		_, err := h.undo()
		if !errors.Is(err, errStaleHistory) {
			t.Errorf("undo error = %v, want stale history", err)
		}
		checkModel(t, called, false)
		checkModel(t, len(h.undoStack), 1)
		checkModel(t, len(h.redoStack), 0)
	})
	t.Run("never runs the same entry twice concurrently", func(t *testing.T) {
		h, _ := historyFixture()
		var calls atomic.Int32
		started := make(chan struct{})
		release := make(chan struct{})
		h.pushHistory(historyEntry{label: "Stash", head: recordedHead(), undo: func() error {
			if calls.Add(1) == 1 {
				close(started)
				<-release
			}
			return nil
		}, redo: func() error { return nil }})
		// result carries both return values of one undo attempt.
		type result struct {
			ok  bool
			err error
		}
		run := func() <-chan result {
			done := make(chan result, 1)
			go func() { ok, err := h.undo(); done <- result{ok, err} }()
			return done
		}
		first := run()
		select {
		case <-started:
		case r := <-first:
			close(release)
			t.Fatalf("first undo returned before callback: %+v", r)
		case <-time.After(2 * time.Second):
			close(release)
			t.Fatal("undo did not start")
		}
		select {
		case r := <-run():
			if r.ok || r.err != nil {
				t.Errorf("second undo = %+v", r)
			}
		case <-time.After(2 * time.Second):
			t.Error("second undo blocked")
		}
		checkModel(t, calls.Load(), int32(1))
		close(release)
		select {
		case r := <-first:
			if !r.ok || r.err != nil {
				t.Errorf("first undo = %+v", r)
			}
		case <-time.After(2 * time.Second):
			t.Error("first undo did not finish")
		}
		checkModel(t, calls.Load(), int32(1))
	})
}
