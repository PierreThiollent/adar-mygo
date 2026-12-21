package hosting

import (
	"fmt"
	"strings"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

const pendingQuery = `query AdarPending($owner: String!, $name: String!, $number: Int!) {
  repository(owner: $owner, name: $name) {
    pullRequest(number: $number) { id reviews(states: PENDING, first: 1) { nodes { id } } }
  }
}`

func missingGithubPull(n int) error {
	return hostingError(shared.CodeNotFound, fmt.Sprintf("Pull request #%d was not found on GitHub", n))
}

func (g *githubProvider) review(n int) (shared.PullReviewData, error) {
	vars := g.variables()
	vars["number"] = n
	data, err := g.graphql(shared.ReviewQuery, vars)
	if err != nil {
		return shared.PullReviewData{}, err
	}
	review, ok := shared.ReviewFromQuery(data)
	if !ok {
		return review, missingGithubPull(n)
	}
	return review, nil
}

// A review started on the website must be completed rather than replaced.
func (g *githubProvider) pending(n int) (pullID, reviewID string, err error) {
	vars := g.variables()
	vars["number"] = n
	data, err := g.graphql(pendingQuery, vars)
	if err != nil {
		return "", "", err
	}
	pr := asObject(decoded(data)).child("repository").child("pullRequest")
	pullID = pr.str("id")
	if pullID == "" {
		return "", "", missingGithubPull(n)
	}
	if nodes := pr.child("reviews").list("nodes"); len(nodes) > 0 {
		reviewID = asObject(nodes[0]).str("id")
	}
	return pullID, reviewID, nil
}

func (g *githubProvider) mutate(query string, input object) error {
	_, err := g.graphql(query, map[string]any{"input": input})
	return err
}

func (g *githubProvider) reviewAction(n int, action shared.ReviewAction, _ string) error {
	comments := g.pull(n) + "/comments"
	switch action.Kind {
	case "comment":
		c := action.Comment
		body := object{
			"body":      c.Body,
			"commit_id": action.Commit,
			"path":      c.Path,
			"line":      c.Line,
			"side":      c.Side,
		}
		if c.StartLine > 0 && c.StartLine < c.Line {
			body["start_line"] = c.StartLine
			body["start_side"] = c.Side
		}
		_, err := g.rest("POST", comments, body)
		return err
	case "reply":
		path := fmt.Sprintf("%s/%d/replies", comments, action.CommentID)
		_, err := g.rest("POST", path, object{"body": action.Body})
		return err
	case "conversation":
		path := fmt.Sprintf("%s/issues/%d/comments", g.path, n)
		_, err := g.rest("POST", path, object{"body": action.Body})
		return err
	case "resolve":
		query := shared.UnresolveMutation
		if action.Resolved {
			query = shared.ResolveMutation
		}
		return g.mutate(query, object{"threadId": action.ThreadID})
	case "viewed":
		pullID, _, err := g.pending(n)
		if err != nil {
			return err
		}
		query := shared.UnviewedMutation
		if action.Viewed {
			query = shared.ViewedMutation
		}
		return g.mutate(query, object{"pullRequestId": pullID, "path": action.Path})
	case "submit":
		return g.submit(n, action)
	}
	return invalid("Invalid review action")
}

func (g *githubProvider) submit(n int, action shared.ReviewAction) error {
	pullID, reviewID, err := g.pending(n)
	if err != nil {
		return err
	}
	input := object{"event": shared.ReviewEvents[action.Event]}
	if strings.TrimSpace(action.Body) != "" {
		input["body"] = action.Body
	}
	if reviewID == "" {
		threads := make([]map[string]any, len(action.Comments))
		for i, c := range action.Comments {
			threads[i] = shared.DraftThread(c)
		}
		input["pullRequestId"] = pullID
		input["commitOID"] = action.Commit
		input["threads"] = threads
		return g.mutate(shared.AddReviewMutation, input)
	}

	for _, c := range action.Comments {
		thread := shared.DraftThread(c)
		thread["pullRequestReviewId"] = reviewID
		if err := g.mutate(shared.AddThreadMutation, thread); err != nil {
			return err
		}
	}
	input["pullRequestReviewId"] = reviewID
	return g.mutate(shared.SubmitReviewMutation, input)
}
