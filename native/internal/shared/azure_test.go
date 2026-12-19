package shared

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

const azureRepoURL = "https://dev.azure.com/contoso/Web/_git/widgets"

func azureSHA(c string) string { return strings.Repeat(c, 40) }

func azurePR(t *testing.T, kv ...any) json.RawMessage {
	t.Helper()
	return hostingJSON(t, hostingWith(map[string]any{
		"pullRequestId":         12,
		"status":                "active",
		"isDraft":               false,
		"title":                 "Saved cards",
		"description":           "Pay with a saved card.",
		"createdBy":             map[string]any{"id": "u-ane", "displayName": "Ane Etxeberria", "uniqueName": "ane@contoso.com"},
		"creationDate":          "2026-11-01T10:00:00Z",
		"sourceRefName":         "refs/heads/feat/cards",
		"targetRefName":         "refs/heads/main",
		"lastMergeSourceCommit": map[string]any{"commitId": azureSHA("a")},
		"mergeStatus":           "succeeded",
		"reviewers": []any{
			map[string]any{"id": "u-jon", "displayName": "Jon", "uniqueName": "jon@contoso.com", "vote": 10},
			map[string]any{"id": "u-me", "displayName": "Mikel", "uniqueName": "mikel@contoso.com", "vote": 0, "isRequired": true},
			map[string]any{"id": "g-web", "displayName": "[Web]\\Web Team", "vote": 0, "isContainer": true},
		},
	}, kv...))
}

func TestAzureDevOpsAnswers(t *testing.T) {
	raw := func(s string) json.RawMessage { return json.RawMessage(s) }
	none := AzureExtra{}
	pull := func(t *testing.T, viewer string, extra AzureExtra, kv ...any) PullRequest {
		t.Helper()
		pr, _ := AzurePull(azurePR(t, kv...), viewer, extra, azureRepoURL)
		return pr
	}

	t.Run("reads who a token belongs to, and refuses an anonymous answer", func(t *testing.T) {
		if got, ok := AzureUserOf(raw(`{"authenticatedUser":{"id":"u-me","providerDisplayName":"Mikel Garcia","properties":{"Account":{"$value":"mikel@contoso.com"}}}}`)); !ok || got != (AzureUser{ID: "u-me", Name: "Mikel Garcia", Login: "mikel@contoso.com"}) {
			t.Errorf("AzureUserOf = %+v, %v", got, ok)
		}
		for _, in := range []string{`{"authenticatedUser":{"id":"x","providerDisplayName":"Anonymous","properties":{}}}`, "null"} {
			if got, ok := AzureUserOf(raw(in)); ok {
				t.Errorf("AzureUserOf(%s) = %+v, want refused", in, got)
			}
		}
		if got := AzureErrorMessage(raw(`{"message":"TF401019: The Git repository with name or identifier x does not exist."}`), "fallback"); got != "The Git repository with name or identifier x does not exist." {
			t.Errorf("AzureErrorMessage = %q", got)
		}
		if got := AzureErrorMessage(raw(`"<html>"`), "fallback"); got != "fallback" {
			t.Errorf("an HTML answer: %q", got)
		}
		repo, ok := AzureRepoOf(hostingJSON(t, map[string]any{"id": "r1", "defaultBranch": "refs/heads/develop", "project": map[string]any{"id": "p1"}, "webUrl": azureRepoURL}))
		if !ok || repo.ID != "r1" || repo.ProjectID != "p1" || repo.DefaultBranch != "develop" || repo.WebURL == nil || *repo.WebURL != azureRepoURL {
			t.Errorf("AzureRepoOf = %+v, %v", repo, ok)
		}
	})

	t.Run("maps a pull request: votes, required reviewers, forks, states and links", func(t *testing.T) {
		open, ok := AzurePull(azurePR(t), "u-me", none, azureRepoURL)
		if !ok || open.Provider != HostingProviderAzure || open.Number != 12 || open.State != PullStateOpen || open.URL != azureRepoURL+"/pullrequest/12" ||
			open.Author != "ane@contoso.com" || open.AuthorName == nil || *open.AuthorName != "Ane Etxeberria" || open.HeadRef != "feat/cards" ||
			open.BaseRef != "main" || open.HeadSha != azureSHA("a") || open.HeadFork != nil || !reflect.DeepEqual(open.ApprovedBy, []string{"Jon"}) ||
			!reflect.DeepEqual(open.ReviewRequests, []string{"Mikel"}) || !open.ReviewRequested ||
			// A required reviewer has not approved yet.
			open.Review != ReviewStateReviewRequired || open.Mergeable != PullRequestMergeable("clean") || open.ViewerIsAuthor || open.Checks != ChecksStateNone {
			t.Errorf("got %+v, %v", open, ok)
		}
		if got := pull(t, "u-me", none, "reviewers", []any{map[string]any{"id": "u-jon", "displayName": "Jon", "vote": -10}}); got.Review != ReviewStateChangesRequested || !reflect.DeepEqual(got.ChangesRequestedBy, []string{"Jon"}) {
			t.Errorf("rejected: %+v", got)
		}
		if got := pull(t, "u-ane", none, "reviewers", []any{map[string]any{"id": "u-jon", "displayName": "Jon", "vote": 5}}); got.Review != ReviewStateApproved || !got.ViewerIsAuthor {
			t.Errorf("approved with suggestions: %+v", got)
		}
		if got := pull(t, "", none, "isDraft", true, "mergeStatus", "conflicts"); got.State != PullStateDraft || got.Mergeable != PullRequestMergeable("conflicts") {
			t.Errorf("a draft with conflicts: %+v", got)
		}
		if got := pull(t, "", none, "status", "completed", "closedDate", "2026-11-02T10:00:00Z"); got.State != PullStateMerged || got.ClosedAt == nil || *got.ClosedAt != "2026-11-02T10:00:00Z" || got.Body != "" || got.Review != ReviewStateNone {
			t.Errorf("completed: %+v", got)
		}
		if got := pull(t, "", none, "status", "abandoned"); got.State != PullStateClosed {
			t.Errorf("abandoned: %q", got.State)
		}
		if got := pull(t, "", none, "forkSource", map[string]any{"repository": map[string]any{"name": "widgets", "project": map[string]any{"name": "Ane"}}}); got.HeadFork == nil || *got.HeadFork != "Ane/widgets" {
			t.Errorf("fork: %v", got.HeadFork)
		}
		if got, ok := AzurePull(azurePR(t, "sourceRefName", "refs/heads/--upload-pack=x"), "", none, azureRepoURL); ok {
			t.Errorf("an unsafe branch: %+v", got)
		}
	})

	t.Run("reads checks from statuses and build policies, and why it would not complete", func(t *testing.T) {
		statuses := raw(`{"value":[
			{"state":"pending","context":{"genre":"ci","name":"lint"},"targetUrl":"https://ci.example.com/1"},
			{"state":"succeeded","context":{"genre":"ci","name":"lint"},"targetUrl":"https://ci.example.com/2"}]}`)
		evaluations := raw(`{"value":[
			{"status":"running","configuration":{"isEnabled":true,"isBlocking":true,"type":{"displayName":"Build"},"settings":{"displayName":"CI build"}},"context":{"buildId":41}},
			{"status":"rejected","configuration":{"isEnabled":true,"isBlocking":true,"type":{"displayName":"Minimum number of reviewers"}}},
			{"status":"rejected","configuration":{"isEnabled":true,"isBlocking":false,"type":{"displayName":"Work item linking"}}},
			{"status":"approved","configuration":{"isEnabled":true,"isBlocking":true,"type":{"displayName":"Comment requirements"}}}]}`)
		url := func(s string) *string { return &s }
		want := []PullCheck{
			{Name: "ci/lint", State: PullCheckStatePassed, URL: url("https://ci.example.com/2")},
			{Name: "CI build", State: PullCheckStateRunning, URL: url("https://dev.azure.com/contoso/Web/_build/results?buildId=41")},
		}
		if got := AzureChecks(statuses, evaluations, "https://dev.azure.com/contoso/Web/_build/results"); !reflect.DeepEqual(got, want) {
			t.Errorf("AzureChecks = %+v, want %+v", got, want)
		}
		blocked := AzureMergeChecks(azurePR(t, "mergeStatus", "conflicts"), evaluations)
		if !blocked.Blocked || !reflect.DeepEqual(blocked.Reasons, []string{"CI build must succeed first", "It needs more approvals", "It conflicts with main"}) || blocked.Conflicts == nil || !*blocked.Conflicts {
			t.Errorf("blocked: %+v", blocked)
		}
		clear := AzureMergeChecks(azurePR(t), raw(`{"value":[]}`))
		if clear.Blocked || len(clear.Reasons) != 0 || clear.Conflicts == nil || *clear.Conflicts {
			t.Errorf("clear: %+v", clear)
		}
		mapped := pull(t, "", AzureExtra{Checks: AzureChecks(statuses, evaluations, ""), Evaluations: evaluations})
		if mapped.Checks != ChecksStateRunning || !mapped.MergeBlocked {
			t.Errorf("mapped: checks %q, blocked %v", mapped.Checks, mapped.MergeBlocked)
		}
	})

	t.Run("reads merge strategies and protected branches from branch policies", func(t *testing.T) {
		configurations := raw(`{"value":[
			{"isEnabled":true,"isBlocking":true,"type":{"displayName":"Require a merge strategy"},"settings":{"allowSquash":true,"allowNoFastForward":false,"allowRebase":true,"scope":[{"refName":"refs/heads/main","matchKind":"Exact","repositoryId":"r1"}]}},
			{"isEnabled":true,"isBlocking":true,"type":{"displayName":"Minimum number of reviewers"},"settings":{"scope":[{"refName":"refs/heads/release","matchKind":"Prefix","repositoryId":null}]}},
			{"isEnabled":true,"isBlocking":true,"type":{"displayName":"Build"},"settings":{"scope":[{"refName":"refs/heads/other","matchKind":"Exact","repositoryId":"r2"}]}},
			{"isEnabled":false,"isBlocking":true,"type":{"displayName":"Build"},"settings":{"scope":[{"refName":"refs/heads/off","matchKind":"Exact"}]}}]}`)
		if got := AzureMergeMethods(configurations, "r1", "main"); !reflect.DeepEqual(got, []MergeMethod{MergeMethodSquash, MergeMethodRebase}) {
			t.Errorf("main: %q", got)
		}
		if got := AzureMergeMethods(configurations, "r1", "develop"); !reflect.DeepEqual(got, []MergeMethod{MergeMethodMerge, MergeMethodSquash, MergeMethodRebase}) {
			t.Errorf("develop: %q", got)
		}
		if got := AzureProtected(configurations, "r1"); !reflect.DeepEqual(got, []string{"main", "release/*"}) {
			t.Errorf("AzureProtected = %q", got)
		}
		commits := AzureCommits(hostingJSON(t, map[string]any{"value": []any{
			map[string]any{"commitId": azureSHA("c"), "comment": "Saved cards\n\nBody", "author": map[string]any{"name": "Ane"}},
			map[string]any{"commitId": "nope"},
		}}))
		if want := []PullCommit{{SHA: azureSHA("c"), Subject: "Saved cards", Author: "Ane"}}; !reflect.DeepEqual(commits, want) {
			t.Errorf("commits = %+v", commits)
		}
	})
}
