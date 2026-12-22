package main

import (
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestGraphRefBadgesFollowColumnWidth(t *testing.T) {
	a, _ := newTestApp(t, nil)
	width := ui.NewSignal(float64(130))
	pills := []pill{
		{Kind: pillBranch, Label: "mygo-port", IsHead: true},
		{Kind: pillBranch, Label: "pi-worker"},
		{Kind: pillTag, Label: "release-candidate-2026-12-21"},
	}
	tt := ui.NewTester(func() {
		ui.Row().Style(s.Dynamic(func() s.Attr { return s.Width(width.Get()) }), s.Height(26), s.Gap(4), s.PaddingLeft(6), s.Overflow(s.Clip)).Children(func() {
			a.graphRefLabels("/repo", pills, 0, width.Get)
		})
	}, 620, 280)
	frames(tt, 3)
	if !tt.HasExactText("mygo-port") || !tt.HasExactText("+2") || tt.HasExactText("pi-worker") {
		t.Fatalf("narrow column should show only the first ref and +2: %q", tt.Texts())
	}
	if err := tt.Click("+2 more refs"); err != nil {
		t.Fatal(err)
	}
	frames(tt, 3)
	if !tt.HasExactText("pi-worker") || !tt.HasExactText("release-candidate-2026-12-21") {
		t.Fatalf("the overflow should reveal both names: %q", tt.Texts())
	}
	tt.KeyPress(0, ui.KeyEscape)
	width.Set(235)
	frames(tt, 3)
	if !tt.HasExactText("pi-worker") || !tt.HasExactText("+1") || tt.HasExactText("release-candidate-2026-12-21") {
		t.Fatalf("medium column should show two refs and +1: %q", tt.Texts())
	}
	width.Set(500)
	frames(tt, 3)
	if !tt.HasExactText("pi-worker") || !tt.HasExactText("release-candidate-2026-12-21") || tt.HasExactText("+1") || tt.HasExactText("+2") {
		t.Fatalf("wide column should reveal all refs: %q", tt.Texts())
	}
}
