package main

// The start screen, shown when no repository is open (src/renderer/src/components/layout/Welcome.tsx).

import (
	"strconv"
	"strings"
	"time"

	"github.com/PierreThiollent/adar-mygo/internal/shared"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The Adar mark: antlers drawn with git lanes, a commit at every tip.
var (
	logoMark    = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="2 2 60 60"><g fill="none" stroke="currentColor" stroke-width="4.6" stroke-linecap="round"><path d="M32 55V45"/><path d="M32 45C25 42 12 38 11 24C10.5 17 12 12 15.5 7.5"/><path d="M32 45C39 42 52 38 53 24C53.5 17 52 12 48.5 7.5"/><path d="M11.6 31C18 29.5 23 26 24.5 19.5"/><path d="M52.4 31C46 29.5 41 26 39.5 19.5"/></g><g fill="currentColor"><circle cx="15.5" cy="7.5" r="4.4"/><circle cx="48.5" cy="7.5" r="4.4"/><circle cx="24.6" cy="19" r="4.4"/><circle cx="39.4" cy="19" r="4.4"/><circle cx="32" cy="55.5" r="5.4"/></g></svg>`))
	antlerLines = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64"><g fill="none" stroke="currentColor" stroke-width="0.4" stroke-linecap="round"><path d="M32 72V45"/><path d="M32 45C25 42 12 38 11 24C10.5 17 12 12 15.5 7.5"/><path d="M32 45C39 42 52 38 53 24C53.5 17 52 12 48.5 7.5"/><path d="M11.6 31C18 29.5 23 26 24.5 19.5"/><path d="M52.4 31C46 29.5 41 26 39.5 19.5"/><circle cx="15.5" cy="7.5" r="1.6"/><circle cx="48.5" cy="7.5" r="1.6"/><circle cx="24.6" cy="19" r="1.6"/><circle cx="39.4" cy="19" r="1.6"/><circle cx="32" cy="55.5" r="2"/></g></svg>`))
)

var (
	wlRoot     = s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Background(tk.Bg0))
	wlContent  = s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Width(s.Fill), s.MaxWidth(1080), s.MarginX(s.AutoMargin), s.Padding(56, 32, 24, 32), s.GapX(64), s.GapY(32), s.Justify(s.Center), s.AlignContent(s.Center), s.MinHeight(s.Fill))
	wlColumn   = s.Of(s.Grow(1), s.Shrink(1), s.Basis(380), s.MinWidth(0), s.MaxWidth(480), s.Gap(18))
	wlTitle    = s.Of(s.Font(fontSerif), s.Italic(true), s.FontSize(64), s.LineHeight(0.95), s.TextColor(tk.Text0))
	wlCard     = s.Of(s.Width(s.Fill), s.Padding(14, 16), s.BorderWidth(1), s.BorderColor(tk.Border), s.Radius(radiusLG), s.Background(tk.Bg1))
	wlAction   = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(14), s.Width(s.Fill), s.Padding(12, 14), s.BorderWidth(1), s.BorderColor(tk.BorderStrong), s.Radius(radiusLG), s.Background(tk.Bg1), s.TextColor(tk.Text0), s.Cursor(s.CursorPointer), s.Hover(s.BorderColor(tk.AccentLine), s.Background(tk.Bg2)))
	wlPrimary  = s.Of(s.BorderColor(tk.AccentFill), s.Background(tk.AccentFill), s.TextColor(tk.AccentText), s.Hover(s.BorderColor(tk.AccentHover), s.Background(tk.AccentHover)))
	wlIconTile = s.Of(s.Width(36), s.Height(36), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), s.Radius(10), s.Background(tk.Bg3), s.TextColor(tk.Text1))
	wlSection  = s.Of(s.FontSize(fsXS), s.FontWeight(s.Bold), s.LetterSpacing(0.66), s.TextColor(tk.Text2))
	wlItem     = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(10), s.Width(s.Fill), s.Padding(7, 8), s.Radius(radius), s.Cursor(s.CursorPointer), s.Hover(s.Background(tk.Bg3)))
	wlPath     = s.Of(s.Font(fontMono), s.FontSize(fsXS), s.TextColor(tk.Text2), s.MaxLines(1), s.Width(s.Fill), s.MinWidth(0))
	wlFooter   = s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Justify(s.Center), s.Align(s.Center), s.Gap(16), s.PaddingTop(4), s.Font(fontMono), s.FontSize(fsXS), s.TextColor(tk.Text3))
)

// welcome is the start screen: the hero, the ways to open a repository and the recent ones.
func (a *app) welcome() {
	ui.ZStack().Style(wlRoot).Children(func() {
		// The antlers, as faint lanes behind the screen.
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Overflow(s.Clip)).Children(func() {
			ui.Icon(antlerLines).Style(s.Position(s.Absolute), s.Right(-140), s.Bottom(-170), s.Width(780), s.Height(780), s.TextColor(tk.Accent.Alpha(0.16)))
		})
		ui.ScrollView().Children(func() {
			ui.Column().Style(wlContent).Children(func() {
				ui.Column().Style(wlColumn).Children(a.welcomeIntro)
				ui.Column().Style(wlColumn).Children(a.welcomeLists)
				a.welcomeFooter()
			})
		}).Style(s.Width(s.Fill), s.Height(s.Fill))
	})
}

func (a *app) welcomeIntro() {
	ui.Column().Style(s.Gap(12), s.MarginBottom(6), s.Align(s.Start)).Children(func() {
		ui.Icon(logoMark).Style(s.Width(44), s.Height(44), s.MarginBottom(6), s.AlignSelf(s.Start), s.TextColor(tk.LogoMark))
		ui.Text("adar").Style(wlTitle)
		ui.Row().Style(s.Gap(14), s.Wrap(true), s.Align(s.Baseline)).Children(func() {
			ui.Text("BASQUE · NOUN").Style(s.Font(fontMono), s.FontSize(fsXS), s.LetterSpacing(1.1), textFaint)
			definition := func(n, text string) {
				ui.Row().Style(s.Gap(4), s.Align(s.Baseline)).Children(func() {
					ui.Text(n).Style(s.Font(fontMono), s.FontWeight(s.Medium), s.TextColor(tk.Accent))
					ui.Text(text).Style(textMuted)
				})
			}
			definition("1", "branch of a tree")
			definition("2", "antler")
		})
		ui.Text("A Git client that draws every repository your git can reach, branch by branch.").Style(s.MarginTop(4), s.MaxWidth(400), s.FontSize(fsLG), s.LineHeight(1.55), s.TextColor(tk.Text1))
	})
	ui.Show(func() bool {
		info := a.info.Get()
		return info.Version != "" && info.GitVersion == ""
	}, func() {
		a.warningCard("triangle-alert", "Git was not found on this system.", "Adar uses your installed git. Install it and restart.", "", nil)
	})
	ui.Column().Style(s.Gap(8), s.Width(s.Fill)).Children(func() {
		a.welcomeAction("folder-open", "Open a repository", "Browse to any local Git repository", true, a.openRepoDialog)
		a.welcomeAction("download", "Clone a repository", "HTTPS or SSH, public or private", false, func() { a.cloneOpen.Set(true) })
		a.welcomeAction("folder-plus", "Start a local repository", "Create a new repo with git init", false, func() { a.initOpen.Set(true) })
	})
	ui.Show(func() bool {
		id := a.identity.Get()
		return id != nil && (id.Scope == shared.ScopeNone || strings.TrimSpace(id.Name) == "" || strings.TrimSpace(id.Email) == "")
	}, func() {
		a.warningCard("user-round", "Your Git identity is not set", "Commits need a name and email. Set a global identity used by all repositories.", "Set identity…", func() { global := ""; a.identityOpen.Set(&global) })
	})
}

// welcomeAction is one of the ways to start, the primary one filled with the accent.
func (a *app) welcomeAction(iconName, title, desc string, primary bool, onClick func()) {
	look := wlAction
	if primary {
		look = s.Of(wlAction, wlPrimary)
	}
	ui.ButtonBase().Style(look).Label(title).OnClick(onClick).Children(func() {
		tile := wlIconTile
		if primary {
			tile = s.Of(wlIconTile, s.Background(tk.AccentText.Alpha(0.1)), s.TextColor(tk.AccentText))
		}
		ui.Row().Style(tile).Children(func() { ui.Icon(icon(iconName)).Style(s.Width(18), s.Height(18)) })
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Text(title).Style(s.FontSize(14), s.FontWeight(s.Semibold))
			descLook := s.Of(s.FontSize(fsSM), s.TextColor(tk.Text2))
			if primary {
				descLook = s.Of(s.FontSize(fsSM), s.Opacity(0.75))
			}
			ui.Text(desc).Style(descLook)
		})
	})
}

// warningCard is a card that warns, with an optional button.
func (a *app) warningCard(iconName, title, body, button string, onClick func()) {
	ui.Row().Style(wlCard, s.Align(s.Center), s.Gap(12), s.BorderColor(tk.Warning), s.Background(tk.WarningSoft)).Children(func() {
		ui.Icon(icon(iconName)).Style(s.Width(18), s.Height(18), s.TextColor(tk.Warning))
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Text(title).Style(s.FontWeight(s.Semibold), s.TextColor(tk.Text0))
			ui.Text(body).Style(s.FontSize(fsSM), s.LineHeight(1.45), s.TextColor(tk.Text1))
		})
		if button != "" {
			ui.PrimaryButton(button).OnClick(onClick)
		}
	})
}

func (a *app) welcomeLists() {
	a.welcomeGroups()
	ui.Column().Style(wlCard).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.MinHeight(26), s.MarginBottom(8)).Children(func() {
			ui.Text("RECENT REPOSITORIES").Style(wlSection)
		})
		ui.Show(func() bool { return len(a.recent.Get()) == 0 }, func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Padding(10, 0, 4, 0), s.FontSize(fsSM), s.TextColor(tk.Text2)).Children(func() {
				ui.Icon(icon("folder-git-2")).Style(s.Width(20), s.Height(20))
				ui.Text("Repositories you open or clone will appear here.")
			})
		}, func() {
			ui.Column().Style(s.MarginX(-8), s.MaxHeight(360)).Children(func() {
				ui.For(a.recent, func(r shared.RecentRepo) string { return r.Path }, a.recentItem)
			})
		})
	})
}

// recentItem is a recent repository: a tile in a lane colour stable for its path, its name and folder, when it
// was opened.
func (a *app) recentItem(r shared.RecentRepo) {
	lane := laneForString(r.Path)
	hints := ui.NewMemoFunc(func() map[string]string {
		var entries []namedPath
		for _, x := range a.recent.Get() {
			entries = append(entries, namedPath{Path: x.Path, Name: x.Name})
		}
		return distinctParents(entries)
	}, deepEqual[map[string]string])
	row := ui.ButtonBase().Style(wlItem).Label(r.Name).Tooltip(r.Path).OnClick(func() { a.openRepo(r.Path) })
	row.Children(func() {
		ui.Row().Style(s.Width(30), s.Height(30), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), s.Radius(radius), s.Background(laneColor(lane).Alpha(0.14)), s.TextColor(laneInk(lane))).Children(func() {
			ui.Show(func() bool { return a.opening.Get() == r.Path }, func() { ui.Spinner().Style(s.Width(14), s.Height(14)) }, func() {
				ui.Icon(icon("folder-git-2")).Style(s.Width(16), s.Height(16))
			})
		})
		ui.Column().Style(s.Grow(1), s.Shrink(1), s.Basis(0), s.MinWidth(0), s.Gap(1)).Children(func() {
			ui.Row().Style(s.Align(s.Baseline), s.MinWidth(0), s.Width(s.Fill)).Children(func() {
				ui.Text(r.Name).Style(s.FontWeight(s.Semibold), s.TextColor(tk.Text0), s.MaxLines(1))
				ui.Text(func() string { return hints.Get()[r.Path] }).Style(s.MarginLeft(6), s.TextColor(tk.Text3), s.NoWrap(true))
			})
			ui.Text(func() string { return tildify(r.Path, a.info.Get().HomeDir) }).Style(wlPath)
		})
		ui.Text(func() string {
			if r.LastOpened == 0 {
				return ""
			}
			return relativeTime(toUnixSeconds(r.LastOpened), time.Now().Unix())
		}).Style(s.FontSize(fsXS), s.TextColor(tk.Text3), s.NoWrap(true), s.NoShrink(true))
		ui.ButtonBase().Style(s.Width(22), s.Height(22), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), s.Radius(radiusSM), s.TextColor(tk.Text2), s.Opacity(0), s.GroupHover(s.Opacity(1)), s.Hover(s.Background(tk.Bg4), s.TextColor(tk.Danger))).
			Label("Remove " + r.Name + " from recent list").Tooltip("Remove from recent list").OnClick(func() { a.removeRecent(r.Path) }).
			Children(func() { ui.Icon(icon("x")).Style(s.Width(13), s.Height(13)) })
	})
	row.Group()
}

func (a *app) welcomeFooter() {
	ui.Row().Style(wlFooter, s.Basis(s.Fill)).Children(func() {
		ui.Text(func() string {
			info := a.info.Get()
			switch {
			case info.GitVersion != "":
				return "git " + formatGitVersion(info.GitVersion)
			case info.Version != "":
				return "git version unknown"
			}
			return ""
		})
		ui.Text(func() string {
			if v := a.info.Get().Version; v != "" {
				return "Adar " + v
			}
			return ""
		})
		ui.ButtonBase().Label("Settings").OnClick(func() { a.settingsOpen.Set(true) }).Style(s.TextColor(tk.Link), s.Hover(s.Underline(true))).Children(func() {
			ui.Text("Settings")
		})
	})
}

// openRepoDialog asks for a folder and opens its repository.
func (a *app) openRepoDialog() {
	var path string
	var err error
	a.run(func() { path, err = a.b.PickDirectory(shared.PickDirectoryOptions{Title: "Open a repository"}) }, func() {
		if err != nil {
			a.toastError(err)
			return
		}
		if path != "" {
			a.openRepo(path)
		}
	})
}

// openWSLRepoDialog opens a repository inside WSL (Windows): the picker starts in the default distribution's home folder,
// the others are under Linux in it.
func (a *app) openWSLRepoDialog() {
	var home, path string
	var err error
	a.run(func() {
		if home, err = a.b.WSLHomeFolder(); err == nil && home != "" {
			path, err = a.b.PickDirectory(shared.PickDirectoryOptions{Title: "Open a Git repository in WSL", DefaultPath: home})
		}
	}, func() {
		switch {
		case err != nil:
			a.toastError(err)
		case home == "":
			a.notify(toastError, "WSL is not installed, or it has no Linux distribution. Install one with: wsl --install", toastOpts{})
		case path != "":
			a.openRepo(path)
		}
	})
}

// trustDialog asks whether to trust a repository whose config makes git run commands.
func (a *app) trustDialog() {
	ui.DialogFor(a.untrusted, func(u *untrustedRepo, panel ui.Element) {
		panel.Label("Trust this repository?").Style(s.MaxWidth(520), s.Gap(12))
		ui.Text("Trust this repository?").Style(s.FontSize(fsLG), s.FontWeight(s.Semibold))
		ui.Text(u.Message).Style(s.TextColor(tk.Text1), s.LineHeight(1.45))
		ui.Column().Style(s.Gap(2), s.Padding(8, 10), s.Radius(radius), s.Background(tk.Bg0)).Children(func() {
			for _, d := range u.Details[:min(len(u.Details), 8)] {
				ui.Text(d).Style(textMono, s.TextColor(tk.Text2), s.MaxLines(1))
			}
			if n := len(u.Details) - 8; n > 0 {
				ui.Text("and "+strconv.Itoa(n)+" more").Style(s.FontSize(fsSM), textFaint)
			}
		})
		ui.Text("Git runs these commands when Adar reads the repository. Trust it only if you know where it comes from.").Style(s.FontSize(fsSM), s.TextColor(tk.Text2))
		ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
			ui.Button("Cancel").OnClick(func() { a.untrusted.Set(nil) })
			ui.PrimaryButton("Trust and Open").OnClick(a.trustAndOpen)
		})
	})
}
