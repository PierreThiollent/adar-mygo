package main

// The window: the tab bar on top, the welcome screen or the open repository, the status bar at the bottom
// (src/renderer/src/App.tsx).

import (
	"math"
	"time"

	"github.com/PierreThiollent/adar-mygo/internal/shared"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	appRoot = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Background(tk.Bg1), s.TextColor(tk.Text0), s.Font(fontUI), s.FontSize(fsMD))
	appBody = s.Of(s.Grow(1), s.MinHeight(0), s.Width(s.Fill))
)

// view makes the window's interface.
func (a *app) view() {
	c := ui.Current()
	a.window = c
	c.After(time.Minute, a.autoFetch)
	type appearance struct {
		theme  shared.ThemeSetting
		accent string
	}
	look := ui.NewMemo(func() appearance {
		st := a.settings.Get()
		return appearance{st.Theme, st.AccentColor}
	})
	ui.Effect(func() {
		p := look.Get()
		applyTheme(c, p.theme, p.accent)
	})
	// The active repository's refs are read when it shows first.
	ui.Watch(a.activeRepo, func(path, _ string) {
		if _, ok := a.refs.Peek()[path]; path != "" && !ok {
			a.loadRefs(path)
		}
	})
	a.shortcuts()
	a.syncPulls()
	a.followOutside(c)
	a.followTerminalLook()
	keepAs(a, c, windowMemoryKey, a.windowNow)
	keepAs(a, c, reviewMemoryKey, a.reviewsNow)
	ui.Column().Style(appRoot).Children(func() {
		a.tabBar()
		ui.Column().Style(appBody).Children(func() {
			type front struct {
				group string
				tab   bool
			}
			ui.DynamicOn(func() front {
				g, _ := a.activeGroup()
				_, inTab := a.activeTab()
				return front{g.ID, inTab}
			}, func(f front) {
				switch {
				case f.group != "":
					a.groupWorkspace(f.group)
				case f.tab:
					a.workspace()
				default:
					a.welcome()
				}
			})
		})
		a.gitConsoleDrawer()
		a.statusBar()
	})
	a.toastViewport()
	a.pictureDialog()
	a.refDropPopover()
	a.groupColorDialog()
	a.trustDialog()
	a.settingsDialog(a.settingsOpen)
	a.initDialog()
	a.cloneDialog()
	a.connectDialog()
	a.createPullDialog()
	a.identityDialog(a.identityOpen)
	a.questionDialog()
	a.cleanupDialog()
	a.keptDialog()
	a.remotesDialog()
	a.addRemoteDialog()
	a.newWorktreeDialog()
	a.palette()
	a.markdownReader()
	a.fileSheet()
	a.rewordDialog()
	a.credentialDialog()
}

// workspace shows the active repository: its toolbar and, until the graph is ported, an empty centre.
func (a *app) workspace() {
	a.toolbar()
	// The panels' widths, which their dividers set, are saved a moment after they stop moving.
	st := ui.Untrack(a.settings.Get)
	left := ui.NewSignal(float32(max(180, st.LeftPanelWidth)))
	right := ui.NewSignal(float32(max(280, st.RightPanelWidth)))
	c := ui.Current()
	cancel := func() {}
	saveLater := func(key string, w float32) {
		cancel()
		cancel = c.After(400*time.Millisecond, func() { a.update(map[string]any{key: math.Round(float64(w))}) })
	}
	ui.Watch(left.Get, func(w, _ float32) { saveLater("leftPanelWidth", w) })
	ui.Watch(right.Get, func(w, _ float32) { saveLater("rightPanelWidth", w) })
	dock := ui.NewSignal(float32(max(140, st.TerminalDockHeight)))
	ui.Watch(dock.Get, func(h, _ float32) { saveLater("terminalDockHeight", h) })
	main := func() {
		ui.Split(left, a.leftPanel, func() {
			ui.Split(right, a.centre, a.rightPanel).Second().Collapsed(a.rightHidden.Get).Reset(380).
				Limits(ui.SplitLimits{FirstMin: 360, SecondMin: 280, SecondMax: 720}).
				Style(s.Width(s.Fill), s.Height(s.Fill))
		}).Collapsed(func() bool {
			return a.leftHidden.Get() || a.hidesGitSidebar()
		}).Reset(260).Limits(ui.SplitLimits{FirstMin: 180, FirstMax: 520, SecondMin: 640}).
			Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill))
	}
	// The terminals of the repository in front: in place of the graph and its panels, or docked under them.
	terminals := func() {
		ui.Dynamic(func() {
			repo := a.active.Get()
			a.terminalWorkspace(repo, repo)
		})
	}
	mode := ui.NewMemo(func() shared.TerminalViewMode { return a.terminalView(a.active.Get()) })
	ui.Dynamic(func() {
		switch mode.Get() {
		case shared.TerminalViewModeTerminal:
			ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).Children(terminals)
		case shared.TerminalViewModeBoth:
			ui.SplitVertical(dock, main, terminals).Second().Limits(ui.SplitLimits{FirstMin: 280, SecondMin: 140}).
				Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill))
		default:
			main()
		}
	})
}

// hidesGitSidebar lets Files and reviews use the space without changing the saved panel preference.
func (a *app) hidesGitSidebar() bool {
	repo := a.active.Get()
	return a.showingFiles() || a.reviewFor.Get()[repo] != nil || a.inboxFor.Get()[repo]
}

// showingFiles follows the priority of the centre views.
func (a *app) showingFiles() bool {
	repo := a.active.Get()
	_, open := a.filesOpen.Get()[repo]
	return open && a.rebaseOpen.Get()[repo] == "" && a.conflictOpen.Get()[repo] == ""
}

// centre is the graph, or the diff of a file in its place. The graph stays made under the diff, keeping its
// scroll and search.
func (a *app) centre() {
	diff := ui.NewMemoFunc(func() *shared.DiffTarget {
		t, _ := a.activeTab()
		return a.center.Get()[t.Path]
	}, func(x, y *shared.DiffTarget) bool { return sameTarget(x, y) })
	conflict := ui.NewMemo(func() string {
		t, _ := a.activeTab()
		return a.conflictOpen.Get()[t.Path]
	})
	rebase := ui.NewMemo(func() string {
		t, _ := a.activeTab()
		base, ok := a.rebaseOpen.Get()[t.Path]
		if !ok {
			return ""
		}
		return base
	})
	view := ui.NewMemoFunc(func() *fileView {
		t, _ := a.activeTab()
		return a.fileViews.Get()[t.Path]
	}, func(x, y *fileView) bool { return x == y || x != nil && y != nil && *x == *y })
	files := ui.NewMemo(func() *string {
		t, _ := a.activeTab()
		if f, ok := a.filesOpen.Get()[t.Path]; ok {
			return &f
		}
		return nil
	})
	reflog := ui.NewMemo(func() reflogMode {
		t, _ := a.activeTab()
		return a.reflogOpen.Get()[t.Path]
	})
	ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill)).Children(func() {
		ui.Dynamic(func() { a.operationBanner(a.active.Get()) })
		inbox := ui.NewMemo(func() bool { return a.inboxFor.Get()[a.active.Get()] })
		review := ui.NewMemo(func() int {
			if t := a.reviewFor.Get()[a.active.Get()]; t != nil {
				return t.Number
			}
			return 0
		})
		ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).Hidden(func() bool {
			return diff.Get() != nil || view.Get() != nil || reflog.Get() != "" || files.Get() != nil || conflict.Get() != "" || rebase.Get() != "" || inbox.Get() || review.Get() != 0
		}).Children(a.graph)
		ui.Dynamic(func() {
			// Files temporarily replaces the review or inbox; closing it reveals the same view.
			if f := files.Get(); f != nil && rebase.Get() == "" && conflict.Get() == "" {
				a.filesView(a.active.Peek(), *f)
				return
			}
			if n := review.Get(); n != 0 {
				a.reviewView(a.active.Peek(), n)
				return
			}
			if inbox.Get() {
				a.inboxView(a.active.Peek())
				return
			}
			if base := rebase.Get(); base != "" {
				a.rebaseView(a.active.Peek(), base)
				return
			}
			if file := conflict.Get(); file != "" {
				a.conflictView(a.active.Peek(), file)
				return
			}
			if mode := reflog.Get(); mode != "" {
				a.reflogView(a.active.Peek(), mode)
				return
			}
			if v := view.Get(); v != nil {
				if v.Blame {
					a.blameView(a.active.Peek(), v.Path, v.Rev)
				} else {
					a.fileHistoryView(a.active.Peek(), v.Path)
				}
				return
			}
			if target := diff.Get(); target != nil {
				a.diffView(a.active.Peek(), *target)
			}
		})
	})
}
