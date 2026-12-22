package main

import (
	"slices"
	"testing"
)

func TestBusyOperations(t *testing.T) {
	a := newApp(nil)
	a.active.Set("/r")
	a.setBusy("fetch:/r", "Fetching…")
	a.setBusy("push:/other", "Pushing…")
	a.setBusy("clone:op-1", "Cloning…")
	if got := a.busyLabels(); !slices.Equal(got, []string{"Fetching…", "Cloning…"}) {
		t.Errorf("labels %q", got)
	}
	if !a.isBusy("fetch", "/r") || a.isBusy("push", "/r") || !a.isBusy("push", "/other") {
		t.Errorf("busy %+v", a.busy.Peek())
	}
	a.setBusy("fetch:/r", "")
	if a.isBusy("fetch", "/r") || slices.Contains(a.busy.Peek().keys, "fetch:/r") {
		t.Errorf("still busy %+v", a.busy.Peek())
	}
}
