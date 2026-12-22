package shared

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

// hostingJSON writes a value the way GitHub would send it.
func hostingJSON(t *testing.T, v any) json.RawMessage {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// hostingWith copies a map and sets some keys.
func hostingWith(m map[string]any, kv ...any) map[string]any {
	out := make(map[string]any, len(m)+len(kv)/2)
	for k, v := range m {
		out[k] = v
	}
	for i := 0; i+1 < len(kv); i += 2 {
		out[kv[i].(string)] = kv[i+1]
	}
	return out
}

var hostingSHA = strings.Repeat("a", 40)

func hostingBase() map[string]any {
	return map[string]any{
		"number":            42,
		"title":             "Workspaces",
		"url":               "https://github.com/acme/widgets/pull/42",
		"state":             "OPEN",
		"isDraft":           false,
		"headRefName":       "feat/workspaces",
		"headRefOid":        hostingSHA,
		"isCrossRepository": false,
		"baseRefName":       "main",
		"author":            map[string]any{"login": "mikel", "name": "Mikel"},
	}
}

func TestGithubRemotes(t *testing.T) {
	t.Run("finds owner/name on github.com only", func(t *testing.T) {
		for in, want := range map[string]GithubRepo{
			"git@github.com:acme/widgets.git":              {Owner: "acme", Name: "widgets"},
			"https://user:tok@github.com/acme/widgets":     {Owner: "acme", Name: "widgets"},
			"ssh://git@github.com/acme/my.repo.git":        {Owner: "acme", Name: "my.repo"},
			"git@github.com-work:acme/widgets.git":         {Owner: "acme", Name: "widgets"},
			"https://gitlab.com/acme/widgets.git":          {},
			"https://github.com.evil.example/acme/widgets": {},
			"https://github.com/acme/widgets/extra":        {},
			"https://github.com:8443/acme/widgets":         {},
			"/local/path":                                  {},
		} {
			got, ok := GithubRepoOf(in)
			if ok != (want != GithubRepo{}) || got != want {
				t.Errorf("GithubRepoOf(%q) = %+v, %v; want %+v", in, got, ok, want)
			}
		}
	})
}

func TestPullRequestMapping(t *testing.T) {
	t.Run("summarises checks: failed beats running beats passed, failed ones listed first", func(t *testing.T) {
		rollup := func(nodes ...any) json.RawMessage {
			return hostingJSON(t, map[string]any{"state": "", "contexts": map[string]any{"nodes": nodes}})
		}
		run := func(name, status string, conclusion any) map[string]any {
			return map[string]any{"__typename": "CheckRun", "name": name, "status": status, "conclusion": conclusion, "detailsUrl": "https://github.com/x"}
		}
		if checks, runs := ChecksOf(json.RawMessage("null")); checks != ChecksStateNone || len(runs) != 0 {
			t.Errorf("no rollup: %q, %+v", checks, runs)
		}
		if checks, _ := ChecksOf(rollup(run("lint", "COMPLETED", "SUCCESS"), run("test", "COMPLETED", "SKIPPED"))); checks != ChecksStatePassed {
			t.Errorf("passed: %q", checks)
		}
		if checks, _ := ChecksOf(rollup(run("lint", "COMPLETED", "SUCCESS"), run("test", "IN_PROGRESS", nil))); checks != ChecksStateRunning {
			t.Errorf("running: %q", checks)
		}
		checks, runs := ChecksOf(rollup(run("a", "COMPLETED", "SUCCESS"), run("test (windows)", "COMPLETED", "FAILURE"),
			map[string]any{"__typename": "StatusContext", "context": "ci/x", "state": "PENDING", "targetUrl": "javascript:alert(1)"}))
		if checks != ChecksStateFailed {
			t.Errorf("failed: %q", checks)
		}
		var got [][2]string
		for _, r := range runs {
			got = append(got, [2]string{r.Name, string(r.State)})
		}
		if want := [][2]string{{"test (windows)", "failed"}, {"ci/x", "running"}, {"a", "passed"}}; !reflect.DeepEqual(got, want) {
			t.Errorf("runs = %q, want %q", got, want)
		}
		if len(runs) > 1 && runs[1].URL != nil {
			t.Errorf("a javascript: URL was kept: %q", *runs[1].URL)
		}
	})

	t.Run("maps open pull requests with reviews, requests and mergeability", func(t *testing.T) {
		node := hostingWith(hostingBase(),
			"body", "Closes #37",
			"additions", 142,
			"deletions", 18,
			"reviewDecision", "CHANGES_REQUESTED",
			"mergeable", "CONFLICTING",
			"mergeStateStatus", "BLOCKED",
			"commits", map[string]any{"totalCount": 3, "nodes": []any{}},
			"reviewRequests", map[string]any{"nodes": []any{
				map[string]any{"requestedReviewer": map[string]any{"__typename": "User", "login": "Mikel"}},
				map[string]any{"requestedReviewer": map[string]any{"__typename": "Team", "name": "core"}},
			}},
			"latestReviews", map[string]any{"nodes": []any{
				map[string]any{"author": map[string]any{"login": "ane"}, "state": "CHANGES_REQUESTED"},
				map[string]any{"author": map[string]any{"login": "jon"}, "state": "APPROVED"},
			}},
		)
		pr, ok := PullFromNode(hostingJSON(t, node), "mikel")
		if !ok || pr.Number != 42 || pr.State != PullStateOpen || pr.Body != "Closes #37" || pr.HeadSha != hostingSHA || pr.HeadFork != nil ||
			pr.Review != ReviewStateChangesRequested || !reflect.DeepEqual(pr.ApprovedBy, []string{"jon"}) ||
			!reflect.DeepEqual(pr.ChangesRequestedBy, []string{"ane"}) || !reflect.DeepEqual(pr.ReviewRequests, []string{"Mikel", "core"}) ||
			!pr.ReviewRequested || pr.Mergeable != PullRequestMergeable("conflicts") || !pr.MergeBlocked || pr.CommitCount != 3 || !pr.ViewerIsAuthor {
			t.Errorf("got %+v, %v", pr, ok)
		}

		draft, ok := PullFromNode(hostingJSON(t, hostingWith(hostingBase(), "isDraft", true, "isCrossRepository", true,
			"headRepository", map[string]any{"nameWithOwner": "ane/widgets"})), "x")
		if !ok || draft.State != PullStateDraft || draft.HeadFork == nil || *draft.HeadFork != "ane/widgets" || draft.ViewerIsAuthor {
			t.Errorf("a draft from a fork: %+v, %v", draft, ok)
		}
		merged, ok := PullFromNode(hostingJSON(t, hostingWith(hostingBase(), "state", "MERGED", "body", "gone", "mergedAt", "2026-10-20T10:00:00Z")), "x")
		if !ok || merged.State != PullStateMerged || merged.Body != "" || merged.ClosedAt == nil || *merged.ClosedAt != "2026-10-20T10:00:00Z" || merged.Checks != ChecksStateNone {
			t.Errorf("merged: %+v, %v", merged, ok)
		}
	})

	t.Run("drops what cannot be trusted", func(t *testing.T) {
		for name, node := range map[string]map[string]any{
			"a URL elsewhere":   hostingWith(hostingBase(), "url", "http://evil.example"),
			"an option for git": hostingWith(hostingBase(), "headRefName", "--upload-pack=sh"),
			"number 0":          hostingWith(hostingBase(), "number", 0),
		} {
			if pr, ok := PullFromNode(hostingJSON(t, node), "x"); ok {
				t.Errorf("%s: %+v, want dropped", name, pr)
			}
		}
		if pr, _ := PullFromNode(hostingJSON(t, hostingWith(hostingBase(), "headRefOid", "not-a-sha")), "x"); pr.HeadSha != "" {
			t.Errorf("a bad SHA was kept: %q", pr.HeadSha)
		}
		for _, bad := range []string{"-x", "a..b", "a b", "a:b", ".hidden", "x/.y", "x.lock", "x/", "a@{1}", "a\\b", ""} {
			if IsSafeBranchName(bad) {
				t.Errorf("IsSafeBranchName(%q) = true", bad)
			}
		}
		for _, ok := range []string{"main", "feat/workspaces", "fix-rebase_todo.2", "pr/7"} {
			if !IsSafeBranchName(ok) {
				t.Errorf("IsSafeBranchName(%q) = false", ok)
			}
		}
		for _, ok := range []string{"pre", "env/*", "*", "release/*/hotfix", "*-stable"} {
			if !IsKeepPattern(ok) {
				t.Errorf("IsKeepPattern(%q) = false", ok)
			}
		}
		for _, bad := range []string{"-*", "* x", "a..*", "*/", ""} {
			if IsKeepPattern(bad) {
				t.Errorf("IsKeepPattern(%q) = true", bad)
			}
		}
		protected := GithubProtected(json.RawMessage(`[{"name":"main"},{"name":"--x"},"prod",{"name":"main"},{"name":"release/4.2"}]`))
		if want := []string{"main", "release/4.2"}; !reflect.DeepEqual(protected, want) {
			t.Errorf("GithubProtected = %q, want %q", protected, want)
		}
		if got := GithubProtected(json.RawMessage(`{"message":"Not Found"}`)); len(got) != 0 {
			t.Errorf("an error answer: %q", got)
		}
		if got, ok := HTTPSURL("https://github.com/a"); !ok || got != "https://github.com/a" {
			t.Errorf("HTTPSURL = %q, %v", got, ok)
		}
		if got, ok := HTTPSURL("https://u:p@github.com/a"); ok {
			t.Errorf("credentials kept: %q", got)
		}
	})

	t.Run("reads the whole answer: open first, merge methods, permissions", func(t *testing.T) {
		data := map[string]any{
			"viewer": map[string]any{"login": "mikel"},
			"repository": map[string]any{
				"url":                 "https://github.com/acme/widgets",
				"viewerPermission":    "READ",
				"squashMergeAllowed":  false,
				"mergeCommitAllowed":  false,
				"rebaseMergeAllowed":  false,
				"deleteBranchOnMerge": true,
				"defaultBranchRef":    map[string]any{"name": "trunk"},
				"open":                map[string]any{"nodes": []any{hostingBase(), map[string]any{"broken": true}}},
				"done":                map[string]any{"nodes": []any{hostingWith(hostingBase(), "number", 40, "state", "CLOSED"), hostingBase()}},
			},
		}
		res, ok := PullsFromQuery(hostingJSON(t, data), PullsAt{Owner: "acme", Name: "widgets", Remote: "origin"})
		if !ok || res.Viewer != "mikel" || res.DefaultBranch != "trunk" || res.CanMerge || !reflect.DeepEqual(res.MergeMethods, []MergeMethod{MergeMethodMerge}) || !res.DeleteBranchOnMerge {
			t.Errorf("got %+v, %v", res, ok)
		}
		var pulls [][2]any
		for _, p := range res.Pulls {
			pulls = append(pulls, [2]any{p.Number, p.State})
		}
		if want := [][2]any{{42, PullStateOpen}, {40, PullStateClosed}}; !reflect.DeepEqual(pulls, want) {
			t.Errorf("pulls = %v, want %v", pulls, want)
		}
		if got, ok := PullsFromQuery(json.RawMessage(`{"repository":null}`), PullsAt{Owner: "a", Name: "b", Remote: "origin"}); ok {
			t.Errorf("no repository: %+v", got)
		}
	})

	t.Run("reads REST answers and error messages", func(t *testing.T) {
		pr, ok := PullFromRest(hostingJSON(t, map[string]any{
			"number":   7,
			"html_url": "https://github.com/acme/widgets/pull/7",
			"state":    "open",
			"draft":    false,
			"user":     map[string]any{"login": "ane"},
			"head":     map[string]any{"ref": "fix", "sha": hostingSHA, "repo": map[string]any{"full_name": "ane/widgets"}},
			"base":     map[string]any{"ref": "main", "repo": map[string]any{"full_name": "acme/widgets"}},
		}), "mikel")
		if !ok || pr.Number != 7 || pr.State != PullStateOpen || pr.HeadRef != "fix" || pr.HeadFork == nil || *pr.HeadFork != "ane/widgets" || pr.Author != "ane" {
			t.Errorf("got %+v, %v", pr, ok)
		}
		for _, c := range []struct{ body, fallback, want string }{
			{`{"message":"Validation Failed","errors":[{"message":"A pull request already exists for acme:feat."}]}`, "x", "A pull request already exists for acme:feat."},
			{`{"message":"Not Found"}`, "x", "Not Found"},
			{`"<html>"`, "502 Bad Gateway", "502 Bad Gateway"},
		} {
			if got := GithubErrorMessage(json.RawMessage(c.body), c.fallback); got != c.want {
				t.Errorf("GithubErrorMessage(%s) = %q, want %q", c.body, got, c.want)
			}
		}
		// Commits come oldest first from GitHub and are listed newest first, like git log.
		commits := PullCommitsFromRest(hostingJSON(t, []any{
			map[string]any{"sha": strings.Repeat("A", 40), "commit": map[string]any{"message": "First\n\nbody", "author": map[string]any{"name": "Ana"}}},
			map[string]any{"sha": "nope", "commit": map[string]any{"message": "Broken"}},
			map[string]any{"sha": strings.Repeat("b", 40), "commit": map[string]any{"message": "Second"}},
		}))
		want := []PullCommit{{SHA: strings.Repeat("b", 40), Subject: "Second"}, {SHA: strings.Repeat("a", 40), Subject: "First", Author: "Ana"}}
		if !reflect.DeepEqual(commits, want) {
			t.Errorf("commits = %+v, want %+v", commits, want)
		}
		if got := PullCommitsFromRest(json.RawMessage(`{"message":"Not Found"}`)); len(got) != 0 {
			t.Errorf("an error answer: %+v", got)
		}
	})
}
