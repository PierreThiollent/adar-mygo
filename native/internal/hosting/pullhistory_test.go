package hosting

import (
	"net/http"
	"testing"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

func TestPullHistoryGithubDraftPages(t *testing.T) {
	f := &fakeHTTP{routes: map[string]route{
		"POST https://api.github.com/graphql": func(v any) reply {
			vars := v.(map[string]any)["variables"].(map[string]any)
			states := vars["states"].([]any)
			if len(states) != 1 || states[0] != "OPEN" {
				t.Fatalf("states: %v", states)
			}
			if cursor, ok := vars["cursor"]; ok && cursor != "page2" {
				t.Fatalf("cursor: %v", cursor)
			}
			if vars["cursor"] == nil {
				return reply{text: `{"data":{"repository":{"pullRequests":{"pageInfo":{"hasNextPage":true,"endCursor":"page2"},"nodes":[{"number":1,"url":"https://github.com/acme/widget/pull/1","headRefName":"topic","baseRefName":"main","state":"OPEN"}]}}}}`}
			}
			return reply{text: `{"data":{"repository":{"pullRequests":{"pageInfo":{"hasNextPage":false},"nodes":[{"number":2,"url":"https://github.com/acme/widget/pull/2","headRefName":"topic","baseRefName":"main","state":"OPEN","isDraft":true}]}}}}`}
		},
	}}
	g := githubProvider{githubClient: &githubClient{api: newAPIClient(Deps{HTTP: &http.Client{Transport: f}}, "https://api.github.com", "GitHub", "")}, at: shared.HostingRemote{Owner: "acme", Name: "widget"}}
	first, err := g.history("draft", "")
	if err != nil || len(first.Pulls) != 0 || first.Next != "page2" {
		t.Fatalf("first: %+v, %v", first, err)
	}
	next, err := g.history("draft", first.Next)
	if err != nil || len(next.Pulls) != 1 || next.Pulls[0].Number != 2 || next.Pulls[0].State != "draft" || next.Next != "" {
		t.Fatalf("next: %+v, %v", next, err)
	}
}

func TestPullHistoryGitlabClosedPages(t *testing.T) {
	const base = "https://gitlab.example/api/v4"
	const query = "/projects/widget/merge_requests?scope=all&state=closed&order_by=updated_at&sort=desc&per_page=30&page="
	f := &fakeHTTP{routes: map[string]route{
		"GET " + base + query + "1": func(any) reply {
			return reply{text: `[{"iid":23,"source_branch":"topic","target_branch":"main","state":"closed","draft":true}]`, headers: map[string]string{"Link": `<https://elsewhere.invalid/>; rel="next"`}}
		},
		"GET " + base + query + "2": func(any) reply {
			return reply{text: `[{"iid":2,"source_branch":"old","target_branch":"main","state":"closed"}]`}
		},
	}}
	g := gitlabProvider{apiClient: newAPIClient(Deps{HTTP: &http.Client{Transport: f}}, base, "GitLab", ""), path: "/projects/widget", web: "https://gitlab.example/acme/widget"}
	first, err := g.history("closed", "")
	if err != nil || len(first.Pulls) != 1 || first.Pulls[0].Number != 23 || first.Pulls[0].State != "closed" || first.Next != "2" {
		t.Fatalf("first: %+v, %v", first, err)
	}
	next, err := g.history("closed", first.Next)
	if err != nil || len(next.Pulls) != 1 || next.Pulls[0].Number != 2 || next.Next != "" || len(f.all()) != 2 {
		t.Fatalf("next: %+v, %v", next, err)
	}
}
