package main

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// reviewThreadIDs extracts thread IDs in their original order.
func reviewThreadIDs(threads []shared.ReviewThread) []string {
	var ids []string
	for _, th := range threads {
		ids = append(ids, th.ID)
	}
	return ids
}

// reviewFixtureRange describes a review with an ancestor as its anchor.
func reviewFixtureRange() shared.ReviewRange {
	return shared.ReviewRange{Base: followSHA("a"), Head: followSHA("b"), Since: strp(followSHA("c")), SinceState: "ancestor"}
}

// reviewData creates a review with service or local Viewed marks.
func reviewData(viewed shared.ReviewFeaturesViewed, threads []shared.ReviewThread) *shared.PullReviewData {
	d := &shared.PullReviewData{Number: 7, NodeID: "7", Features: shared.GithubFeatures, Viewer: "mikel", Author: "ane", HeadSha: followSHA("h"), Viewed: map[string]shared.FileViewed{}, Threads: threads}
	d.Features.Viewed = viewed
	if viewed == "service" {
		d.Viewed["a.ts"] = "viewed"
	}
	return d
}

// TestReviewViewHelpers covers Review view helpers.
func TestReviewViewHelpers(t *testing.T) {
	t.Run("folds generated files away", func(t *testing.T) {
		for _, path := range []string{"package-lock.json", "web/yarn.lock", "go.sum", "dist/app.js", "src/api_pb2.py", "app.min.js", "__snapshots__/a.test.ts.snap"} {
			eq(t, path, isGenerated(path), true)
		}
		for _, path := range []string{"src/main.ts", "package.json", "docs/build.md", "distance.ts"} {
			eq(t, path, isGenerated(path), false)
		}
	})
	t.Run("finds the coding agents of Co-Authored-By trailers", func(t *testing.T) {
		eq(t, "agents", shared.CoAuthorAgents([]string{"Fix\n\nCo-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>", "More\n\nCo-authored-by: Copilot <175728472+Copilot@users.noreply.github.com>\nCo-authored-by: Ane <ane@example.com>", "Claude wrote no trailer here"}), []string{"Claude", "Copilot"})
		eq(t, "plain", len(shared.CoAuthorAgents([]string{"Plain\n\nCo-authored-by: Jon <jon@example.com>"})), 0)
	})
	t.Run("groups files: changed since the review, already reviewed, generated", func(t *testing.T) {
		all := []shared.FileChange{{Path: "src/b.ts", Status: "modified"}, {Path: "src/a.ts", Status: "modified"}, {Path: "package-lock.json", Status: "modified"}, {Path: "README.md", Status: "added"}}
		g := fileGroups(all, nil)
		eq(t, "changed", g.changed, []shared.FileChange{all[3], all[1], all[0]})
		eq(t, "reviewed", len(g.reviewed), 0)
		eq(t, "generated", g.generated, all[2:3])
		since := []shared.FileChange{{Path: "src/b.ts", Status: "modified", Additions: new(2)}}
		eq(t, "since", fileGroups(all, since), reviewFileGroups{since, []shared.FileChange{all[3], all[1]}, all[2:3]})
	})
	t.Run("puts threads on their lines, the rest aside", func(t *testing.T) {
		thread := func(id string) shared.ReviewThread {
			return shared.ReviewThread{ID: id, Path: "a.ts", Side: "RIGHT", Line: new(3), OriginalLine: new(3), CanResolve: true, CanReply: true, Comments: []shared.ReviewComment{{ID: 1, Author: "ane", Body: "x"}}}
		}
		threads := []shared.ReviewThread{thread("R3"), thread("L4"), thread("old"), thread("other")}
		threads[1].Side = "LEFT"
		threads[1].Line = new(4)
		threads[2].Outdated = true
		threads[2].Line = nil
		threads[3].Path = "b.ts"
		all := threadsOf(threads, "a.ts", true)
		eq(t, "keys", all.lineOrder, []string{"R:3", "L:4"})
		eq(t, "lines", slices.Sorted(maps.Keys(all.byLine)), []string{"L:4", "R:3"})
		eq(t, "old", reviewThreadIDs(all.elsewhere), []string{"old"})
		eq(t, "since", reviewThreadIDs(threadsOf(threads, "a.ts", false).elsewhere), []string{"L4", "old"})
		done := thread("done")
		done.Resolved = true
		eq(t, "counts", threadCounts(append(threads, done)), map[string]int{"a.ts": 3, "b.ts": 1})
	})
	t.Run("says how the pull request moved on since the review", func(t *testing.T) {
		r := reviewFixtureRange()
		r.SinceCommits = 2
		eq(t, "review", sinceBanner(r, "review", "yesterday", "main"), reviewBanner{"2 commits since your review yesterday.", "new"})
		r.OnlyMerges = true
		r.SinceCommits = 1
		eq(t, "merge", sinceBanner(r, "review", "", "main").text, "Only main was merged in since your review: the pull request’s own changes are the same.")
		r.OnlyMerges = false
		r.SinceCommits = 2
		r.SinceState = "same-changes"
		eq(t, "same", sinceBanner(r, "comment", "", "main").tone, "calm")
		r.SinceState = "rewritten"
		eq(t, "rewrite", strings.Contains(sinceBanner(r, "seen", "2 h ago", "main").text, "Rewritten since you last looked 2 h ago"), true)
	})
	t.Run("orders the conversation", func(t *testing.T) {
		data := shared.PullReviewData{Author: "ane", Body: "Desc", Reviews: []shared.ReviewSummary{{ID: "R1", Author: "jon", Verdict: "approved", SubmittedAt: "2026-11-02T09:00:00Z"}, {ID: "R2", Author: "jon", Verdict: "commented", SubmittedAt: "2026-11-02T09:30:00Z", Comments: 1}}, Comments: []shared.ConversationComment{{ID: 1, Author: "ane", Body: "hi", CreatedAt: "2026-11-01T10:00:00Z"}}, Timeline: []shared.TimelineEvent{{Kind: "ready", At: "2026-11-01T09:00:00Z", Actor: "ane"}}}
		var kinds []string
		for _, e := range conversation(data, "2026-11-01T08:00:00Z") {
			kinds = append(kinds, string(e.kind))
		}
		eq(t, "order", kinds, []string{"description", "event", "comment", "review"})
	})
}

// TestTheReviewAtItsHead covers The review at its head.
func TestTheReviewAtItsHead(t *testing.T) {
	t.Run("keeps Adar’s Viewed marks while their file stays the same, asking git once per commit", func(t *testing.T) {
		var asked []string
		changed := func(from string) map[string]bool {
			asked = append(asked, from)
			if from == followSHA("g") {
				return nil
			}
			return map[string]bool{"b.ts": true, "old/c.ts": true}
		}
		e, h := followSHA("e"), followSHA("h")
		r := settleReview(reviewData("adar", nil), h, map[string]string{"a.ts": h, "b.ts": e, "d.ts": e, "old/c.ts": e, "e.ts": followSHA("g")}, changed)
		slices.Sort(asked)
		eq(t, "asked", asked, []string{e, followSHA("g")})
		if r == nil {
			t.Error("missing local review")
		} else {
			eq(t, "viewed", r.Viewed, map[string]shared.FileViewed{"a.ts": "viewed", "b.ts": "changed", "d.ts": "viewed", "old/c.ts": "changed", "e.ts": "changed"})
		}
		service := settleReview(reviewData("service", nil), h, map[string]string{"b.ts": e}, changed)
		if service == nil {
			t.Fatal("missing service review")
		}
		eq(t, "service", service.Viewed, map[string]shared.FileViewed{"a.ts": "viewed"})
	})
	t.Run("shows a thread written on an earlier version as outdated once its file changed", func(t *testing.T) {
		thread := func(id, path string, sha *string) shared.ReviewThread {
			return shared.ReviewThread{ID: id, Path: path, Side: "RIGHT", Line: new(12), StartLine: new(10), OriginalLine: new(12), CanResolve: true, CanReply: true, WrittenOn: sha}
		}
		e, h, g := followSHA("e"), followSHA("h"), followSHA("g")
		threads := []shared.ReviewThread{thread("1", "a.ts", strp(h[:12])), thread("2", "a.ts", strp(e[:12])), thread("3", "b.ts", strp(e[:12])), thread("4", "c.ts", nil), thread("5", "d.ts", &g)}
		r := settleReview(reviewData("service", threads), h, nil, func(from string) map[string]bool {
			if from == g {
				return nil
			}
			return map[string]bool{"b.ts": true}
		})
		if r == nil {
			t.Error("missing settled review")
		} else {
			eq(t, "ids", reviewThreadIDs(r.Threads), []string{"1", "2", "3", "4", "5"})
			var old []bool
			var lines []*int
			for _, th := range r.Threads {
				old = append(old, th.Outdated)
				lines = append(lines, th.Line)
			}
			eq(t, "outdated", old, []bool{false, false, true, false, true})
			eq(t, "lines", lines, []*int{new(12), new(12), nil, new(12), nil})
		}
		same := reviewData("service", []shared.ReviewThread{thread("4", "c.ts", nil)})
		eq(t, "identity", settleReview(same, h, nil, func(string) map[string]bool { return nil }) == same, true)
	})
}

// TestReviewingAnAgentsWork covers Reviewing an agent’s work.
func TestReviewingAnAgentsWork(t *testing.T) {
	t.Run("says what changed since the last review", func(t *testing.T) {
		w := shared.WorkReviewRange{ReviewRange: reviewFixtureRange(), Branch: strp("claude/login"), BaseRef: strp("origin/main"), Tip: followSHA("b")}
		eq(t, "unchanged", workSinceBanner(w, 0, "2 hours ago", "main").text, "Nothing changed since your review 2 hours ago.")
		w.SinceCommits = 2
		w.Uncommitted = 3
		eq(t, "both", workSinceBanner(w, 4, "", "main"), reviewBanner{"4 files changed since your review in 2 commits and changes not committed.", "new"})
		w.SinceCommits = 0
		w.Uncommitted = 1
		eq(t, "uncommitted", workSinceBanner(w, 1, "", "main").text, "1 file changed since your review, not committed yet.")
		w.Uncommitted = 0
		w.SinceState = "rewritten"
		eq(t, "rewrite", workSinceBanner(w, 3, "", "main").tone, "new")
		w.SinceState = "missing"
		eq(t, "missing", strings.HasPrefix(workSinceBanner(w, 0, "yesterday", "main").text, "What you reviewed yesterday is no longer"), true)
	})
	t.Run("leaves out what the base branch brought in", func(t *testing.T) {
		since := []shared.FileChange{{Path: "a.ts", Status: "modified"}, {Path: "main-only.ts", Status: "modified"}, {Path: "b2.ts", OldPath: "b.ts", Status: "renamed"}}
		work := []shared.FileChange{{Path: "a.ts", Status: "modified"}, {Path: "b.ts", Status: "modified"}}
		var paths []string
		for _, f := range workSinceFiles(since, work) {
			paths = append(paths, f.Path)
		}
		eq(t, "paths", paths, []string{"a.ts", "b2.ts"})
	})
	t.Run("writes the notes as one message for the agent", func(t *testing.T) {
		var lines []string
		for i := range 10 {
			lines = append(lines, fmt.Sprintf("l%d", i))
		}
		eq(t, "quote", len(noteQuote(lines)), 9)
		notes := []shared.DraftComment{{Path: "src/z.ts", Side: "RIGHT", Line: 3, Body: "Rename this.", Quote: []string{"const x = 1"}}, {Path: "src/a.ts", Side: "RIGHT", Line: 12, StartLine: 10, Body: "Simpler:\n```suggestion\nreturn ok\n```", Quote: []string{"if (a) {", "  return ok", "}"}}, {Path: "src/a.ts", Side: "LEFT", Line: 4, Body: "Keep this check."}}
		want := strings.Join([]string{"I reviewed your work on claude/login (compared with main).",
			"",
			"Looks close.",
			"",
			"Please address these notes:",
			"",
			"1. src/a.ts, removed line 4 (numbered as before your changes):",
			"   Keep this check.",
			"",
			"2. src/a.ts, lines 10–12:",
			"   ```",
			"   if (a) {",
			"     return ok",
			"   }",
			"   ```",
			"   Simpler:",
			"   Replace those lines with:",
			"   ```",
			"   return ok",
			"   ```",
			"",
			"3. src/z.ts, line 3:",
			"   ```",
			"   const x = 1",
			"   ```",
			"   Rename this.",
			""}, "\n")
		eq(t, "notes", agentPrompt("claude/login", "origin/main", notes, "  Looks close. "), want)
		eq(t, "summary", agentPrompt("", "", nil, "All good, commit it."), "I reviewed your changes.\n\nAll good, commit it.\n")
	})
}
