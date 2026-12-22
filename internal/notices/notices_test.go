package notices

import (
	"encoding/base64"
	"errors"
	"reflect"
	"strings"
	"testing"
)

// notices.test.ts. The window's pauses while a page loads have no counterpart in native UI: the gate only waits
// for a window that listens.

type fake struct {
	opts      Options
	shown     bool
	listeners map[string][]func()
}

func (f *fake) Identifier() string { return f.opts.ID }
func (f *fake) On(event string, l func()) {
	if f.listeners == nil {
		f.listeners = map[string][]func(){}
	}
	f.listeners[event] = append(f.listeners[event], l)
}
func (f *fake) Show() { f.shown = true }
func (f *fake) fire(event string) {
	for _, l := range f.listeners[event] {
		l()
	}
}

type setupT struct {
	n      *Notices
	made   *[]*fake
	opened *[]Target
}

func setup(ids bool, history func() ([]Handle, error)) setupT {
	made := &[]*fake{}
	opened := &[]Target{}
	n := New(Deps{
		Create:  func(o Options) Handle { f := &fake{opts: o}; *made = append(*made, f); return f },
		Open:    func(t Target) { *opened = append(*opened, t) },
		IDs:     ids,
		History: history,
	})
	return setupT{n, made, opened}
}

var (
	text     = Text{Title: "Claude Code finished", Subtitle: "Basoa › landing", Body: "3 files changed"}
	terminal = Target{Kind: "terminal", Owner: "/Users/ana/code/landing", ID: "t7"}
	repoT    = Target{Kind: "repo", Repo: "/Users/ana/code/api"}
)

func TestNotices(t *testing.T) {
	t.Run("shows a notification, keeps it, and opens what it is about when it is clicked", func(t *testing.T) {
		s := setup(true, nil)
		s.n.Show(text, terminal)
		made := *s.made
		if len(made) != 1 || !made[0].shown || made[0].opts.Text != text || s.n.Size() != 1 {
			t.Fatalf("made %+v", made)
		}
		made[0].fire("click")
		// Clicked, it is gone from the screen: nothing left to keep.
		if !reflect.DeepEqual(*s.opened, []Target{terminal}) || s.n.Size() != 0 {
			t.Errorf("opened %+v, kept %d", *s.opened, s.n.Size())
		}
	})

	t.Run("writes what a click opens in the identifier, each notification with its own", func(t *testing.T) {
		s := setup(true, nil)
		s.n.Show(text, repoT)
		s.n.Show(text, repoT)
		made := *s.made
		if len(made) != 2 || made[0].opts.ID == made[1].opts.ID {
			t.Fatalf("ids %+v", made)
		}
		for _, f := range made {
			if got, ok := TargetOfID(f.opts.ID); !ok || got != repoT {
				t.Errorf("%s: %+v", f.opts.ID, got)
			}
		}
		// Where identifiers are short (Windows' are), the notification has the system's own.
		plain := setup(false, nil)
		plain.n.Show(text, repoT)
		if id := madeAt(t, plain.made, 0).opts.ID; id != "" {
			t.Errorf("id %q", id)
		}
		madeAt(t, plain.made, 0).fire("click")
		if !reflect.DeepEqual(*plain.opened, []Target{repoT}) {
			t.Errorf("opened %+v", *plain.opened)
		}
	})

	t.Run("keeps the latest ones only, and forgets one that could not be shown", func(t *testing.T) {
		s := setup(true, nil)
		for i := 0; i < MaxKept+5; i++ {
			s.n.Show(text, Target{Kind: "repo", Repo: "/code/r" + itoa(i)})
		}
		if s.n.Size() != MaxKept {
			t.Errorf("kept %d", s.n.Size())
		}
		made := *s.made
		if len(made) == 0 {
			t.Fatal("no notification made")
		}
		made[len(made)-1].fire("failed")
		if s.n.Size() != MaxKept-1 {
			t.Errorf("kept %d", s.n.Size())
		}
		made[len(made)-2].fire("click")
		if want := []Target{{Kind: "repo", Repo: "/code/r" + itoa(MaxKept+3)}}; !reflect.DeepEqual(*s.opened, want) {
			t.Errorf("opened %+v", *s.opened)
		}
	})

	t.Run("answers the clicks on notifications an earlier run left in Notification Center", func(t *testing.T) {
		old := &fake{opts: Options{Text: text, ID: NoticeID(repoT, "earlier0")}}
		foreign := &fake{opts: Options{Text: text, ID: "something-else"}}
		var s setupT
		s = setup(true, func() ([]Handle, error) {
			out := []Handle{old, foreign}
			for _, f := range *s.made {
				out = append(out, f)
			}
			return out, nil
		})
		s.n.Show(text, terminal)
		if n := s.n.Restore(); n != 1 || s.n.Size() != 2 {
			t.Errorf("restored %d, kept %d", n, s.n.Size())
		}
		old.fire("click")
		foreign.fire("click")
		if !reflect.DeepEqual(*s.opened, []Target{repoT}) {
			t.Errorf("opened %+v", *s.opened)
		}
		// The one shown in this run is not taken twice.
		madeAt(t, s.made, 0).fire("click")
		if !reflect.DeepEqual(*s.opened, []Target{repoT, terminal}) {
			t.Errorf("opened %+v", *s.opened)
		}
	})

	t.Run("opens once when a notification is two objects, and goes on when Notification Center will not say", func(t *testing.T) {
		s := setup(true, nil)
		s.n.Show(text, terminal)
		madeAt(t, s.made, 0).fire("click")
		madeAt(t, s.made, 0).fire("click")
		if !reflect.DeepEqual(*s.opened, []Target{terminal}) {
			t.Errorf("opened %+v", *s.opened)
		}
		failing := setup(true, func() ([]Handle, error) { return nil, errors.New("not signed") })
		if n := failing.n.Restore(); n != 0 {
			t.Errorf("failing %d", n)
		}
		if n := setup(true, nil).n.Restore(); n != 0 {
			t.Errorf("no history %d", n)
		}
	})
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	s := ""
	for ; n > 0; n /= 10 {
		s = string(rune('0'+n%10)) + s
	}
	return s
}

func TestWhatANotificationOpens(t *testing.T) {
	t.Run("is only what Adar writes", func(t *testing.T) {
		for _, target := range []Target{
			repoT,
			terminal,
			{Kind: "terminal", Owner: "group:g1", ID: "t2"},
			{Kind: "pull", Repo: "/code/api", Number: 42, View: "review"},
			{Kind: "agent", Path: "/code/api-wt", Repo: "/code/api", View: "commit", SHA: strings.Repeat("a", 40)},
			{Kind: "agent", Path: `C:\code\api`, Repo: `C:\code\api`, View: "changes"},
		} {
			if got, ok := TargetOfID(NoticeID(target, "x1")); !ok || got != target {
				t.Errorf("%+v: %+v, %v", target, got, ok)
			}
		}
		for _, bad := range []any{
			map[string]any{"kind": "repo", "repo": "relative/path"},
			map[string]any{"kind": "repo", "repo": "/a\x00b"},
			map[string]any{"kind": "pull", "repo": "/code/api", "number": -1, "view": "review"},
			map[string]any{"kind": "pull", "repo": "/code/api", "number": 1, "view": "settings"},
			map[string]any{"kind": "agent", "path": "/a", "repo": "/a", "view": "graph"},
			map[string]any{"kind": "terminal", "owner": "somewhere", "id": "t1"},
			map[string]any{"kind": "terminal", "owner": "/code/api", "id": ""},
			map[string]any{"kind": "run", "command": "rm -rf /"},
			nil,
			"repo",
		} {
			if got, ok := ParseTarget(bad); ok {
				t.Errorf("%v: %+v", bad, got)
			}
		}
		// A commit's name that is none is left out, not passed on.
		if got, ok := ParseTarget(map[string]any{"kind": "agent", "path": "/a", "repo": "/a", "view": "commit", "sha": "--all"}); !ok || got != (Target{Kind: "agent", Path: "/a", Repo: "/a", View: "commit"}) {
			t.Errorf("--all: %+v, %v", got, ok)
		}
		for _, id := range []string{"", "adar.", "adar.x", "adar.x.not base64!", "adar.x." + base64.RawURLEncoding.EncodeToString([]byte("not json")), "other.x.e30"} {
			if got, ok := TargetOfID(id); ok {
				t.Errorf("%q: %+v", id, got)
			}
		}
	})
}

func TestGate(t *testing.T) {
	t.Run("keeps what a click opens until the window listens, then sends it in order", func(t *testing.T) {
		var sent []string
		g := NewGate(func(e string) { sent = append(sent, e) })
		// The window was closed: the click made a new one, which hears nothing yet.
		g.Emit("open-terminal")
		g.Emit("open-pull")
		if len(sent) != 0 {
			t.Errorf("sent %q", sent)
		}
		g.Ready()
		if !reflect.DeepEqual(sent, []string{"open-terminal", "open-pull"}) {
			t.Errorf("sent %q", sent)
		}
		g.Emit("open-agent")
		if len(sent) != 3 {
			t.Errorf("sent %q", sent)
		}
		// The window closes: what comes waits for the next one.
		g.Gone()
		g.Emit("later")
		if len(sent) != 3 {
			t.Errorf("sent %q", sent)
		}
		g.Ready()
		if len(sent) != 4 || sent[3] != "later" {
			t.Errorf("sent %q", sent)
		}
	})
}

// madeAt is the i-th notification made, failing the test when there are fewer.
func madeAt(t *testing.T, made *[]*fake, i int) *fake {
	t.Helper()
	if i >= len(*made) {
		t.Fatalf("%d notifications made", len(*made))
	}
	return (*made)[i]
}
