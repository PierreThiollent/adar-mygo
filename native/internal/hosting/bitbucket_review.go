package hosting

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

func (b *bitbucketProvider) review(n int) (shared.PullReviewData, error) {
	var data shared.PullReviewData
	p := b.pull(n)
	raw, err := b.get(p)
	if err != nil {
		return data, err
	}
	pr := decoded(raw)
	var ok bool
	if b.cloud {
		comments, err := b.values(p+"/comments?pagelen=100", 5)
		if err != nil {
			return data, err
		}
		events, err := b.values(p+"/activity?pagelen=50", 3)
		if err != nil {
			return data, err
		}
		commits, err := b.values(p+"/commits?pagelen=100", 2)
		if err != nil {
			return data, err
		}
		data, ok = shared.CloudReview(shared.CloudReviewAnswers{
			PR:       pr,
			Comments: comments,
			Activity: events,
			Commits:  commits,
			Viewer:   b.viewer(),
		})
		if ok && data.HeadSha == "" {
			msg := fmt.Sprintf("Bitbucket did not list the last commit of pull request #%d. Try again in a moment.", n)
			return data, hostingError(shared.CodeNotFound, msg)
		}
	} else {
		events, err := b.values(p+"/activities", 5)
		if err != nil {
			return data, err
		}
		commits, _ := b.read(p + "/commits?limit=100")
		review, err := b.optional(p + "/review?limit=100")
		if err != nil {
			return data, err
		}
		var pending []map[string]any
		if review != nil {
			pending = pageValues(asObject(review))
		}
		data, ok = shared.ServerReview(shared.ServerReviewAnswers{
			PR:         pr,
			Activities: events,
			Commits:    pageValues(commits),
			Pending:    pending,
			Viewer:     viewerName(b.viewer()),
		})
	}
	if !ok {
		return data, hostingError(shared.CodeNotFound, fmt.Sprintf("Pull request #%d was not found on Bitbucket", n))
	}
	return data, nil
}

func mergeBase(repo, a, b string) (string, error) {
	if !commitID.MatchString(a) || !commitID.MatchString(b) {
		return "", invalid("Invalid commit")
	}
	res, err := runGit(repo, true, "merge-base", a, b)
	if err != nil {
		return "", err
	}
	base := strings.TrimSpace(res.Stdout)
	if res.Code != 0 || !commitID.MatchString(base) {
		return "", invalid("The repository does not have the pull request’s commits. Refresh the review and try again.")
	}
	return base, nil
}

func serverAnchor(pr object, c shared.DraftComment, repo string) (object, error) {
	head, target := fullSHA(pr.child("fromRef").str("latestCommit")), fullSHA(pr.child("toRef").str("latestCommit"))
	if head == "" || target == "" {
		return nil, invalid("Bitbucket did not say which commits the pull request compares")
	}
	base, err := mergeBase(repo, target, head)
	if err != nil {
		return nil, err
	}
	file, err := ReadFileLines(repo, base, head, c.Path)
	if err != nil {
		return nil, err
	}
	l := file.At(c.Side, c.Line)
	kind, side, line := "CONTEXT", "TO", l.NewLine
	if l.OldLine == nil {
		kind = "ADDED"
	} else if l.NewLine == nil {
		kind, side, line = "REMOVED", "FROM", l.OldLine
	}
	anchor := object{"diffType": "EFFECTIVE", "line": line, "lineType": kind, "fileType": side, "path": l.NewPath, "fromHash": base, "toHash": head}
	if l.OldPath != l.NewPath {
		anchor["srcPath"] = l.OldPath
	}
	return anchor, nil
}

func cloudInline(c shared.DraftComment) object {
	key := "to"
	if c.Side == shared.DiffSideLeft {
		key = "from"
	}
	p := object{"path": c.Path, key: c.Line}
	if c.StartLine > 0 && c.StartLine < c.Line {
		p["start_"+key] = c.StartLine
	}
	return p
}

func (b *bitbucketProvider) comment(text string) object {
	if b.cloud {
		return object{"content": object{"raw": text}}
	}
	return object{"text": text}
}

func (b *bitbucketProvider) anchored(pr object, repo string, c shared.DraftComment) (object, error) {
	body := b.comment(c.Body)
	if b.cloud {
		body["inline"] = cloudInline(c)
		return body, nil
	}
	anchor, err := serverAnchor(pr, c, repo)
	if err != nil {
		return nil, err
	}
	body["anchor"] = anchor
	return body, nil
}

func (b *bitbucketProvider) reviewAction(n int, a shared.ReviewAction, repo string) error {
	p := b.pull(n)
	comments := p + "/comments"
	switch a.Kind {
	case "conversation", "reply":
		body := b.comment(a.Body)
		if a.Kind == "reply" {
			body["parent"] = object{"id": a.CommentID}
		}
		return b.send("POST", comments, body)
	case "resolve":
		path := comments + "/" + url.PathEscape(a.ThreadID)
		if b.cloud {
			method := "DELETE"
			if a.Resolved {
				method = "POST"
			}
			return b.send(method, path+"/resolve", nil)
		}
		if _, err := strconv.ParseUint(a.ThreadID, 10, 64); err != nil {
			return invalid("Invalid thread")
		}
		c, err := b.read(path)
		if err != nil {
			return err
		}
		return b.send("PUT", path, object{"version": c.num("version"), "threadResolved": a.Resolved})
	case "viewed":
		return invalid("Bitbucket keeps no Viewed marks Adar can change: Adar keeps them on this computer")
	}
	pr, err := b.read(p)
	if err != nil {
		return err
	}
	head := strings.ToLower(b.head(pr))
	if head == "" || !shared.SameCommit(head, a.Commit) {
		return changedSinceLooked("Bitbucket", "pull request")
	}
	if a.Kind == "comment" {
		body, err := b.anchored(pr, repo, *a.Comment)
		if err != nil {
			return err
		}
		return b.send("POST", comments, body)
	}
	return b.submit(p, repo, pr, a)
}

func (b *bitbucketProvider) submit(p, repo string, pr object, a shared.ReviewAction) (err error) {
	// Cloud and older Data Center releases publish each comment immediately.
	pending := false
	if !b.cloud {
		v, err := b.optional(p + "/review?limit=1")
		if err != nil {
			return err
		}
		pending = v != nil
	}

	// Roll back only comments created by this attempt, never existing drafts.
	var made []int
	defer func() {
		if err == nil {
			return
		}
		for _, id := range made {
			path := fmt.Sprintf("%s/comments/%d", p, id)
			if !b.cloud {
				path += "?version=0"
			}
			_ = b.send("DELETE", path, nil) // Preserve the original submission error.
		}
	}()

	post := func(body object) error {
		v, err := b.json("POST", p+"/comments", body)
		if id := asObject(decoded(v)).num("id"); id > 0 {
			made = append(made, id)
		}
		return err
	}
	for _, c := range a.Comments {
		body, err := b.anchored(pr, repo, c)
		if err != nil {
			return err
		}
		if pending {
			body["state"] = "PENDING"
		}
		if err = post(body); err != nil {
			return err
		}
	}

	if !pending && strings.TrimSpace(a.Body) != "" {
		if err := post(b.comment(a.Body)); err != nil {
			return err
		}
	}
	return b.finishReview(p, pr, a, pending)
}

func (b *bitbucketProvider) finishReview(p string, pr object, a shared.ReviewAction, pending bool) error {
	var status string
	switch a.Event {
	case "approve":
		status = "APPROVED"
	case "request-changes":
		status = "NEEDS_WORK"
	}

	head := strings.ToLower(b.head(pr))
	if pending {
		body := object{"lastReviewedCommit": head}
		if strings.TrimSpace(a.Body) != "" {
			body["commentText"] = a.Body
		}
		if status != "" {
			body["participantStatus"] = status
		}
		return b.send("PUT", p+"/review", body)
	}

	if status == "" {
		return nil
	}
	if b.cloud {
		return b.send("POST", p+"/"+string(a.Event), nil)
	}
	slug := participantSlug(pr, viewerName(b.viewer()))
	return b.send("PUT", p+"/participants/"+url.PathEscape(slug), object{"status": status, "lastReviewedCommit": head})
}

func participantSlug(pr object, viewer string) string {
	for _, group := range []string{"reviewers", "participants"} {
		for _, r := range pr.list(group) {
			u := asObject(r).child("user")
			if strings.EqualFold(u.str("name"), viewer) || strings.EqualFold(u.str("slug"), viewer) {
				if slug := u.str("slug"); slug != "" {
					return slug
				}
			}
		}
	}
	return strings.ToLower(viewer)
}
