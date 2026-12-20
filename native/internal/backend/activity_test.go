package backend

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// system/activity.test.ts: reading a folder's HEAD and upstream, and following a repository's folder and a linked
// worktree through commits (an agent's and Adar's own) and pushes.

func worktreeSetup(t *testing.T) (repo, wt string) {
	t.Helper()
	repo = initRepo(t)
	commitFile(t, repo, "a.txt", "one\ntwo\n", "first")
	wt = filepath.Join(tempDir(t), "claude-rooms")
	git(t, repo, "worktree", "add", "-q", "-b", "claude/hold-rooms", wt)
	return repo, wt
}

func addOrigin(t *testing.T, repo string) string {
	t.Helper()
	origin := filepath.Join(tempDir(t), "origin.git")
	git(t, repo, "init", "-q", "--bare", origin)
	git(t, repo, "remote", "add", "origin", origin)
	return origin
}

func TestActivityReading(t *testing.T) {
	isolateGitConfig(t, true)

	t.Run("reads commits and the agents of their Co-Authored-By trailers", func(t *testing.T) {
		rec := func(sha string, at, s, trailers string) string {
			return sha + "\x1f" + at + "\x1f" + s + "\x1f" + trailers + "\x1e\n"
		}
		out := rec(sha40("a"), "200", "Second", "Codex <codex@openai.com>") + rec(sha40("b"), "100", "First", "Claude <noreply@anthropic.com>\x1dAne <ane@example.com>")
		want := AgentLog{
			Commits:   []shared.AgentCommit{{SHA: sha40("a"), Subject: "Second", At: 200_000}, {SHA: sha40("b"), Subject: "First", At: 100_000}},
			CoAuthors: []string{"Claude", "Codex"},
		}
		if got := ParseAgentLog(out); !reflect.DeepEqual(got, want) {
			t.Errorf("got %+v", got)
		}
	})

	t.Run("says where a folder's HEAD and upstream are", func(t *testing.T) {
		repo, wt := worktreeSetup(t)
		h := head(t, repo, "HEAD")
		look := func(dir string) (HeadLook, bool) {
			t.Helper()
			l, ok, err := LookAtHead(dir)
			must(t, err)
			return l, ok
		}
		if l, ok := look(wt); !ok || l != (HeadLook{Head: h, Branch: "claude/hold-rooms"}) {
			t.Errorf("worktree %+v, %v", l, ok)
		}
		addOrigin(t, repo)
		git(t, repo, "push", "-q", "-u", "origin", "main")
		if l, ok := look(repo); !ok || l != (HeadLook{Head: h, Branch: "main", Upstream: "origin/main", UpstreamSHA: h}) {
			t.Errorf("repo %+v, %v", l, ok)
		}
		git(t, wt, "checkout", "-q", "--detach")
		if l, ok := look(wt); !ok || l.Head != h || l.Branch != "" || l.Upstream != "" {
			t.Errorf("detached %+v, %v", l, ok)
		}
		if l, ok := look(filepath.Join(repo, "no-such-folder")); ok {
			t.Errorf("missing %+v", l)
		}
	})
}

type tracked struct {
	tracker *ActivityTracker
	mu      sync.Mutex
	events  []shared.AdarEvent
}

func (tr *tracked) said() []shared.AgentEvent {
	tr.mu.Lock()
	defer tr.mu.Unlock()
	var out []shared.AgentEvent
	for _, e := range tr.events {
		if e.Type == shared.EventAgents {
			out = append(out, e.Events...)
		}
	}
	return out
}

func track(t *testing.T, on bool) *tracked {
	tr := &tracked{}
	tr.tracker = NewActivityTracker(ActivityOptions{
		Emit:     func(e shared.AdarEvent) { tr.mu.Lock(); tr.events = append(tr.events, e); tr.mu.Unlock() },
		Notify:   func() bool { return on },
		OwnGrace: 200 * time.Millisecond,
	})
	t.Cleanup(tr.tracker.Close)
	return tr
}

func TestActivityTracker(t *testing.T) {
	isolateGitConfig(t, true)

	t.Run("follows the repository's folder and its worktrees, and nothing while the notifications are off", func(t *testing.T) {
		repo, wt := worktreeSetup(t)
		on := track(t, true)
		must(t, on.tracker.Watch([]string{repo}))
		must(t, on.tracker.LookNow())
		want := []TrackedFolder{{Path: repo, Repo: repo, IsMain: true, Branch: "main"}, {Path: wt, Repo: repo, Branch: "claude/hold-rooms"}}
		if got := on.tracker.List(); !reflect.DeepEqual(got, want) {
			t.Errorf("list %+v", got)
		}
		// Nothing happened yet: the first look only records where things are.
		if s := on.said(); len(s) != 0 {
			t.Errorf("said %+v", s)
		}
		off := track(t, false)
		must(t, off.tracker.Watch([]string{repo}))
		must(t, off.tracker.LookNow())
		if got := off.tracker.List(); len(got) != 0 {
			t.Errorf("off %+v", got)
		}
	})

	t.Run("tells of an agent's commits and its first push, and marks Adar's own", func(t *testing.T) {
		repo, wt := worktreeSetup(t)
		tr := track(t, true)
		must(t, tr.tracker.Watch([]string{repo}))
		must(t, tr.tracker.LookNow())

		commitFile(t, wt, "hold.ts", "a\nb\n", "Hold rooms while paying\n\nCo-Authored-By: Claude <noreply@anthropic.com>")
		must(t, tr.tracker.LookNow())
		said := tr.said()
		if len(said) != 1 {
			t.Fatalf("said %+v", said)
		}
		if e := said[0]; e.Kind != shared.AgentEventCommit || e.Path != wt || e.Repo != repo || deref(e.Branch) != "claude/hold-rooms" || e.IsMain || e.Files != 1 ||
			deref(e.Agent) != "Claude" || e.Own || len(e.Commits) != 1 || e.Commits[0].Subject != "Hold rooms while paying" {
			t.Errorf("commit %+v", e)
		}

		// What Adar commits itself is its own.
		tr.tracker.OwnStart(wt)
		commitFile(t, wt, "b.txt", "b\n", "From Adar")
		tr.tracker.OwnEnd(wt)
		must(t, tr.tracker.LookNow())
		if s := tr.said(); len(s) < 2 || s[len(s)-1].Kind != shared.AgentEventCommit || !s[len(s)-1].Own {
			t.Errorf("own %+v", s)
		}
		time.Sleep(300 * time.Millisecond)

		addOrigin(t, repo)
		git(t, wt, "push", "-q", "-u", "origin", "claude/hold-rooms")
		must(t, tr.tracker.LookNow())
		// A first push counts from the base the branch started at; the agent is the one its commits name.
		s := tr.said()
		if len(s) == 0 {
			t.Fatal("nothing said")
		}
		if e := s[len(s)-1]; e.Kind != shared.AgentEventPush || e.Path != wt || e.Upstream != "origin/claude/hold-rooms" || e.Count != 2 || e.Subject != "From Adar" || deref(e.Agent) != "Claude" || e.Own {
			t.Errorf("push %+v", e)
		}
	})

	t.Run("names the commit pushed on the base branch, in the repository's own folder", func(t *testing.T) {
		repo := initRepo(t)
		commitFile(t, repo, "a.txt", "one\n", "first")
		addOrigin(t, repo)
		git(t, repo, "push", "-q", "-u", "origin", "main")
		tr := track(t, true)
		must(t, tr.tracker.Watch([]string{repo}))
		must(t, tr.tracker.LookNow())

		commitFile(t, repo, "hero.css", "h1 { margin: 0 }\n", "Fix hero spacing")
		commitFile(t, repo, "nav.css", "nav { gap: 8px }\n", "Tighten the nav")
		must(t, tr.tracker.LookNow())
		said := tr.said()
		if len(said) != 1 || said[0].Kind != shared.AgentEventCommit || said[0].Path != repo || !said[0].IsMain || deref(said[0].Branch) != "main" || said[0].Agent != nil || said[0].Files != 2 {
			t.Errorf("commit %+v", said)
		}
		git(t, repo, "push", "-q")
		must(t, tr.tracker.LookNow())
		s := tr.said()
		if len(s) == 0 {
			t.Fatal("nothing said")
		}
		if e := s[len(s)-1]; e.Kind != shared.AgentEventPush || e.Path != repo || !e.IsMain || e.Upstream != "origin/main" || e.Count != 2 || e.Subject != "Tighten the nav" || e.Own {
			t.Errorf("push %+v", e)
		}
	})

	t.Run("looks again when the tabs' watcher reports a change of refs", func(t *testing.T) {
		repo, wt := worktreeSetup(t)
		tr := track(t, true)
		must(t, tr.tracker.Watch([]string{repo}))
		must(t, tr.tracker.LookNow())
		commitFile(t, wt, "hold.ts", "a\n", "Hold rooms")
		// Files changing is no reason to look; refs are (they are shared by every worktree of the repository).
		tr.tracker.RepoChanged(shared.AdarEvent{Type: shared.EventRepoChanged, RepoPath: repo, Scopes: []shared.RepoChangeScope{"worktree"}})
		time.Sleep(150 * time.Millisecond)
		if s := tr.said(); len(s) != 0 {
			t.Errorf("said %+v", s)
		}
		tr.tracker.RepoChanged(shared.AdarEvent{Type: shared.EventRepoChanged, RepoPath: repo, Scopes: []shared.RepoChangeScope{"refs"}})
		if !waitFor(func() bool {
			s := tr.said()
			return len(s) == 1 && s[0].Kind == shared.AgentEventCommit && s[0].Path == wt
		}, 8*time.Second) {
			t.Errorf("said %+v", tr.said())
		}
	})
	_ = os.Remove
	_ = strings.TrimSpace
}
