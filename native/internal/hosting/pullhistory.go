package hosting

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

const pullHistorySize = 30

// PullHistory reads one page on demand, separate from the periodic inbox and graph refresh.
func (s *Service) PullHistory(repo string, state shared.PullState, cursor string) (shared.PullHistoryPage, error) {
	switch state {
	case "", "open", "draft", "merged", "closed":
	default:
		return shared.PullHistoryPage{}, invalid("Unknown pull request filter")
	}
	if len(cursor) > 1024 {
		return shared.PullHistoryPage{}, invalid("Invalid pull request page")
	}
	r, err := s.providerFor(repo)
	if err != nil {
		return shared.PullHistoryPage{}, err
	}
	switch p := r.provider.(type) {
	case *githubProvider:
		return p.history(state, cursor)
	case *gitlabProvider:
		return p.history(state, cursor)
	default:
		return shared.PullHistoryPage{}, invalid("Pull request history is not available for this repository")
	}
}

func (g *githubProvider) history(state shared.PullState, cursor string) (shared.PullHistoryPage, error) {
	vars := g.variables()
	states := []string{"OPEN", "MERGED", "CLOSED"}
	switch state {
	case "open", "draft":
		states = []string{"OPEN"}
	case "merged":
		states = []string{"MERGED"}
	case "closed":
		states = []string{"CLOSED"}
	}
	vars["states"], vars["limit"] = states, pullHistorySize
	if cursor != "" {
		vars["cursor"] = cursor
	}
	data, err := g.graphql(shared.PullHistoryQuery, vars)
	if err != nil {
		return shared.PullHistoryPage{}, err
	}
	page, ok := shared.PullHistoryFromQuery(data, state, cursor)
	if !ok {
		return page, hostingError(shared.CodeUnknown, "GitHub could not load pull request history")
	}
	return page, nil
}

func (g *gitlabProvider) history(state shared.PullState, cursor string) (shared.PullHistoryPage, error) {
	page := 1
	if cursor != "" {
		var err error
		if page, err = strconv.Atoi(cursor); err != nil || page < 2 {
			return shared.PullHistoryPage{}, invalid("Invalid merge request page")
		}
	}
	remoteState := "all"
	switch state {
	case "open", "draft":
		remoteState = "opened"
	case "merged", "closed":
		remoteState = string(state)
	}
	r, err := g.call("GET", fmt.Sprintf("%s/merge_requests?scope=all&state=%s&order_by=updated_at&sort=desc&per_page=%d&page=%d", g.path, remoteState, pullHistorySize, page), nil)
	if err != nil {
		return shared.PullHistoryPage{}, err
	}
	var rows []json.RawMessage
	if len(r.json) == 0 || r.json[0] != '[' || json.Unmarshal(r.json, &rows) != nil {
		return shared.PullHistoryPage{}, hostingError(shared.CodeUnknown, "GitLab could not load merge request history")
	}
	var out shared.PullHistoryPage
	for _, raw := range rows {
		pr, ok := shared.GitlabPull(raw, nil, shared.GitlabExtra{}, g.web)
		if ok && (state == "" || pr.State == state) {
			out.Pulls = append(out.Pulls, pr)
		}
	}
	// Reconstruct from the page number rather than following an arbitrary Link with credentials.
	if next := r.headers.Get("X-Next-Page"); next != "" {
		if n, err := strconv.Atoi(next); err == nil && n > page {
			out.Next = strconv.Itoa(n)
		}
	} else if strings.Contains(r.headers.Get("Link"), `rel="next"`) || (len(rows) == pullHistorySize && r.headers.Get("Link") == "" && len(r.headers.Values("X-Next-Page")) == 0) {
		out.Next = strconv.Itoa(page + 1)
	}
	return out, nil
}
