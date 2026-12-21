package main

import (
	"slices"
	"testing"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

func TestPullMenu(t *testing.T) {
	a := newApp(nil)
	st := shared.DefaultSettings
	st.DefaultPullMode = shared.PullRebase
	a.settings.Set(st)
	items := a.pullMenu("/r")
	var labels []string
	for _, it := range items {
		labels = append(labels, it.Label)
	}
	want := []string{"Fetch All", "", "Pull (fast-forward if possible)", "Pull (fast-forward only)", "Pull (rebase)", "", "Set Default"}
	if !slices.Equal(labels, want) {
		t.Errorf("labels %q, want %q", labels, want)
	}
	if items[4].Shortcut == "" || items[2].Shortcut != "" {
		t.Errorf("the default mode carries Pull's shortcut: %+v", items[2:5])
	}
	if sub := items[6].Submenu; len(sub) != 3 || !sub[2].Checked || sub[0].Checked {
		t.Errorf("Set Default %+v", sub)
	}
	a.setBusy("pull:/r", "Pulling…")
	if items := a.pullMenu("/r"); !items[2].Disabled || items[0].Disabled {
		t.Errorf("while pulling %+v", items[:3])
	}
}
