package main

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

const inboxNow int64 = 1800000000000

// inboxPull supplies a request with deterministic dates.
func inboxPull(n int) shared.PullRequest {
	p, _ := followFixture()
	p.Activity = nil
	p.Number = n
	p.Title = fmt.Sprintf("PR %d", n)
	p.URL = fmt.Sprintf("https://github.com/acme/widgets/pull/%d", n)
	p.HeadRef = fmt.Sprintf("feat/%d", n)
	p.UpdatedAt = fmt.Sprintf("2026-11-0%dT08:00:00Z", n%3+1)
	p.CommitCount = 2
	p.CheckRuns = []shared.PullCheck{{Name: "test", State: "passed"}}
	return p
}

// inboxActivity places the viewer's review on one of two commits.
func inboxActivity(c, at string, verdict shared.ReviewVerdict) *shared.PullActivity {
	return &shared.PullActivity{ViewerReview: &shared.PullActivityReview{Commit: strp(followSHA(c)), At: at, Verdict: verdict}, Commits: []shared.PullActivityCommit{{SHA: followSHA("c"), At: "2026-11-02T08:00:00Z"}, {SHA: followSHA("d"), At: "2026-11-03T08:00:00Z"}}}
}

// inboxFixture includes requests for each section and two unrelated requests.
func inboxFixture() inboxSource {
	p := make([]shared.PullRequest, 8)
	for i := range p {
		p[i] = inboxPull(i + 1)
	}
	p[0].ReviewRequested = true
	p[1].Activity = inboxActivity("c", "2026-11-02T09:00:00Z", "changes-requested")
	p[2].Activity = inboxActivity("d", "2026-11-03T09:00:00Z", "approved")
	p[3].ViewerIsAuthor = true
	p[3].Review = "approved"
	p[4].ViewerIsAuthor = true
	p[4].Checks = "failed"
	p[4].CheckRuns = []shared.PullCheck{{Name: "test (ubuntu)", State: "failed"}}
	p[6].State = "merged"
	p[6].ViewerIsAuthor = true
	p[6].ClosedAt = strp(time.UnixMilli(inboxNow - 3600000).UTC().Format(time.RFC3339))
	p[7].State = "closed"
	return inboxSource{"/a", "widgets", pullData(p...)}
}

// inboxNumbers extracts the request numbers in display order.
func inboxNumbers(rows []inboxRow) []int {
	var out []int
	for _, r := range rows {
		out = append(out, r.pr.Number)
	}
	return out
}

// TestTheInbox covers The inbox.
func TestTheInbox(t *testing.T) {
	t.Run("sorts pull requests into waiting, following and yours, changed ones first", func(t *testing.T) {
		source := inboxFixture()
		wt := source
		wt.repo = "/a-wt"
		box := buildInbox([]inboxSource{source, wt}, shared.AppSettings{FollowParticipated: true}, inboxNow)
		eq(t, "requested", inboxNumbers(box.requested), []int{1})
		eq(t, "following", inboxNumbers(box.following), []int{2, 3})
		if len(box.following) == 0 || box.following[0].news.label != "1 commit since your review" {
			t.Error("missing review update")
		}
		mine := inboxNumbers(box.yours)
		slices.Sort(mine)
		eq(t, "mine", mine, []int{4, 5})
		eq(t, "merged", inboxNumbers(box.merged), []int{7})
		eq(t, "others", box.others, 1)
		eq(t, "badge", needsYou(box), 2)
	})
	t.Run("says the one thing to know, and the next step", func(t *testing.T) {
		box := buildInbox([]inboxSource{inboxFixture()}, shared.AppSettings{FollowParticipated: true}, inboxNow)
		mine := map[int]inboxRow{}
		for _, r := range box.yours {
			mine[r.pr.Number] = r
		}
		eq(t, "approved", rowPill(mine[4]), inboxPill{"Approved · ready to merge", "ok"})
		eq(t, "merge", rowAction(mine[4], true), "merge")
		eq(t, "open", rowAction(mine[4], false), "open")
		eq(t, "failed", rowPill(mine[5]), inboxPill{"test (ubuntu) failed", "bad"})
		if len(box.requested) < 1 || len(box.following) < 2 {
			t.Fatal("missing inbox rows")
		}
		eq(t, "request", rowPill(box.requested[0]), inboxPill{"New · 2 commits", "mut"})
		eq(t, "following", rowPill(box.following[1]), inboxPill{"You approved · nothing new", "mut"})
		eq(t, "review", rowAction(box.following[1], true), "review")
	})
}

// TestPullRequestNotifications covers Pull request notifications.
func TestPullRequestNotifications(t *testing.T) {
	t.Run("says nothing on the first look, then what changed", func(t *testing.T) {
		var tracker pullNoticeTracker
		s := shared.DefaultSettings
		one, two, four := inboxPull(1), inboxPull(2), inboxPull(4)
		four.ViewerIsAuthor = true
		two.Activity = inboxActivity("c", "2026-11-02T09:00:00Z", "commented")
		two.Activity.Commits = two.Activity.Commits[:1]
		two.HeadSha = followSHA("c")
		before := pullData(one, two, four)
		eq(t, "first", len(tracker.noticesFor("/a", "widgets", before, true, s)), 0)
		eq(t, "same", len(tracker.noticesFor("/a", "widgets", before, false, s)), 0)
		one.ReviewRequested = true
		two.Activity = inboxActivity("c", "2026-11-02T09:00:00Z", "commented")
		two.HeadSha = followSHA("d")
		four.Checks = "failed"
		four.CheckRuns = []shared.PullCheck{{Name: "lint", State: "failed"}}
		after := pullData(one, two, four)
		found := tracker.noticesFor("/a", "widgets", after, false, s)
		var titles []string
		for _, n := range found {
			titles = append(titles, n.notice.Title)
			eq(t, "open", string(n.notice.Open), "review")
		}
		eq(t, "titles", titles, []string{"#1 · review requested", "#2 · 1 commit since your review", "#4 · lint failed"})
		if len(found) < 2 || found[1].notice.Subtitle != "widgets · PR 2" {
			t.Error("missing PR 2 subtitle")
		}
		tracker.resetNotices()
		tracker.noticesFor("/a", "widgets", before, true, s)
		s.NotifyReviewRequests = false
		s.NotifyFollowedPulls = false
		s.NotifyOwnPulls = false
		eq(t, "disabled", len(tracker.noticesFor("/a", "widgets", after, false, s)), 0)
	})
	t.Run("makes one of more than three", func(t *testing.T) {
		var list []pendingPullNotice
		for i := 1; i <= 4; i++ {
			list = append(list, pendingPullNotice{"/a", shared.PullNotice{Number: i, Title: fmt.Sprintf("#%d · x", i), Subtitle: fmt.Sprintf("widgets · PR %d", i), Open: "review"}})
		}
		eq(t, "three", len(bundlePullNotices(list[:3])), 3)
		eq(t, "four", bundlePullNotices(list), []pendingPullNotice{{"/a", shared.PullNotice{Number: 1, Title: "4 pull requests changed", Subtitle: "Pull requests you follow, and yours", Body: "widgets #1, widgets #2, widgets #3 and 1 more", Open: "inbox"}}})
	})
}
