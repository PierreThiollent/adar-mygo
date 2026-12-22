package main

// The Git console (src/renderer/src/components/palette/GitConsole.tsx): a drawer under the repository, above the
// status bar, running any git command in it. A line is split as a shell would and passed to git as arguments,
// never through a shell; the history is kept with its credentials masked.

import (
	"maps"
	"slices"
	"sync"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The console's stored values, as Electron's localStorage keys.
const (
	consoleHistoryKey = "adar.console.history"
	consoleHistoryMax = 200
	consoleDefaultH   = 240
)

// gitConsole is the console's state: the lines of each repository, written off the window's thread.
type gitConsole struct {
	mu    sync.Mutex
	state consoleState
	// rev changes with the lines; busy names the repositories running a command.
	rev  *ui.Signal[int]
	busy *ui.Signal[map[string]bool]
}

// lines are a repository's lines as they are now.
func (g *gitConsole) lines(repo string) []consoleLine {
	g.mu.Lock()
	defer g.mu.Unlock()
	return slices.Clone(g.state.logs[repo])
}

// clear forgets a repository's lines.
func (g *gitConsole) clear(repo string) {
	g.mu.Lock()
	delete(g.state.logs, repo)
	g.mu.Unlock()
	g.rev.Set(g.rev.Peek() + 1)
}

// consoleFor is the app's console, made on first use.
func (a *app) consoleFor() *gitConsole {
	if a.console == nil {
		a.console = &gitConsole{state: consoleState{runner: a.b}, rev: ui.NewSignal(0), busy: ui.NewSignalFunc(map[string]bool{}, maps.Equal[map[string]bool])}
	}
	return a.console
}

// runConsole runs a console line in repo off the window's thread.
func (a *app) runConsole(repo, line string) {
	g := a.consoleFor()
	if g.busy.Peek()[repo] {
		return
	}
	setBusy := func(on bool) {
		m := map[string]bool{}
		for k, v := range g.busy.Peek() {
			m[k] = v
		}
		m[repo] = on
		g.busy.Set(m)
	}
	setBusy(true)
	closed := false
	a.run(func() {
		g.mu.Lock()
		defer g.mu.Unlock()
		g.state.open = true
		g.state.runConsoleLine(repo, line)
		closed = !g.state.open
	}, func() {
		setBusy(false)
		g.rev.Set(g.rev.Peek() + 1)
		if closed {
			a.consoleOpen.Set(false)
		}
		// What the command changed shows: its refs, its status.
		a.refresh(repo)
		a.loadStatus(repo)
	})
}

// gitConsoleDrawer is the console, while it is open and a repository shows.
func (a *app) gitConsoleDrawer() {
	ui.Show(func() bool { return a.consoleOpen.Get() && a.activeRepo() != "" }, func() {
		g := a.consoleFor()
		height := ui.NewSignal(float64(consoleDefaultH))
		input := ui.NewSignal("")
		history := loadHistory(a.store, consoleHistoryKey, consoleHistoryMax)
		cursor := historyCursor{index: len(history)}
		repo := a.active.Get
		submit := func() {
			r := repo()
			line := input.Peek()
			if r == "" || g.busy.Peek()[r] || line == "" {
				return
			}
			history = pushHistory(history, line, consoleHistoryMax)
			saveHistory(a.store, consoleHistoryKey, history)
			cursor = historyCursor{index: len(history)}
			input.Set("")
			a.runConsole(r, line)
		}
		ui.Column().Style(s.NoShrink(true), s.Width(s.Fill), s.Background(tk.Bg0), s.BorderWidth(1, 0, 0, 0), s.BorderColor(tk.BorderStrong), s.Dynamic(func() s.Attr {
			return s.Height(height.Get())
		})).Label("Git console").Children(func() {
			// The edge above drags the height.
			ui.Box().Style(s.Height(6), s.MarginTop(-3), s.MarginBottom(-3), s.Width(s.Fill), s.Cursor(s.CursorResizeRow), s.Hover(s.Background(tk.AccentSoft))).
				Scrub(height, 120, 2000, 1, ui.ScrubOptions{Axis: s.Vertical, Pixels: 1}).Tooltip("Resize console")
			ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Height(30), s.NoShrink(true), s.Padding(0, 6, 0, 12), s.Background(tk.Bg2), s.BorderWidth(0, 0, 1, 0), s.BorderColor(tk.Border), s.FontSize(fsSM)).Children(func() {
				ui.Icon(icon("terminal")).Style(s.Width(13), s.Height(13), s.TextColor(tk.Accent))
				ui.Text("Git console").Style(s.FontWeight(s.Semibold), s.TextColor(tk.Text0))
				ui.Text(func() string { return a.tabInfo(repo()).Name }).Style(s.MaxWidth(260), s.MaxLines(1), s.Padding(1, 7), s.Radius(9), s.Background(tk.Bg4), s.TextColor(tk.Text1), s.FontSize(fsXS))
				ui.Show(func() bool { return g.busy.Get()[repo()] }, func() { ui.Spinner().Style(s.Width(12), s.Height(12)) })
				ui.Box().Style(s.Grow(1))
				searchButton("eraser", "Clear (Ctrl+L)", func() { g.clear(repo()) })
				searchButton("x", "Close console ("+shortcutLabel("Ctrl+`")+")", func() { a.consoleOpen.Set(false) })
			})
			lines := ui.NewMemoFunc(func() []consoleLine {
				g.rev.Get()
				return g.lines(repo())
			}, func(x, y []consoleLine) bool { return false })
			ui.Show(func() bool { return len(lines.Get()) == 0 }, func() {
				ui.Text(func() string {
					return "Run any git command in " + a.tabInfo(repo()).Name + ". Your git config, SSH keys and credential helpers apply. ↑/↓ for history, Ctrl+L to clear, Esc to close."
				}).Style(s.Grow(1), s.Padding(8, 12), s.FontSize(fsSM), s.TextColor(tk.Text2))
			}, func() {
				ui.List(lines, func(l consoleLine) int { return l.id }, func(l consoleLine, _ ui.ListRow) {
					consoleRow(l)
				}).FollowEnd().Label("Output").Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Padding(8, 12))
			})
			ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Height(34), s.NoShrink(true), s.Padding(0, 12), s.BorderWidth(1, 0, 0, 0), s.BorderColor(tk.Border), s.Background(tk.Bg1)).Children(func() {
				ui.Text("git").Style(s.Padding(1, 6), s.Radius(4), s.Background(tk.AccentSoft), s.TextColor(tk.Accent), s.Font(fontMono), s.FontSize(12), s.FontWeight(s.Bold), s.Dynamic(func() s.Attr {
					if g.busy.Get()[repo()] {
						return s.Opacity(0.6)
					}
					return s.Of()
				}))
				in := ui.TextInput(input).Placeholder(func() string {
					if g.busy.Get()[repo()] {
						return "Running…"
					}
					return "status"
				}).OnSubmit(submit).OnTextKey(func(k ui.TextKey) bool {
					switch {
					case k.Key == ui.KeyUp || k.Key == ui.KeyDown:
						dir := 1
						if k.Key == ui.KeyUp {
							dir = -1
						}
						var text string
						cursor, text = navigateHistory(history, cursor, dir, k.Text())
						k.SetText(text)
						return true
					case k.Key == ui.KeyEscape:
						a.consoleOpen.Set(false)
						return true
					case k.Key == ui.KeyL && k.Mods == ui.Ctrl:
						g.clear(repo())
						return true
					}
					return false
				})
				in.Label("Git command").Style(s.Grow(1), s.MinWidth(0), s.BorderWidth(0), s.Background(s.Transparent), s.Padding(0), s.Font(fontMono), s.FontSize(12.5))
				in.Focus()
			})
		})
	})
}

// consoleRow is a line of the console's output.
func consoleRow(l consoleLine) {
	look := s.Of(s.Font(fontMono), s.FontSize(12), s.LineHeight(1.5), s.Width(s.Fill))
	switch l.kind {
	case consoleLineCmd:
		ui.Row().Style(look, s.MarginTop(8), s.Gap(6), s.FontWeight(s.Semibold), s.TextColor(tk.Text0)).Children(func() {
			ui.Text("$").Style(s.TextColor(tk.Accent))
			ui.Text(l.text).Style(s.Shrink(1), s.MinWidth(0))
		})
	case consoleLineExit:
		color := tk.Text3
		if l.code != nil && *l.code != 0 {
			color = tk.Danger
		}
		ui.Text(l.text).Style(look, s.FontSize(11), s.TextColor(color))
	default:
		colors := map[consoleLineKind]s.Color{consoleLineOut: tk.Text1, consoleLineErr: tk.Warning, consoleLineInfo: tk.Info}
		st := s.Of(look, s.TextColor(colors[l.kind]))
		if l.kind == consoleLineInfo {
			st = s.Of(st, s.Italic(true))
		}
		ui.Text(l.text).Style(st).Selectable()
	}
}
