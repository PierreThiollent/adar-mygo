package main

import (
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestAccentColorSettingsApplyOnlyOnConfirmation(t *testing.T) {
	a, tt := settingsPage(t, "General")
	before := a.window.Theme()
	if err := tt.Click("Ocean blue"); err != nil {
		t.Fatal(err)
	}
	frames(tt, 2)
	if a.window.Theme() != before || a.settings.Peek().AccentColor != "" {
		t.Fatal("choosing a swatch must not repaint the global theme or save it")
	}
	if err := tt.Click("Apply accent"); err != nil {
		t.Fatal(err)
	}
	frames(tt, 2)
	stored, err := a.b.Settings()
	themed := a.window.Theme()
	if err != nil || stored.AccentColor != "#6cb4ff" || themed.Resolve(tk.Accent) != s.Hex("#6cb4ff") || themed.Resolve(tk.AccentFill) == s.Hex("#6cb4ff") || themed.Resolve(tk.AccentSoft) == before.Resolve(tk.AccentSoft) {
		t.Fatalf("accent not saved or applied: %+v, %v", themed.Accent, err)
	}
	if themed.Resolve(tk.Success) != before.Resolve(tk.Success) || themed.Resolve(tk.Danger) != before.Resolve(tk.Danger) {
		t.Fatal("accent must not recolor statuses")
	}
	a.update(map[string]any{"wrapLongLines": true})
	frames(tt, 2)
	if a.window.Theme() != themed {
		t.Fatal("changing an unrelated setting must not rebuild the theme")
	}
	if err := tt.Click("Reset accent"); err != nil {
		t.Fatal(err)
	}
	frames(tt, 2)
	if a.settings.Peek().AccentColor != "" || a.window.Theme().Resolve(tk.AccentFill) != before.Resolve(tk.AccentFill) {
		t.Fatal("reset should restore the original accent")
	}
	if err := tt.Click("Custom accent color"); err != nil {
		t.Fatal(err)
	}
	frames(tt, 2)
	if got, ok := tt.AccessNamed("Hex"); !ok || got.Role != ui.RoleTextField {
		if !tt.HasExactText("Hex") {
			t.Fatalf("native picker is missing the Hex input: %q", tt.Texts())
		}
	}
}

func TestAccentColorContrastInBothThemes(t *testing.T) {
	for _, dark := range []bool{false, true} {
		for _, hex := range []string{"#ffffff", "#000000", "#767676", "#6cb4ff", "#ff8c5f", "#b595ff", "#00ff00"} {
			theme := adarTheme(dark, hex)
			if colorContrast(theme.Accent, theme.AccentText) < 4.5 ||
				colorContrast(theme.AccentHover, theme.AccentText) < 4.5 ||
				colorContrast(theme.Resolve(tk.Accent), theme.Resolve(tk.Bg3)) < 4.5 {
				t.Fatalf("insufficient contrast or changed accent for dark=%t, %s", dark, hex)
			}
		}
	}
}
