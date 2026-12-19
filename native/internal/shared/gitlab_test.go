package shared

import (
	"encoding/json"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

func gitlabSHA(c string) string { return strings.Repeat(c, 40) }

var gitlabViewer = &GitlabUser{Username: "mikel", Name: "Mikel Garcia"}

const gitlabRepo = "https://gitlab.com/acme/shop/widgets"

func gitlabMR(t *testing.T, kv ...any) json.RawMessage {
	t.Helper()
	return hostingJSON(t, hostingWith(map[string]any{
		"iid":                   42,
		"title":                 "Checkout: pay with saved cards",
		"description":           "Saved **cards**",
		"state":                 "opened",
		"draft":                 false,
		"author":                map[string]any{"username": "ane", "name": "Ane Etxeberria"},
		"source_branch":         "feat/saved-cards",
		"target_branch":         "main",
		"sha":                   gitlabSHA("a"),
		"source_project_id":     7,
		"target_project_id":     7,
		"reviewers":             []any{map[string]any{"username": "jon", "name": "Jon Ibarra"}, map[string]any{"username": "mikel", "name": "Mikel Garcia"}},
		"detailed_merge_status": "mergeable",
		"has_conflicts":         false,
		"created_at":            "2026-10-24T10:00:00Z",
		"updated_at":            "2026-10-25T10:00:00Z",
	}, kv...))
}

func TestGitlabRemotes(t *testing.T) {
	t.Run("recognises gitlab.com, gitlab.* hosts and known instances, with subgroups", func(t *testing.T) {
		gitlab := KnownServers{Gitlab: []HostingServer{{URL: "https://example.com/gitlab", Hosts: []string{"example.com", "ssh.example.com"}}}}
		for _, c := range []struct {
			in      string
			servers KnownServers
			check   func(h RemoteHosting) bool
		}{
			{"git@gitlab.com:acme/shop/widgets.git", KnownServers{}, func(h RemoteHosting) bool {
				return h == RemoteHosting{Provider: HostingProviderGitlab, Host: "gitlab.com", Owner: "acme/shop", Name: "widgets", Server: "https://gitlab.com"}
			}},
			{"https://oauth2:token@gitlab.com/acme/widgets.git", KnownServers{}, func(h RemoteHosting) bool {
				return h.Provider == HostingProviderGitlab && h.Owner == "acme" && h.Name == "widgets"
			}},
			{"git@gitlab.com-work:acme/widgets.git", KnownServers{}, func(h RemoteHosting) bool { return h.Provider == HostingProviderGitlab && h.Host == "gitlab.com" }},
			{"ssh://git@gitlab.example.com:2222/web/widgets.git", KnownServers{}, func(h RemoteHosting) bool {
				return h.Provider == HostingProviderGitlab && h.Server == "https://gitlab.example.com" && h.Owner == "web"
			}},
			{"https://gitlab.example.com:8443/web/widgets.git", KnownServers{}, func(h RemoteHosting) bool { return h.Server == "https://gitlab.example.com:8443" }},
			// Any other host is GitLab only once it is a known instance (its SSH host may differ).
			{"git@ssh.example.com:web/widgets.git", gitlab, func(h RemoteHosting) bool {
				return h.Provider == HostingProviderGitlab && h.Server == "https://example.com/gitlab" && h.Owner == "web"
			}},
			{"https://example.com/gitlab/web/sub/widgets.git", gitlab, func(h RemoteHosting) bool { return h.Owner == "web/sub" && h.Name == "widgets" }},
			// Bitbucket Data Center stays Bitbucket.
			{"ssh://git@gitlab.example.com:7999/web/widgets.git", KnownServers{}, func(h RemoteHosting) bool { return h.Provider == HostingProviderBitbucketServer }},
		} {
			if got, ok := HostingOf(c.in, c.servers); !ok || !c.check(got) {
				t.Errorf("HostingOf(%q) = %+v, %v", c.in, got, ok)
			}
		}
		// Not projects: one segment, GitLab's own /-/ pages; unknown hosts and paths.
		for _, c := range []struct {
			in      string
			servers KnownServers
		}{
			{"git@code.example.com:web/widgets.git", KnownServers{}},
			{"https://example.com/other/web/widgets.git", gitlab},
			{"https://gitlab.com/widgets.git", KnownServers{}},
			{"https://gitlab.com/acme/-/widgets", KnownServers{}},
		} {
			if got, ok := HostingOf(c.in, c.servers); ok {
				t.Errorf("HostingOf(%q) = %+v, want none", c.in, got)
			}
		}
		picked, ok := PickHostingRemote([]RemoteURL{{Name: "origin", URL: "git@gitlab.com:acme/widgets.git"}, {Name: "gh", URL: "git@github.com:acme/widgets.git"}}, KnownServers{}, "")
		if !ok || picked.Remote != "origin" || picked.Provider != HostingProviderGitlab {
			t.Errorf("PickHostingRemote = %+v, %v", picked, ok)
		}
	})
}

func TestGitlabAnswers(t *testing.T) {
	none := GitlabExtra{}
	raw := func(s string) json.RawMessage { return json.RawMessage(s) }

	t.Run("maps an open merge request with its pipeline, approvals and reviewers", func(t *testing.T) {
		extra := GitlabExtra{
			Approvers: GitlabApprovers(raw(`{"approved_by":[{"user":{"username":"jon","name":"Jon Ibarra"}}]}`)),
			Pipeline: &GitlabPipeline{Status: "running", Jobs: GitlabJobs(raw(`[
				{"name":"test","status":"running","web_url":"https://gitlab.com/acme/shop/widgets/-/jobs/1"},
				{"name":"lint","status":"success"},
				{"name":"flaky","status":"failed","allow_failure":true},
				{"name":"deploy","status":"manual"}]`))},
		}
		pr, ok := GitlabPull(gitlabMR(t), gitlabViewer, extra, gitlabRepo)
		if !ok || pr.Provider != HostingProviderGitlab || pr.Number != 42 || pr.URL != gitlabRepo+"/-/merge_requests/42" || pr.State != PullStateOpen ||
			pr.HeadSha != gitlabSHA("a") || pr.HeadFork != nil || pr.Checks != ChecksStateRunning || pr.Review != ReviewStateApproved ||
			!reflect.DeepEqual(pr.ApprovedBy, []string{"Jon Ibarra"}) || !reflect.DeepEqual(pr.ReviewRequests, []string{"Mikel Garcia"}) ||
			!pr.ReviewRequested || pr.Mergeable != PullRequestMergeable("clean") || pr.MergeBlocked || pr.ViewerIsAuthor ||
			pr.Author != "ane" || pr.AuthorName == nil || *pr.AuthorName != "Ane Etxeberria" {
			t.Errorf("got %+v, %v", pr, ok)
		}
		var runs [][2]string
		for _, r := range pr.CheckRuns {
			runs = append(runs, [2]string{r.Name, string(r.State)})
		}
		if want := [][2]string{{"test", "running"}, {"lint", "passed"}, {"deploy", "skipped"}, {"flaky", "skipped"}}; !reflect.DeepEqual(runs, want) {
			t.Errorf("runs = %q, want %q", runs, want)
		}

		pull := func(extra GitlabExtra, kv ...any) PullRequest {
			pr, _ := GitlabPull(gitlabMR(t, kv...), gitlabViewer, extra, gitlabRepo)
			return pr
		}
		if got := pull(none, "draft", true).State; got != PullStateDraft {
			t.Errorf("draft: %q", got)
		}
		if got := pull(none, "state", "merged", "merged_at", "2026-10-25T11:00:00Z"); got.State != PullStateMerged || got.ClosedAt == nil || *got.ClosedAt != "2026-10-25T11:00:00Z" || got.Body != "" {
			t.Errorf("merged: %+v", got)
		}
		if got := pull(none, "state", "closed").State; got != PullStateClosed {
			t.Errorf("closed: %q", got)
		}
		if got := pull(none, "has_conflicts", true, "detailed_merge_status", "conflict"); got.Mergeable != PullRequestMergeable("conflicts") || got.MergeBlocked {
			t.Errorf("conflicts: %+v", got)
		}
		if !pull(none, "detailed_merge_status", "ci_must_pass").MergeBlocked {
			t.Error("ci_must_pass is not blocked")
		}
		if got := pull(none, "detailed_merge_status", "checking").Mergeable; got != PullRequestMergeable("unknown") {
			t.Errorf("checking: %q", got)
		}
		if got := pull(none, "detailed_merge_status", "requested_changes").Review; got != ReviewStateChangesRequested {
			t.Errorf("requested_changes: %q", got)
		}
		fork := "ane/widgets"
		if got := pull(GitlabExtra{Fork: &fork}, "source_project_id", 99).HeadFork; got == nil || *got != fork {
			t.Errorf("fork: %v", got)
		}
		if got, ok := GitlabPull(gitlabMR(t, "source_branch", "-x"), gitlabViewer, none, gitlabRepo); ok {
			t.Errorf("an unsafe branch: %+v", got)
		}
		if !pull(none, "author", map[string]any{"username": "mikel", "name": "Mikel Garcia"}).ViewerIsAuthor {
			t.Error("the viewer's own merge request")
		}
		if got := pull(GitlabExtra{Pipeline: &GitlabPipeline{Status: "failed"}}).Checks; got != ChecksStateFailed {
			t.Errorf("a failed pipeline: %q", got)
		}
	})

	t.Run("reads merge methods, merge status, commits and errors", func(t *testing.T) {
		for in, want := range map[string][]MergeMethod{
			`{"merge_method":"merge","squash_option":"default_off"}`:  {MergeMethodMerge, MergeMethodSquash},
			`{"merge_method":"ff","squash_option":"default_on"}`:      {MergeMethodSquash, MergeMethodFastForward},
			`{"merge_method":"rebase_merge","squash_option":"never"}`: {MergeMethodMerge},
			`{"squash_option":"always"}`:                              {MergeMethodSquash},
		} {
			if got := GitlabMergeMethods(raw(in)); !reflect.DeepEqual(got, want) {
				t.Errorf("GitlabMergeMethods(%s) = %q, want %q", in, got, want)
			}
		}
		no := false
		if got := GitlabMergeChecks(raw(`{"detailed_merge_status":"mergeable","user":{"can_merge":true}}`)); got.Blocked || len(got.Reasons) != 0 || got.Conflicts == nil || *got.Conflicts {
			t.Errorf("mergeable: %+v", got)
		}
		got := GitlabMergeChecks(raw(`{"detailed_merge_status":"need_rebase","target_branch":"main","user":{"can_merge":false}}`))
		if want := (MergeChecks{Blocked: true, Reasons: []string{"You do not have permission to merge it", "It needs a rebase onto main"}, Conflicts: &no}); !reflect.DeepEqual(got, want) {
			t.Errorf("need_rebase: %+v", got)
		}
		if got := GitlabMergeChecks(raw(`{"detailed_merge_status":"something_new"}`)).Reasons; !reflect.DeepEqual(got, []string{"It cannot be merged yet"}) {
			t.Errorf("an unknown status: %q", got)
		}
		commits := GitlabCommits(hostingJSON(t, []any{map[string]any{"id": gitlabSHA("c"), "title": "Remember the card", "author_name": "Ane"}, map[string]any{"id": "short"}}))
		if want := []PullCommit{{SHA: gitlabSHA("c"), Subject: "Remember the card", Author: "Ane"}}; !reflect.DeepEqual(commits, want) {
			t.Errorf("commits = %+v", commits)
		}
		for _, c := range []struct{ body, fallback, want string }{
			{`{"message":["Another open merge request already exists for this source branch: !12"]}`, "x", "^Another open merge request already exists for this source branch: !12$"},
			{`{"message":{"source_branch":["is invalid"],"base":["Branch cannot be merged"]}}`, "x", "^source branch is invalid; Branch cannot be merged$"},
			{`{"message":"401 Unauthorized"}`, "x", "^the token is wrong, expired or revoked$"},
			{`{"error":"insufficient_scope","scope":"api"}`, "x", "^the token lacks the api scope"},
			{"null", "500 Internal Server Error", "^500 Internal Server Error$"},
		} {
			if got := GitlabErrorMessage(raw(c.body), c.fallback); !regexp.MustCompile(c.want).MatchString(got) {
				t.Errorf("GitlabErrorMessage(%s) = %q, want %s", c.body, got, c.want)
			}
		}
	})
}
