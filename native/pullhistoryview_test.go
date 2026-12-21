package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
	"github.com/egoist/mygo/ui"
)

func TestPullHistoryOpensGitlabDraftOverOldReview(t *testing.T) {
	a, _ := newTestApp(t, nil)
	const repo, other = "/gitlab/project", "/another/project"
	a.inboxFor.Set(map[string]bool{repo: true, other: true})
	a.reviewFor.Set(map[string]*reviewTarget{repo: {Number: 7}})
	a.pulls.Set(map[string]repoPulls{repo: {Data: &shared.RepoPullRequests{Provider: shared.HostingProviderGitlab}}})
	draft := shared.PullRequest{Provider: shared.HostingProviderGitlab, Number: 19, State: shared.PullStateDraft, Title: "A historical draft"}
	a.openHistoryPull(other, inboxSource{repo: repo}, draft)
	if a.active.Peek() != repo || a.inboxFor.Peek()[repo] || a.inboxFor.Peek()[other] || a.reviewFor.Peek()[repo] != nil {
		t.Fatal("previous views still hide the request")
	}
	if got := a.selected.Peek()[repo]; got.Kind != selectPull || got.Number != 19 {
		t.Fatalf("selection: %+v", got)
	}
	if pr, ok := a.pullOf(repo, 19); !ok || pr.Title != draft.Title {
		t.Fatalf("draft lookup: %+v %v", pr, ok)
	}
	if len(a.pulls.Peek()[repo].Data.Pulls) != 0 {
		t.Fatal("history leaked into the normal list")
	}
}

func TestPullHistoryKeepsNextPageAndDeduplicates(t *testing.T) {
	first := shared.PullHistoryPage{Pulls: []shared.PullRequest{{Number: 3}}, Next: "next"}
	next := mergeHistoryPage(first, shared.PullHistoryPage{Pulls: []shared.PullRequest{{Number: 3}, {Number: 2}}, Next: "old"})
	if len(next.Pulls) != 2 || next.Pulls[1].Number != 2 || next.Next != "old" {
		t.Fatalf("rows: %+v", next)
	}
}

func TestGitlabInboxOpensSelectedMergeRequestAndReview(t *testing.T) {
	repo, other := realTempDir(t), realTempDir(t)
	git := func(path string, args ...string) string {
		t.Helper()
		out, err := runTestGit(path, append([]string{"-c", "user.name=Test", "-c", "user.email=t@example.com"}, args...)...)
		if err != nil {
			t.Fatalf("git %v: %s (%v)", args, out, err)
		}
		return strings.TrimSpace(out)
	}
	write := func(content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(repo, "changes.txt"), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	git(other, "init", "-q", "-b", "main")
	git(other, "commit", "-q", "--allow-empty", "-m", "Other project")
	git(repo, "init", "-q", "-b", "main")
	git(repo, "remote", "add", "origin", "https://gitlab.com/example/sample.git")
	write("base\n")
	git(repo, "add", "changes.txt")
	git(repo, "commit", "-qm", "Base")
	base := git(repo, "rev-parse", "HEAD")
	git(repo, "checkout", "-qb", "update")
	write("review this change\n")
	git(repo, "commit", "-qam", "Moussé fixture tip commit")
	head := git(repo, "rev-parse", "HEAD")
	write("local WIP, not the merge request\n")
	encode := func(v any) string { b, _ := json.Marshal(v); return string(b) }
	a, _ := newTestApp(t, map[string]string{
		"trusted.json":  encode(map[string]any{"version": 1, "repos": []string{repo, other}}),
		"settings.json": encode(map[string]any{"openTabs": []string{other, repo}, "activeTab": other, "autoFetchMinutes": 0}),
	})
	tt := ui.NewTester(a.view, 1440, 900)
	frames(tt, 5)
	pr := shared.PullRequest{Provider: shared.HostingProviderGitlab, Number: 4, Title: "Update the sample", State: "draft", ViewerIsAuthor: true, Author: "me", HeadRef: "update", BaseRef: "main", HeadSha: head, ReviewRequests: []string{"Reviewer"}}
	data := &shared.RepoPullRequests{Provider: shared.HostingProviderGitlab, Host: "gitlab.com", Owner: "example", Name: "sample", Remote: "origin", Pulls: []shared.PullRequest{pr}}
	a.pulls.Set(map[string]repoPulls{repo: {Data: data, At: time.Now()}})
	a.conns.Set(pullConnections{Gitlab: &shared.GitlabConnections{Servers: []shared.GitlabConnectionsServer{{URL: "https://gitlab.com"}}}})
	a.selectRow(repo, selection{Kind: selectWip})
	files, err := a.b.CompareFiles(repo, base, head)
	if err != nil || len(files) != 1 {
		t.Fatalf("files %v, %v", files, err)
	}
	a.reviews.Set(map[string]reviewEntry{reviewKey(repo, 4): {data: &shared.PullReviewData{Number: 4, Title: pr.Title, HeadSha: head, BaseSha: base}, rng: &shared.ReviewRange{Base: base, Head: head}, files: files, at: time.Now()}})
	a.active.Set(repo)
	frames(tt, 4)
	commitRow, ok := tt.Find("Moussé fixture tip commit")
	if !ok {
		t.Fatalf("cannot find the branch tip in the graph: %q", tt.Texts())
	}
	x, y := int(commitRow.X+commitRow.W+32), int(commitRow.Y+commitRow.H/2)
	background := tt.Image().RGBAAt(x, y)
	wipRow, ok := tt.Find("// WIP")
	if !ok {
		t.Fatalf("no WIP row in %q", tt.Texts())
	}
	wy := int(wipRow.Y + wipRow.H/2)
	if tt.Image().RGBAAt(x, wy) == background {
		t.Fatal("test must start with a visible WIP highlight")
	}
	if err := tt.Click("Update the sample"); err != nil {
		t.Fatal(err)
	}
	frames(tt, 4)
	if mr := a.selected.Peek()[repo]; mr.Kind != selectPull || mr.Number != 4 {
		t.Fatalf("opening a MR must replace the WIP selection: %+v", mr)
	}
	if got := tt.Image().RGBAAt(x, wy); got != background {
		t.Errorf("WIP should have a neutral background while MR !4 is selected: got %v, want %v", got, background)
	}
	if tt.Image().RGBAAt(x, y) == background {
		t.Fatal("the draft badge's commit should be highlighted from the WIP")
	}
	mainRow, ok := tt.Find("Base")
	if !ok {
		t.Fatalf("no other commit in %q", tt.Texts())
	}
	my := int(mainRow.Y + mainRow.H/2)
	mainBackground := tt.Image().RGBAAt(x, my)
	branch, ok := tt.AccessByRole(ui.RoleButton, "main")
	if !ok {
		t.Fatalf("no main button in %q", tt.Texts())
	}
	tt.ClickAt(ui.Point{X: branch.Bounds.X + branch.Bounds.W/2, Y: branch.Bounds.Y + branch.Bounds.H/2})
	frames(tt, 4)
	if selected := a.selected.Peek()[repo]; selected.Kind != selectCommit || selected.SHA != base {
		t.Fatalf("the branch click must select the tip: %+v", selected)
	}
	if tt.Image().RGBAAt(x, my) == mainBackground {
		t.Fatal("sample does not show the selected row")
	}
	if err := tt.Click("Update the sample"); err != nil {
		t.Fatal(err)
	}
	frames(tt, 4)
	if mr := a.selected.Peek()[repo]; mr.Kind != selectPull || mr.Number != 4 || !tt.HasExactText("Review changes") {
		t.Fatalf("the right panel must still show MR !4: %+v; %q", mr, tt.Texts())
	}
	if got := tt.Image().RGBAAt(x, my); got != mainBackground {
		t.Errorf("the other commit stays highlighted after the sidebar MR click: got %v, unselected %v", got, mainBackground)
	}
	if tt.Image().RGBAAt(x, y) == background {
		t.Error("the draft badge's commit should be highlighted after leaving the other branch")
	}
	a.active.Set(other)
	frames(tt, 3)
	a.runCommand("pull-requests")
	frames(tt, 4)
	if err := tt.Click("!4 Update the sample"); err != nil {
		t.Fatalf("inbox: %v; %q", err, tt.Texts())
	}
	frames(tt, 4)
	selected := a.selected.Peek()[repo]
	if a.active.Peek() != repo || selected.Kind != selectPull || selected.Number != 4 || selectionKey(selected) != "" {
		t.Fatalf("expected MR !4 to stay selected in the details panel, got %+v", selected)
	}
	if err := tt.Click("Review changes"); err != nil {
		t.Fatalf("details: %v; %q", err, tt.Texts())
	}
	frames(tt, 4)
	r := a.reviewFor.Peek()[repo]
	entry := a.reviews.Peek()[reviewKey(repo, 4)]
	if r == nil || r.Number != 4 || !tt.HasExactText("!4") || !tt.HasExactText("changes.txt") || entry.rng == nil || entry.rng.Head != head || entry.rng.Base != base {
		t.Fatalf("wrong review or diff: target=%+v range=%+v; %q", r, entry.rng, tt.Texts())
	}
}
