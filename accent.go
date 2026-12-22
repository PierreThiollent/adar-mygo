package main

import (
	"fmt"
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const basoaAccent = "#c5f56a"

type accentColors struct {
	fill, hover, onFill, ink, selection s.Color
}

// accentForTheme keeps the chosen fill but makes accent text legible over the window's surfaces.
func accentForTheme(dark bool, hex string, surface s.Color) accentColors {
	if value, err := s.ParseHex(hex); err == nil && value.A == 255 {
		black, white := s.RGB(0, 0, 0), s.RGB(255, 255, 255)
		onFill, hoverToward, towardInk := black, white, black
		if dark {
			towardInk = white
		}
		if colorContrast(value, white) > colorContrast(value, black) {
			onFill, hoverToward = white, black
		}
		ink := value
		for i := 1; i <= 20 && colorContrast(ink, surface) < 4.5; i++ {
			ink = value.Mix(towardInk, float32(i)/20)
		}
		selection := ink.Alpha(0.12)
		if dark {
			selection = ink.Alpha(0.16)
		}
		return accentColors{fill: value, hover: value.Mix(hoverToward, 0.14), onFill: onFill, ink: ink, selection: selection}
	}
	a := accentColors{fill: s.Hex(basoaAccent), onFill: s.Hex("#0b1104")}
	if dark {
		a.ink, a.hover = s.Hex(basoaAccent), s.Hex("#d4f98a")
		a.selection = a.ink.Alpha(0.10)
	} else {
		a.ink, a.hover = s.Hex("#3f6a06"), s.Hex("#b6ec52")
		a.selection = a.ink.Alpha(0.09)
	}
	return a
}

func colorContrast(a, b s.Color) float64 {
	lum := func(c s.Color) float64 {
		linear := func(value uint8) float64 {
			x := float64(value) / 255
			if x <= 0.04045 {
				return x / 12.92
			}
			return math.Pow((x+0.055)/1.055, 2.4)
		}
		return 0.2126*linear(c.R) + 0.7152*linear(c.G) + 0.0722*linear(c.B)
	}
	x, y := lum(a), lum(b)
	return (max(x, y) + 0.05) / (min(x, y) + 0.05)
}

func (a *app) accentPicker() {
	saved := func() string { return a.settings.Get().AccentColor }
	initial := a.settings.Peek().AccentColor
	if initial == "" {
		initial = basoaAccent
	}
	draft := ui.NewSignal(s.Hex(initial))
	hex := func() string {
		c := draft.Get()
		return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
	}
	ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
		for _, swatch := range []struct{ name, hex string }{
			{"Ocean blue", "#6cb4ff"}, {"Iris purple", "#b595ff"}, {"Copper orange", "#ff8c5f"},
		} {
			color := s.Hex(swatch.hex)
			ui.ButtonBase().Label(swatch.name).Tooltip(swatch.name).Style(
				s.Width(25), s.Height(25), s.Align(s.Center), s.Justify(s.Center), s.Radius(6), s.BorderWidth(1),
				s.Dynamic(func() s.Attr {
					if hex() == swatch.hex {
						return s.BorderColor(tk.Accent)
					}
					return s.BorderColor(tk.BorderStrong)
				}),
			).OnClick(func() { draft.Set(color) }).Children(func() {
				ui.Box().Style(s.Width(13), s.Height(13), s.Radius(4), s.Background(color))
			})
		}
		ui.ColorWell(draft).Label("Custom accent color").Tooltip("Choose a custom accent")
		ui.PrimaryButton("Apply accent").Disabled(func() bool { return saved() == hex() }).OnClick(func() {
			a.update(map[string]any{"accentColor": ui.Untrack(hex)})
		})
		ui.Button("Reset accent").Disabled(func() bool { return saved() == "" && hex() == basoaAccent }).OnClick(func() {
			draft.Set(s.Hex(basoaAccent))
			if a.settings.Peek().AccentColor != "" {
				a.update(map[string]any{"accentColor": ""})
			}
		})
	})
}
