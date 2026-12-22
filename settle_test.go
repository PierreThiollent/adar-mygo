package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PierreThiollent/adar-mygo/internal/shared"
	"github.com/egoist/mygo/ui"
)

// settleApp is an app over a repository whose changes come from outside, as git run in a terminal.
type settleApp struct {
	*app
	t    *testing.T
	tt   *ui.Tester
	repo string
}

func newSettleApp(t *testing.T) *settleApp {
	t.Helper()
	a, tt, repo, _, _ := newNoticeApp(t)
	return &settleApp{app: a, t: t, tt: tt, repo: repo}
}

func (a *settleApp) put(text string) {
	a.t.Helper()
	if err := os.WriteFile(filepath.Join(a.repo, "notes.txt"), []byte(text), 0o644); err != nil {
		a.t.Fatal(err)
	}
}

// git runs git, then tells Adar the repository changed, as its watcher does.
func (a *settleApp) git(args ...string) {
	a.t.Helper()
	if out, err := runTestGit(a.repo, append([]string{"-c", "user.name=A", "-c", "user.email=a@x"}, args...)...); err != nil {
		a.t.Fatalf("git %v: %v %s", args, err, out)
	}
	a.reread()
}

func (a *settleApp) reread() {
	a.onEvent(shared.AdarEvent{Type: shared.EventRepoChanged, RepoPath: a.repo, Scopes: []shared.RepoChangeScope{shared.ChangedRefs}})
	a.tt.Advance(refreshDelay * 2)
	frames(a.tt, 3)
}

func (a *settleApp) choose(sel selection) {
	a.selectRow(a.repo, sel)
	frames(a.tt, 2)
}

func (a *settleApp) head() string { return a.logs.Peek()[a.repo][0].SHA }

func (a *settleApp) wantHead(what string) {
	a.t.Helper()
	eq(a.t, what, a.selected.Peek()[a.repo], selection{Kind: selectCommit, SHA: a.head()})
}

func TestNothingLeftToCommit(t *testing.T) {
	a := newSettleApp(t)
	a.put("one\n")
	a.reread()
	a.choose(selection{Kind: selectWip})
	a.openDiff(a.repo, shared.DiffTarget{Kind: shared.DiffUnstaged, Path: "notes.txt"})

	a.git("add", ".")
	if d := a.center.Peek()[a.repo]; d == nil || d.Kind != shared.DiffStaged {
		t.Errorf("the diff does not follow the file staged elsewhere: %+v", d)
	}
	eq(t, "with changes left, the panel stays", a.selected.Peek()[a.repo].Kind, selectWip)

	a.git("commit", "-q", "-m", "Add notes")
	a.wantHead("after the commit")
	if a.center.Peek()[a.repo] != nil {
		t.Error("the diff of a file already committed stays")
	}
	if !a.tt.HasText("Add notes") {
		t.Errorf("the panel shows %q", a.tt.Texts())
	}

	a.choose(selection{Kind: selectWip})
	a.reread()
	eq(t, "opened with nothing to commit, to amend, it stays", a.selected.Peek()[a.repo].Kind, selectWip)
}

func TestSelectedCommitReplaced(t *testing.T) {
	a := newSettleApp(t)
	a.git("commit", "-q", "--allow-empty", "-m", "second")
	first := a.logs.Peek()[a.repo][1].SHA

	a.choose(selection{Kind: selectCommit, SHA: a.head()})
	a.git("commit", "-q", "--amend", "--allow-empty", "-m", "second, amended")
	a.wantHead("after an amend")

	a.choose(selection{Kind: selectCommit, SHA: first})
	a.git("commit", "-q", "--allow-empty", "-m", "third")
	eq(t, "a commit still there stays selected", a.selected.Peek()[a.repo].SHA, first)

	a.choose(selection{Kind: selectCommit, SHA: a.head()})
	a.git("reset", "-q", "--hard", "HEAD~1")
	a.wantHead("after a reset")
}

func TestSelectedCommitHiddenWithItsBranch(t *testing.T) {
	a := newSettleApp(t)
	a.git("checkout", "-q", "-b", "topic")
	a.git("commit", "-q", "--allow-empty", "-m", "on topic")
	topic := a.head()
	a.git("checkout", "-q", "main")
	a.choose(selection{Kind: selectCommit, SHA: topic})
	a.hidden.Set(map[string]map[string]bool{a.repo: {"refs/heads/topic": true}})
	a.loadRefs(a.repo)
	eq(t, "selected", a.selected.Peek()[a.repo].SHA, topic)
}

func TestSelectedStash(t *testing.T) {
	a := newSettleApp(t)
	for _, text := range []string{"one\n", "two\n"} {
		a.put(text)
		a.git("stash", "push", "-q", "-u", "-m", "Keep "+strings.TrimSpace(text))
	}
	older := a.refs.Peek()[a.repo].Stashes[1]
	a.choose(selection{Kind: selectStash, Index: 1, SHA: older.SHA})
	shot(t, a.tt, "stash-panel")
	for _, text := range []string{"STASH", "stash@{1}", "Keep one", "1 file changed", "Pop"} {
		if !a.tt.HasText(text) {
			t.Errorf("no %q in %q", text, a.tt.Texts())
		}
	}

	a.git("stash", "drop", "-q", "stash@{0}")
	eq(t, "once the newer one is dropped", a.selected.Peek()[a.repo], selection{Kind: selectStash, Index: 0, SHA: older.SHA})
	if err := a.tt.Click("Pop"); err != nil {
		t.Fatal(err)
	}
	frames(a.tt, 4)
	a.wantHead("once popped")
}

func TestCommitGone(t *testing.T) {
	list := func(shas string) []shared.Commit {
		var out []shared.Commit
		for _, c := range shas {
			out = append(out, shared.Commit{SHA: string(c)})
		}
		return out
	}
	for _, c := range []struct {
		name, before, now, sha string
		more, want             bool
	}{
		{"still there", "cba", "dcba", "a", false, false},
		{"amended", "cba", "dba", "c", false, true},
		{"the only commit, amended", "a", "b", "a", false, true},
		{"pushed off the end of the page", "cba", "dcb", "a", true, false},
		{"amended, with more to load", "cba", "dba", "c", true, true},
		{"never loaded", "cba", "cba", "z", false, false},
		{"the log could not be read", "cba", "", "c", false, false},
	} {
		eq(t, c.name, commitGone(list(c.before), list(c.now), c.sha, c.more), c.want)
	}
}
