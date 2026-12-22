package main

// The status bar: the repository's folder on the left; its branch, the zoom and the versions on the right
// (src/renderer/src/components/layout/StatusBar.tsx).

import (
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/PierreThiollent/adar-mygo/internal/shared"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	statusLook = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Height(statusbarH), s.NoShrink(true), s.Width(s.Fill), s.Padding(0, 12), s.Gap(10), s.Background(tk.Chrome), s.BorderWidth(1, 0, 0, 0), s.BorderColor(tk.Border), s.FontSize(fsXS), s.TextColor(tk.Text2))
	statusItem = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.NoShrink(true))
)

// opsProgress is the latest progress line of each network operation running, in the order they started.
type opsProgress struct {
	ids  []string
	byID map[string]progressState
}

// with is the progress after ev: a done operation leaves it.
func (p opsProgress) with(ev shared.AdarEvent) opsProgress {
	next := opsProgress{ids: slices.Clone(p.ids), byID: maps.Clone(p.byID)}
	if next.byID == nil {
		next.byID = map[string]progressState{}
	}
	if ev.Done {
		next.ids = slices.DeleteFunc(next.ids, func(id string) bool { return id == ev.OpID })
		delete(next.byID, ev.OpID)
		return next
	}
	if _, ok := next.byID[ev.OpID]; !ok {
		next.ids = append(next.ids, ev.OpID)
	}
	next.byID[ev.OpID] = progressState{Message: ev.Message, RepoPath: ev.RepoPath, Percent: ev.Percent}
	return next
}

// busyOps are the operations running, by "kind:repo" (or "kind:opId"), in the order they started.
type busyOps struct {
	keys   []string
	labels map[string]string
}

// setBusy marks the operation key running with label, or done with "".
func (a *app) setBusy(key, label string) {
	b := a.busy.Peek()
	next := busyOps{labels: maps.Clone(b.labels)}
	if next.labels == nil {
		next.labels = map[string]string{}
	}
	next.keys = slices.DeleteFunc(slices.Clone(b.keys), func(k string) bool { return k == key })
	if label == "" {
		delete(next.labels, key)
	} else {
		next.keys = append(next.keys, key)
		next.labels[key] = label
	}
	a.busy.Set(next)
}

// busyLabels are what the operations running in the active repository (and clones) say.
func (a *app) busyLabels() []string {
	b := a.busy.Get()
	return busyLabelsFor(b.labels, b.keys, a.active.Get())
}

// isBusy reports whether an operation of kind runs in repo.
func (a *app) isBusy(kind, repo string) bool {
	return isBusyFor(a.busy.Get().labels, kind, repo)
}

// runBusy runs work as a.run does, marked busy as kind in repo with label while it runs (as Electron's run).
func (a *app) runBusy(kind, repo, label string, work, done func()) {
	key := kind + ":" + repo
	a.setBusy(key, label)
	a.run(work, func() {
		a.setBusy(key, "")
		done()
	})
}

// newOpID is a new id for an operation of that kind ("fetch", "pull", "push", "clone"), which its progress
// events carry. It may be called off the window's thread.
func (a *app) newOpID(kind string) string {
	return kind + "-" + strconv.FormatInt(a.opSeq.Add(1), 10)
}

// statusBar shows where the active repository is and what runs.
func (a *app) statusBar() {
	ui.Row().Style(statusLook).Children(func() {
		ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(10)).Children(func() {
			running := func() (progressEntry, bool) {
				ops := a.ops.Get()
				return pickProgress(ops.byID, ops.ids, a.active.Get())
			}
			ui.Show(func() bool { _, ok := running(); return ok }, func() {
				ui.Row().Style(s.Gap(7), s.Align(s.Center), s.MinWidth(0), s.TextColor(tk.Text1)).Children(func() {
					ui.Spinner().Style(s.Width(11), s.Height(11), s.NoShrink(true))
					ui.Text(func() string {
						p, _ := running()
						if p.State.Message != "" {
							return p.State.Message
						}
						if labels := a.busyLabels(); len(labels) > 0 {
							return labels[0]
						}
						return "Working…"
					}).Style(s.MaxLines(1), s.Shrink(1))
					percent := func() (float64, bool) {
						p, _ := running()
						if p.State.Percent == nil {
							return 0, false
						}
						return min(max(*p.State.Percent, 0), 100), true
					}
					ui.Show(func() bool { _, ok := percent(); return ok }, func() {
						ui.Box().Style(s.Width(120), s.Height(4), s.Radius(2), s.NoShrink(true), s.Overflow(s.Clip), s.Background(tk.Bg4)).Children(func() {
							ui.Box().Style(s.Height(s.Fill), s.Background(tk.Accent), s.Dynamic(func() s.Attr { v, _ := percent(); return s.Width(1.2 * v) }))
						})
						ui.Text(func() string { v, _ := percent(); return strconv.Itoa(int(v+0.5)) + "%" }).Style(s.NoShrink(true), s.Font(fontMono))
					})
				})
			}, func() {
				ui.Show(func() bool { return len(a.busyLabels()) > 0 }, func() {
					ui.Row().Style(s.Gap(7), s.Align(s.Center), s.MinWidth(0), s.TextColor(tk.Text1)).Children(func() {
						ui.Spinner().Style(s.Width(11), s.Height(11), s.NoShrink(true))
						ui.Text(func() string { return strings.Join(a.busyLabels(), " · ") }).Style(s.MaxLines(1), s.Shrink(1))
					})
				}, func() {
					ui.Text(func() string {
						if t, ok := a.activeTab(); ok {
							return tildify(t.Path, a.info.Get().HomeDir)
						}
						return ""
					}).Style(s.Font(fontMono), s.FontSize(10.5), s.MaxLines(1))
				})
			})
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
			ui.Row().Style(statusItem).Tooltip(func() string {
				t, _ := a.activeTab()
				_, tip := versionLabel(a.info.Get(), t.Info.WSL)
				return tip
			}).Children(func() {
				ui.Icon(logoMark).Style(s.Width(12), s.Height(12), s.TextColor(tk.LogoMark))
				ui.Text(func() string {
					t, _ := a.activeTab()
					label, _ := versionLabel(a.info.Get(), t.Info.WSL)
					return label
				}).Style(s.Font(fontMono))
			})
		})
	})
}

// versionLabel names the versions of Adar and of the git that runs in the repository in front, wsl's when it is inside a
// distribution; tip says it at length.
func versionLabel(info shared.AppInfo, wsl *shared.RepoWSL) (label, tip string) {
	label = "Adar " + info.Version
	tip = label
	version, short, long := info.GitVersion, "", ""
	if wsl != nil {
		version, short, long = wsl.GitVersion, " (WSL)", " in WSL ("+wsl.Distro+")"
	}
	if v := formatGitVersion(version); v != "" {
		label += " · git " + v + short
		tip += " · git " + v + long
	}
	return label, tip + " · " + string(info.Platform)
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
