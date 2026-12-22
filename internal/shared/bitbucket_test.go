package shared

import (
	"encoding/json"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"
)

var bitbucketViewer = &CloudViewer{UUID: "{me}", AccountID: "acc-me", Name: "Mikel Garcia"}

func bitbucketSHA(c string) string { return strings.Repeat(c, 40) }

func bitbucketCloudSource() map[string]any {
	return map[string]any{"branch": map[string]any{"name": "feat/saved-cards"}, "commit": map[string]any{"hash": "abcdef123456"}, "repository": map[string]any{"full_name": "acme/widgets"}}
}

func bitbucketCloudPR(t *testing.T, kv ...any) json.RawMessage {
	t.Helper()
	return hostingJSON(t, hostingWith(map[string]any{
		"id":          128,
		"title":       "Booking: pay with saved cards",
		"description": "Saved **cards**",
		"state":       "OPEN",
		"draft":       false,
		"author":      map[string]any{"display_name": "Ane Etxeberria", "nickname": "ane", "uuid": "{ane}", "account_id": "acc-ane"},
		"source":      bitbucketCloudSource(),
		"destination": map[string]any{"branch": map[string]any{"name": "main"}, "repository": map[string]any{"full_name": "acme/widgets"}},
		"links":       map[string]any{"html": map[string]any{"href": "https://bitbucket.org/acme/widgets/pull-requests/128"}},
		"created_on":  "2026-10-24T10:00:00Z",
		"updated_on":  "2026-10-25T10:00:00Z",
		"task_count":  1,
		"participants": []any{
			map[string]any{"user": map[string]any{"display_name": "Jon Ibarra", "uuid": "{jon}"}, "role": "REVIEWER", "approved": true, "state": "approved"},
			map[string]any{"user": map[string]any{"display_name": "Mikel Garcia", "uuid": "{me}"}, "role": "REVIEWER", "approved": false, "state": nil},
		},
		"reviewers": []any{map[string]any{"display_name": "Jon Ibarra", "uuid": "{jon}"}, map[string]any{"display_name": "Mikel Garcia", "uuid": "{me}"}},
	}, kv...))
}

func bitbucketServerFrom(projectKey string) map[string]any {
	return map[string]any{"displayId": "fix/rounding", "latestCommit": bitbucketSHA("a"), "repository": map[string]any{"slug": "widgets", "project": map[string]any{"key": projectKey}}}
}

func bitbucketServerPR(t *testing.T, kv ...any) json.RawMessage {
	t.Helper()
	ms := func(s string) int64 { at, _ := time.Parse(time.RFC3339, s); return at.UnixMilli() }
	return hostingJSON(t, hostingWith(map[string]any{
		"id":          57,
		"version":     3,
		"title":       "Rates: round prices per currency",
		"description": "Per currency",
		"state":       "OPEN",
		"fromRef":     bitbucketServerFrom("WEB"),
		"toRef":       map[string]any{"displayId": "main", "latestCommit": bitbucketSHA("b"), "repository": map[string]any{"slug": "widgets", "project": map[string]any{"key": "WEB"}}},
		"author":      map[string]any{"user": map[string]any{"name": "mikel", "slug": "mikel", "displayName": "Mikel Garcia"}},
		"reviewers": []any{
			map[string]any{"user": map[string]any{"name": "ane", "displayName": "Ane Etxeberria"}, "status": "NEEDS_WORK"},
			map[string]any{"user": map[string]any{"name": "jon", "displayName": "Jon Ibarra"}, "status": "UNAPPROVED"},
		},
		"properties":  map[string]any{"openTaskCount": 2, "mergeResult": map[string]any{"outcome": "CONFLICTED"}},
		"createdDate": ms("2026-10-24T10:00:00Z"),
		"updatedDate": ms("2026-10-25T09:00:00Z"),
	}, kv...))
}

func TestBitbucketRemotes(t *testing.T) {
	t.Run("recognises bitbucket.org and Data Center remotes", func(t *testing.T) {
		servers := KnownServers{Bitbucket: []HostingServer{{URL: "https://code.example.com", Hosts: []string{"code.example.com", "ssh.example.com"}}}}
		for _, c := range []struct {
			in      string
			servers KnownServers
			check   func(h RemoteHosting) bool
		}{
			{"git@bitbucket.org:acme/widgets.git", KnownServers{}, func(h RemoteHosting) bool {
				return h == RemoteHosting{Provider: HostingProviderBitbucketCloud, Host: "bitbucket.org", Owner: "acme", Name: "widgets"}
			}},
			{"https://mikel@bitbucket.org/acme/widgets.git", KnownServers{}, func(h RemoteHosting) bool {
				return h.Provider == HostingProviderBitbucketCloud && h.Owner == "acme" && h.Name == "widgets"
			}},
			{"https://bitbucket.example.com/scm/web/widgets.git", KnownServers{}, func(h RemoteHosting) bool {
				return h == RemoteHosting{Provider: HostingProviderBitbucketServer, Host: "bitbucket.example.com", Owner: "web", Name: "widgets", Server: "https://bitbucket.example.com"}
			}},
			{"https://git.example.com:8443/bitbucket/scm/~mikel/dots.git", KnownServers{}, func(h RemoteHosting) bool {
				return h.Owner == "~mikel" && h.Name == "dots" && h.Server == "https://git.example.com:8443/bitbucket"
			}},
			{"ssh://git@bitbucket.example.com:7999/web/widgets.git", KnownServers{}, func(h RemoteHosting) bool {
				return h.Provider == HostingProviderBitbucketServer && h.Server == "https://bitbucket.example.com"
			}},
			{"git@ssh.example.com:web/widgets.git", servers, func(h RemoteHosting) bool {
				return h.Provider == HostingProviderBitbucketServer && h.Server == "https://code.example.com" && h.Owner == "web"
			}},
		} {
			if got, ok := HostingOf(c.in, c.servers); !ok || !c.check(got) {
				t.Errorf("HostingOf(%q) = %+v, %v", c.in, got, ok)
			}
		}
		// A plain ssh remote is only Bitbucket when its host is a known server.
		for _, in := range []string{"git@ssh.example.com:web/widgets.git", "https://bitbucket.org/acme/widgets/extra"} {
			if got, ok := HostingOf(in, KnownServers{}); ok {
				t.Errorf("HostingOf(%q) = %+v, want none", in, got)
			}
		}
		picked, ok := PickHostingRemote([]RemoteURL{{Name: "up", URL: "git@bitbucket.org:acme/widgets.git"}, {Name: "lab", URL: "git@gitlab.com:a/b.git"}}, KnownServers{}, "")
		if !ok || picked.Remote != "up" || picked.Provider != HostingProviderBitbucketCloud {
			t.Errorf("PickHostingRemote = %+v, %v", picked, ok)
		}
	})
}

func TestBitbucketCloudAnswers(t *testing.T) {
	raw := func(s string) json.RawMessage { return json.RawMessage(s) }

	t.Run("maps an open pull request with reviewers, tasks and builds", func(t *testing.T) {
		builds := BuildRuns(raw(`{"values":[{"name":"test","state":"SUCCESSFUL","url":"https://ci.example.com/1"},{"key":"lint","state":"INPROGRESS"}]}`))
		pr, ok := CloudPull(bitbucketCloudPR(t), bitbucketViewer, builds)
		if !ok || pr.Provider != HostingProviderBitbucketCloud || pr.Number != 128 || pr.State != PullStateOpen || pr.HeadRef != "feat/saved-cards" ||
			pr.HeadSha != "abcdef123456" || pr.HeadFork != nil || pr.Checks != ChecksStateRunning || !reflect.DeepEqual(pr.ApprovedBy, []string{"Jon Ibarra"}) ||
			!reflect.DeepEqual(pr.ReviewRequests, []string{"Mikel Garcia"}) || !pr.ReviewRequested || pr.Review != ReviewStateApproved ||
			pr.Mergeable != PullRequestMergeable("unknown") || pr.OpenTasks != 1 || pr.ViewerIsAuthor || pr.Author != "ane" ||
			pr.AuthorName == nil || *pr.AuthorName != "Ane Etxeberria" {
			t.Errorf("got %+v, %v", pr, ok)
		}
		var runs [][2]string
		for _, r := range pr.CheckRuns {
			runs = append(runs, [2]string{r.Name, string(r.State)})
		}
		if want := [][2]string{{"lint", "running"}, {"test", "passed"}}; !reflect.DeepEqual(runs, want) {
			t.Errorf("runs = %q, want %q", runs, want)
		}
		if !SameCommit(pr.HeadSha, "abcdef123456"+strings.Repeat("0", 28)) {
			t.Error("a short head SHA does not match its full SHA")
		}
		declined, _ := CloudPull(bitbucketCloudPR(t, "state", "DECLINED"), bitbucketViewer, nil)
		if declined.State != PullStateClosed || declined.Body != "" || declined.Checks != ChecksStateNone {
			t.Errorf("declined: %+v", declined)
		}
		if draft, _ := CloudPull(bitbucketCloudPR(t, "draft", true), bitbucketViewer, nil); draft.State != PullStateDraft {
			t.Errorf("draft: %q", draft.State)
		}
		if got, ok := CloudPull(bitbucketCloudPR(t, "source", map[string]any{"branch": map[string]any{"name": "-x"}}), bitbucketViewer, nil); ok {
			t.Errorf("an unsafe branch: %+v", got)
		}
		fork := hostingWith(bitbucketCloudSource(), "repository", map[string]any{"full_name": "ane/widgets"})
		if got, _ := CloudPull(bitbucketCloudPR(t, "source", fork), bitbucketViewer, nil); got.HeadFork == nil || *got.HeadFork != "ane/widgets" {
			t.Errorf("fork: %v", got.HeadFork)
		}
		changes, _ := CloudPull(bitbucketCloudPR(t, "participants", []any{map[string]any{"user": map[string]any{"display_name": "Ane Etxeberria"}, "state": "changes_requested"}}), bitbucketViewer, nil)
		if changes.Review != ReviewStateChangesRequested || !reflect.DeepEqual(changes.ChangesRequestedBy, []string{"Ane Etxeberria"}) {
			t.Errorf("changes requested: %+v", changes)
		}
		if got, ok := CloudViewerOf(raw(`{"display_name":"Mikel Garcia","uuid":"{me}","account_id":"acc-me"}`)); !ok || got != *bitbucketViewer {
			t.Errorf("CloudViewerOf = %+v, %v", got, ok)
		}
	})

	t.Run("lists merge strategies with the default first, and commits newest first", func(t *testing.T) {
		got := CloudMergeMethods(raw(`{"merge_strategies":["merge_commit","squash","fast_forward"],"default_merge_strategy":"squash"}`))
		want := BitbucketMergeMethods{
			Methods: []MergeMethod{MergeMethodSquash, MergeMethodMerge, MergeMethodFastForward},
			IDs:     map[MergeMethod]string{MergeMethodSquash: "squash", MergeMethodMerge: "merge_commit", MergeMethodFastForward: "fast_forward"},
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("CloudMergeMethods = %+v, want %+v", got, want)
		}
		if got := CloudMergeMethods(nil).Methods; !reflect.DeepEqual(got, []MergeMethod{MergeMethodMerge, MergeMethodSquash, MergeMethodFastForward}) {
			t.Errorf("no branch: %q", got)
		}
		commits := CloudCommits(raw(`{"values":[{"hash":"` + bitbucketSHA("c") + `","message":"Remember the card\n\nbody","author":{"raw":"Ane <ane@example.com>"}},{"hash":"short"}]}`))
		if want := []PullCommit{{SHA: bitbucketSHA("c"), Subject: "Remember the card", Author: "Ane"}}; !reflect.DeepEqual(commits, want) {
			t.Errorf("commits = %+v", commits)
		}
		if got := BitbucketErrorMessage(raw(`{"type":"error","error":{"message":"Bad request","detail":"No commits"}}`), "x"); got != "Bad request: No commits" {
			t.Errorf("got %q", got)
		}
		// Tokens without Bitbucket scopes, or missing one: say how to make the right one.
		noScopes := BitbucketErrorMessage(raw(`{"type":"error","error":{"message":"API Token provided has no Bitbucket scopes."}}`), "x")
		if !regexp.MustCompile(`^this API token has no Bitbucket scopes\. Create a new one with “Create API token with scopes”: choose Bitbucket and select read:user:bitbucket, `).MatchString(noScopes) ||
			!strings.Contains(noScopes, "read:pullrequest:bitbucket and write:pullrequest:bitbucket.") {
			t.Errorf("no scopes: %q", noScopes)
		}
		missing := BitbucketErrorMessage(raw(`{"type":"error","error":{"message":"Your credentials lack one or more required privilege scopes.","detail":{"granted":["read:user:bitbucket"],"required":["write:pullrequest:bitbucket","<b>"]}}}`), "x")
		if !regexp.MustCompile(`^Your credentials lack one or more required privilege scopes\. It needs write:pullrequest:bitbucket\. Create a new one`).MatchString(missing) {
			t.Errorf("missing scope: %q", missing)
		}
	})
}

func TestBitbucketDataCenterAnswers(t *testing.T) {
	raw := func(s string) json.RawMessage { return json.RawMessage(s) }

	t.Run("maps a pull request needing work, with conflicts, tasks and builds", func(t *testing.T) {
		pr, ok := ServerPull(bitbucketServerPR(t), "jon", BuildRuns(raw(`{"values":[{"name":"ci","state":"SUCCESSFUL"}]}`)), "https://bitbucket.example.com/projects/WEB/repos/widgets")
		if !ok || pr.Provider != HostingProviderBitbucketServer || pr.Number != 57 || pr.URL != "https://bitbucket.example.com/projects/WEB/repos/widgets/pull-requests/57" ||
			pr.HeadSha != bitbucketSHA("a") || pr.HeadFork != nil || pr.Checks != ChecksStatePassed || pr.Review != ReviewStateChangesRequested ||
			!reflect.DeepEqual(pr.ChangesRequestedBy, []string{"Ane Etxeberria"}) || !reflect.DeepEqual(pr.ReviewRequests, []string{"Jon Ibarra"}) ||
			!pr.ReviewRequested || pr.Mergeable != PullRequestMergeable("conflicts") || pr.OpenTasks != 2 || pr.CreatedAt != "2026-10-24T10:00:00.000Z" ||
			pr.AuthorName == nil || *pr.AuthorName != "Mikel Garcia" {
			t.Errorf("got %+v, %v", pr, ok)
		}
		if got, _ := ServerPull(bitbucketServerPR(t, "state", "DECLINED"), "jon", nil, "https://x"); got.State != PullStateClosed {
			t.Errorf("declined: %q", got.State)
		}
		if got, _ := ServerPull(bitbucketServerPR(t, "fromRef", bitbucketServerFrom("~ANE")), "", nil, "https://x"); got.HeadFork == nil || *got.HeadFork != "~ane/widgets" {
			t.Errorf("a personal fork: %v", got.HeadFork)
		}
	})

	t.Run("reads strategies, merge checks and commits", func(t *testing.T) {
		settings := raw(`{"mergeConfig":{"defaultStrategy":{"id":"squash"},"strategies":[{"id":"no-ff","enabled":true},{"id":"squash","enabled":true},{"id":"ff-only","enabled":false}]}}`)
		if got, want := ServerMergeMethods(settings), (BitbucketMergeMethods{Methods: []MergeMethod{MergeMethodSquash, MergeMethodMerge}, IDs: map[MergeMethod]string{MergeMethodSquash: "squash", MergeMethodMerge: "no-ff"}}); !reflect.DeepEqual(got, want) {
			t.Errorf("ServerMergeMethods = %+v, want %+v", got, want)
		}
		if got, want := ServerMergeMethods(raw("null")), (BitbucketMergeMethods{Methods: []MergeMethod{MergeMethodMerge}, IDs: map[MergeMethod]string{MergeMethodMerge: "no-ff"}}); !reflect.DeepEqual(got, want) {
			t.Errorf("no settings: %+v", got)
		}
		blocked := ServerMergeChecks(raw(`{"canMerge":false,"conflicted":true,"vetoes":[{"summaryMessage":"Requires 2 approvals"}]}`))
		if !blocked.Blocked || !reflect.DeepEqual(blocked.Reasons, []string{"Requires 2 approvals"}) || blocked.Conflicts == nil || !*blocked.Conflicts {
			t.Errorf("blocked: %+v", blocked)
		}
		clear := ServerMergeChecks(raw(`{"canMerge":true,"conflicted":false,"vetoes":[]}`))
		if clear.Blocked || len(clear.Reasons) != 0 || clear.Conflicts == nil || *clear.Conflicts {
			t.Errorf("clear: %+v", clear)
		}
		commits := ServerCommits(hostingJSON(t, map[string]any{"values": []any{map[string]any{"id": bitbucketSHA("d"), "message": "Round prices", "author": map[string]any{"name": "mikel", "displayName": "Mikel Garcia"}}}}))
		if want := []PullCommit{{SHA: bitbucketSHA("d"), Subject: "Round prices", Author: "Mikel Garcia"}}; !reflect.DeepEqual(commits, want) {
			t.Errorf("commits = %+v", commits)
		}
		if got := BitbucketErrorMessage(raw(`{"errors":[{"message":"Only one pull request may be open"}]}`), "x"); got != "Only one pull request may be open" {
			t.Errorf("got %q", got)
		}
	})
}
