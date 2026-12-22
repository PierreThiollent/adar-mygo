package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/PierreThiollent/adar-mygo/internal/backend"
	"github.com/PierreThiollent/adar-mygo/internal/shared"
	"github.com/egoist/mygo/ui"
)

// newNoticeApp is an app over an open repository, whose notifications are kept rather than shown.
func newNoticeApp(t *testing.T) (a *app, tt *ui.Tester, repo string, terminals *[]shared.TerminalNotice, agents *[]shared.AgentNotice) {
	t.Helper()
	repo = realTempDir(t)
	for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"-c", "user.name=A", "-c", "user.email=a@x", "commit", "-q", "--allow-empty", "-m", "first"}} {
		if _, err := runTestGit(repo, args...); err != nil {
			t.Fatal(err)
		}
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "trusted.json"), []byte(`{"version":1,"repos":[`+quoted(repo)+`]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	terminals, agents = new([]shared.TerminalNotice), new([]shared.AgentNotice)
	b := backend.New(backend.Options{UserDataDir: dir, AppVersion: "0.9.0", Platform: &testPlatform{}, Emit: func(shared.AdarEvent) {},
		NotifyTerminal: func(n shared.TerminalNotice) { *terminals = append(*terminals, n) },
		NotifyAgent:    func(n shared.AgentNotice) { *agents = append(*agents, n) }})
	t.Cleanup(func() { b.Close() })
	a = newApp(b)
	a.load()
	tt = ui.NewTester(a.view, 1440, 900)
	a.openRepo(repo)
	tt.Frame()
	return a, tt, repo, terminals, agents
}

func TestRepositoryChangedOutside(t *testing.T) {
	a, tt, repo, _, _ := newNoticeApp(t)
	t.Run("reads the status again when a file changes, once for a burst", func(t *testing.T) {
		if err := os.WriteFile(filepath.Join(repo, "new.txt"), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		for range 3 {
			a.onEvent(shared.AdarEvent{Type: shared.EventRepoChanged, RepoPath: repo, Scopes: []shared.RepoChangeScope{shared.ChangedWorktree}})
		}
		if n := len(a.status.Peek()[repo].Unstaged); n != 0 {
			t.Fatalf("read %d files before the burst ended", n)
		}
		tt.Advance(refreshDelay + 10*time.Millisecond)
		if n := len(a.status.Peek()[repo].Unstaged); n != 1 {
			t.Errorf("%d files changed, want 1", n)
		}
	})
	t.Run("shows a commit made elsewhere", func(t *testing.T) {
		if _, err := runTestGit(repo, "-c", "user.name=A", "-c", "user.email=a@x", "commit", "-q", "--allow-empty", "-m", "by an agent"); err != nil {
			t.Fatal(err)
		}
		a.onEvent(shared.AdarEvent{Type: shared.EventRepoChanged, RepoPath: repo, Scopes: []shared.RepoChangeScope{shared.ChangedRefs}})
		tt.Advance(refreshDelay + 10*time.Millisecond)
		if commits := a.logs.Peek()[repo]; len(commits) != 2 || commits[0].Subject != "by an agent" {
			t.Errorf("commits %+v", commits)
		}
	})
	t.Run("ignores a repository that is not open", func(t *testing.T) {
		a.onEvent(shared.AdarEvent{Type: shared.EventRepoChanged, RepoPath: "/elsewhere", Scopes: []shared.RepoChangeScope{shared.ChangedRefs}})
		eq(t, "waiting", len(a.changed), 0)
	})
}

func TestTerminalNotifications(t *testing.T) {
	a, _, repo, notices, _ := newNoticeApp(t)
	say := func(state shared.AgentRunState) {
		a.onEvent(shared.AdarEvent{Type: shared.EventTerminalInfo, Info: &shared.TerminalInfo{ID: "t1", Owner: repo, Name: "Claude Code", State: &state}})
	}
	say(shared.AgentRunStateWorking)
	say(shared.AgentRunStateNeedsYou)
	say(shared.AgentRunStateNeedsYou)
	if len(*notices) != 1 || (*notices)[0].Title != "Claude Code needs you" {
		t.Fatalf("notices %+v", *notices)
	}
	a.update(map[string]any{"notifyTerminalFinished": false})
	say(shared.AgentRunStateFinished)
	eq(t, "notices once turned off", len(*notices), 1)
}

func TestNoticeTarget(t *testing.T) {
	for _, want := range []noticeTarget{
		{Terminal: &shared.TerminalNoticeOpen{Owner: "/w/api", ID: "t1"}},
		{Agent: &shared.AgentOpen{Path: "/w/api", Repo: "/w/api", View: shared.AgentViewCommit, SHA: "abc"}},
		{Repo: "/w/api"},
	} {
		got, ok := parseNoticeTarget(want.id())
		if !ok {
			t.Fatalf("%s is not read back", want.id())
		}
		eq(t, "target", got, want)
	}
	for _, id := range []string{"", "pull:/w/api#1:x", "open:", "open:{}", "open:[1]"} {
		if _, ok := parseNoticeTarget(id); ok {
			t.Errorf("%q opens something", id)
		}
	}
}

func TestShowAgentWork(t *testing.T) {
	a, tt, repo, _, _ := newNoticeApp(t)
	sha := a.logs.Peek()[repo][0].SHA
	a.setTerminalView(repo, shared.TerminalViewModeTerminal)
	a.openNotice(noticeTarget{Agent: &shared.AgentOpen{Path: repo, Repo: repo, View: shared.AgentViewCommit, SHA: sha}}.id())
	tt.Frame()
	eq(t, "view", a.settings.Peek().TerminalViews[repo], shared.TerminalViewModeBoth)
	eq(t, "selection", a.selected.Peek()[repo].SHA, sha)
}

func TestClosingAsks(t *testing.T) {
	a, _, repo, _, _ := newNoticeApp(t)
	eq(t, "nothing open", a.quitQuestion(time.Now()), "")
	info := shared.TerminalInfo{ID: "t1", Owner: repo, Name: "Claude Code", Busy: true}
	a.terms.infos["t1"] = info
	a.terms.workspaces[repo] = terminalWorkspace{tabs: []terminalTab{{id: "tab", tree: pane("t1"), focused: "t1"}}, active: "tab"}
	if q := a.quitQuestion(time.Now()); q == "" {
		t.Error("quits over a running program")
	}
	a.closeTab(repo)
	q := a.question.Peek()
	if q == nil || a.repoTab(repo) == nil {
		t.Fatal("closed a tab over a running program")
	}
	q.onConfirm("")
	if a.repoTab(repo) != nil || len(a.terms.workspaces[repo].tabs) != 0 {
		t.Error("the tab or its terminals stay once confirmed")
	}
}

func TestAddLauncher(t *testing.T) {
	list := []shared.TerminalLauncher{{ID: "aider", Name: "Aider", Command: "aider"}}
	list = addLauncher(list, " Aider ", "aider --model sonnet")
	eq(t, "launcher", list[1], shared.TerminalLauncher{ID: "aider-2", Name: "Aider", Command: "aider --model sonnet"})
	eq(t, "without a command", len(addLauncher(list, "x", " ")), 2)
	eq(t, "the shell's name", addLauncher(nil, "Shell", "fish")[0].ID, "shell-2")
	eq(t, "no letters", addLauncher(nil, "→", "x")[0].ID, "launcher")
}

func TestTerminalSettings(t *testing.T) {
	a, tt := settingsPage(t, "Terminal")
	shot(t, tt, "settings-terminal")
	if err := tt.Click("Remove " + a.settings.Peek().TerminalLaunchers[0].Name); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	eq(t, "launchers", len(a.settings.Peek().TerminalLaunchers), len(shared.DefaultTerminalLaunchers)-1)
}
