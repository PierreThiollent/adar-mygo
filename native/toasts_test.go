package main

import (
	"testing"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
	"github.com/egoist/mygo/ui"
)

func TestToasts(t *testing.T) {
	t.Run("shows each kind with its icon, git's words under an error, and an action that runs and closes it", func(t *testing.T) {
		a, _ := newTestApp(t, nil)
		tt := ui.NewTester(a.view, 1440, 900)
		tt.Frame()
		ran := false
		a.toastSuccess("Pushed main to origin/main")
		a.notify(toastWarning, "Merge stopped with 1 conflicted file", toastOpts{action: "Resolve conflicts", onAction: func() { ran = true }})
		a.toastError(&shared.AdarError{AdarErrorPayload: shared.AdarErrorPayload{Message: "Push rejected", Code: shared.CodeGitFailed, Stderr: "! [rejected] main -> main (fetch first)"}})
		frames(tt, 3)
		shot(t, tt, "toasts")
		for _, want := range []string{"Pushed main to origin/main", "Merge stopped with 1 conflicted file", "Push rejected", "! [rejected] main -> main (fetch first)"} {
			if !tt.HasExactText(want) {
				t.Errorf("no %q in %q", want, tt.Texts())
			}
		}
		if err := tt.Click("Resolve conflicts"); err != nil {
			t.Fatal(err)
		}
		frames(tt, 2)
		if !ran || tt.HasText("Merge stopped") {
			t.Errorf("action ran %v, texts %q", ran, tt.Texts())
		}
	})
}
