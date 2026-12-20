package main

import (
	"strings"
	"testing"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// followSHA makes a full commit ID for the timeline.
func followSHA(c string) string { return strings.Repeat(c, 40) }

// followFixture starts an independent timeline with automatic following enabled.
func followFixture() (shared.PullRequest, followMarks) {
	a := &shared.PullActivity{Commits: []shared.PullActivityCommit{
		{SHA: followSHA("a"), At: "2026-11-01T08:00:00Z"}, {SHA: followSHA("b"), At: "2026-11-02T08:00:00Z"}, {SHA: followSHA("c"), At: "2026-11-03T07:00:00Z"}, {SHA: followSHA("d"), At: "2026-11-03T07:30:00Z"},
	}}
	return shared.PullRequest{Provider: "github", Number: 42, Title: "Workspaces", URL: "https://github.com/acme/widgets/pull/42", State: "open", Author: "ane", AuthorName: new("Ane"), HeadRef: "ane/workspaces", HeadSha: followSHA("d"), BaseRef: "main", CreatedAt: "2026-11-01T08:00:00Z", UpdatedAt: "2026-11-03T08:00:00Z", Additions: 1, Deletions: 1, CommitCount: 3, Checks: "passed", Review: "none", Mergeable: "clean", Activity: a}, followMarks{followParticipated: true}
}

// TestWhatChangedSinceTheUserLooked covers What changed since the user looked.
func TestWhatChangedSinceTheUserLooked(t *testing.T) {
	t.Run("counts the commits since their review", func(t *testing.T) {
		p, m := followFixture()
		p.Activity.ViewerReview = &shared.PullActivityReview{Commit: new(followSHA("b")), At: "2026-11-02T09:00:00Z", Verdict: "changes-requested"}
		n := pullNews(p, m)
		checkModel(t, n.relation, "following")
		checkModel(t, n.newCommits, new(2))
		checkModel(t, n.updated, true)
		checkModel(t, n.label, "2 commits since your review")
		checkModel(t, n.anchor, &newsAnchor{sha: followSHA("b"), at: "2026-11-02T09:00:00Z", how: "review"})
	})
	t.Run("takes the last commit before a comment, and leaves merges of the base branch out", func(t *testing.T) {
		p, m := followFixture()
		p.Activity.Commits[3].BaseMerge = true
		p.Activity.ViewerCommentAt = new("2026-11-02T10:00:00Z")
		n := pullNews(p, m)
		checkModel(t, n.newCommits, new(1))
		checkModel(t, n.label, "1 commit since your comment")
		p.Activity.ViewerCommentAt = new("2026-11-03T07:10:00Z")
		n = pullNews(p, m)
		checkModel(t, n.newCommits, new(0))
		checkModel(t, n.baseMerged, true)
		checkModel(t, n.updated, false)
		checkModel(t, n.label, "main merged in since your comment")
	})
	t.Run("says when the branch was rewritten, and who spoke since", func(t *testing.T) {
		p, m := followFixture()
		p.Activity.ViewerReview = &shared.PullActivityReview{Commit: new(followSHA("e")), At: "2026-11-02T09:00:00Z", Verdict: "approved"}
		n := pullNews(p, m)
		checkModel(t, n.rewritten, true)
		checkModel(t, n.updated, true)
		checkModel(t, n.label, "Rewritten since your review")
		p.Activity.ViewerReview = &shared.PullActivityReview{Commit: new(followSHA("c")), At: "2026-11-03T07:05:00Z", Verdict: "commented"}
		p.Activity.Others = []shared.PullActivityOther{{Who: "ane", At: "2026-11-03T08:00:00Z", Kind: "comment"}}
		n = pullNews(p, m)
		checkModel(t, n.newCommits, new(1))
		checkModel(t, n.label, "ane replied · 1 commit")
		if n.talk == nil || n.talk.who != "ane" || n.talk.count != 1 {
			t.Errorf("talk = %+v", n.talk)
		}
	})
	t.Run("looking in Adar counts, and newer looks win", func(t *testing.T) {
		p, m := followFixture()
		p.Activity.ViewerReview = &shared.PullActivityReview{Commit: new(followSHA("a")), At: "2026-11-01T09:00:00Z", Verdict: "approved"}
		m.seen = &shared.PullSeen{Head: followSHA("c"), At: "2026-11-03T07:20:00Z"}
		n := pullNews(p, m)
		if n.anchor == nil || n.anchor.how != "seen" || n.anchor.sha != followSHA("c") {
			t.Errorf("anchor = %+v", n.anchor)
		}
		checkModel(t, n.newCommits, new(1))
		checkModel(t, n.label, "1 commit since you looked")
		p.Activity.ViewerReview = nil
		m.followed = true
		m.seen = &shared.PullSeen{Head: followSHA("d"), At: "2026-11-03T08:00:00Z"}
		n = pullNews(p, m)
		checkModel(t, n.updated, false)
		checkModel(t, n.label, "")
	})
	t.Run("follows only what the user took part in or followed, and never after they stop", func(t *testing.T) {
		p, m := followFixture()
		checkModel(t, pullNews(p, m).relation, "")
		m.followed = true
		checkModel(t, pullNews(p, m).relation, "following")
		m.followed = false
		p.Activity.ViewerCommentAt = new("2026-11-02T10:00:00Z")
		m.unfollowed = true
		checkModel(t, pullNews(p, m).relation, "")
		checkModel(t, pullNews(p, followMarks{}).relation, "")
		m.unfollowed = false
		checkModel(t, isFollowing(p, m), true)
		p.State = "merged"
		checkModel(t, pullNews(p, m).relation, "")
	})
	t.Run("waiting for the first review: no dot; theirs: the reviews and comments of others", func(t *testing.T) {
		p, m := followFixture()
		p.ReviewRequested = true
		p.Activity.Others = []shared.PullActivityOther{{Who: "jon", At: "2026-11-03T08:00:00Z", Kind: "comment"}}
		n := pullNews(p, m)
		checkModel(t, n.relation, "requested")
		checkModel(t, n.updated, false)
		checkModel(t, n.label, "")
		p.ReviewRequested = false
		p.ViewerIsAuthor = true
		p.Activity.Others = []shared.PullActivityOther{{Who: "ane", At: "2026-11-03T08:00:00Z", Kind: "review", Verdict: "changes-requested"}}
		n = pullNews(p, m)
		checkModel(t, n.relation, "yours")
		checkModel(t, n.updated, true)
		checkModel(t, n.label, "ane requested changes")
		p.Activity.Others = []shared.PullActivityOther{{Who: "ane", At: "2026-11-03T07:00:00Z", Kind: "comment"}}
		checkModel(t, pullNews(p, m).updated, false)
	})
	t.Run("elsewhere (no activity from the service): the head moved since Adar showed it", func(t *testing.T) {
		p, m := followFixture()
		p.Provider = "gitlab"
		p.Activity = nil
		m.followed = true
		m.seen = &shared.PullSeen{Head: followSHA("c"), At: "2026-11-03T07:00:00Z"}
		n := pullNews(p, m)
		checkModel(t, n.updated, true)
		checkModel(t, n.label, "Changed since you looked")
		m.seen.Head = followSHA("d")
		checkModel(t, pullNews(p, m).updated, false)
	})
	t.Run("keys and marks", func(t *testing.T) {
		const key = "github.com/acme/widgets#42"
		checkModel(t, pullKey(shared.RepoPullRequests{Host: "github.com", Owner: "acme", Name: "widgets"}, 42), key)
		seen := shared.PullSeen{Head: followSHA("d"), At: "x"}
		s := shared.AppSettings{PullsSeen: map[string]shared.PullSeen{key: seen}, PullsFollowed: []string{key}}
		checkModel(t, marksOf(s, key), followMarks{seen: &seen, followed: true})
	})
}
