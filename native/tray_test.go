package main

import (
	"testing"

	"github.com/PierreThiollent/adar-mygo/native/internal/menubar"
	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

func TestTrayLabel(t *testing.T) {
	branch := "main"
	status := shared.WorkingStatus{Branch: &branch, Ahead: 1, Behind: 2, Unstaged: make([]shared.FileChange, 3), Conflicted: make([]shared.ConflictFile, 1)}
	if got := trayLabel("Adar", shared.HeadInfo{}, status); got != "Adar · main ↓2 ↑1 ±3 !1" {
		t.Fatal(got)
	}
	if got := trayLabel("Adar", shared.HeadInfo{Detached: true}, shared.WorkingStatus{Branch: &branch}); got != "Adar · HEAD" {
		t.Fatal(got)
	}
	for _, name := range append([]string{menubar.IconRest, menubar.IconNew}, menubar.FetchFrames...) {
		if len(trayImage(name)) == 0 {
			t.Error(name)
		}
	}
}
