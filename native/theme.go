package main

// Adar's look: the Basoa palette (Gaua by night, Eguna by day, see themetokens.go), the Geist fonts and the sizes
// of the window's chrome, as src/renderer/src/styles/theme.css sets them.

import (
	"embed"
	"fmt"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The font families Adar registers.
const (
	fontUI    = "Geist"
	fontMono  = "Geist Mono"
	fontSerif = "Instrument Serif"
)

// Font sizes and the chrome's heights, in DIPs.
const (
	fsXS        = 11
	fsSM        = 12
	fsMD        = 13
	fsLG        = 15
	radiusSM    = 5
	radius      = 8
	radiusLG    = 14
	tabbarH     = 40
	toolbarH    = 52
	statusbarH  = 26
	panelHeadH  = 40
	graphRowH   = 32
	defaultZoom = 1
)

//go:embed resources/fonts/*.ttf
var fontFiles embed.FS

// registerFonts registers Geist, Geist Mono and Instrument Serif with MyGo.
func registerFonts() error {
	faces := map[string]string{
		"Geist-Regular.ttf":          fontUI,
		"Geist-Medium.ttf":           fontUI,
		"Geist-SemiBold.ttf":         fontUI,
		"Geist-Bold.ttf":             fontUI,
		"GeistMono-Regular.ttf":      fontMono,
		"GeistMono-Medium.ttf":       fontMono,
		"GeistMono-SemiBold.ttf":     fontMono,
		"InstrumentSerif-Italic.ttf": fontSerif,
	}
	for name, family := range faces {
		data, err := fontFiles.ReadFile("resources/fonts/" + name)
		if err != nil {
			return err
		}
		if err := ui.RegisterFont(data, family); err != nil {
			return fmt.Errorf("registering %s: %w", name, err)
		}
	}
	return nil
}

// adarTheme is MyGo's theme in the Basoa palette, dark (Gaua) or light (Eguna).
func adarTheme(dark bool) *ui.Theme {
	var t ui.Theme
	if dark {
		t = *ui.DarkTheme()
	} else {
		t = *ui.LightTheme()
	}
	pick := func(c s.Color) s.Color {
		resolved := ui.DarkTheme()
		if !dark {
			resolved = ui.LightTheme()
		}
		return resolved.Resolve(c)
	}
	t.Dark = dark
	t.Background = pick(tk.Bg1)
	t.Surface = pick(tk.Bg2)
	t.SurfaceHover = pick(tk.Bg3)
	t.SurfacePressed = pick(tk.Bg4)
	t.Border = pick(tk.BorderStrong)
	t.BorderStrong = pick(tk.BorderStrong)
	t.Text = pick(tk.Text0)
	t.TextMuted = pick(tk.Text2)
	t.Accent = pick(tk.AccentFill)
	t.AccentHover = pick(tk.AccentHover)
	t.AccentPressed = pick(tk.AccentHover)
	t.AccentText = pick(tk.AccentText)
	t.Danger = pick(tk.Danger)
	t.Warning = pick(tk.Warning)
	t.Success = pick(tk.Success)
	t.Selection = pick(tk.AccentSoft)
	t.Focus = pick(tk.Focus)
	t.Scrollbar = pick(tk.Scrollbar)
	t.Inverse = pick(tk.Text0)
	t.InverseText = pick(tk.Bg0)
	t.Font = fontUI
	t.FontSize = fsMD
	t.Radius = radiusSM
	return &t
}

// applyTheme follows the theme setting: Gaua, Eguna or the system's choice between them.
func applyTheme(c *ui.Context, setting shared.ThemeSetting) {
	switch setting {
	case shared.ThemeLight:
		c.SetTheme(adarTheme(false))
	case shared.ThemeSystem:
		c.SetTheme(nil)
		c.SetThemes(adarTheme(false), adarTheme(true))
	default:
		c.SetTheme(adarTheme(true))
	}
}

// Text styles used across the chrome.
var (
	textMono  = s.Of(s.Font(fontMono), s.FontSize(fsSM))
	textMuted = s.TextColor(tk.Text2)
	textFaint = s.TextColor(tk.Text3)
)
