package main

// Settings (src/renderer/src/components/modals/SettingsModal.tsx): every control applies at once and is kept. The
// General section is here; the others come with their features.

import (
	"runtime"
	"strconv"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// settingsSection is a page of the settings.
type settingsSection struct {
	ID, Label, Icon string
	// Feature is the feature that brings the page, 0 when it is here.
	Feature int
}

var settingsSections = []settingsSection{
	{"general", "General", "sliders-horizontal", 0},
	{"graph", "Graph", "git-graph", 2},
	{"diff", "Diff", "file-diff", 3},
	{"terminal", "Terminal", "square-terminal", 8},
	{"integrations", "Integrations", "plug", 0},
	{"git", "Git", "git-branch", 4},
}

// themeChoice is a theme card: its Basque name, what it means and a note.
type themeChoice struct {
	Value               shared.ThemeSetting
	Name, Meaning, Note string
}

var themeChoices = []themeChoice{
	{shared.ThemeDark, "Gaua", "night", "The default"},
	{shared.ThemeLight, "Eguna", "day", "Warm paper, deeper inks"},
	{shared.ThemeSystem, "System", "", "Follows the system"},
}

var (
	autoFetchMinutes = []int{0, 1, 2, 5, 10, 15, 30, 60}
	pullModes        = []shared.PullMode{shared.PullMerge, shared.PullFFOnly, shared.PullRebase}
	pullModeLabels   = []string{"Fast-forward if possible (merge)", "Fast-forward only", "Rebase"}
	zoomChoices      = []float64{0.9, 1, 1.1, 1.25}
)

// update applies a patch to the settings and keeps them.
func (a *app) update(patch map[string]any) {
	if st, err := a.b.UpdateSettings(patch); err == nil {
		a.settings.Set(st)
	} else {
		a.toastError(err)
	}
}

var (
	settingsNavItem = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Start), s.Gap(9), s.Width(s.Fill), s.Height(32), s.Padding(0, 10), s.Radius(radius), s.FontSize(fsMD), s.TextColor(tk.Text1), s.Hover(s.Background(tk.Bg3), s.TextColor(tk.Text0)))
	settingsGroup   = s.Of(s.Width(s.Fill), s.Gap(0), s.MarginBottom(18))
	settingsRow     = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(24), s.Width(s.Fill), s.Padding(12, 0), s.BorderWidth(0, 0, 1, 0), s.BorderColor(tk.Border))
)

// settingsDialog shows the settings while open is true.
func (a *app) settingsDialog(open *ui.Signal[bool]) {
	ui.Dialog(open, func(panel ui.Element) {
		panel.Label("Settings").Style(s.Width(860), s.MaxWidth(860), s.Height(600), s.Padding(0), s.Gap(0))
		section := ui.NewSignal("general")
		ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Height(48), s.Padding(0, 18), s.BorderWidth(0, 0, 1, 0), s.BorderColor(tk.Border)).Children(func() {
			ui.Icon(icon("settings")).Style(s.Width(16), s.Height(16))
			ui.Text("Settings").Style(s.FontWeight(s.Semibold), s.FontSize(fsLG), s.Grow(1))
			ui.ButtonBase().Label("Close").Style(s.Width(26), s.Height(26), s.Align(s.Center), s.Justify(s.Center), s.Radius(radiusSM), s.TextColor(tk.Text2), s.Hover(s.Background(tk.Bg3))).
				OnClick(func() { open.Set(false) }).Children(func() { ui.Icon(icon("x")).Style(s.Width(15), s.Height(15)) })
		})
		ui.Row().Style(s.Grow(1), s.MinHeight(0), s.Align(s.Stretch)).Children(func() {
			ui.Column().Style(s.Width(190), s.NoShrink(true), s.Padding(12, 10), s.Gap(2), s.BorderWidth(0, 1, 0, 0), s.BorderColor(tk.Border), s.Background(tk.Bg1)).Children(func() {
				for _, sec := range settingsSections {
					ui.ButtonBase().Label(sec.Label).OnClick(func() { section.Set(sec.ID) }).Style(s.Dynamic(func() s.Attr {
						if section.Get() == sec.ID {
							return s.Of(settingsNavItem, s.Background(tk.Bg4), s.TextColor(tk.Text0))
						}
						return settingsNavItem
					})).Children(func() {
						ui.Icon(icon(sec.Icon)).Style(s.Width(15), s.Height(15))
						ui.Text(sec.Label)
					})
				}
			})
			ui.ScrollView().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Column().Style(s.Padding(20, 28), s.Gap(4), s.Width(s.Fill)).Children(func() {
					ui.Dynamic(func() {
						id := section.Get()
						for _, sec := range settingsSections {
							if sec.ID != id {
								continue
							}
							ui.Text(sec.Label).Style(s.FontSize(20), s.FontWeight(s.Semibold), s.MarginBottom(12))
							if sec.Feature > 0 {
								ui.Text("These settings come with feature " + strconv.Itoa(sec.Feature) + " of the port.").Style(textMuted)
								return
							}
						}
						ui.Untrack(func() struct{} {
							if id == "integrations" {
								a.integrationSettings(open)
							} else {
								a.generalSettings()
							}
							return struct{}{}
						})
					})
				})
			})
		})
	})
}

// settingRow is a setting: its label and description on the left, its control on the right (below them when
// stacked).
func settingRow(label, description string, stacked bool, control func()) {
	look := settingsRow
	if stacked {
		look = s.Of(settingsRow, s.Direction(s.Vertical), s.Align(s.Stretch), s.Gap(12))
	}
	ui.Row().Style(look).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
			ui.Text(label).Style(s.FontWeight(s.Medium), s.TextColor(tk.Text0))
			if description != "" {
				ui.Text(description).Style(s.FontSize(fsSM), s.TextColor(tk.Text2), s.LineHeight(1.4))
			}
		})
		ui.Row().Style(s.NoShrink(true), s.Align(s.Center)).Children(control)
	})
}

// settingGroup is a titled group of settings.
func settingGroup(title string, rows func()) {
	ui.Column().Style(settingsGroup).Children(func() {
		ui.Text(title).Style(s.FontSize(fsXS), s.FontWeight(s.Bold), s.LetterSpacing(0.66), s.TextColor(tk.Text2), s.MarginBottom(4))
		rows()
	})
}

// generalSettings is the General page: appearance and behaviour.
func (a *app) generalSettings() {
	settingGroup("APPEARANCE", func() {
		settingRow("Theme", "Gaua and Eguna are Basque for night and day.", true, a.themePicker)
		settingRow("Zoom", "Interface scale.", false, func() {
			zoom := ui.NewSignal(max(0, indexOf(zoomChoices, a.settings.Peek().Zoom)))
			ui.Segmented(zoom, "90%", "100%", "110%", "125%").OnChange(func() { a.update(map[string]any{"zoom": zoomChoices[zoom.Peek()]}) })
		})
		settingRow("Dates", "How commit dates are shown in the graph and details.", false, func() {
			initial := 0
			if a.settings.Peek().DateFormat == shared.DateAbsolute {
				initial = 1
			}
			format := ui.NewSignal(initial)
			ui.Segmented(format, "3 hours ago", "Oct 19, 11:24").OnChange(func() {
				a.update(map[string]any{"dateFormat": []string{"relative", "absolute"}[format.Peek()]})
			})
		})
	})
	settingGroup("BEHAVIOUR", func() {
		settingRow("Auto-fetch", "Fetch all remotes of open repositories in the background.", false, func() {
			var labels []string
			for _, m := range autoFetchMinutes {
				switch m {
				case 0:
					labels = append(labels, "Off")
				case 1:
					labels = append(labels, "Every minute")
				default:
					labels = append(labels, "Every "+strconv.Itoa(m)+" minutes")
				}
			}
			current := ui.NewSignal(labels[max(0, indexOf(autoFetchMinutes, a.settings.Peek().AutoFetchMinutes))])
			ui.Select(current, labels).OnChange(func() {
				a.update(map[string]any{"autoFetchMinutes": autoFetchMinutes[max(0, indexOf(labels, current.Peek()))]})
			})
		})
		settingRow("Default pull", "What the Pull button does.", false, func() {
			current := ui.NewSignal(pullModeLabels[max(0, indexOf(pullModes, a.settings.Peek().DefaultPullMode))])
			ui.Select(current, pullModeLabels).OnChange(func() {
				a.update(map[string]any{"defaultPullMode": pullModes[max(0, indexOf(pullModeLabels, current.Peek()))]})
			})
		})
		switchRow := func(label, description, key string, value bool) {
			settingRow(label, description, false, func() {
				on := ui.NewSignal(value)
				ui.Switch(on, label).OnChange(func() { a.update(map[string]any{key: on.Peek()}) })
			})
		}
		st := a.settings.Peek()
		if runtime.GOOS == "darwin" {
			switchRow("Menu bar icon", "Show open repositories and their branches in the menu bar.", "menuBarIcon", st.MenuBarIcon)
		}
		switchRow("Confirm dangerous actions", "Ask before force push, hard reset and discarding changes.", "confirmDangerous", st.ConfirmDangerous)
		switchRow("Gravatar avatars", "Load author pictures from gravatar.com (sends a hash of the email). Initials are used otherwise.", "gravatar", st.Gravatar)
		switchRow("Pictures from GitHub, GitLab and Bitbucket", "For repositories whose pull requests are on: authors' pictures from their accounts there, when Gravatar has none.", "providerAvatars", st.ProviderAvatars)
	})
}

// indexOf is the place of v in list, -1 when absent.
func indexOf[T comparable](list []T, v T) int {
	for i, x := range list {
		if x == v {
			return i
		}
	}
	return -1
}

// themePicker is the theme cards, each with a miniature of the window in its theme.
func (a *app) themePicker() {
	ui.Row().Style(s.Gap(12), s.Width(s.Fill)).Children(func() {
		for _, t := range themeChoices {
			ui.ButtonBase().Label(t.Name).OnClick(func() { a.update(map[string]any{"theme": string(t.Value)}) }).
				Style(s.Dynamic(func() s.Attr {
					look := s.Of(s.Grow(1), s.Basis(0), s.Direction(s.Vertical), s.Align(s.Start), s.Gap(4), s.Padding(10), s.Radius(radius), s.BorderWidth(1), s.BorderColor(tk.BorderStrong), s.Background(tk.Bg1), s.Hover(s.BorderColor(tk.AccentLine)))
					if a.settings.Get().Theme == t.Value {
						look = s.Of(look, s.BorderColor(tk.Accent), s.Background(tk.AccentSoft), s.Hover(s.BorderColor(tk.Accent)))
					}
					return look
				})).
				Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Height(72), s.Gap(6), s.MarginBottom(6)).Children(func() {
						switch t.Value {
						case shared.ThemeSystem:
							themeMiniature(true)
							themeMiniature(false)
						default:
							themeMiniature(t.Value == shared.ThemeDark)
						}
					})
					name := t.Name
					if t.Meaning != "" {
						name += " · " + t.Meaning
					}
					ui.Text(name).Style(s.FontWeight(s.Semibold), s.TextColor(tk.Text0))
					ui.Text(t.Note).Style(s.FontSize(fsSM), s.TextColor(tk.Text2))
				})
		}
	})
}

// themeMiniature is a tiny window in one theme: side panel, two lanes with HEAD on top, details panel.
func themeMiniature(dark bool) {
	// Fixed swatches of both themes, whichever one is active (--swatch-* of theme.css).
	bg0, bg1, lane1, lane2 := s.Hex("#fbfaf6"), s.Hex("#ebe8de"), s.Hex("#5f9a12"), s.Hex("#12a07a")
	if dark {
		bg0, bg1, lane1, lane2 = s.Hex("#0a0d0c"), s.Hex("#131817"), s.Hex("#c5f56a"), s.Hex("#46e2b4")
	}
	ui.Row().Style(s.Grow(1), s.Height(s.Fill), s.Radius(6), s.Background(bg0), s.BorderWidth(1), s.BorderColor(tk.Border), s.Overflow(s.Clip)).Children(func() {
		ui.Box().Style(s.Width(14), s.Height(s.Fill), s.Background(bg1))
		ui.ZStack().Style(s.Grow(1), s.Height(s.Fill)).Children(func() {
			ui.Box().Style(s.Position(s.Absolute), s.Left(14), s.Top(8), s.Bottom(8), s.Width(2), s.Background(lane1))
			ui.Box().Style(s.Position(s.Absolute), s.Left(24), s.Top(22), s.Bottom(8), s.Width(2), s.Background(lane2))
			ui.Box().Style(s.Position(s.Absolute), s.Left(11), s.Top(6), s.Width(8), s.Height(8), s.Radius(4), s.Background(lane1))
		})
		ui.Box().Style(s.Width(18), s.Height(s.Fill), s.Background(bg1))
	})
}
