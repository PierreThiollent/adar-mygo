package main

import (
	"slices"
	"testing"

	"github.com/PierreThiollent/adar-mygo/internal/shared"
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

// render.test.tsx: "shows the git of a repository inside WSL, not Adar's own".
func TestVersionLabel(t *testing.T) {
	info := shared.AppInfo{Version: "0.36.0", GitVersion: "2.45.2.windows.1", Platform: shared.PlatformWin32}
	label, tip := versionLabel(info, nil)
	eq(t, "label", label, "Adar 0.36.0 · git 2.45.2.windows.1")
	eq(t, "tip", tip, "Adar 0.36.0 · git 2.45.2.windows.1 · win32")
	label, tip = versionLabel(info, &shared.RepoWSL{Distro: "Ubuntu", GitVersion: "2.43.0"})
	eq(t, "label in WSL", label, "Adar 0.36.0 · git 2.43.0 (WSL)")
	eq(t, "tip in WSL", tip, "Adar 0.36.0 · git 2.43.0 in WSL (Ubuntu) · win32")
}
