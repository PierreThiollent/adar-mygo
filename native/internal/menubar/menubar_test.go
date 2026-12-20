package menubar

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// menuBar.test.ts.

const repo = "/work/api"

func refsAt(upstreamSHA string, behind int, branch string) shared.RefsResult {
	zero, b := 0, behind
	return shared.RefsResult{
		Head:     shared.HeadInfo{SHA: ptr("local"), Branch: &branch},
		Branches: []shared.Ref{{Name: branch, FullName: "refs/heads/" + branch, Type: shared.RefTypeBranch, SHA: "local", IsHead: true, Upstream: "origin/" + branch, Ahead: &zero, Behind: &b}},
		Remotes:  []shared.Ref{{Name: "origin/" + branch, FullName: "refs/remotes/origin/" + branch, Type: shared.RefTypeRemote, SHA: upstreamSHA, Remote: "origin"}},
	}
}

func ptr(s string) *string { return &s }

type fakeTray struct {
	image     string
	destroyed bool
}

func (f *fakeTray) SetImage(name string) { f.image = name }
func (f *fakeTray) Destroy()             { f.destroyed = true }

type world struct {
	current       shared.RefsResult
	trays         []*fakeTray
	notifications []struct{ title, body, repo string }
	goos          string
}

// tray is the menu bar item, failing the test when there is none.
func (w *world) tray(t *testing.T) *fakeTray {
	t.Helper()
	if len(w.trays) == 0 {
		t.Fatal("no menu bar item")
	}
	return w.trays[0]
}

func (w *world) setup(over func(*shared.AppSettings)) *MenuBar {
	m := New(Deps{
		Refs:    func(string) (shared.RefsResult, error) { return w.current, nil },
		NewTray: func(image string) Tray { t := &fakeTray{image: image}; w.trays = append(w.trays, t); return t },
		Notify: func(title, body, r string) {
			w.notifications = append(w.notifications, struct{ title, body, repo string }{title, body, r})
		},
		GOOS: w.goos,
	})
	s := shared.DefaultSettings
	s.TabGroups = []shared.TabGroup{{ID: "g", Name: "OBSFootball", Color: "sea", Repos: []string{repo}}}
	if over != nil {
		over(&s)
	}
	m.Apply(s)
	return m
}

func newWorld() *world {
	return &world{current: refsAt("up1", 0, "main"), goos: "darwin"}
}

func TestMenuBar(t *testing.T) {
	t.Run("notifies and marks the icon when a fetch brings new commits to the checked-out branch", func(t *testing.T) {
		w := newWorld()
		m := w.setup(nil)
		m.BeforeFetch(repo)
		w.current = refsAt("up2", 3, "main")
		m.AfterFetch(repo)
		if len(w.notifications) != 1 || w.notifications[0].title != "api · OBSFootball" || w.notifications[0].body != "3 new commits on main from origin." || w.notifications[0].repo != repo {
			t.Errorf("notifications %+v", w.notifications)
		}
		if w.tray(t).image != IconNew {
			t.Errorf("trays %+v", w.trays)
		}
	})

	t.Run("tells of new commits on other local branches too, and marks the icon only for the checked-out one", func(t *testing.T) {
		withOthers := func(releaseSHA string, releaseBehind int) shared.RefsResult {
			r := refsAt("up1", 0, "main")
			for _, o := range []struct {
				name, sha string
				behind    int
			}{{"release/1.0", releaseSHA, releaseBehind}, {"feature/x", "f1", 0}} {
				zero, b := 0, o.behind
				r.Branches = append(r.Branches, shared.Ref{Name: o.name, FullName: "refs/heads/" + o.name, Type: shared.RefTypeBranch, SHA: "l", Upstream: "origin/" + o.name, Ahead: &zero, Behind: &b})
				r.Remotes = append(r.Remotes, shared.Ref{Name: "origin/" + o.name, FullName: "refs/remotes/origin/" + o.name, Type: shared.RefTypeRemote, SHA: o.sha, Remote: "origin"})
			}
			return r
		}
		w := newWorld()
		m := w.setup(nil)
		w.current = withOthers("r1", 0)
		m.BeforeFetch(repo)
		w.current = withOthers("r2", 2)
		m.AfterFetch(repo)
		if len(w.notifications) != 1 || w.notifications[0].body != "2 new commits on release/1.0 from origin." {
			t.Errorf("notifications %+v", w.notifications)
		}
		// The panel shows the checked-out branch: nothing new there.
		if w.tray(t).image != IconRest {
			t.Errorf("icon %s", w.tray(t).image)
		}
		for _, c := range []struct {
			list []NewCommits
			want string
		}{
			{[]NewCommits{{"main", "origin", 3, true}}, "3 new commits on main from origin."},
			{[]NewCommits{{"release/1.0", "origin", 1, false}, {"main", "origin", 1, true}, {"feature/x", "origin", 2, false}}, "1 new commit on main from origin. Also on release/1.0 (1) and feature/x (2)."},
			{[]NewCommits{{"a", "origin", 1, false}, {"b", "origin", 1, false}, {"c", "origin", 1, false}, {"d", "origin", 1, false}}, "New commits on a (1), b (1), c (1) and 1 more."},
		} {
			if got := NewCommitsText(c.list); got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
		}
	})

	t.Run("stays quiet when nothing new arrived, the branch changed, or notifications are off", func(t *testing.T) {
		w := newWorld()
		m := w.setup(nil)
		m.BeforeFetch(repo)
		m.AfterFetch(repo)
		m.BeforeFetch(repo)
		w.current = refsAt("up2", 3, "other")
		m.AfterFetch(repo)
		if len(w.notifications) != 0 || w.tray(t).image != IconRest {
			t.Errorf("notifications %+v, icon %s", w.notifications, w.tray(t).image)
		}
		quiet := w.setup(func(s *shared.AppSettings) { s.NotifyNewCommits = false })
		w.current = refsAt("up1", 0, "main")
		quiet.BeforeFetch(repo)
		w.current = refsAt("up2", 1, "main")
		quiet.AfterFetch(repo)
		if len(w.notifications) != 0 || w.trays[1].image != IconNew {
			t.Errorf("quiet: %+v, icon %s", w.notifications, w.trays[1].image)
		}
	})

	t.Run("animates the icon while network operations run and counts the panel's own", func(t *testing.T) {
		w := newWorld()
		m := w.setup(nil)
		m.NetworkStarted(true)
		if w.tray(t).image != FetchFrames[0] {
			t.Errorf("first frame %s", w.tray(t).image)
		}
		time.Sleep(FrameEvery + FrameEvery/2)
		if w.tray(t).image != FetchFrames[1] {
			t.Errorf("second frame %s", w.tray(t).image)
		}
		if !m.PanelOperationRunning() {
			t.Error("not running")
		}
		m.NetworkEnded(true)
		if m.PanelOperationRunning() || w.tray(t).image != IconRest {
			t.Errorf("after: %v, %s", m.PanelOperationRunning(), w.tray(t).image)
		}
	})

	t.Run("shows the icon only on macOS and while the setting is on", func(t *testing.T) {
		w := newWorld()
		m := w.setup(nil)
		if len(w.trays) != 1 {
			t.Fatalf("trays %d", len(w.trays))
		}
		s := shared.DefaultSettings
		s.MenuBarIcon = false
		m.Apply(s)
		if !w.tray(t).destroyed {
			t.Error("not destroyed")
		}
		w.goos = "linux"
		w.setup(nil)
		if len(w.trays) != 1 {
			t.Errorf("linux tray: %d", len(w.trays))
		}
	})

	t.Run("lets the panel read only repositories Adar opened", func(t *testing.T) {
		w := newWorld()
		m := w.setup(nil)
		if m.IsAdmitted(repo) {
			t.Error("admitted before")
		}
		if err := m.Admit(repo); err != nil || !m.IsAdmitted(repo) {
			t.Errorf("admit: %v", err)
		}
		if err := m.Admit("relative/path"); err == nil || !strings.Contains(err.Error(), "repository path") {
			t.Errorf("relative: %v", err)
		}
		_ = slices.Contains[[]string]
	})
}
