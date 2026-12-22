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

func TestPullRequestMapping(t *testing.T) {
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
