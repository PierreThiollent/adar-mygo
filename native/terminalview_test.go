package main

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/PierreThiollent/adar-mygo/native/internal/backend"
	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
	"github.com/egoist/mygo/ui"
)

func TestTerminalsInTheWindow(t *testing.T) {
	t.Run("starts a shell from the terminal view, types into it, splits it and closes the pane", func(t *testing.T) {
		if _, err := os.Stat("/bin/sh"); err != nil {
			t.Skip("no /bin/sh")
		}
		t.Setenv("SHELL", "/bin/sh")
		repo := realTempDir(t)
		for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"-c", "user.name=A", "-c", "user.email=a@x", "commit", "-q", "--allow-empty", "-m", "first"}} {
			if _, err := runTestGit(repo, args...); err != nil {
				t.Fatal(err)
			}
		}
		dir := t.TempDir()
		if err := os.WriteFile(dir+"/trusted.json", []byte(`{"version":1,"repos":["`+repo+`"]}`), 0o644); err != nil {
			t.Fatal(err)
		}
		// The backend's events come back on this goroutine, as the window's Post brings them to its thread.
		events := make(chan shared.AdarEvent, 4096)
		p := &testPlatform{picked: repo}
		b := backend.New(backend.Options{UserDataDir: dir, AppVersion: "0.9.0", Platform: p, Emit: func(ev shared.AdarEvent) { events <- ev }})
		t.Cleanup(func() { b.Close() })
		a := newApp(b)
		a.load()
		tt := ui.NewTester(a.view, 1440, 900)
		frame := func() {
			for {
				select {
				case ev := <-events:
					a.onEvent(ev)
					continue
				default:
				}
				break
			}
			tt.Frame()
		}
		if err := tt.Click("Open a repository"); err != nil {
			t.Fatal(err)
		}
		frame()
		a.setTerminalView(repo, shared.TerminalViewModeTerminal)
		frame()
		shot(t, tt, "terminal-empty")
		if !tt.HasText("Start a terminal") {
			t.Fatalf("no start choice in %q", tt.Texts())
		}
		if err := tt.Click("Start Shell"); err != nil {
			t.Fatal(err)
		}
		frame()
		id := a.terms.currentTerminal(repo)
		e := a.termObjs[id]
		if id == "" || e == nil {
			t.Fatalf("no terminal: %q", id)
		}
		tt.Type("echo adar-$((40+2))")
		tt.KeyPress(0, ui.KeyEnter)
		deadline := time.Now().Add(10 * time.Second)
		for !strings.Contains(e.term.Text(), "adar-42") && time.Now().Before(deadline) {
			time.Sleep(20 * time.Millisecond)
			frame()
		}
		shot(t, tt, "terminal-shell")
		if !strings.Contains(e.term.Text(), "adar-42") {
			t.Fatalf("the shell did not answer: %q", e.term.Text())
		}
		// ⌘F with the terminal shown alone finds in it; Esc closes the bar and ends the search.
		a.findInCurrentView()
		frame()
		if !a.termFind.PeekHas(repo) {
			t.Fatal("Find did not open the terminal's find bar")
		}
		if _, ok := tt.Find("Find in the terminal"); !ok {
			t.Fatalf("no find bar in %q", tt.Texts())
		}
		tt.Type("adar-42")
		for e.search.Peek().Total == 0 && time.Now().Before(deadline.Add(5*time.Second)) {
			time.Sleep(20 * time.Millisecond)
			frame()
		}
		if st := e.search.Peek(); st.Text != "adar-42" || st.Total == 0 {
			t.Fatalf("search = %+v", st)
		}
		shot(t, tt, "terminal-find")
		tt.KeyPress(0, ui.KeyEscape)
		frame()
		if a.termFind.PeekHas(repo) || e.search.Peek().Text != "" {
			t.Fatalf("Esc left the find bar open: %v %+v", a.termFind.PeekHas(repo), e.search.Peek())
		}
		a.splitTerminal(repo, repo, paneAxisRow)
		frame()
		if tab := activeTermTab(a.terms.workspaces[repo]); tab == nil || len(panesOf(tab.tree)) != 2 {
			t.Fatalf("not split: %+v", tab)
		}
		shot(t, tt, "terminal-split")
		a.closeTerminal(a.terms.currentTerminal(repo))
		frame()
		if tab := activeTermTab(a.terms.workspaces[repo]); tab == nil || len(panesOf(tab.tree)) != 1 {
			t.Errorf("the choice is still there: %+v", tab)
		}
		a.closeTermTab(repo, activeTermTab(a.terms.workspaces[repo]).id)
		frame()
		if tab := activeTermTab(a.terms.workspaces[repo]); tab != nil {
			t.Errorf("a tab is left: %+v", tab)
		}
	})
}

func TestTerminalTabDrag(t *testing.T) {
	const owner = "repo"
	a := &app{
		termRev: ui.NewSignal(0),
		terms: &terminalSplits{workspaces: map[string]terminalWorkspace{
			owner: {tabs: []terminalTab{{id: "a", name: "Alpha"}, {id: "b", name: "Beta"}, {id: "c", name: "Gamma"}}, active: "c"},
		}},
	}
	tt := ui.NewTester(func() {
		ui.Row().Children(func() {
			ui.Dynamic(func() {
				a.termRev.Get()
				ws := a.terms.workspaces[owner]
				for i, tab := range ws.tabs {
					a.terminalTabButton(owner, tab, terminalTabLabel{text: tab.name}, tab.id == ws.active, i > 0, i+1 < len(ws.tabs))
				}
			})
		})
	}, 480, 80)
	tt.Frame()
	alpha, foundAlpha := tt.Find("Alpha")
	gamma, foundGamma := tt.Find("Gamma")
	if !foundAlpha || !foundGamma {
		t.Fatalf("tabs missing: %v", tt.Texts())
	}
	tt.Drag(alpha.Center(), ui.Point{X: gamma.X + gamma.W*0.68, Y: gamma.Center().Y})
	ws := a.terms.workspaces[owner]
	if got := terminalIDs(ws.tabs); got != "bca" || ws.active != "c" {
		t.Fatalf("after dragging Alpha past Gamma: order = %q, active = %q", got, ws.active)
	}
}
