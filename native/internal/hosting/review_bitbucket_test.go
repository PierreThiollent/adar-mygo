package hosting

// Reviewing Bitbucket pull requests in Adar (Cloud and Data Center): what their answers become, and the review's
// calls against fake APIs (inline comments, Data Center's anchors and pending reviews, approvals, take-backs).

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

var bbToken = "ATATT" + strings.Repeat("x", 60)

// bbSetup is a service against a fake Bitbucket that answers with answer (ok false: 404).
func bbSetup(t *testing.T, answer func(c call) (reply, bool)) *harness {
	t.Helper()
	h := setup(t, nil)
	h.http.fallback = answer
	return h
}

// nonGET are the calls that change something, as "METHOD url" with prefix taken out of the URLs.
func nonGET(calls []call, prefix string) []string {
	out := []string{}
	for _, c := range calls {
		if c.Method != "GET" {
			out = append(out, c.Method+" "+strings.Replace(c.URL, prefix, "", 1))
		}
	}
	return out
}

// listJSON is a list of strings as JSON.
func listJSON(items ...string) string {
	quoted := make([]string, len(items))
	for i, s := range items {
		quoted[i] = strconv.Quote(s)
	}
	return "[" + strings.Join(quoted, ",") + "]"
}

// noContent is an empty 204 answer.
var noContent = reply{status: 204, body: []byte{}}

// ── Bitbucket Cloud ───────────────────────────────────────────────────────────

func bbcUser(name, uuid, account string) map[string]any {
	return obj("display_name", name, "uuid", uuid, "account_id", account)
}

var (
	bbcMe     = bbcUser("Mikel Garcia", "{me}", "acc-me")
	bbcAne    = bbcUser("Ane", "{ane}", "acc-ane")
	bbcJon    = bbcUser("Jon", "{jon}", "acc-jon")
	bbcViewer = &shared.CloudViewer{UUID: "{me}", AccountID: "acc-me", Name: "Mikel Garcia"}
)

// bbcCode is the links of an inline comment written on the commit hash.
func bbcCode(hash string) map[string]any {
	return obj("code", obj("href", "https://api.bitbucket.org/2.0/repositories/acme/widgets/diff/acme/widgets:"+hash[:12]+"%0D"+sha40("a")[:12]+"?path=src%2Fa.ts"))
}

func bbcComments() []map[string]any {
	return []map[string]any{
		obj("id", 1, "user", bbcJon, "created_on", "2026-11-02T10:00:00Z", "content", obj("raw", "Ask git once"), "inline", obj("path", "src/a.ts", "to", 12, "start_to", 10, "from", nil), "links", bbcCode(sha40("c"))),
		obj("id", 2, "user", bbcAne, "created_on", "2026-11-02T11:00:00Z", "content", obj("raw", "Done"), "parent", obj("id", 1), "inline", obj("path", "src/a.ts", "to", 12)),
		obj("id", 3, "user", bbcMe, "created_on", "2026-11-02T12:00:00Z", "content", obj("raw", "Thanks"), "parent", obj("id", 2)),
		obj("id", 4, "user", bbcJon, "created_on", "2026-11-01T09:00:00Z", "content", obj("raw", "Old"), "inline", obj("path", "src/b.ts", "from", 4, "to", nil, "outdated", true), "resolution", obj("type", "resolved", "user", bbcAne)),
		obj("id", 5, "user", bbcAne, "created_on", "2026-11-01T08:00:00Z", "content", obj("raw", "Ready for review")),
		obj("id", 6, "user", bbcMe, "created_on", "2026-11-03T08:00:00Z", "content", obj("raw", "my draft"), "inline", obj("path", "src/a.ts", "to", 3), "pending", true),
		obj("id", 7, "user", bbcJon, "created_on", "2026-11-03T09:00:00Z", "content", obj("raw", "gone"), "deleted", true),
		obj("id", 8, "user", bbcJon, "created_on", "2026-11-03T09:30:00Z", "content", obj("raw", "Escape it"), "inline", obj("path", "../etc/passwd", "to", 1)),
	}
}

func bbcPR() map[string]any {
	return obj(
		"id", 128,
		"title", "Saved cards",
		"description", "Cards kept for next time",
		"author", bbcAne,
		"source", obj("branch", obj("name", "feat/cards"), "commit", obj("hash", sha40("b")[:12])),
		"destination", obj("branch", obj("name", "main"), "commit", obj("hash", sha40("a")[:12])),
		"reviewers", []any{bbcJon, bbcMe},
		"participants", []any{
			obj("user", bbcJon, "role", "REVIEWER", "approved", true, "state", "approved"),
			obj("user", bbcAne, "role", "PARTICIPANT", "approved", false, "state", nil),
		},
	)
}

func bbcCommits() []map[string]any {
	return []map[string]any{
		obj("hash", sha40("b"), "message", "Third\n\nbody", "date", "2026-11-03T07:30:00Z", "author", obj("user", bbcAne), "parents", []any{obj("hash", sha40("d"))}),
		obj("hash", sha40("d"), "message", "Second", "date", "2026-11-03T07:00:00Z", "author", obj("user", bbcAne), "parents", []any{obj("hash", sha40("c"))}),
		obj("hash", sha40("c"), "message", "First", "date", "2026-11-01T08:00:00Z", "author", obj("raw", "Ane <ane@example.com>"), "parents", []any{obj("hash", sha40("a"))}),
	}
}

// threadRows are each thread's id, place, state and comments, to compare.
func threadRows(threads []shared.ReviewThread, f func(th shared.ReviewThread) []any) [][]any {
	return pick(threads, func(th shared.ReviewThread) []any {
		ids := []any{}
		for _, c := range th.Comments {
			ids = append(ids, c.ID)
		}
		return append(f(th), ids)
	})
}

func TestWhatBitbucketCloudSaysAboutAReview(t *testing.T) {
	t.Run("maps threads, the conversation, approvals and reviewers", func(t *testing.T) {
		r, ok := shared.CloudReview(shared.CloudReviewAnswers{
			PR:       asJSON(t, bbcPR()),
			Comments: bbcComments(),
			Activity: []map[string]any{obj("approval", obj("date", "2026-11-02T09:00:00Z", "user", bbcJon)), obj("changes_requested", obj("date", "2026-11-02T08:00:00Z", "user", bbcJon)), obj("comment", obj())},
			Commits:  bbcCommits(),
			Viewer:   bbcViewer,
		})
		if !ok {
			t.Fatal("no review")
		}
		like(t, r.Features, `{"viewed":"adar","multiLine":true,"suggestions":null}`)
		same(t, []any{r.HeadSha, r.BaseSha, r.Author, r.Viewer}, `["`+sha40("b")+`","","Ane","Mikel Garcia"]`)
		same(t, threadRows(r.Threads, func(th shared.ReviewThread) []any {
			return []any{th.ID, th.Path, th.Side, th.Line, th.StartLine, th.Outdated, th.Resolved, th.WrittenOn}
		}), `[["1","src/a.ts","RIGHT",12,10,false,false,"`+sha40("c")+`",[1,2,3]],["4","src/b.ts","LEFT",null,null,true,true,null,[4]]]`)
		if len(r.Threads) > 0 && len(r.Threads[0].Comments) > 2 {
			like(t, r.Threads[0].Comments[2], `{"author":"Mikel Garcia","viewerDidAuthor":true}`)
		}
		same(t, pick(r.Comments, func(c shared.ConversationComment) []any { return []any{c.ID} }), `[[5]]`)
		same(t, pick(r.Reviews, func(x shared.ReviewSummary) []any { return []any{x.Author, x.Verdict} }), `[["Jon","changes-requested"],["Jon","approved"]]`)
		same(t, r.Reviewers, `[{"login":"Jon","verdict":"approved"},{"login":"Mikel Garcia","verdict":"requested"}]`)
		like(t, r.Timeline, `[{"kind":"commits","author":"Ane","commits":[{"sha":"`+sha40("c")+`","subject":"First"}]},{"kind":"commits","author":"Ane","commits":[{"subject":"Second"},{"subject":"Third"}]}]`)
		if r.PendingOnService != nil {
			t.Errorf("pending on service %+v", r.PendingOnService)
		}
		if _, ok := shared.CloudReview(shared.CloudReviewAnswers{}); ok {
			t.Error("a review without a pull request")
		}
	})

	t.Run("reads the signed-in user’s part for the dots", func(t *testing.T) {
		act := shared.CloudActivity([]map[string]any{
			obj("update", obj("date", "2026-11-01T08:05:00Z", "source", obj("commit", obj("hash", sha40("c")[:12])))),
			obj("update", obj("date", "2026-11-03T07:35:00Z", "source", obj("commit", obj("hash", sha40("b")[:12])))),
			obj("approval", obj("date", "2026-11-02T09:00:00Z", "user", bbcMe)),
			obj("comment", obj("id", 9, "user", bbcMe, "created_on", "2026-11-02T10:00:00Z", "inline", obj("path", "a", "to", 1), "links", bbcCode(sha40("c")))),
			obj("comment", obj("id", 10, "user", bbcMe, "created_on", "2026-11-02T11:00:00Z")),
			obj("comment", obj("id", 11, "user", bbcAne, "created_on", "2026-11-03T08:00:00Z")),
			obj("changes_requested", obj("date", "2026-11-03T09:00:00Z", "user", bbcJon)),
		}, bbcCommits(), bbcViewer, "main", 30)
		// The approval was of the head Bitbucket had then; the inline comment came later, on the same commit.
		same(t, act.ViewerReview, `{"commit":"`+sha40("c")+`","at":"2026-11-02T10:00:00Z","verdict":"commented"}`)
		if deref(act.ViewerCommentAt) != "2026-11-02T11:00:00Z" {
			t.Errorf("comment at %v", deref(act.ViewerCommentAt))
		}
		same(t, pick(act.Commits, func(c shared.PullActivityCommit) []any { return []any{c.SHA[:1]} }), `[["c"],["d"],["b"]]`)
		same(t, act.Others, `[{"who":"Ane","at":"2026-11-03T08:00:00Z","kind":"comment"},{"who":"Jon","at":"2026-11-03T09:00:00Z","kind":"review","verdict":"changes-requested"}]`)
	})
}

const (
	bbcAPI = "https://api.bitbucket.org/2.0"
	bbcPRs = bbcAPI + "/repositories/acme/widgets/pullrequests/128"
)

func TestReviewingOnBitbucketCloud(t *testing.T) {
	t.Run("reads the review, comments on lines, replies, resolves and submits, taking back what a failure left", func(t *testing.T) {
		failAt, nextID := "", 100
		h := bbSetup(t, func(c call) (reply, bool) {
			key := c.Method + " " + c.URL
			switch key {
			case "GET " + bbcAPI + "/user":
				return reply{json: bbcMe}, true
			case "GET " + bbcPRs:
				return reply{json: withKeys(bbcPR(), obj("links", obj("html", obj("href", "https://bitbucket.org/acme/widgets/pull-requests/128"))))}, true
			case "GET " + bbcPRs + "/comments?pagelen=100":
				return reply{json: obj("values", bbcComments()[:3], "next", bbcPRs+"/comments?pagelen=100&page=2")}, true
			case "GET " + bbcPRs + "/comments?pagelen=100&page=2":
				return reply{json: obj("values", bbcComments()[3:])}, true
			case "GET " + bbcPRs + "/activity?pagelen=50":
				return reply{json: obj("values", []any{})}, true
			case "GET " + bbcPRs + "/commits?pagelen=100":
				return reply{json: obj("values", bbcCommits())}, true
			}
			switch {
			case failAt != "" && key == failAt:
				return reply{status: 400, json: obj("type", "error", "error", obj("message", "You can not approve your own pull request"))}, true
			case key == "POST "+bbcPRs+"/comments":
				nextID++
				return reply{status: 201, json: obj("id", nextID-1)}, true
			case c.Method == "DELETE":
				return noContent, true
			case c.Method == "POST":
				return reply{json: obj()}, true
			}
			return reply{}, false
		})
		repo := githubRepo(t, "git@bitbucket.org:acme/widgets.git")
		_, err := h.s.ConnectBitbucket(shared.BitbucketConnect{Kind: shared.BitbucketKindCloud, Email: "mikel@example.com", Token: bbToken})
		must(t, err)
		h.http.reset()

		review, err := h.s.PullReview(repo, 128)
		must(t, err)
		same(t, pick(review.Threads, func(th shared.ReviewThread) []any { return []any{th.ID} }), `[["1"],["4"]]`)
		if review.HeadSha != sha40("b") {
			t.Errorf("head %q", review.HeadSha)
		}

		act := func(a shared.ReviewAction) {
			t.Helper()
			must(t, h.s.PullReviewAction(repo, 128, a))
		}
		comment := func(side shared.DiffSide, line, start int, body, commit string) shared.ReviewAction {
			return shared.ReviewAction{Kind: shared.ReviewActionKindComment, Commit: commit, Comment: &shared.DraftComment{Path: "src/a.ts", Side: side, Line: line, StartLine: start, Body: body}}
		}
		act(comment(shared.DiffSideRight, 12, 10, "Why?", sha40("b")))
		like(t, h.http.last(), `{"method":"POST","url":"`+bbcPRs+`/comments","body":{"content":{"raw":"Why?"},"inline":{"path":"src/a.ts","to":12,"start_to":10}}}`)
		act(comment(shared.DiffSideLeft, 4, 0, "Gone?", sha40("b")))
		same(t, h.http.last().Body, `{"content":{"raw":"Gone?"},"inline":{"path":"src/a.ts","from":4}}`)
		fails(t, h.s.PullReviewAction(repo, 128, comment(shared.DiffSideRight, 1, 0, "x", sha40("e"))), "changed on Bitbucket")
		act(shared.ReviewAction{Kind: shared.ReviewActionKindReply, ThreadID: "1", CommentID: 3, Body: "Thanks"})
		same(t, h.http.last().Body, `{"content":{"raw":"Thanks"},"parent":{"id":3}}`)
		act(shared.ReviewAction{Kind: shared.ReviewActionKindResolve, ThreadID: "1", Resolved: true})
		like(t, h.http.last(), `{"method":"POST","url":"`+bbcPRs+`/comments/1/resolve"}`)
		act(shared.ReviewAction{Kind: shared.ReviewActionKindResolve, ThreadID: "4", Resolved: false})
		like(t, h.http.last(), `{"method":"DELETE","url":"`+bbcPRs+`/comments/4/resolve"}`)
		act(shared.ReviewAction{Kind: shared.ReviewActionKindConversation, Body: "Looks good"})
		same(t, h.http.last().Body, `{"content":{"raw":"Looks good"}}`)

		// Comments, the summary, then the request for changes.
		h.http.reset()
		draft := shared.DraftComment{Path: "src/a.ts", Side: shared.DiffSideRight, Line: 3, Body: "Rename it"}
		act(shared.ReviewAction{Kind: shared.ReviewActionKindSubmit, Commit: sha40("b"), Event: shared.ReviewEventRequestChanges, Body: "Two things", Comments: []shared.DraftComment{draft}})
		calls := h.http.all()
		same(t, paths(calls, bbcPRs), `["GET ","POST /comments","POST /comments","POST /request-changes"]`)
		if len(calls) > 2 {
			same(t, calls[2].Body, `{"content":{"raw":"Two things"}}`)
		}

		// Bitbucket refuses the approval: the comments just sent are taken back.
		failAt = "POST " + bbcPRs + "/approve"
		h.http.reset()
		fails(t, h.s.PullReviewAction(repo, 128, shared.ReviewAction{Kind: shared.ReviewActionKindSubmit, Commit: sha40("b"), Event: shared.ReviewEventApprove, Comments: []shared.DraftComment{draft}}), "approve your own")
		same(t, paths(h.http.all(), bbcPRs), listJSON("GET ", "POST /comments", "POST /approve", "DELETE /comments/"+strconv.Itoa(nextID-1)))
	})
}

// ── Bitbucket Data Center ─────────────────────────────────────────────────────

// msOf is an ISO time as Unix milliseconds, as Data Center writes dates.
func msOf(iso string) int64 {
	at, err := time.Parse(time.RFC3339, iso)
	if err != nil {
		panic(err) // a typo in a test's date
	}
	return at.UnixMilli()
}

func dcUser(name string) map[string]any {
	return obj("name", name, "slug", name, "displayName", strings.ToUpper(name[:1])+name[1:])
}

func dcActivities() []map[string]any {
	return []map[string]any{
		obj("id", 30, "action", "APPROVED", "createdDate", msOf("2026-11-03T09:00:00Z"), "user", dcUser("jon")),
		obj("id", 29, "action", "COMMENTED", "commentAction", "ADDED", "createdDate", msOf("2026-11-03T08:30:00Z"), "user", dcUser("ane"),
			"comment", obj("id", 12, "text", "Done", "author", dcUser("ane"), "createdDate", msOf("2026-11-03T08:30:00Z"), "parent", obj("id", 11), "comments", []any{})),
		obj("id", 28, "action", "RESCOPED", "createdDate", msOf("2026-11-03T08:00:00Z"), "user", dcUser("ane"), "fromHash", sha40("b"), "previousFromHash", sha40("d"),
			"added", obj("commits", []any{obj("id", sha40("b"), "message", "Third")}), "removed", obj("commits", []any{})),
		obj("id", 27, "action", "REVIEWED", "createdDate", msOf("2026-11-02T12:00:00Z"), "user", dcUser("jon")),
		obj("id", 26, "action", "COMMENTED", "commentAction", "ADDED", "createdDate", msOf("2026-11-02T11:00:00Z"), "user", dcUser("jon"),
			"comment", obj("id", 11, "version", 2, "text", "Ask git once", "author", dcUser("jon"), "createdDate", msOf("2026-11-02T11:00:00Z"), "threadResolved", false,
				"comments", []any{obj("id", 12, "text", "Done", "author", dcUser("ane"), "createdDate", msOf("2026-11-03T08:30:00Z"), "comments", []any{})}),
			"commentAnchor", obj("path", "src/a.ts", "line", 12, "lineType", "ADDED", "fileType", "TO", "diffType", "EFFECTIVE", "toHash", sha40("d"))),
		obj("id", 25, "action", "COMMENTED", "commentAction", "ADDED", "createdDate", msOf("2026-11-02T10:00:00Z"), "user", dcUser("jon"),
			"comment", obj("id", 10, "text", "Old", "author", dcUser("jon"), "createdDate", msOf("2026-11-02T10:00:00Z"), "threadResolved", true, "comments", []any{}),
			"commentAnchor", obj("path", "src/b.ts", "line", 4, "lineType", "REMOVED", "fileType", "FROM", "diffType", "EFFECTIVE", "orphaned", true)),
		obj("id", 24, "action", "COMMENTED", "commentAction", "ADDED", "createdDate", msOf("2026-11-02T09:00:00Z"), "user", dcUser("ane"),
			"comment", obj("id", 9, "text", "Ready", "author", dcUser("ane"), "createdDate", msOf("2026-11-02T09:00:00Z"), "comments", []any{})),
		obj("id", 23, "action", "UPDATED", "createdDate", msOf("2026-11-02T08:30:00Z"), "user", dcUser("ane"), "addedReviewers", []any{dcUser("mikel")}),
		obj("id", 22, "action", "OPENED", "createdDate", msOf("2026-11-02T08:00:00Z"), "user", dcUser("ane"), "fromHash", sha40("d")),
	}
}

// dcPR is the pull request at head, onto base.
func dcPR(head, base string) map[string]any {
	repo := obj("slug", "widgets", "project", obj("key", "WEB"))
	return obj(
		"id", 57,
		"version", 4,
		"title", "Rounding",
		"description", "Round prices",
		"state", "OPEN",
		"createdDate", msOf("2026-11-02T08:00:00Z"),
		"fromRef", obj("displayId", "fix/rounding", "latestCommit", head, "repository", repo),
		"toRef", obj("displayId", "main", "latestCommit", base, "repository", repo),
		"author", obj("user", dcUser("ane")),
		"reviewers", []any{
			obj("user", dcUser("jon"), "status", "APPROVED"),
			obj("user", obj("name", "mikel", "slug", "mikel.g", "displayName", "Mikel"), "status", "UNAPPROVED"),
		},
	)
}

func TestWhatBitbucketDataCenterSaysAboutAReview(t *testing.T) {
	t.Run("maps threads with their replies, the conversation, reviews, rescopes and reviewers", func(t *testing.T) {
		r, ok := shared.ServerReview(shared.ServerReviewAnswers{
			PR:         asJSON(t, dcPR(sha40("b"), sha40("a"))),
			Activities: dcActivities(),
			Commits:    []map[string]any{obj("id", sha40("b"), "message", "Third"), obj("id", sha40("d"), "message", "Second"), obj("id", sha40("c"), "message", "First")},
			Pending:    []map[string]any{obj("comment", obj("id", 40, "state", "PENDING", "comments", []any{obj("id", 41, "state", "PENDING")}))},
			Viewer:     "mikel",
		})
		if !ok {
			t.Fatal("no review")
		}
		like(t, r.Features, `{"multiLine":false,"suggestions":"github"}`)
		same(t, []any{r.HeadSha, r.BaseSha, r.Author, r.Viewer}, `["`+sha40("b")+`","`+sha40("a")+`","Ane","Mikel"]`)
		same(t, threadRows(r.Threads, func(th shared.ReviewThread) []any {
			return []any{th.ID, th.Side, th.Line, th.Outdated, th.Resolved}
		}), `[["11","RIGHT",12,false,false,[11,12]],["10","LEFT",null,true,true,[10]]]`)
		same(t, pick(r.Comments, func(c shared.ConversationComment) []any { return []any{c.ID} }), `[[9]]`)
		same(t, pick(r.Reviews, func(x shared.ReviewSummary) []any { return []any{x.Author, x.Verdict} }), `[["Jon","changes-requested"],["Jon","approved"]]`)
		same(t, pick(r.Timeline, func(e shared.TimelineEvent) []any { return []any{e.Kind} }), `[["commits"],["review-requested"],["commits"]]`)
		if len(r.Timeline) == 3 {
			like(t, r.Timeline[0], `{"author":"Ane","commits":[{"sha":"`+sha40("c")+`"},{"sha":"`+sha40("d")+`"}]}`)
			like(t, r.Timeline[2], `{"commits":[{"sha":"`+sha40("b")+`","subject":"Third"}]}`)
		}
		same(t, r.Reviewers, `[{"login":"Jon","verdict":"approved"},{"login":"Mikel","verdict":"requested"}]`)
		same(t, r.PendingOnService, `{"id":"review","comments":2}`)
	})

	t.Run("reads the signed-in user’s part for the dots", func(t *testing.T) {
		act := shared.ServerActivity(
			[]map[string]any{
				obj("action", "COMMENTED", "commentAction", "ADDED", "createdDate", msOf("2026-11-03T10:00:00Z"), "user", dcUser("ane"), "comment", obj("id", 1)),
				obj("action", "APPROVED", "createdDate", msOf("2026-11-03T09:00:00Z"), "user", dcUser("mikel")),
				obj("action", "RESCOPED", "createdDate", msOf("2026-11-03T08:00:00Z"), "user", dcUser("ane"), "fromHash", sha40("b")),
				obj("action", "COMMENTED", "commentAction", "ADDED", "createdDate", msOf("2026-11-02T11:00:00Z"), "user", dcUser("mikel"), "comment", obj("id", 2)),
				obj("action", "OPENED", "createdDate", msOf("2026-11-02T08:00:00Z"), "user", dcUser("ane"), "fromHash", sha40("d")),
			},
			[]map[string]any{
				obj("id", sha40("b"), "message", "Merge branch 'main' into fix/rounding", "parents", []any{obj(), obj()}, "committerTimestamp", msOf("2026-11-03T07:59:00Z")),
				obj("id", sha40("d"), "message", "Second", "parents", []any{obj()}, "committerTimestamp", msOf("2026-11-02T07:00:00Z")),
			},
			"mikel", "main", 30,
		)
		same(t, act.ViewerReview, `{"commit":"`+sha40("b")+`","at":"2026-11-03T09:00:00.000Z","verdict":"approved"}`)
		if deref(act.ViewerCommentAt) != "2026-11-02T11:00:00.000Z" {
			t.Errorf("comment at %v", deref(act.ViewerCommentAt))
		}
		same(t, pick(act.Commits, func(c shared.PullActivityCommit) []any { return []any{c.SHA[:1], c.BaseMerge} }), `[["d",false],["b",true]]`)
		same(t, act.Others, `[{"who":"Ane","at":"2026-11-03T10:00:00.000Z","kind":"comment"}]`)
	})
}

const (
	dcServer = "https://bitbucket.example.com"
	dcPRs    = dcServer + "/rest/api/1.0/projects/WEB/repos/widgets/pull-requests/57"
)

func TestReviewingOnBitbucketDataCenter(t *testing.T) {
	t.Run("anchors comments by line kind, finishes a pending review, falls back without reviews and resolves threads", func(t *testing.T) {
		repo, base, head := reviewRepo(t)
		git(t, repo, "remote", "add", "origin", dcServer+"/scm/web/widgets.git")
		reviews, nextID, failReview := true, 200, false
		h := bbSetup(t, func(c call) (reply, bool) {
			key := c.Method + " " + c.URL
			switch key {
			case "GET " + dcServer + "/rest/api/1.0/application-properties":
				return reply{json: obj("version", "9.6.0"), headers: map[string]string{"x-ausername": "mikel"}}, true
			case "GET " + dcPRs:
				return reply{json: dcPR(head, base)}, true
			case "GET " + dcPRs + "/activities?limit=100&start=0":
				return reply{json: obj("values", dcActivities(), "isLastPage", true)}, true
			case "GET " + dcPRs + "/commits?limit=100":
				return reply{json: obj("values", []any{})}, true
			case "PUT " + dcPRs + "/review":
				switch {
				case failReview:
					return reply{status: 409, json: obj("errors", []any{obj("message", "The pull request was updated")})}, true
				case reviews:
					return reply{json: obj()}, true
				}
				return reply{}, false
			case "POST " + dcPRs + "/comments":
				nextID++
				return reply{status: 201, json: obj("id", nextID-1, "version", 0)}, true
			case "GET " + dcPRs + "/comments/11":
				return reply{json: obj("id", 11, "version", 7)}, true
			}
			switch {
			case strings.HasPrefix(c.URL, dcPRs+"/review?"):
				return reply{json: obj("values", []any{}, "isLastPage", true)}, reviews
			case c.Method == "DELETE":
				return noContent, true
			case c.Method == "PUT":
				return reply{json: obj()}, true
			}
			return reply{}, false
		})
		_, err := h.s.ConnectBitbucket(shared.BitbucketConnect{Kind: shared.BitbucketKindServer, URL: dcServer, Token: bbToken, RemoteHost: "bitbucket.example.com"})
		must(t, err)
		h.http.reset()

		review, err := h.s.PullReview(repo, 57)
		must(t, err)
		same(t, []any{review.HeadSha, review.BaseSha}, listJSON(head, base))

		// Added, kept and removed lines, the last in a renamed file.
		anchorFor := func(path string, side shared.DiffSide, line int) any {
			t.Helper()
			must(t, h.s.PullReviewAction(repo, 57, shared.ReviewAction{Kind: shared.ReviewActionKindComment, Commit: head, Comment: &shared.DraftComment{Path: path, Side: side, Line: line, Body: "x"}}))
			return bodyOf(h.http.last())["anchor"]
		}
		same(t, anchorFor("src/a.ts", shared.DiffSideRight, 8), `{"diffType":"EFFECTIVE","line":8,"lineType":"ADDED","fileType":"TO","path":"src/a.ts","fromHash":"`+base+`","toHash":"`+head+`"}`)
		like(t, anchorFor("src/a.ts", shared.DiffSideRight, 10), `{"line":10,"lineType":"CONTEXT","fileType":"TO"}`)
		like(t, anchorFor("new.txt", shared.DiffSideLeft, 2), `{"line":2,"lineType":"REMOVED","fileType":"FROM","path":"new.txt","srcPath":"old.txt"}`)
		fails(t, h.s.PullReviewAction(repo, 57, shared.ReviewAction{Kind: shared.ReviewActionKindComment, Commit: sha40("e"), Comment: &shared.DraftComment{Path: "src/a.ts", Side: shared.DiffSideRight, Line: 1, Body: "x"}}), "changed on Bitbucket")

		act := func(a shared.ReviewAction) {
			t.Helper()
			must(t, h.s.PullReviewAction(repo, 57, a))
		}
		act(shared.ReviewAction{Kind: shared.ReviewActionKindReply, ThreadID: "11", CommentID: 12, Body: "Thanks"})
		same(t, h.http.last().Body, `{"text":"Thanks","parent":{"id":12}}`)
		act(shared.ReviewAction{Kind: shared.ReviewActionKindResolve, ThreadID: "11", Resolved: true})
		like(t, h.http.last(), `{"method":"PUT","url":"`+dcPRs+`/comments/11","body":{"version":7,"threadResolved":true}}`)

		firstPOST := func() call { return h.http.find(func(c call) bool { return c.Method == "POST" }) }

		// A review: the comments pending, then finished with the summary and the status.
		h.http.reset()
		draft := shared.DraftComment{Path: "src/a.ts", Side: shared.DiffSideRight, Line: 3, Body: "Rename it"}
		act(shared.ReviewAction{Kind: shared.ReviewActionKindSubmit, Commit: head, Event: shared.ReviewEventRequestChanges, Body: "Two things", Comments: []shared.DraftComment{draft}})
		same(t, nonGET(h.http.all(), dcPRs), `["POST /comments","PUT /review"]`)
		like(t, firstPOST().Body, `{"text":"Rename it","state":"PENDING","anchor":{"line":3,"lineType":"ADDED"}}`)
		same(t, h.http.last().Body, `{"commentText":"Two things","lastReviewedCommit":"`+head+`","participantStatus":"NEEDS_WORK"}`)

		// The review fails: the pending comments are taken back.
		failReview = true
		h.http.reset()
		fails(t, h.s.PullReviewAction(repo, 57, shared.ReviewAction{Kind: shared.ReviewActionKindSubmit, Commit: head, Event: shared.ReviewEventApprove, Comments: []shared.DraftComment{draft}}), "was updated")
		same(t, nonGET(h.http.all(), dcPRs), listJSON("POST /comments", "PUT /review", "DELETE /comments/"+strconv.Itoa(nextID-1)+"?version=0"))

		// A server without reviews: comments and the summary one by one, then the status by the user's slug.
		failReview, reviews = false, false
		h.http.reset()
		act(shared.ReviewAction{Kind: shared.ReviewActionKindSubmit, Commit: head, Event: shared.ReviewEventApprove, Body: "Nice", Comments: []shared.DraftComment{draft}})
		same(t, nonGET(h.http.all(), dcPRs), `["POST /comments","POST /comments","PUT /participants/mikel.g"]`)
		if _, has := bodyOf(firstPOST())["state"]; has {
			t.Error("a comment left pending without reviews")
		}
		same(t, h.http.last().Body, `{"status":"APPROVED","lastReviewedCommit":"`+head+`"}`)
	})
}
