package main

import "github.com/PierreThiollent/adar-mygo/native/internal/shared"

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
	// not ported
	return ""
}

// marksOf reads the viewer's settings for one request.
func marksOf(s shared.AppSettings, key string) followMarks {
	// not ported
	return followMarks{}
}

// isFollowing reports whether the viewer follows this request.
func isFollowing(pr shared.PullRequest, marks followMarks) bool {
	// not ported
	return false
}

// pullNews summarises changes since the viewer's last interaction.
func pullNews(pr shared.PullRequest, marks followMarks) pullUpdate {
	// not ported
	return pullUpdate{}
}
