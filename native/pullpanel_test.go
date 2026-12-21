package main

import (
	"strings"
	"testing"
	"time"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
	"github.com/egoist/mygo/ui"
)

func TestPullRequestsInTheWindow(t *testing.T) {
	t.Run("shows a branch's pull request by its label and its details in the right panel", func(t *testing.T) {
		repo := realTempDir(t)
		for _, args := range [][]string{
			{"init", "-q", "-b", "main"},
			{"-c", "user.name=A", "-c", "user.email=a@x", "commit", "-q", "--allow-empty", "-m", "Base"},
			{"remote", "add", "origin", "https://github.com/acme/widgets.git"},
			{"checkout", "-q", "-b", "feat/x"},
			{"-c", "user.name=A", "-c", "user.email=a@x", "commit", "-q", "--allow-empty", "-m", "Add x"},
		} {
			if out, err := runTestGit(repo, args...); err != nil {
				t.Fatalf("git %v: %v %s", args, err, out)
			}
		}
		a, _ := newTestApp(t, map[string]string{
			"trusted.json":  `{"version":1,"repos":["` + repo + `"]}`,
			"settings.json": `{"openTabs":["` + repo + `"],"activeTab":"` + repo + `","autoFetchMinutes":0}`,
		})
		tt := ui.NewTester(a.view, 1440, 900)
		frames(tt, 4)
		pr := shared.PullRequest{Provider: shared.HostingProviderGithub, Number: 42, Title: "Add the x widget", URL: "https://github.com/acme/widgets/pull/42",
			State: shared.PullStateOpen, Author: "ane", HeadRef: "feat/x", BaseRef: "main", CreatedAt: "2026-12-20T10:00:00Z", UpdatedAt: "2026-12-20T10:00:00Z",
			Checks: shared.ChecksStateFailed, CheckRuns: []shared.PullCheck{{Name: "build", State: shared.PullCheckStateFailed}}, Mergeable: shared.PullRequestMergeableClean, CommitCount: 1}
		data := &shared.RepoPullRequests{Provider: shared.HostingProviderGithub, Host: "github.com", Owner: "acme", Name: "widgets", Remote: "origin",
			DefaultBranch: "main", Pulls: []shared.PullRequest{pr}, MergeMethods: []shared.MergeMethod{shared.MergeMethodSquash, shared.MergeMethodMerge}, CanMerge: true, ReportsConflicts: true}
		// Fresh, so that turning pull requests on reads nothing from GitHub.
		a.pulls.Set(map[string]repoPulls{repo: {Data: data, At: time.Now()}})
		a.pullCommitCache.Set(map[string]pullCommitList{repo + "\x00" + "42" + "\x00": {commits: []shared.PullCommit{{SHA: "0123456789abcdef", Subject: "Add x", Author: "ane"}}}})
		method := shared.GithubAuthMethodGH
		a.conns.Set(pullConnections{Github: &shared.GithubConnection{Method: &method}})
		frames(tt, 3)
		if !tt.HasExactText("42") {
			t.Fatalf("no chip in %q", tt.Texts())
		}
		if err := tt.Click("Pull request 42"); err != nil {
			t.Fatal(err)
		}
		frames(tt, 3)
		shot(t, tt, "pull-panel")
		for _, want := range []string{"Add the x widget", "#42", "Open", "feat/x", "main", "1 check failed", "No conflicts with main", "Squash and merge", "Add x"} {
			if !tt.HasExactText(want) && !strings.Contains(strings.Join(tt.Texts(), "\n"), want) {
				t.Errorf("no %q in %q", want, tt.Texts())
			}
		}
		if sel := a.selected.Peek()[repo]; sel.Kind != selectPull || sel.Number != 42 {
			t.Errorf("selection %+v", sel)
		}
		// feat/x has one: Create shows it; main has none and nothing that origin/main lacks... origin has no branches.
		a.StartPullRequest(repo, "feat/x", "")
		if sel := a.selected.Peek()[repo]; sel.Kind != selectPull || a.createPullFor.Peek() != nil {
			t.Errorf("started a second pull request for feat/x")
		}
		// The inbox lists it under Yours... it is ane's: none of the sections waits for the viewer, so it is among the others.
		if err := tt.Click("Reviews"); err != nil {
			t.Fatal(err)
		}
		frames(tt, 3)
		shot(t, tt, "inbox")
		if !tt.HasExactText("Pull requests") || !a.inboxFor.Peek()[repo] {
			t.Errorf("no inbox in %q", tt.Texts())
		}
		a.closeInbox(repo)
		frames(tt, 2)
		a.StartPullRequest(repo, "main", "")
		frames(tt, 4)
		shot(t, tt, "create-pull")
		for _, want := range []string{"Create pull request", "From", "Into", "origin has no branches to merge into."} {
			if !tt.HasExactText(want) {
				t.Errorf("no %q in %q", want, tt.Texts())
			}
		}
	})
}
