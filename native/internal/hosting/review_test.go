package hosting

// Reviewing pull requests in Adar: what GitHub's answers become, what the UI may ask for, the review's calls against
// a fake GitHub (the token only goes to its API), and PreparePullReview against real repositories ("github.com"
// rewritten to a bare repository on disk with url.<path>.insteadOf).

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

const reviewAnswer = `{"viewer":{"login":"mikel"},"repository":{"pullRequest":{"id":"PR_42","number":42,"title":"Workspaces","body":"A dashboard per tab group","headRefOid":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb","baseRefOid":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","author":{"login":"ane"},"files":{"nodes":[{"path":"src/a.ts","viewerViewedState":"VIEWED"},{"path":"src/b.ts","viewerViewedState":"DISMISSED"},{"path":"README.md","viewerViewedState":"UNVIEWED"},{"path":"../etc/passwd","viewerViewedState":"VIEWED"}]},"reviewThreads":{"nodes":[{"id":"T1","path":"src/a.ts","line":12,"startLine":10,"originalLine":9,"diffSide":"RIGHT","isResolved":false,"isOutdated":false,"viewerCanResolve":true,"viewerCanUnresolve":false,"viewerCanReply":true,"comments":{"nodes":[{"databaseId":101,"author":{"login":"mikel"},"body":"Ask git once","createdAt":"2026-11-02T10:00:00Z","viewerDidAuthor":true,"state":"SUBMITTED"},{"databaseId":102,"author":{"login":"ane"},"body":"Done in 3f2a91c","createdAt":"2026-11-03T08:00:00Z","viewerDidAuthor":false,"state":"SUBMITTED"}]}},{"id":"T2","path":"src/b.ts","line":null,"originalLine":4,"diffSide":"LEFT","isResolved":true,"isOutdated":true,"viewerCanResolve":false,"viewerCanUnresolve":true,"comments":{"nodes":[{"databaseId":103,"author":{"login":"jon"},"body":"Old","createdAt":"2026-11-01T08:00:00Z","state":"SUBMITTED"}]}},{"id":"T3","path":"src/a.ts","line":3,"diffSide":"RIGHT","comments":{"nodes":[{"databaseId":104,"author":{"login":"mikel"},"body":"draft","state":"PENDING"}]}}]},"reviews":{"nodes":[{"id":"R1","author":{"login":"jon"},"state":"APPROVED","body":"","submittedAt":"2026-11-02T09:00:00Z","commit":{"oid":"cccccccccccccccccccccccccccccccccccccccc"},"comments":{"totalCount":0}},{"id":"R2","author":{"login":"mikel"},"state":"CHANGES_REQUESTED","body":"Two things","submittedAt":"2026-11-02T10:00:00Z","commit":{"oid":"cccccccccccccccccccccccccccccccccccccccc"},"comments":{"totalCount":1}},{"id":"R3","author":{"login":"jon"},"state":"COMMENTED","body":"nit","submittedAt":"2026-11-02T11:00:00Z","commit":{"oid":"cccccccccccccccccccccccccccccccccccccccc"},"comments":{"totalCount":1}},{"id":"R4","author":{"login":"mikel"},"state":"PENDING","body":"","commit":{"oid":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"}}]},"reviewRequests":{"nodes":[{"requestedReviewer":{"__typename":"User","login":"mikel"}},{"requestedReviewer":{"__typename":"Team","name":"web"}}]},"comments":{"nodes":[{"databaseId":201,"author":{"login":"ane"},"body":"Ready again","createdAt":"2026-11-03T08:05:00Z","viewerDidAuthor":false}]},"timelineItems":{"nodes":[{"__typename":"PullRequestCommit","commit":{"oid":"cccccccccccccccccccccccccccccccccccccccc","messageHeadline":"First","committedDate":"2026-11-01T08:00:00Z","author":{"name":"Ane","user":{"login":"ane"}}}},{"__typename":"PullRequestCommit","commit":{"oid":"dddddddddddddddddddddddddddddddddddddddd","messageHeadline":"Second","committedDate":"2026-11-03T07:00:00Z","author":{"name":"Ane","user":{"login":"ane"}}}},{"__typename":"PullRequestCommit","commit":{"oid":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb","messageHeadline":"Third","committedDate":"2026-11-03T07:30:00Z","author":{"name":"Ane","user":{"login":"ane"}}}},{"__typename":"HeadRefForcePushedEvent","createdAt":"2026-11-03T07:40:00Z","actor":{"login":"ane"},"beforeCommit":{"oid":"dddddddddddddddddddddddddddddddddddddddd"},"afterCommit":{"oid":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"}},{"__typename":"ReviewRequestedEvent","createdAt":"2026-11-03T08:00:00Z","actor":{"login":"ane"},"requestedReviewer":{"__typename":"User","login":"mikel"}},{"__typename":"PullRequestCommit","commit":{"oid":"not-a-sha"}}]}}}}`

func TestWhatGithubSaysAboutAReview(t *testing.T) {
	t.Run("maps threads, reviews, reviewers, the conversation and the timeline", func(t *testing.T) {
		r, ok := shared.ReviewFromQuery(json.RawMessage(reviewAnswer))
		if !ok {
			t.Fatal("no review")
		}
		if r.NodeID != "PR_42" {
			t.Errorf("node %q", r.NodeID)
		}
		same(t, r.Viewed, `{"src/a.ts":"viewed","src/b.ts":"changed","README.md":"unviewed"}`)
		same(t, pick(r.Threads, func(th shared.ReviewThread) []any {
			return []any{th.ID, th.Side, th.Line, th.StartLine, th.Outdated, th.Resolved, th.CanResolve, len(th.Comments)}
		}), `[["T1","RIGHT",12,10,false,false,true,2],["T2","LEFT",null,null,true,true,true,1]]`)
		same(t, r.PendingOnService, `{"id":"R4","comments":1}`)
		same(t, pick(r.Reviews, func(x shared.ReviewSummary) []any { return []any{x.ID, x.Verdict} }), `[["R1","approved"],["R2","changes-requested"],["R3","commented"]]`)
		// A comment does not undo Jon's approval; asked again, Mikel is "requested".
		same(t, r.Reviewers, `[{"login":"jon","verdict":"approved"},{"login":"mikel","verdict":"requested"},{"login":"web","verdict":"requested"}]`)
		same(t, r.Comments, `[{"id":201,"author":"ane","body":"Ready again","createdAt":"2026-11-03T08:05:00Z","viewerDidAuthor":false}]`)
		// Commits made close together read as one push; days apart, as two.
		same(t, pick(r.Timeline, func(e shared.TimelineEvent) []any { return []any{e.Kind} }), `[["commits"],["commits"],["force-push"],["review-requested"]]`)
		if len(r.Timeline) == 4 {
			like(t, r.Timeline[0], `{"kind":"commits","author":"ane","commits":[{"subject":"First"}]}`)
			like(t, r.Timeline[1], `{"kind":"commits","author":"ane","at":"2026-11-03T07:30:00Z","commits":[{"subject":"Second"},{"subject":"Third"}]}`)
		}
		if _, ok := shared.ReviewFromQuery(json.RawMessage(`{"repository":{"pullRequest":null}}`)); ok {
			t.Error("a review without a pull request")
		}
	})

	t.Run("tells the base branch merged in from other merges", func(t *testing.T) {
		for _, c := range []struct {
			subject string
			want    bool
		}{
			{"Merge branch 'main' into feat/x", true},
			{"Merge remote-tracking branch 'origin/main' into feat/x", true},
			{"Merge branch 'main' of github.com:acme/widgets into feat/x", true},
			{"Merge branch 'feat/y' into feat/x", false},
			{"Merge branch 'maintenance'", false},
		} {
			if got := shared.IsBaseMerge(c.subject, "main"); got != c.want {
				t.Errorf("IsBaseMerge(%q) = %v", c.subject, got)
			}
		}
	})

	t.Run("reads the signed-in user’s part from the list", func(t *testing.T) {
		a := shared.ActivityOf(json.RawMessage(`{"viewerLatestReview":{"state":"CHANGES_REQUESTED","submittedAt":"2026-11-02T10:00:00Z","commit":{"oid":"cccccccccccccccccccccccccccccccccccccccc"}},"recent":{"totalCount":3,"nodes":[{"commit":{"oid":"cccccccccccccccccccccccccccccccccccccccc","committedDate":"2026-11-01T08:00:00Z","messageHeadline":"First","parents":{"totalCount":1}}},{"commit":{"oid":"dddddddddddddddddddddddddddddddddddddddd","committedDate":"2026-11-03T07:00:00Z","messageHeadline":"Merge branch 'main' into feat/x","parents":{"totalCount":2}}},{"commit":{"oid":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb","committedDate":"2026-11-03T07:30:00Z","messageHeadline":"Count only visible tabs","parents":{"totalCount":1}}}]},"talk":{"nodes":[{"author":{"login":"Mikel"},"createdAt":"2026-11-02T10:05:00Z"},{"author":{"login":"ane"},"createdAt":"2026-11-03T08:00:00Z"}]},"said":{"nodes":[{"author":{"login":"jon"},"state":"APPROVED","submittedAt":"2026-11-02T09:00:00Z"},{"author":{"login":"mikel"},"state":"COMMENTED","submittedAt":"2026-11-02T10:00:00Z"}]}}`), "mikel", "main")
		same(t, a.ViewerReview, `{"commit":"`+sha40("c")+`","at":"2026-11-02T10:00:00Z","verdict":"changes-requested"}`)
		if deref(a.ViewerCommentAt) != "2026-11-02T10:05:00Z" {
			t.Errorf("comment at %v", deref(a.ViewerCommentAt))
		}
		same(t, pick(a.Commits, func(c shared.PullActivityCommit) []any { return []any{c.BaseMerge} }), `[[false],[true],[false]]`)
		if a.MoreCommits {
			t.Error("more commits")
		}
		same(t, a.Others, `[{"who":"jon","at":"2026-11-02T09:00:00Z","kind":"review","verdict":"approved"},{"who":"ane","at":"2026-11-03T08:00:00Z","kind":"comment"}]`)
		// The list query carries it for open pull requests only.
		list, ok := shared.PullsFromQuery(json.RawMessage(`{"viewer":{"login":"mikel"},"repository":{"url":"https://github.com/acme/widgets","open":{"nodes":[{"number":1,"url":"https://github.com/acme/widgets/pull/1","state":"OPEN","headRefName":"feat/x","baseRefName":"main","viewerLatestReview":{"state":"CHANGES_REQUESTED","submittedAt":"2026-11-02T10:00:00Z","commit":{"oid":"cccccccccccccccccccccccccccccccccccccccc"}},"recent":{"totalCount":3,"nodes":[{"commit":{"oid":"cccccccccccccccccccccccccccccccccccccccc","committedDate":"2026-11-01T08:00:00Z","messageHeadline":"First","parents":{"totalCount":1}}},{"commit":{"oid":"dddddddddddddddddddddddddddddddddddddddd","committedDate":"2026-11-03T07:00:00Z","messageHeadline":"Merge branch 'main' into feat/x","parents":{"totalCount":2}}},{"commit":{"oid":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb","committedDate":"2026-11-03T07:30:00Z","messageHeadline":"Count only visible tabs","parents":{"totalCount":1}}}]},"talk":{"nodes":[{"author":{"login":"Mikel"},"createdAt":"2026-11-02T10:05:00Z"},{"author":{"login":"ane"},"createdAt":"2026-11-03T08:00:00Z"}]},"said":{"nodes":[{"author":{"login":"jon"},"state":"APPROVED","submittedAt":"2026-11-02T09:00:00Z"},{"author":{"login":"mikel"},"state":"COMMENTED","submittedAt":"2026-11-02T10:00:00Z"}]}}]},"done":{"nodes":[{"number":2,"url":"https://github.com/acme/widgets/pull/2","state":"MERGED","headRefName":"feat/y","baseRefName":"main"}]}}}`), shared.PullsAt{Owner: "acme", Name: "widgets", Remote: "origin"})
		if !ok || len(list.Pulls) != 2 {
			t.Fatalf("list %+v", list)
		}
		if act := list.Pulls[0].Activity; act == nil || act.ViewerReview == nil || act.ViewerReview.Verdict != shared.ReviewVerdictChangesRequested {
			t.Errorf("activity %+v", act)
		}
		if list.Pulls[1].Activity != nil {
			t.Errorf("closed pull request with activity %+v", list.Pulls[1].Activity)
		}
	})
}

func TestWhatTheUIMayAskFor(t *testing.T) {
	t.Run("takes well-formed actions only", func(t *testing.T) {
		action, ok := shared.ParseReviewAction(json.RawMessage(`{"kind":"comment","commit":"` + sha40("B") + `","comment":{"path":"src/a.ts","side":"RIGHT","line":12,"body":"Why?","startLine":10}}`))
		if !ok {
			t.Error("refused a comment")
		}
		same(t, action, `{"kind":"comment","commit":"`+sha40("b")+`","comment":{"path":"src/a.ts","side":"RIGHT","line":12,"startLine":10,"body":"Why?"},"body":"","resolved":false,"viewed":false}`)
		for _, good := range []string{`{"kind":"submit","commit":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb","event":"approve","body":"","comments":[]}`, `{"kind":"reply","threadId":"PRRT_1","commentId":101,"body":"ok"}`, `{"kind":"reply","threadId":"dddddddddddddddddddddddddddddddddddddddd","commentId":101,"body":"ok"}`, `{"kind":"resolve","threadId":"PRRT_kwDOAbc-12","resolved":true}`} {
			if _, ok := shared.ParseReviewAction(json.RawMessage(good)); !ok {
				t.Errorf("refused %s", good)
			}
		}
		// Asking for changes needs something said.
		for _, bad := range []string{`null`,
			`{"kind":"comment","commit":"HEAD","comment":{"path":"src/a.ts","side":"RIGHT","line":12,"body":"Why?"}}`,
			`{"kind":"comment","commit":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb","comment":{"path":"../x","side":"RIGHT","line":12,"body":"Why?"}}`,
			`{"kind":"comment","commit":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb","comment":{"path":"/etc/passwd","side":"RIGHT","line":12,"body":"Why?"}}`,
			`{"kind":"comment","commit":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb","comment":{"path":"src/a.ts","side":"MIDDLE","line":12,"body":"Why?"}}`,
			`{"kind":"comment","commit":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb","comment":{"path":"src/a.ts","side":"RIGHT","line":0,"body":"Why?"}}`,
			`{"kind":"comment","commit":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb","comment":{"path":"src/a.ts","side":"RIGHT","line":12,"body":"Why?","startLine":20}}`,
			`{"kind":"comment","commit":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb","comment":{"path":"src/a.ts","side":"RIGHT","line":12,"body":"   "}}`,
			`{"kind":"reply","threadId":"T1","commentId":-1,"body":"x"}`,
			`{"kind":"reply","commentId":101,"body":"x"}`,
			`{"kind":"reply","threadId":"../x","commentId":101,"body":"x"}`,
			`{"kind":"resolve","threadId":"a b","resolved":true}`,
			`{"kind":"viewed","path":"a","viewed":"yes"}`,
			`{"kind":"submit","commit":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb","event":"request-changes","body":" ","comments":[]}`,
			`{"kind":"submit","commit":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb","event":"approve","body":"","comments":[{"path":"src/a.ts","side":"RIGHT","line":-2,"body":"Why?"}]}`,
			`{"kind":"delete-everything"}`} {
			if a, ok := shared.ParseReviewAction(json.RawMessage(bad)); ok {
				t.Errorf("took %s as %+v", bad, a)
			}
		}
	})

	t.Run("cleans notifications", func(t *testing.T) {
		n, ok := shared.ParsePullNotice(mustJSON(t, obj("number", 42, "title", "#42 · 2 new commits", "subtitle", "booking-web\n· Workspaces", "body", strings.Repeat("x", 500), "open", "review")))
		if !ok {
			t.Fatal("refused")
		}
		same(t, n, `{"number":42,"title":"#42 · 2 new commits","subtitle":"booking-web · Workspaces","body":"`+strings.Repeat("x", 300)+`","open":"review"}`)
		if n, ok := shared.ParsePullNotice(json.RawMessage(`{"number":42,"title":"x","open":"shell"}`)); ok {
			t.Errorf("took %+v", n)
		}
	})

	t.Run("reads git range-diff", func(t *testing.T) {
		sameOut := "1:  6a3ad8e = 1:  1b8a3c9 First\n2:  0d8f1e2 = 2:  9c1e2aa Second\n"
		changed := "1:  6a3ad8e = 1:  1b8a3c9 First\n2:  0d8f1e2 ! 2:  9c1e2aa Second\n-:  ------- > 3:  77aa001 Third\n"
		if !shared.RangeDiffSame(sameOut) || shared.RangeDiffSame(changed) || shared.RangeDiffSame("") {
			t.Error("RangeDiffSame")
		}
		if got := shared.RangeDiffChanged(changed); got != 2 {
			t.Errorf("RangeDiffChanged = %d", got)
		}
	})
}

// reviewSetup is a service against a fake GitHub that answers its sign-in, and answer for the rest (ok false: 404).
func reviewSetup(t *testing.T, answer func(c call) (any, bool)) (*harness, *[]any) {
	t.Helper()
	var notices []any
	h := setup(t, map[string]route{"GET " + GH + "/user": ok(obj("login", "mikel"))}, func(d *Deps) {
		d.Notify = func(repo string, notice shared.PullNotice) {
			notices = append(notices, obj("repo", repo, "notice", notice))
		}
	})
	h.http.fallback = func(c call) (reply, bool) {
		json, ok := answer(c)
		return reply{json: json}, ok
	}
	return h, &notices
}

// query is the GraphQL query a call asked, "" for none.
func query(c call) string {
	b, _ := c.Body.(map[string]any)
	q, _ := b["query"].(string)
	return q
}

var operationName = regexp.MustCompile(`mutation (\w+)|query (\w+)`)

// operations are the GraphQL operations the calls asked, by name.
func operations(calls []call) []string {
	names := []string{}
	for _, c := range calls {
		m := operationName.FindStringSubmatch(query(c))
		switch {
		case m == nil:
			names = append(names, "")
		case m[1] != "":
			names = append(names, m[1])
		default:
			names = append(names, m[2])
		}
	}
	return names
}

func TestReviewingOnGithub(t *testing.T) {
	t.Run("reads the review, posts comments, replies, resolves, marks viewed and submits", func(t *testing.T) {
		pendingReview := ""
		h, notices := reviewSetup(t, func(c call) (any, bool) {
			q := query(c)
			switch {
			case strings.Contains(q, "AdarReview("):
				return obj("data", json.RawMessage(reviewAnswer)), true
			case strings.Contains(q, "AdarPending"):
				nodes := []any{}
				if pendingReview != "" {
					nodes = append(nodes, obj("id", pendingReview))
				}
				return obj("data", obj("repository", obj("pullRequest", obj("id", "PR_42", "reviews", obj("nodes", nodes))))), true
			case strings.Contains(q, "mutation"):
				return obj("data", obj("ok", true)), true
			case c.Method == "POST" && strings.HasPrefix(c.URL, GH+"/repos/acme/widgets/"):
				return obj("id", 1), true
			}
			return nil, false
		})
		repo := githubRepo(t, "git@github.com:acme/widgets.git")

		_, err := h.s.PullReview(repo, 42)
		fails(t, err, "off for this repository")
		_, err = h.s.ConnectGithub(shared.GithubAuthMethodToken, TOKEN, nil)
		must(t, err)
		h.http.reset()

		review, err := h.s.PullReview(repo, 42)
		must(t, err)
		if len(review.Threads) != 2 {
			t.Errorf("%d threads", len(review.Threads))
		}
		if calls := h.http.all(); len(calls) > 0 {
			same(t, calls[0].Body.(map[string]any)["variables"], `{"owner":"acme","name":"widgets","number":42}`)
		}

		draft := shared.DraftComment{Path: "src/a.ts", Side: shared.DiffSideRight, Line: 12, Body: "Why?"}
		ranged := draft
		ranged.StartLine = 10
		act := func(a shared.ReviewAction) {
			t.Helper()
			must(t, h.s.PullReviewAction(repo, 42, a))
		}
		act(shared.ReviewAction{Kind: shared.ReviewActionKindComment, Commit: sha40("b"), Comment: &ranged})
		like(t, h.http.last(), `{"method":"POST","url":"https://api.github.com/repos/acme/widgets/pulls/42/comments","body":{"body":"Why?","commit_id":"`+sha40("b")+`","path":"src/a.ts","line":12,"side":"RIGHT","start_line":10,"start_side":"RIGHT"}}`)
		act(shared.ReviewAction{Kind: shared.ReviewActionKindReply, ThreadID: "T1", CommentID: 102, Body: "Thanks"})
		like(t, h.http.last(), `{"url":"https://api.github.com/repos/acme/widgets/pulls/42/comments/102/replies"}`)
		act(shared.ReviewAction{Kind: shared.ReviewActionKindConversation, Body: "Looks good"})
		like(t, h.http.last(), `{"url":"https://api.github.com/repos/acme/widgets/issues/42/comments"}`)
		act(shared.ReviewAction{Kind: shared.ReviewActionKindResolve, ThreadID: "T1", Resolved: true})
		like(t, h.http.last(), `{"body":{"variables":{"input":{"threadId":"T1"}}}}`)
		if !strings.Contains(query(h.http.last()), "resolveReviewThread") {
			t.Errorf("query %q", query(h.http.last()))
		}
		act(shared.ReviewAction{Kind: shared.ReviewActionKindViewed, Path: "src/a.ts", Viewed: false})
		if !strings.Contains(query(h.http.last()), "unmarkFileAsViewed") {
			t.Errorf("query %q", query(h.http.last()))
		}
		like(t, h.http.last(), `{"body":{"variables":{"input":{"pullRequestId":"PR_42","path":"src/a.ts"}}}}`)

		// No review started on the website: one review with its comments.
		h.http.reset()
		second := draft
		second.Line = 20
		act(shared.ReviewAction{Kind: shared.ReviewActionKindSubmit, Commit: sha40("b"), Event: shared.ReviewEventRequestChanges, Body: "Two things", Comments: []shared.DraftComment{draft, second}})
		calls := h.http.all()
		same(t, operations(calls), `["AdarPending","AdarAddReview"]`)
		if len(calls) == 2 {
			same(t, calls[1].Body.(map[string]any)["variables"], `{"input":{"pullRequestId":"PR_42","commitOID":"`+sha40("b")+`","event":"REQUEST_CHANGES","body":"Two things","threads":[{"path":"src/a.ts","line":12,"side":"RIGHT","body":"Why?"},{"path":"src/a.ts","line":20,"side":"RIGHT","body":"Why?"}]}}`)
		}
		// One started there: Adar's comments join it, then it is submitted.
		pendingReview = "R4"
		h.http.reset()
		act(shared.ReviewAction{Kind: shared.ReviewActionKindSubmit, Commit: sha40("b"), Event: shared.ReviewEventApprove, Comments: []shared.DraftComment{draft}})
		calls = h.http.all()
		same(t, operations(calls), `["AdarPending","AdarAddThread","AdarSubmitReview"]`)
		if len(calls) == 3 {
			same(t, calls[2].Body.(map[string]any)["variables"], `{"input":{"pullRequestReviewId":"R4","event":"APPROVE"}}`)
		}

		// Nothing is sent for a malformed action; the token only ever went to GitHub's API.
		h.http.reset()
		bad := draft
		bad.Path = "../../x"
		fails(t, h.s.PullReviewAction(repo, 42, shared.ReviewAction{Kind: shared.ReviewActionKindComment, Commit: sha40("b"), Comment: &bad}), "Invalid review action")
		if calls := h.http.all(); len(calls) != 0 {
			t.Errorf("asked %+v", calls)
		}

		notice := shared.PullNotice{Number: 42, Title: "#42 · 2 new commits", Subtitle: "widgets", Body: "Ane pushed", Open: shared.PullNoticeOpenReview}
		must(t, h.s.NotifyPullRequest(repo, notice))
		same(t, *notices, `[{"repo":`+string(mustJSON(t, repo))+`,"notice":{"number":42,"title":"#42 · 2 new commits","subtitle":"widgets","body":"Ane pushed","open":"review"}}]`)
	})

	t.Run("fails a change GitHub refuses", func(t *testing.T) {
		h, _ := reviewSetup(t, func(c call) (any, bool) {
			if strings.Contains(query(c), "AdarPending") {
				return obj("data", obj("repository", obj("pullRequest", obj("id", "PR_42", "reviews", obj("nodes", []any{}))))), true
			}
			return obj("data", nil, "errors", []any{obj("message", "Can not request changes on your own pull request")}), true
		})
		repo := githubRepo(t, "git@github.com:acme/widgets.git")
		_, err := h.s.ConnectGithub(shared.GithubAuthMethodToken, TOKEN, nil)
		must(t, err)
		err = h.s.PullReviewAction(repo, 42, shared.ReviewAction{Kind: shared.ReviewActionKindSubmit, Commit: sha40("b"), Event: shared.ReviewEventRequestChanges, Body: "x"})
		fails(t, err, "Can not request changes on your own pull request")
	})
}

func TestPreparePullReview(t *testing.T) {
	t.Run("fetches what is missing and says how the pull request moved on since the review", func(t *testing.T) {
		work := initRepo(t)
		base := commitFile(t, work, "a.txt", "a\n", "first")
		git(t, work, "checkout", "-q", "-b", "feat/x")
		reviewed := commitFile(t, work, "b.txt", "b\n", "Add b")
		bare := filepath.Join(tmpDir(t), "widgets.git")
		git(t, work, "init", "-q", "--bare", bare)
		git(t, work, "push", "-q", bare, "main", "feat/x")

		repo := tmpDir(t)
		git(t, repo, "clone", "-q", bare, ".")
		git(t, repo, "remote", "set-url", "origin", "https://github.com/acme/widgets.git")
		git(t, repo, "config", "url."+bare+".insteadOf", "https://github.com/acme/widgets.git")

		// Two commits pushed after the review: one of them brings main in.
		git(t, work, "checkout", "-q", "main")
		mainMoved := commitFile(t, work, "m.txt", "m\n", "Main moves on")
		git(t, work, "checkout", "-q", "feat/x")
		git(t, work, "merge", "-q", "--no-edit", "main")
		after := commitFile(t, work, "b.txt", "b2\n", "Change b")
		git(t, work, "push", "-q", bare, "main", "feat/x")

		pull := obj("number", 5, "html_url", "https://github.com/acme/widgets/pull/5", "state", "open", "user", obj("login", "ane"),
			"head", obj("ref", "feat/x", "sha", after, "repo", obj("full_name", "acme/widgets")),
			"base", obj("ref", "main", "repo", obj("full_name", "acme/widgets")))
		h, _ := reviewSetup(t, func(c call) (any, bool) {
			return pull, c.Method == "GET" && c.URL == GH+"/repos/acme/widgets/pulls/5"
		})
		_, err := h.s.ConnectGithub(shared.GithubAuthMethodToken, TOKEN, nil)
		must(t, err)
		prepare := func(head, baseRef, baseSHA, since string) shared.ReviewRange {
			t.Helper()
			o := shared.PreparePullReviewOptions{Head: head, BaseRef: baseRef}
			if baseSHA != "" {
				o.BaseSHA = &baseSHA
			}
			if since != "" {
				o.Since = &since
			}
			r, err := h.s.PreparePullReview(repo, 5, o)
			must(t, err)
			return r
		}

		r := prepare(after, "main", mainMoved, reviewed)
		// The local main was behind: fetched, so the changes start at main as merged in.
		same(t, r, `{"base":"`+mainMoved+`","head":"`+after+`","since":"`+reviewed+`","sinceState":"ancestor","sinceCommits":2,"onlyMerges":false}`)
		if r.Base == base {
			t.Error("the changes start at the old main")
		}
		if got := head(t, repo, "origin/feat/x"); got != after {
			t.Errorf("origin/feat/x at %s", got)
		}

		// Only main merged in since.
		git(t, work, "checkout", "-q", "main")
		commitFile(t, work, "m.txt", "m2\n", "Main again")
		git(t, work, "checkout", "-q", "feat/x")
		git(t, work, "merge", "-q", "--no-edit", "main")
		merged := head(t, work, "HEAD")
		git(t, work, "push", "-q", bare, "main", "feat/x")
		like(t, prepare(merged, "main", "", after), `{"sinceState":"ancestor","sinceCommits":1,"onlyMerges":true}`)

		// Rebased onto the new main with the same changes, then with a change.
		git(t, work, "checkout", "-q", "-b", "rebased", "main")
		git(t, work, "cherry-pick", reviewed)
		sameChanges := head(t, work, "HEAD")
		git(t, work, "push", "-q", "-f", bare, "rebased:feat/x")
		like(t, prepare(sameChanges, "main", head(t, work, "main"), reviewed), `{"since":"`+reviewed+`","sinceState":"same-changes"}`)
		must(t, os.WriteFile(filepath.Join(work, "b.txt"), []byte("b3\n"), 0o644))
		git(t, work, "commit", "-q", "-a", "--amend", "--no-edit")
		changed := head(t, work, "HEAD")
		git(t, work, "push", "-q", "-f", bare, "rebased:feat/x")
		like(t, prepare(changed, "main", head(t, work, "main"), reviewed), `{"sinceState":"rewritten","sinceCommits":1}`)

		// A commit nobody has.
		like(t, prepare(changed, "main", "", sha40("e")), `{"since":null,"sinceState":"missing"}`)
		_, err = h.s.PreparePullReview(repo, 5, shared.PreparePullReviewOptions{Head: "HEAD", BaseRef: "main"})
		fails(t, err, "Invalid commit")
		_, err = h.s.PreparePullReview(repo, 5, shared.PreparePullReviewOptions{Head: changed, BaseRef: "--upload-pack=x"})
		fails(t, err, "Invalid branch name")
	})
}
