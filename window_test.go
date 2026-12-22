package main

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/PierreThiollent/adar-mygo/internal/backend"
	"github.com/PierreThiollent/adar-mygo/internal/shared"
	"github.com/egoist/mygo/ui"
)

// testPlatform picks nothing.
type testPlatform struct{ picked string }

func (p *testPlatform) PickDirectory(shared.PickDirectoryOptions) (string, error) {
	return p.picked, nil
}
func (*testPlatform) OpenExternal(string) error                       { return nil }
func (*testPlatform) ShowInFolder(string) error                       { return nil }
func (*testPlatform) PickFile(backend.PickFileDialog) (string, error) { return "", nil }
func (*testPlatform) PickSaveFile(string) (string, error)             { return "", nil }

// newTestApp is an app over a backend of its own, its user data seeded with files (name → content).
func newTestApp(t *testing.T, files map[string]string) (*app, *testPlatform) {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	p := &testPlatform{}
	b := backend.New(backend.Options{UserDataDir: dir, AppVersion: "0.9.0", Platform: p, Emit: func(shared.AdarEvent) {}})
	t.Cleanup(func() { b.Close() })
	a := newApp(b)
	a.load()
	return a, p
}

// shot writes what the tester shows to ADAR_SHOTS/name.png when ADAR_SHOTS is set (to look at it).
func shot(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	dir := os.Getenv("ADAR_SHOTS")
	if dir == "" {
		return
	}
	tt.Frame()
	f, err := os.Create(filepath.Join(dir, name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, tt.Image()); err != nil {
		t.Fatal(err)
	}
}

// realTempDir is a temporary folder as git names it: macOS's /var/folders is a link into /private/var.
func realTempDir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestNetworkProgress(t *testing.T) {
	t.Run("shows git's progress of the active repository's operation in the status bar, until it is done", func(t *testing.T) {
		repo := realTempDir(t)
		if out, err := runTestGit(repo, "init", "-q", "-b", "main"); err != nil {
			t.Fatal(err, out)
		}
		a, _ := newTestApp(t, map[string]string{
			"trusted.json":  `{"version":1,"repos":[` + quoted(repo) + `]}`,
			"settings.json": `{"openTabs":[` + quoted(repo) + `],"activeTab":` + quoted(repo) + `}`,
		})
		tt := ui.NewTester(a.view, 1440, 900)
		tt.Frame()
		half := 45.0
		a.onEvent(shared.AdarEvent{Type: shared.EventProgress, OpID: a.newOpID("fetch"), RepoPath: "/elsewhere", Message: "Counting objects"})
		op := a.newOpID("fetch")
		a.onEvent(shared.AdarEvent{Type: shared.EventProgress, OpID: op, RepoPath: repo, Message: "Receiving objects:  45% (450/1000)", Percent: &half})
		tt.Frame()
		shot(t, tt, "progress")
		if !tt.HasExactText("Receiving objects:  45% (450/1000)") || !tt.HasExactText("45%") || tt.HasText("Counting objects") {
			t.Errorf("texts %q", tt.Texts())
		}
		a.onEvent(shared.AdarEvent{Type: shared.EventProgress, OpID: op, RepoPath: repo, Done: true})
		tt.Frame()
		if tt.HasText("Receiving objects") || !tt.HasExactText(tildify(repo, a.info.Peek().HomeDir)) {
			t.Errorf("after: %q", tt.Texts())
		}
	})
}

func TestWindow(t *testing.T) {
	t.Run("leaves the traffic lights their room, and moves the window from the tab bar and the toolbar", func(t *testing.T) {
		repo := t.TempDir()
		if out, err := runTestGit(repo, "init", "-q", "-b", "main"); err != nil {
			t.Fatal(err, out)
		}
		a, _ := newTestApp(t, map[string]string{
			"trusted.json":  `{"version":1,"repos":[` + quoted(repo) + `]}`,
			"settings.json": `{"openTabs":[` + quoted(repo) + `],"activeTab":` + quoted(repo) + `}`,
		})
		tt := ui.NewTester(a.view, 1440, 900)
		// The traffic lights of a macOS window with a hidden title bar.
		tt.SetTitleBar(ui.TitleBar{Height: 38, Left: 78, ControlsLeft: 14, Bottom: 27})
		for range 5 {
			tt.Frame()
		}
		shot(t, tt, "titlebar")
		plus, ok := tt.Find("New tab")
		if !ok || plus.X < 78 {
			t.Errorf("new tab button at %+v, under the traffic lights", plus)
		}
		if !tt.DragRegionAt(ui.Point{X: 700, Y: 10}) {
			t.Error("the tab bar does not move the window")
		}
		push, _ := tt.Find("Push")
		// The empty room between the Files button and the view switch.
		files, _ := tt.Find("Files")
		if !tt.DragRegionAt(ui.Point{X: files.X + files.W + 40, Y: push.Y + push.H/2}) {
			t.Error("the toolbar does not move the window")
		}
		if tt.DragRegionAt(ui.Point{X: push.X + push.W/2, Y: push.Y + push.H/2}) || tt.DragRegionAt(ui.Point{X: plus.X + plus.W/2, Y: plus.Y + plus.H/2}) {
			t.Error("a button moves the window")
		}
	})

	// Without a text engine (a server with no Pango), the tester draws in its own font.
	if err := registerFonts(); err != nil {
		t.Log(err)
	}

	t.Run("shows the welcome screen with the recent repositories", func(t *testing.T) {
		a, _ := newTestApp(t, map[string]string{
			"recents.json": `[{"path":"/Users/me/Projects/demo","name":"demo","lastOpened":1700000000000},{"path":"/Users/me/work/api","name":"api","lastOpened":1690000000000},{"path":"/Users/me/a/very/long/path/that/goes/on/and/on/and/does/not/fit/in/the/card/at/all/demo","name":"demo","lastOpened":1680000000000}]`,
		})
		tt := ui.NewTester(a.view, 1440, 900)
		shot(t, tt, "welcome")
		for _, text := range []string{"adar", "Open a repository", "Clone a repository", "RECENT REPOSITORIES", "demo", "api"} {
			if !tt.HasText(text) {
				t.Errorf("no %q in %q", text, tt.Texts())
			}
		}
		if u := tt.Untracked(); len(u) > 0 {
			t.Errorf("signals read outside bindings at %v", u)
		}
	})

	t.Run("shows tab groups with their chip, and collapses them", func(t *testing.T) {
		base := realTempDir(t)
		var repos []string
		for _, name := range []string{"api", "app", "landing"} {
			repo := filepath.Join(base, "acme", name)
			if err := os.MkdirAll(repo, 0o755); err != nil {
				t.Fatal(err)
			}
			if _, err := runTestGit(repo, "init", "-q", "-b", "main"); err != nil {
				t.Fatal(err)
			}
			repos = append(repos, repo)
		}
		settings := `{"openTabs":[` + quoted(repos[0]) + `,` + quoted(repos[1]) + `,` + quoted(repos[2]) + `],"activeTab":` + quoted(repos[1]) + `,"tabGroups":[{"id":"g1","name":"Acme","color":"sea","repos":[` + quoted(repos[0]) + `,` + quoted(repos[1]) + `]}]}`
		a, _ := newTestApp(t, map[string]string{"settings.json": settings, "trusted.json": `{"version":1,"repos":[` + quoted(repos[0]) + `,` + quoted(repos[1]) + `,` + quoted(repos[2]) + `]}`})
		tt := ui.NewTester(a.view, 1440, 900)
		shot(t, tt, "groups")
		if !tt.HasText("Acme") || len(a.tabs.Peek()) != 3 {
			t.Fatalf("tabs %d, texts %q", len(a.tabs.Peek()), tt.Texts())
		}
		if err := tt.Click("Acme"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		shot(t, tt, "groups-collapsed")
		if g := a.settings.Peek().TabGroups; len(g) != 1 || !g[0].Collapsed {
			t.Errorf("groups %+v", g)
		}
		if tt.HasText("Close api") {
			t.Error("a collapsed group shows a tab not active")
		}
		// Dropped on the right half of the group's first tab, landing joins the group there.
		a.toggleGroup("g1")
		a.dropTab(repos[2], repos[0], true)
		tt.Frame()
		var order []string
		for _, tab := range a.tabs.Peek() {
			order = append(order, filepath.Base(tab.Path))
		}
		if g := a.settings.Peek().TabGroups; len(g) != 1 || len(g[0].Repos) != 3 || strings.Join(order, " ") != "api landing app" {
			t.Errorf("order %q, groups %+v", order, g)
		}
	})

	t.Run("switches branch from the toolbar's picker", func(t *testing.T) {
		repo := t.TempDir()
		for _, args := range [][]string{
			{"init", "-q", "-b", "main"},
			{"-c", "user.name=A", "-c", "user.email=a@x", "commit", "-q", "--allow-empty", "-m", "first"},
			{"branch", "feature/login"},
			{"branch", "release-1.0"},
		} {
			if out, err := runTestGit(repo, args...); err != nil {
				t.Fatal(err, out)
			}
		}
		a, p := newTestApp(t, nil)
		p.picked = repo
		tt := ui.NewTester(a.view, 1440, 900)
		if err := tt.Click("Open a repository"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if err := tt.Click("Switch branch"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		shot(t, tt, "branch-picker")
		for _, text := range []string{"Local (3)", "feature/login", "release-1.0"} {
			if !tt.HasText(text) {
				t.Errorf("no %q in %q", text, tt.Texts())
			}
		}
		if err := tt.Click("feature/login"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if tab, ok := a.activeTab(); !ok || tab.Info.Head.Branch == nil || *tab.Info.Head.Branch != "feature/login" {
			t.Errorf("head %+v", tab.Info.Head)
		}
	})

	t.Run("groups a tab from its menu, and lists the repositories in the toolbar's", func(t *testing.T) {
		base := t.TempDir()
		var repos []string
		for _, name := range []string{"api", "app"} {
			repo := filepath.Join(base, "acme", name)
			if err := os.MkdirAll(repo, 0o755); err != nil {
				t.Fatal(err)
			}
			if _, err := runTestGit(repo, "init", "-q", "-b", "main"); err != nil {
				t.Fatal(err)
			}
			repos = append(repos, repo)
		}
		a, _ := newTestApp(t, map[string]string{
			"settings.json": `{"openTabs":[` + quoted(repos[0]) + `,` + quoted(repos[1]) + `],"activeTab":` + quoted(repos[0]) + `}`,
			"trusted.json":  `{"version":1,"repos":[` + quoted(repos[0]) + `,` + quoted(repos[1]) + `]}`,
		})
		tt := ui.NewTester(a.view, 1440, 900)
		menu := a.tabMenu(repos[1])
		for _, label := range []string{"Close", "Close Others", "Add to New Group", revealLabel(), "Copy Path"} {
			if _, ok := findMenuItem(menu, label); !ok {
				t.Errorf("no %q in %q", label, menuLabels(menu))
			}
		}
		click(t, menu, "Add to New Group")
		tt.Frame()
		if g := a.settings.Peek().TabGroups; len(g) != 1 || g[0].Name != "acme" || len(g[0].Repos) != 1 || g[0].Repos[0] != repos[1] {
			t.Errorf("groups %+v", g)
		}
		click(t, a.tabMenu(repos[0]), "Add to acme")
		tt.Frame()
		if g := a.settings.Peek().TabGroups; len(g) != 1 || len(g[0].Repos) != 2 {
			t.Errorf("groups %+v", g)
		}
		labels := menuLabels(a.repoMenu(repos[0]))
		if !slices.Contains(labels, "api") || !slices.Contains(labels, "app") || !slices.Contains(labels, "Refresh") {
			t.Errorf("repository menu %q", labels)
		}
		if err := tt.Click("Repository"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		shot(t, tt, "repo-menu")
	})

	t.Run("changes the theme from the settings, and keeps it", func(t *testing.T) {
		a, _ := newTestApp(t, nil)
		tt := ui.NewTester(a.view, 1440, 900)
		tt.KeyPress(ui.Cmd, ui.KeyComma)
		tt.Frame()
		shot(t, tt, "settings")
		for _, text := range []string{"APPEARANCE", "Gaua · night", "Eguna · day", "BEHAVIOUR", "Auto-fetch"} {
			if !tt.HasText(text) {
				t.Errorf("no %q in %q", text, tt.Texts())
			}
		}
		if err := tt.Click("Eguna"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if th := a.settings.Peek().Theme; th != shared.ThemeLight {
			t.Errorf("theme %q", th)
		}
		shot(t, tt, "settings-light")
		if err := tt.Click("Close"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		shot(t, tt, "welcome-light")
	})

	t.Run("starts and clones repositories from the welcome screen", func(t *testing.T) {
		parent := realTempDir(t)
		a, _ := newTestApp(t, nil)
		tt := ui.NewTester(a.view, 1440, 900)
		if err := tt.Click("Start a local repository"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if err := tt.Click("Name"); err != nil {
			t.Fatal(err)
		}
		tt.Type("fresh")
		if err := tt.Click("Initialize in"); err != nil {
			t.Fatal(err)
		}
		tt.KeyPress(ui.Cmd, ui.KeyA)
		tt.Type(parent)
		tt.Frame()
		shot(t, tt, "init")
		if err := tt.Click("Create repository"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		fresh := filepath.Join(parent, "fresh")
		if tab, ok := a.activeTab(); !ok || tab.Path != fresh || tab.Info.Head.Branch == nil || *tab.Info.Head.Branch != "main" {
			t.Fatalf("tab %+v, %v; texts %q", tab, ok, tt.Texts())
		}
		if _, err := runTestGit(fresh, "-c", "user.name=A", "-c", "user.email=a@x", "commit", "-q", "--allow-empty", "-m", "first"); err != nil {
			t.Fatal(err)
		}
		a.active.Set("")
		tt.Frame()
		if err := tt.Click("Clone a repository"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if err := tt.Click("Repository URL"); err != nil {
			t.Fatal(err)
		}
		tt.Type("file://" + fresh)
		if err := tt.Click("Clone into"); err != nil {
			t.Fatal(err)
		}
		tt.KeyPress(ui.Cmd, ui.KeyA)
		tt.Type(filepath.Join(parent, "clones"))
		tt.Frame()
		shot(t, tt, "clone")
		if err := tt.Click("Clone"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if tab, ok := a.activeTab(); !ok || tab.Path != filepath.Join(parent, "clones", "fresh") || len(tab.Info.Remotes) != 1 {
			t.Fatalf("tab %+v, %v; texts %q", tab, ok, tt.Texts())
		}
	})

	t.Run("draws the commit graph of a repository", func(t *testing.T) {
		demo := os.Getenv("ADAR_DEMO_REPO")
		if demo == "" {
			t.Skip("set ADAR_DEMO_REPO to a repository made by scripts/make-fixture-repo.sh")
		}
		a, p := newTestApp(t, map[string]string{"trusted.json": `{"version":1,"repos":[` + quoted(demo) + `]}`})
		p.picked = demo
		tt := ui.NewTester(a.view, 1440, 900)
		if err := tt.Click("Open a repository"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		tt.Frame()
		shot(t, tt, "graph")
		// A push running turns its button to a spinner and says so in the status bar.
		a.setBusy("push:"+demo, "Pushing…")
		tt.Frame()
		shot(t, tt, "busy")
		if !slices.Contains(tt.Texts(), "Pushing…") {
			t.Errorf("no Pushing… among %q", tt.Texts())
		}
		a.setBusy("push:"+demo, "")
		tt.Frame()
		if err := tt.Click("Add value v7"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		tt.Frame()
		shot(t, tt, "commit")
		// A file of the commit shows its diff in place of the graph; Close puts the graph back.
		if err := tt.Click("values.ts"); err != nil {
			t.Fatal(err)
		}
		for range 5 {
			tt.Frame()
		}
		if tab, _ := a.activeTab(); a.center.Peek()[tab.Path] == nil || !tt.HasText("commit 91b758d") {
			t.Errorf("no diff: %v", a.center.Peek())
		}
		shot(t, tt, "diff")
		// The toolbar's repository button opens its menu on a click.
		if err := tt.Click("Repository"); err != nil {
			t.Fatal(err)
		}
		if menu := tt.Menu(); len(menu) == 0 {
			t.Error("no repository menu")
		}
		tt.CloseMenu()
		// Its options: the whole file, then the menu's whitespace.
		if err := tt.Click("Full file"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if !a.settings.Peek().DiffFullFile {
			t.Error("not the full file")
		}
		shot(t, tt, "fullfile")
		if err := tt.Click("More options"); err != nil {
			t.Fatal(err)
		}
		if err := tt.ChooseMenuItem("Ignore whitespace"); err != nil {
			t.Fatalf("%v in %q", err, tt.Menu())
		}
		tt.Frame()
		if !a.settings.Peek().DiffIgnoreWhitespace {
			t.Error("whitespace still compared")
		}
		a.update(map[string]any{"diffFullFile": false, "diffIgnoreWhitespace": false})
		if err := tt.Click("Close (Esc)"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if tab, _ := a.activeTab(); a.center.Peek()[tab.Path] != nil {
			t.Error("the diff stays")
		}
		// The commit's menu copies its hash; hiding a branch reads the log without it.
		tab0, _ := a.activeTab()
		row := a.graphFor(tab0.Path).model.Rows[2]
		click(t, a.rowMenu(tab0.Path, row, nil, nil), "Copy commit SHA")
		eq(t, "copied", tt.Clipboard(), row.Commit.SHA)
		before := len(a.logs.Peek()[tab0.Path])
		a.SetSoloRef(tab0.Path, "refs/heads/main")
		tt.Frame()
		if n := len(a.logs.Peek()[tab0.Path]); n == 0 || n >= before {
			t.Errorf("solo main: %d commits of %d", n, before)
		}
		a.SetSoloRef(tab0.Path, "")
		tt.Frame()
		// The header's handles resize the columns: the author's from its start.
		if r, ok := tt.Find("AUTHOR"); ok {
			y := r.Y + r.H/2
			// The title's box starts right after the handle.
			tt.PressButton(ui.Point{X: r.X - 3, Y: y}, 0, 1)
			tt.MoveTo(ui.Point{X: r.X - 43, Y: y})
			tt.ReleaseButton(ui.Point{X: r.X - 43, Y: y}, 0)
			tt.Frame()
		}
		if w := a.columns.Peek().Author; w <= defaultWidths.Author+20 {
			t.Errorf("author column %d wide after dragging its handle 40 to the left", w)
		}
		shot(t, tt, "columns")
		a.columns.Set(defaultWidths)
		tt.Frame()
		// Cmd-click picks a second commit: the menu acts on both.
		if err := tt.Click("Graph work part 2"); err != nil {
			t.Fatal(err)
		}
		tt.HoldModifiers(ui.Cmd)
		if err := tt.Click("Graph work part 1"); err != nil {
			t.Fatal(err)
		}
		tt.HoldModifiers(0)
		if err := tt.RightClick("Graph work part 1"); err != nil {
			t.Fatal(err)
		}
		if menu := tt.Menu(); len(menu) == 0 || menu[0] != "2 commits selected" {
			t.Errorf("menu %q", menu)
		}
		if err := tt.ChooseMenuItem("Copy commit SHAs"); err != nil {
			t.Fatal(err)
		}
		if n := strings.Count(tt.Clipboard(), "\n"); n != 1 {
			t.Errorf("copied %q", tt.Clipboard())
		}
		tt.Click("Add value v7")
		tt.Frame()
		// Cmd+F searches the messages: the commits found are stepped through.
		tt.Key(ui.Cmd, ui.KeyF)
		tt.Frame()
		tt.Type("graph work")
		tt.Advance(time.Second)
		tt.Frame()
		if !tt.HasText("1 of 3") {
			t.Errorf("search count: %q", tt.Texts())
		}
		tt.Key(0, ui.KeyEnter)
		tt.Frame()
		if sel := a.selected.Peek()[tab0.Path]; !strings.HasPrefix(sel.SHA, "0d83458") {
			t.Errorf("second result %+v", sel)
		}
		shot(t, tt, "search")
		tt.Key(0, ui.KeyEscape)
		tt.Frame()
		if a.searchOpen.Peek() || tt.HasText("1 of 3") {
			t.Error("Esc leaves the search open")
		}
		tt.Click("Add value v7")
		tt.Frame()
		// The left panel's menu of a remote branch hides it from the graph.
		if err := tt.RightClick("experiment"); err != nil {
			t.Fatal(err)
		}
		if menu := tt.Menu(); !slices.Contains(menu, "Checkout (create tracking branch)") {
			t.Errorf("menu %q", menu)
		}
		if err := tt.ChooseMenuItem("Hide in graph"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if !a.hidden.Peek()[tab0.Path]["refs/remotes/origin/experiment"] || tt.HasText("Try an experimental idea") {
			t.Errorf("hidden %v", a.hidden.Peek()[tab0.Path])
		}
		a.SetRefsHidden(tab0.Path, []string{"refs/remotes/origin/experiment"}, false)
		tt.Frame()
		tt.Click("Add value v7")
		tt.Frame()
		// The arrows move the selection.
		tt.KeyPress(0, ui.KeyDown)
		tt.Frame()
		tab, _ := a.activeTab()
		if sel := a.selected.Peek()[tab.Path]; sel.Kind != selectCommit || !strings.HasPrefix(sel.SHA, "331b419") {
			t.Errorf("selection after Down %+v", sel)
		}
		if !tt.HasText("Initial commit") {
			t.Errorf("texts %q", tt.Texts())
		}
	})

	t.Run("stages the working tree's changes and commits them", func(t *testing.T) {
		demo := os.Getenv("ADAR_DEMO_REPO")
		if demo == "" {
			t.Skip("set ADAR_DEMO_REPO to a repository made by scripts/make-fixture-repo.sh")
		}
		repo := filepath.Join(realTempDir(t), "wip")
		if err := os.CopyFS(repo, os.DirFS(demo)); err != nil {
			t.Fatal(err)
		}
		for name, text := range map[string]string{"notes.txt": "new\n", "scratch.log": "noise\n"} {
			if err := os.WriteFile(filepath.Join(repo, name), []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		a, _ := newTestApp(t, map[string]string{
			"trusted.json":  `{"version":1,"repos":[` + quoted(repo) + `]}`,
			"settings.json": `{"openTabs":[` + quoted(repo) + `],"activeTab":` + quoted(repo) + `}`,
		})
		tt := ui.NewTester(a.view, 1440, 900)
		for range 5 {
			tt.Frame()
		}
		if err := tt.Click("// WIP"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if !tt.HasText("UNSTAGED FILES") || !tt.HasText("notes.txt") {
			t.Fatalf("no staging area: %q", tt.Texts())
		}
		// A file's menu ignores files like it.
		if err := tt.RightClick("scratch.log"); err != nil {
			t.Fatal(err)
		}
		if err := tt.ChooseMenuItem("Ignore", "Ignore all *.log files"); err != nil {
			t.Fatalf("%v in %q", err, tt.Menu())
		}
		tt.Frame()
		if gi, _ := os.ReadFile(filepath.Join(repo, ".gitignore")); !strings.Contains(string(gi), "*.log") || tt.HasText("scratch.log") {
			t.Errorf(".gitignore %q", gi)
		}
		// The file shows its diff.
		if err := tt.Click("notes.txt"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if !tt.HasText("Unstaged changes") {
			t.Errorf("no diff of the unstaged file")
		}
		if err := tt.Click("Stage all"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		// The tree view shows the files under their folders.
		if err := tt.Click("File view"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if a.fileView.Peek() != detailsTree || !tt.HasText("src") {
			t.Errorf("tree view %v: %q", a.fileView.Peek(), tt.Texts())
		}
		shot(t, tt, "wip-tree")
		st := a.status.Peek()[repo]
		if len(st.Unstaged) != 0 || !slices.ContainsFunc(st.Staged, func(f shared.FileChange) bool { return f.Path == "notes.txt" }) {
			t.Fatalf("status after Stage all %+v", st)
		}
		if c := a.center.Peek()[repo]; c == nil || c.Kind != shared.DiffStaged {
			t.Errorf("the diff stays on the unstaged side: %+v", c)
		}
		shot(t, tt, "wip")
		// The identity line opens its dialog, which sets the repository's own.
		if err := tt.Click("Author identity"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if a.identityOpen.Peek() == nil {
			t.Fatal("the identity line opens nothing")
		}
		for range 3 {
			tt.Frame()
		}
		if err := tt.Click("Name"); err != nil {
			t.Fatal(err)
		}
		tt.KeyPress(ui.Cmd, ui.KeyA)
		tt.Type("Ada Lovelace")
		if err := tt.Click("Email"); err != nil {
			t.Fatal(err)
		}
		tt.KeyPress(ui.Cmd, ui.KeyA)
		tt.Type("ada@example.com")
		if err := tt.Click("Save"); err != nil {
			t.Fatal(err)
		}
		for range 3 {
			tt.Frame()
		}
		if out, _ := runTestGit(repo, "config", "--local", "user.email"); strings.TrimSpace(out) != "ada@example.com" {
			t.Errorf("local email %q", out)
		}
		if err := tt.Focus("Commit summary"); err != nil {
			t.Fatal(err)
		}
		tt.Type("Add notes")
		tt.Frame()
		if err := tt.Click(fmt.Sprintf("Commit changes to %d files", len(st.Staged))); err != nil {
			t.Fatal(err)
		}
		for range 3 {
			tt.Frame()
		}
		if log := a.logs.Peek()[repo]; len(log) == 0 || log[0].Subject != "Add notes" {
			t.Errorf("no new commit: %+v", log[:min(1, len(log))])
		}
		if st := a.status.Peek()[repo]; len(st.Staged)+len(st.Unstaged) != 0 {
			t.Errorf("status after the commit %+v", st)
		}
	})

	t.Run("makes, renames and deletes branches and tags", func(t *testing.T) {
		demo := os.Getenv("ADAR_DEMO_REPO")
		if demo == "" {
			t.Skip("set ADAR_DEMO_REPO to a repository made by scripts/make-fixture-repo.sh")
		}
		repo := filepath.Join(realTempDir(t), "refs")
		if err := os.CopyFS(repo, os.DirFS(demo)); err != nil {
			t.Fatal(err)
		}
		// A clean working tree, for checking out other commits.
		for _, args := range [][]string{{"reset", "-q", "--hard"}, {"clean", "-qfd"}} {
			if out, err := runTestGit(repo, args...); err != nil {
				t.Fatalf("git %v: %v %s", args, err, out)
			}
		}
		a, _ := newTestApp(t, map[string]string{
			"trusted.json":  `{"version":1,"repos":[` + quoted(repo) + `]}`,
			"settings.json": `{"openTabs":[` + quoted(repo) + `],"activeTab":` + quoted(repo) + `}`,
		})
		tt := ui.NewTester(a.view, 1440, 900)
		for range 5 {
			tt.Frame()
		}
		branches := func() []string {
			out, _ := runTestGit(repo, "branch", "--format=%(refname:short)")
			return strings.Fields(out)
		}
		answer := func(field, value, button string) {
			t.Helper()
			tt.Frame()
			if err := tt.Click(field); err != nil {
				t.Fatalf("%v in %q", err, tt.Texts())
			}
			tt.KeyPress(ui.Cmd, ui.KeyA)
			tt.Type(value)
			if err := tt.Click(button); err != nil {
				t.Fatal(err)
			}
			for range 3 {
				tt.Frame()
			}
		}
		// A commit's menu makes a branch there and checks it out.
		if err := tt.RightClick("Add value v6"); err != nil {
			t.Fatal(err)
		}
		if err := tt.ChooseMenuItem("Create branch here…"); err != nil {
			t.Fatal(err)
		}
		answer("Branch name", "topic", "Create and checkout")
		if head, _ := runTestGit(repo, "branch", "--show-current"); strings.TrimSpace(head) != "topic" {
			t.Fatalf("HEAD on %q, branches %q", head, branches())
		}
		// The left panel's menu renames it (the toolbar shows "topic" too, without a menu).
		branchMenu := func(name string) []menuItem {
			t.Helper()
			c := a.menuContext(repo)
			i := slices.IndexFunc(c.refs.Branches, func(b shared.Ref) bool { return b.Name == name })
			if i < 0 {
				t.Fatalf("no branch %s", name)
			}
			return a.sidebarMenus().localBranchMenu(c, c.refs.Branches[i])
		}
		click(t, branchMenu("topic"), "Rename…")
		answer("New name", "topic-2", "Rename")
		if !slices.Contains(branches(), "topic-2") {
			t.Errorf("branches %q", branches())
		}
		// A tag at a commit.
		if err := tt.RightClick("Add value v5"); err != nil {
			t.Fatal(err)
		}
		if err := tt.ChooseMenuItem("Create tag here…"); err != nil {
			t.Fatal(err)
		}
		answer("Tag name", "v2.0", "Create tag")
		if out, _ := runTestGit(repo, "tag"); !strings.Contains(out, "v2.0") {
			t.Errorf("tags %q", out)
		}
		// Deleting the checked-out branch checks out another one first.
		click(t, branchMenu("topic-2"), "Delete…")
		tt.Frame()
		shot(t, tt, "delete-branch")
		if err := tt.Click("Check out and delete"); err != nil {
			t.Fatalf("%v in %q", err, tt.Texts())
		}
		for range 3 {
			tt.Frame()
		}
		if slices.Contains(branches(), "topic-2") {
			t.Errorf("not deleted: %q", branches())
		}
	})

	t.Run("pushes and pulls from the toolbar", func(t *testing.T) {
		parent := t.TempDir()
		mustGit := func(dir string, args ...string) {
			t.Helper()
			if out, err := runTestGit(dir, args...); err != nil {
				t.Fatalf("git %v: %v %s", args, err, out)
			}
		}
		commit := func(dir, file, message string) {
			t.Helper()
			if err := os.WriteFile(filepath.Join(dir, file), []byte(message+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			mustGit(dir, "add", file)
			mustGit(dir, "-c", "user.name=T", "-c", "user.email=t@example.com", "commit", "-q", "-m", message)
		}
		mustGit(parent, "init", "-q", "--bare", "-b", "main", "origin.git")
		mustGit(parent, "clone", "-q", "origin.git", "work")
		mustGit(parent, "clone", "-q", "origin.git", "other")
		work, other := filepath.Join(parent, "work"), filepath.Join(parent, "other")
		commit(work, "a.txt", "first")
		mustGit(work, "push", "-q", "-u", "origin", "main")
		commit(work, "b.txt", "second")
		a, _ := newTestApp(t, map[string]string{
			"trusted.json":  `{"version":1,"repos":[` + quoted(work) + `]}`,
			"settings.json": `{"openTabs":[` + quoted(work) + `],"activeTab":` + quoted(work) + `}`,
		})
		tt := ui.NewTester(a.view, 1440, 900)
		for range 5 {
			tt.Frame()
		}
		if err := tt.Click("Push"); err != nil {
			t.Fatal(err)
		}
		for range 3 {
			tt.Frame()
		}
		if out, _ := runTestGit(parent+"/origin.git", "log", "-1", "--format=%s", "main"); strings.TrimSpace(out) != "second" {
			t.Errorf("origin's main at %q", out)
		}
		// Someone else pushes; Pull brings it in.
		mustGit(other, "pull", "-q")
		commit(other, "c.txt", "third")
		mustGit(other, "push", "-q")
		if err := tt.Click("Pull"); err != nil {
			t.Fatal(err)
		}
		for range 3 {
			tt.Frame()
		}
		if out, _ := runTestGit(work, "log", "-1", "--format=%s"); strings.TrimSpace(out) != "third" {
			t.Errorf("work at %q", out)
		}
		if !slices.ContainsFunc(tt.Texts(), func(s string) bool { return strings.HasPrefix(s, "fetched ") }) {
			t.Errorf("status bar %q", tt.Texts())
		}
	})

	t.Run("reads the next pages of the log as they come into view", func(t *testing.T) {
		demo := os.Getenv("ADAR_DEMO_REPO")
		if demo == "" {
			t.Skip("set ADAR_DEMO_REPO to a repository made by scripts/make-fixture-repo.sh")
		}
		a, _ := newTestApp(t, map[string]string{
			"trusted.json":  `{"version":1,"repos":[` + quoted(demo) + `]}`,
			"settings.json": `{"graphPageSize":5,"openTabs":[` + quoted(demo) + `],"activeTab":` + quoted(demo) + `}`,
		})
		// A window showing three rows: the list scrolls, and its end reads the next page.
		tt := ui.NewTester(a.view, 1440, 260)
		tt.Frame()
		for range 20 {
			tt.Wheel(ui.Point{X: 700, Y: 180}, 0, 400, true, 0)
			tt.Frame()
		}
		// The fixture has 19 commits besides its stash: four pages of five.
		if n := len(a.logs.Peek()[demo]); n != 19 || a.more[demo] {
			t.Errorf("%d commits loaded, more %v", n, a.more[demo])
		}
	})

	t.Run("opens a repository in a tab, with its toolbar and status bar", func(t *testing.T) {
		repo := t.TempDir()
		for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"-c", "user.name=A", "-c", "user.email=a@x", "commit", "-q", "--allow-empty", "-m", "first"}} {
			if _, err := runTestGit(repo, args...); err != nil {
				t.Fatal(err)
			}
		}
		a, p := newTestApp(t, nil)
		p.picked = repo
		tt := ui.NewTester(a.view, 1440, 900)
		if err := tt.Click("Open a repository"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		shot(t, tt, "repo")
		real, _ := filepath.EvalSymlinks(repo)
		if got := a.active.Peek(); got != real && got != repo {
			t.Fatalf("active %q, want %q", got, repo)
		}
		for _, text := range []string{"REPOSITORY", "BRANCH", "main", "Pull", "Push"} {
			if !tt.HasText(text) {
				t.Errorf("no %q in %q", text, tt.Texts())
			}
		}
		s := a.settings.Peek()
		if len(s.OpenTabs) != 1 || s.ActiveTab == nil || !strings.HasSuffix(*s.ActiveTab, filepath.Base(repo)) {
			t.Errorf("tabs kept %+v, active %v", s.OpenTabs, s.ActiveTab)
		}
		// The zoom follows the shortcuts and is kept.
		tt.KeyPress(ui.Cmd, ui.KeyEqual)
		tt.Frame()
		if z := a.settings.Peek().Zoom; z != 1.1 {
			t.Errorf("zoom %v after zooming in", z)
		}
		tt.KeyPress(ui.Cmd, ui.Key0)
		// Closing the tab shows the welcome screen again.
		if err := tt.Click("Close " + filepath.Base(repo)); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if a.active.Peek() != "" || !tt.HasText("Open a repository") {
			t.Errorf("active %q after closing", a.active.Peek())
		}
	})
}
