package main

// The status bar: the repository's folder on the left; its branch, the zoom and the versions on the right
// (src/renderer/src/components/layout/StatusBar.tsx).

import (
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	statusLook = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Height(statusbarH), s.NoShrink(true), s.Width(s.Fill), s.Padding(0, 12), s.Gap(10), s.Background(tk.Chrome), s.BorderWidth(1, 0, 0, 0), s.BorderColor(tk.Border), s.FontSize(fsXS), s.TextColor(tk.Text2))
	statusItem = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.NoShrink(true))
)

// statusBar shows where the active repository is and what runs.
func (a *app) statusBar() {
	ui.Row().Style(statusLook).Children(func() {
		ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(10)).Children(func() {
			ui.Text(func() string {
				if t, ok := a.activeTab(); ok {
					return tildify(t.Path, a.info.Get().HomeDir)
				}
				return ""
			}).Style(s.Font(fontMono), s.FontSize(10.5), s.MaxLines(1))
		})
		ui.Row().Style(s.NoShrink(true), s.Align(s.Center), s.Gap(14)).Children(func() {
			ui.Show(func() bool { _, ok := a.activeTab(); return ok }, func() {
				ui.Row().Style(statusItem).Children(func() {
					ui.Icon(icon("cloud")).Style(s.Width(12), s.Height(12))
					ui.Text(func() string {
						t, _ := a.activeTab()
						at, ok := a.fetchedAt.Get()[t.Path]
						if !ok {
							return "not fetched yet"
						}
						return "fetched " + relativeTime(at.Unix(), a.now.Get().Unix())
					})
				})
				ui.Row().Style(statusItem).Children(func() {
					ui.Box().Style(s.Width(7), s.Height(7), s.Radius(4), s.Background(tk.Accent))
					ui.Text(func() string {
						t, _ := a.activeTab()
						return headLabel(headOf(t))
					}).Style(s.MaxWidth(180), s.MaxLines(1), s.TextColor(tk.Text1), s.Font(fontMono))
					ui.Text(func() string { ahead, _ := a.tracking(); return "↑" + strconv.Itoa(ahead) }).Style(s.Font(fontMono), s.Dynamic(func() s.Attr {
						if ahead, _ := a.tracking(); ahead > 0 {
							return s.TextColor(tk.Accent)
						}
						return s.TextColor(tk.Text3)
					}))
					ui.Text(func() string { _, behind := a.tracking(); return "↓" + strconv.Itoa(behind) }).Style(s.Font(fontMono), s.Dynamic(func() s.Attr {
						if _, behind := a.tracking(); behind > 0 {
							return s.TextColor(tk.Accent)
						}
						return s.TextColor(tk.Text3)
					}))
				})
			})
			ui.Text(func() string {
				z := a.settings.Get().Zoom
				return strconv.Itoa(int(z*100+0.5)) + "%"
			}).Style(s.Font(fontMono), s.Dynamic(func() s.Attr {
				if a.settings.Get().Zoom != defaultZoom {
					return s.TextColor(tk.Accent)
				}
				return s.Attr{}
			}))
			ui.Row().Style(statusItem).Children(func() {
				ui.Icon(logoMark).Style(s.Width(12), s.Height(12), s.TextColor(tk.LogoMark))
				ui.Text(func() string {
					info := a.info.Get()
					text := "Adar " + info.Version
					if v := formatGitVersion(info.GitVersion); v != "" {
						text += " · git " + v
					}
					return text
				}).Style(s.Font(fontMono))
			})
		})
	})
}

// headOf is what the status bar reads of a tab's HEAD.
func headOf(t openTab) *headView {
	if t.Path == "" {
		return nil
	}
	h := headView{Detached: t.Info.Head.Detached, Unborn: t.Info.Head.Unborn}
	if t.Info.Head.Branch != nil {
		h.Branch = *t.Info.Head.Branch
	}
	if t.Info.Head.SHA != nil {
		h.SHA = *t.Info.Head.SHA
	}
	return &h
}

// tracking is how far the active repository's checked-out branch is ahead of and behind its upstream.
func (a *app) tracking() (ahead, behind int) {
	t, ok := a.activeTab()
	if !ok {
		return 0, 0
	}
	refs, ok := a.refs.Get()[t.Path]
	if !ok {
		return 0, 0
	}
	for _, b := range refs.Branches {
		if b.IsHead {
			if b.Ahead != nil {
				ahead = *b.Ahead
			}
			if b.Behind != nil {
				behind = *b.Behind
			}
		}
	}
	return ahead, behind
}
