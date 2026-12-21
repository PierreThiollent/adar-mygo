package main

import (
	"fmt"
	"slices"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// followMarks combines explicit choices and the last visit to a request.
type followMarks struct {
	seen                                     *shared.PullSeen
	followed, unfollowed, followParticipated bool
}

// pullRelation describes why a request matters to the viewer.
type pullRelation string

const (
	relationRequested pullRelation = "requested"
	relationFollowing pullRelation = "following"
	relationYours     pullRelation = "yours"
)

// newsSource says how the viewer last interacted with a request.
type newsSource string

const (
	newsReview  newsSource = "review"
	newsComment newsSource = "comment"
	newsSeen    newsSource = "seen"
)

// newsAnchor identifies the review, comment or visit used for comparison.
type newsAnchor struct {
	sha, at string
	how     newsSource
}

// newsTalk summarises replies and verdicts from other participants.
type newsTalk struct {
	who     string
	count   int
	verdict shared.ReviewVerdict
}

// pullUpdate describes the dot and label; a nil commit count means unknown.
type pullUpdate struct {
	relation              pullRelation
	anchor                *newsAnchor
	newCommits            *int
	rewritten, baseMerged bool
	talk                  *newsTalk
	updated               bool
	label                 string
}

// pullKey identifies a request across repositories.
func pullKey(data shared.RepoPullRequests, number int) string {
	return fmt.Sprintf("%s/%s/%s#%d", data.Host, data.Owner, data.Name, number)
}

// marksOf reads the viewer's settings for one request.
func marksOf(s shared.AppSettings, key string) followMarks {
	marks := followMarks{
		followed:           slices.Contains(s.PullsFollowed, key),
		unfollowed:         slices.Contains(s.PullsUnfollowed, key),
		followParticipated: s.FollowParticipated,
	}
	if seen, ok := s.PullsSeen[key]; ok {
		marks.seen = &seen
	}
	return marks
}

// isFollowing reports whether the viewer follows this request.
func isFollowing(pr shared.PullRequest, marks followMarks) bool {
	if pr.ViewerIsAuthor || marks.unfollowed {
		return false
	}
	a := pr.Activity
	participated := a != nil && (a.ViewerReview != nil || derefString(a.ViewerCommentAt) != "")
	return marks.followed || marks.followParticipated && participated
}

func relationOf(pr shared.PullRequest, marks followMarks) pullRelation {
	switch {
	case !openPull(pr):
		return ""
	case pr.ViewerIsAuthor:
		return relationYours
	case pr.ReviewRequested:
		return relationRequested
	case isFollowing(pr, marks):
		return relationFollowing
	}
	return ""
}

// pullNews summarises changes since the viewer's last interaction.
func pullNews(pr shared.PullRequest, marks followMarks) pullUpdate {
	news := pullUpdate{relation: relationOf(pr, marks)}
	if news.relation == "" {
		return news
	}
	activity := pr.Activity
	if activity == nil {
		activity = &shared.PullActivity{}
	}
	news.anchor = lastInteraction(activity, marks.seen)
	since := ""
	if news.anchor != nil {
		since = news.anchor.at
		if news.relation != relationYours {
			news.countCommits(pr)
		}
	}
	// Authors care about replies after their last push, not the push itself.
	if news.relation == relationYours && len(activity.Commits) > 0 {
		since = max(since, activity.Commits[len(activity.Commits)-1].At)
	}
	if news.anchor != nil || news.relation == relationYours {
		news.talk = repliesSince(activity.Others, since)
	}
	changed := pr.Activity == nil && marks.seen != nil && news.relation != relationYours &&
		!shared.SameCommit(marks.seen.Head, pr.HeadSha)
	news.updated = deref(news.newCommits) > 0 || news.rewritten || news.talk != nil || changed
	news.label = news.describe(pr, changed)
	return news
}

func lastInteraction(activity *shared.PullActivity, seen *shared.PullSeen) *newsAnchor {
	var anchor *newsAnchor
	if review := activity.ViewerReview; review != nil && review.At != "" {
		anchor = &newsAnchor{sha: derefString(review.Commit), at: review.At, how: newsReview}
	}
	if at := derefString(activity.ViewerCommentAt); at != "" && (anchor == nil || at > anchor.at) {
		anchor = &newsAnchor{at: at, how: newsComment}
	}
	if seen != nil && (anchor == nil || seen.At > anchor.at) {
		anchor = &newsAnchor{sha: seen.Head, at: seen.At, how: newsSeen}
	}
	// A conversation comment has a timestamp but no associated commit.
	if anchor != nil && anchor.sha == "" {
		for _, c := range activity.Commits {
			if c.At != "" && c.At <= anchor.at {
				anchor.sha = c.SHA
			}
		}
	}
	return anchor
}

func (news *pullUpdate) countCommits(pr shared.PullRequest) {
	sha := news.anchor.sha
	if sha != "" && shared.SameCommit(sha, pr.HeadSha) {
		news.newCommits = new(int)
		return
	}
	if pr.Activity == nil {
		return
	}
	after := pr.Activity.Commits
	if sha != "" {
		i := slices.IndexFunc(after, func(c shared.PullActivityCommit) bool {
			return shared.SameCommit(c.SHA, sha)
		})
		if i < 0 {
			// A partial history cannot tell us whether the branch was rewritten.
			news.rewritten = !pr.Activity.MoreCommits
			return
		}
		after = after[i+1:]
	}
	count := 0
	for _, c := range after {
		if !c.BaseMerge {
			count++
		}
	}
	news.newCommits = &count
	news.baseMerged = sha != "" && len(after) > 0 && count == 0
}

func repliesSince(others []shared.PullActivityOther, since string) *newsTalk {
	var talk newsTalk
	for _, event := range others {
		if since != "" && event.At <= since {
			continue
		}
		talk.count++
		talk.who = event.Who
		if event.Kind == "review" {
			talk.verdict = event.Verdict
		}
	}
	if talk.count == 0 {
		return nil
	}
	return &talk
}

func (news pullUpdate) describe(pr shared.PullRequest, changed bool) string {
	since := "since you looked"
	if news.anchor != nil {
		switch news.anchor.how {
		case newsReview:
			since = "since your review"
		case newsComment:
			since = "since your comment"
		}
	}
	commits := ""
	if n := deref(news.newCommits); n > 0 {
		commits = pluralize(n, "commit", "commits")
	}
	switch {
	case news.talk != nil:
		said := news.talk.describe(news.relation != relationYours && news.talk.who == pr.Author)
		if commits != "" {
			return said + " · " + commits
		}
		return said
	case commits != "":
		return commits + " " + since
	case news.rewritten:
		return "Rewritten " + since
	case changed:
		return "Changed since you looked"
	case news.baseMerged:
		return pr.BaseRef + " merged in " + since
	}
	return ""
}

func (talk newsTalk) describe(reply bool) string {
	switch {
	case talk.verdict == "changes-requested":
		return talk.who + " requested changes"
	case talk.verdict == "approved":
		return talk.who + " approved"
	case reply:
		return talk.who + " replied"
	case talk.count > 1:
		return pluralize(talk.count, "new comment", "new comments")
	default:
		return talk.who + " commented"
	}
}
