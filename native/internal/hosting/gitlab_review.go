package hosting

import (
	"crypto/sha1"
	"fmt"
	"net/url"
	"strings"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

func (g *gitlabProvider) review(n int) (shared.PullReviewData, error) {
	var empty shared.PullReviewData
	p := g.mr(n)
	mr, err := g.get(p)
	if err != nil {
		return empty, err
	}
	discussions := []any{}
	for page := 1; page <= 5; page++ {
		b, err := g.get(fmt.Sprintf("%s/discussions?per_page=100&page=%d", p, page))
		if err != nil {
			return empty, err
		}
		list := asList(decoded(b))
		discussions = append(discussions, list...)
		if len(list) < 100 {
			break
		}
	}
	extra, err := g.optionalAnswers(p, "/reviewers", "/approvals", "/draft_notes?per_page=100", "/commits?per_page=100")
	if err != nil {
		return empty, err
	}
	data, ok := shared.GitlabReview(shared.GitlabReviewAnswers{
		MR:          decoded(mr),
		Discussions: discussions,
		Reviewers:   extra[0],
		Approvals:   extra[1],
		Drafts:      extra[2],
		Commits:     extra[3],
		Viewer:      g.viewer(),
	})
	if !ok {
		return empty, hostingError(shared.CodeNotFound, fmt.Sprintf("Merge request !%d was not found on GitLab", n))
	}
	return data, nil
}

type diffRefs struct{ base, start, head string }

func fullSHA(s string) string {
	if !commitID.MatchString(s) {
		return ""
	}
	return strings.ToLower(s)
}

func (g *gitlabProvider) current(n int, commit string) (diffRefs, error) {
	m, err := g.read(g.mr(n))
	if err != nil {
		return diffRefs{}, err
	}
	r := m.child("diff_refs")
	refs := diffRefs{fullSHA(r.str("base_sha")), fullSHA(r.str("start_sha")), fullSHA(r.str("head_sha"))}
	if refs.head == "" {
		refs.head = fullSHA(m.str("sha"))
	}
	if refs.base == "" || refs.start == "" || refs.head == "" {
		return refs, hostingError(shared.CodeNotFound, fmt.Sprintf("GitLab has no diff for merge request !%d yet. Try again in a moment.", n))
	}
	if !shared.SameCommit(refs.head, commit) {
		return refs, changedSinceLooked("GitLab", "merge request")
	}
	return refs, nil
}

func lineNumbers(l PlacedLine) object {
	o := object{}
	if l.OldLine != nil {
		o["old_line"] = *l.OldLine
	}
	if l.NewLine != nil {
		o["new_line"] = *l.NewLine
	}
	return o
}

func lineRef(l PlacedLine) object {
	o := lineNumbers(l)
	o["line_code"] = fmt.Sprintf("%x_%d_%d", sha1.Sum([]byte(l.NewPath)), l.OldPos, l.NewPos)
	o["type"] = "old"
	if l.OldLine == nil {
		o["type"] = "new"
	}
	return o
}

func (r diffRefs) position(repo string, c shared.DraftComment) (object, error) {
	file, err := ReadFileLines(repo, r.base, r.head, c.Path)
	if err != nil {
		return nil, err
	}
	end := file.At(c.Side, c.Line)
	p := lineNumbers(end)
	p["base_sha"], p["start_sha"], p["head_sha"] = r.base, r.start, r.head
	p["position_type"] = "text"
	p["old_path"], p["new_path"] = file.OldPath, file.NewPath
	if c.StartLine > 0 && c.StartLine < c.Line {
		p["line_range"] = object{"start": lineRef(file.At(c.Side, c.StartLine)), "end": lineRef(end)}
	}
	return p, nil
}

func (g *gitlabProvider) reviewAction(n int, a shared.ReviewAction, repo string) error {
	p := g.mr(n)
	thread := p + "/discussions/" + url.PathEscape(a.ThreadID)
	switch a.Kind {
	case "reply":
		return g.send("POST", thread+"/notes", object{"body": a.Body})
	case "resolve":
		return g.send("PUT", thread, object{"resolved": a.Resolved})
	case "conversation":
		return g.send("POST", p+"/notes", object{"body": a.Body})
	case "viewed":
		return invalid("GitLab keeps no Viewed marks Adar can change: Adar keeps them on this computer")
	}
	refs, err := g.current(n, a.Commit)
	if err != nil {
		return err
	}
	if a.Kind == "comment" {
		pos, err := refs.position(repo, *a.Comment)
		if err != nil {
			return err
		}
		return g.send("POST", p+"/discussions", object{"body": a.Comment.Body, "position": pos})
	}
	return g.submit(p, repo, refs, a)
}

func (g *gitlabProvider) submit(p, repo string, refs diffRefs, a shared.ReviewAction) error {
	path := p + "/draft_notes"
	started, err := g.optional(path + "?per_page=100")
	if err != nil {
		return err
	}
	made := []int{}
	add := func(note object) error {
		b, err := g.json("POST", path, note)
		if err == nil {
			made = append(made, asObject(decoded(b)).num("id"))
		}
		return err
	}
	if strings.TrimSpace(a.Body) != "" {
		if err := add(object{"note": a.Body}); err != nil {
			return err
		}
	}
	for _, c := range a.Comments {
		pos, err := refs.position(repo, c)
		if err == nil {
			err = add(object{"note": c.Body, "position": pos})
		}
		if err != nil {
			// Roll back only our own draft notes, retaining the original failure.
			for _, id := range made {
				if id > 0 {
					_ = g.send("DELETE", fmt.Sprintf("%s/%d", path, id), nil)
				}
			}
			return err
		}
	}
	if a.Event != "approve" {
		state := "reviewed"
		if a.Event == "request-changes" {
			state = "requested_changes"
		}
		return g.send("POST", path+"/bulk_publish", object{"reviewer_state": state})
	}
	if len(made) > 0 || len(asList(started)) > 0 {
		if err := g.send("POST", path+"/bulk_publish", object{}); err != nil {
			return err
		}
	}
	err = g.send("POST", p+"/approve", object{"sha": refs.head})
	if err != nil {
		msg := strings.ToLower(err.Error())
		if strings.Contains(msg, "sha") || strings.Contains(msg, "409") || strings.Contains(msg, "conflict") {
			return changedSinceLooked("GitLab", "merge request")
		}
	}
	return err
}
