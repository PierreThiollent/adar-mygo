package hosting

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf16"

	gitcmd "github.com/PierreThiollent/adar-mygo/native/internal/git"
	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

func (a *azureProvider) review(n int) (shared.PullReviewData, error) {
	var empty shared.PullReviewData
	pr, err := a.get(a.pull(n))
	if err != nil {
		return empty, err
	}
	threads, err := a.get(a.resource(n, "threads"))
	if err != nil {
		return empty, err
	}
	iterations, err := a.get(a.resource(n, "iterations?includeCommits=true"))
	if err != nil {
		return empty, err
	}
	data, ok := shared.AzureReview(shared.AzureReviewAnswers{
		PR:         decoded(pr),
		Threads:    decoded(threads),
		Iterations: decoded(iterations),
		Viewer:     a.viewer(),
	})
	if !ok {
		return empty, hostingError(shared.CodeNotFound, fmt.Sprintf("Pull request !%d was not found on Azure DevOps", n))
	}
	return data, nil
}

// Azure uses UTF-16 offsets. Fall back to the start of the line for missing or large blobs.
func lineLength(repo, commit, path string, line int) int {
	if !commitID.MatchString(commit) || path == "" || strings.HasPrefix(path, "-") || line < 1 {
		return 0
	}
	args := []string{"cat-file", "blob", commit + ":" + path}
	res, err := gitcmd.RunGit(context.Background(), args, gitcmd.RunOptions{
		Dir:          repo,
		MaxBuffer:    8 << 20,
		AllowFailure: true,
	})
	if err != nil || res.Code != 0 || res.Truncated {
		return 0
	}
	for text := range strings.SplitSeq(res.Stdout, "\n") {
		line--
		if line == 0 {
			return len(utf16.Encode([]rune(strings.TrimSuffix(text, "\r"))))
		}
	}
	return 0
}

func azureThread(content string) object {
	return object{
		"comments": []object{{"parentCommentId": 0, "content": content, "commentType": 1}},
		"status":   1,
	}
}

func (a *azureProvider) threadOn(n int, pr object, c shared.DraftComment, repo string) (object, error) {
	side, commit := "right", fullSHA(azureHead(pr))
	if c.Side == shared.DiffSideLeft {
		target := pr.child("lastMergeTargetCommit").str("commitId")
		base, err := mergeBase(repo, target, commit)
		if err != nil {
			return nil, err
		}
		side, commit = "left", base
	}
	first := c.Line
	if c.StartLine > 0 && c.StartLine < first {
		first = c.StartLine
	}
	end := lineLength(repo, commit, c.Path, c.Line) + 1
	body := azureThread(c.Body)
	body["threadContext"] = object{
		"filePath":         "/" + c.Path,
		side + "FileStart": object{"line": first, "offset": 1},
		side + "FileEnd":   object{"line": c.Line, "offset": end},
	}

	iterations, err := a.read(a.resource(n, "iterations"))
	if err != nil {
		return nil, err
	}
	latest := 0
	for _, v := range iterations.list("value") {
		latest = max(latest, asObject(v).num("id"))
	}
	if latest > 0 {
		body["pullRequestThreadContext"] = a.trackingContext(n, latest, c.Path)
	}
	return body, nil
}

// The tracking ID keeps a thread attached to its file across pushes. Azure
// also accepts the iteration alone when the changes list is unavailable.
func (a *azureProvider) trackingContext(n, latest int, path string) object {
	tracking := object{"iterationContext": object{
		"firstComparingIteration":  latest,
		"secondComparingIteration": latest,
	}}
	resource := fmt.Sprintf("iterations/%d/changes?$compareTo=0&$top=2000", latest)
	changes, err := a.read(a.resource(n, resource))
	if err != nil {
		return tracking
	}
	for _, v := range changes.list("changeEntries") {
		entry := asObject(v)
		if entry.child("item").str("path") == "/"+path {
			tracking["changeTrackingId"] = entry.num("changeTrackingId")
			break
		}
	}
	return tracking
}

func (a *azureProvider) reviewAction(n int, action shared.ReviewAction, repo string) error {
	switch action.Kind {
	case "conversation":
		return a.send("POST", a.resource(n, "threads"), azureThread(action.Body))
	case "viewed":
		return invalid("Azure DevOps keeps no Viewed marks Adar can change: Adar keeps them on this computer")
	case "reply", "resolve":
		if _, err := strconv.ParseUint(action.ThreadID, 10, 64); err != nil {
			return invalid("Invalid thread")
		}
		path := "threads/" + action.ThreadID
		if action.Kind == "reply" {
			return a.send("POST", a.resource(n, path+"/comments"), object{
				"content":         action.Body,
				"parentCommentId": action.CommentID,
				"commentType":     1,
			})
		}
		status := "active"
		if action.Resolved {
			status = "fixed"
		}
		return a.send("PATCH", a.resource(n, path), object{"status": status})
	}

	pr, err := a.current(n, action.Commit)
	if err != nil {
		return err
	}
	if action.Kind == "comment" {
		body, err := a.threadOn(n, pr, *action.Comment, repo)
		if err != nil {
			return err
		}
		return a.send("POST", a.resource(n, "threads"), body)
	}
	return a.submit(n, pr, action, repo)
}

func (a *azureProvider) submit(n int, pr object, action shared.ReviewAction, repo string) (err error) {
	who := a.viewer()
	if action.Event != "comment" && who == nil {
		return hostingError(shared.CodeAuthFailed, "Azure DevOps did not say who the token belongs to")
	}

	// Azure publishes each thread immediately. On failure remove only the
	// first comment in each thread we created, preserving the original error.
	var made []int
	defer func() {
		if err == nil {
			return
		}
		for _, id := range made {
			path := fmt.Sprintf("threads/%d/comments/1", id)
			_ = a.send("DELETE", a.resource(n, path), nil)
		}
	}()
	post := func(body object) error {
		data, err := a.json("POST", a.resource(n, "threads"), body)
		if id := asObject(decoded(data)).num("id"); id > 0 {
			made = append(made, id)
		}
		return err
	}
	for _, c := range action.Comments {
		body, err := a.threadOn(n, pr, c, repo)
		if err != nil {
			return err
		}
		if err := post(body); err != nil {
			return err
		}
	}
	if strings.TrimSpace(action.Body) != "" {
		if err := post(azureThread(action.Body)); err != nil {
			return err
		}
	}
	if action.Event == "comment" {
		return nil
	}
	return a.send("PUT", a.resource(n, "reviewers/"+url.PathEscape(who.ID)), object{
		"vote": shared.AzureVotes[action.Event],
		"id":   who.ID,
	})
}
