package main

import (
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

func settingsPage(t *testing.T, page string) (*app, *ui.Tester) {
	t.Helper()
	a, _ := newTestApp(t, nil)
	tt := ui.NewTester(a.view, 1440, 900)
	tt.KeyPress(ui.Cmd, ui.KeyComma)
	tt.Frame()
	if err := tt.Click(page); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	return a, tt
}

func TestGraphSettings(t *testing.T) {
	a, tt := settingsPage(t, "Graph")
	shot(t, tt, "settings-graph")
	if err := tt.Click("SHA"); err != nil {
		t.Fatal(err)
	}
	if c := a.settings.Peek().GraphColumns; c.SHA || !c.Date || !c.Author {
		t.Fatal(c)
	}
}

func TestDiffSettings(t *testing.T) {
	a, tt := settingsPage(t, "Diff")
	shot(t, tt, "settings-diff")
	if err := tt.Click("Ignore whitespace"); err != nil {
		t.Fatal(err)
	}
	if !a.settings.Peek().DiffIgnoreWhitespace {
		t.Fatal("whitespace setting not saved")
	}
}

func TestWrapLongLinesSetting(t *testing.T) {
	a, tt := settingsPage(t, "Diff")
	for _, want := range []bool{true, false} {
		if err := tt.Click("Wrap lines"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		stored, err := a.b.Settings()
		if err != nil || stored.WrapLongLines != want || a.settings.Peek().WrapLongLines != want {
			t.Fatalf("wrap setting should be %t, persisted %t, err %v", want, stored.WrapLongLines, err)
		}
	}
}

func TestGitSettings(t *testing.T) {
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(t.TempDir(), "config"))
	a, tt := settingsPage(t, "Git")
	for _, field := range []struct{ label, value string }{{"Name", "Jane Doe"}, {"Email", "jane@example.com"}} {
		if err := tt.Click(field.label); err != nil {
			t.Fatal(err)
		}
		tt.Type(field.value)
		tt.Frame()
	}
	shot(t, tt, "settings-git")
	if err := tt.Click("Save identity"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	// Git stores this page's setting in global config, not AppSettings.
	if id, err := a.b.Identity(""); err != nil || id.Name != "Jane Doe" || id.Email != "jane@example.com" {
		t.Fatal(id, err)
	}
}
