package hosting

// Reviewing Azure DevOps pull requests in Adar: what its threads, votes and iterations become, and the review's
// calls against a fake Azure DevOps (threads on lines with their tracking ids, replies, status, votes, take-backs).

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// azPerson is an Azure DevOps identity as its answers name it.
func azPerson(id, name, unique string) map[string]any {
	return obj("id", id, "displayName", name, "uniqueName", unique)
}

var (
	azAne    = azPerson("u-ane", "Ane", "ane@contoso.com")
	azJon    = azPerson("u-jon", "Jon", "jon@contoso.com")
	azMe     = azPerson("U-ME", "Mikel Garcia", "mikel@contoso.com")
	azViewer = &shared.AzureUser{ID: "u-me", Name: "Mikel Garcia", Login: "mikel@contoso.com"}
)

// azText is a text comment of a thread.
func azText(id int, author map[string]any, content, published string, extra ...map[string]any) map[string]any {
	c := obj("id", id, "parentCommentId", 0, "author", author, "content", content, "publishedDate", published, "commentType", "text")
	for _, e := range extra {
		c = withKeys(c, e)
	}
	return c
}

// azVote is the system thread Azure DevOps writes when someone votes.
func azVote(id int, author map[string]any, result int, at string) map[string]any {
	who := "Mikel"
	if author["id"] == azJon["id"] {
		who = "Jon"
	}
	return obj(
		"id", id,
		"status", "active",
		"properties", obj(
			"CodeReviewThreadType", obj("$type", "System.String", "$value", "VoteUpdate"),
			"CodeReviewVoteResult", obj("$type", "System.String", "$value", strconv.Itoa(result)),
		),
		"comments", []any{obj("id", 1, "author", author, "content", who+" voted "+strconv.Itoa(result), "publishedDate", at, "commentType", "system")},
	)
}

func azThreads() map[string]any {
	return obj("value", []any{
		obj(
			"id", 11,
			"status", "active",
			"threadContext", obj("filePath", "/src/a.ts", "rightFileStart", obj("line", 10, "offset", 1), "rightFileEnd", obj("line", 12, "offset", 30)),
			"pullRequestThreadContext", obj("iterationContext", obj("firstComparingIteration", 1, "secondComparingIteration", 1), "changeTrackingId", 3),
			"comments", []any{
				azText(1, azJon, "Ask git once", "2026-11-02T10:00:00Z"),
				azText(2, azAne, "Done", "2026-11-03T08:30:00Z", obj("parentCommentId", 1)),
				azText(3, azAne, "gone", "2026-11-03T08:31:00Z", obj("isDeleted", true)),
			},
		),
		obj("id", 12, "status", "fixed", "threadContext", obj("filePath", "/src/b.ts", "leftFileStart", obj("line", 4, "offset", 1), "leftFileEnd", obj("line", 4, "offset", 9)), "comments", []any{azText(1, azJon, "Old", "2026-11-02T09:00:00Z")}),
		obj("id", 13, "status", "active", "comments", []any{azText(1, azAne, "Ready for review", "2026-11-02T08:00:00Z")}),
		obj("id", 14, "status", "active", "threadContext", obj("filePath", "/../etc/passwd", "rightFileStart", obj("line", 1, "offset", 1)), "comments", []any{azText(1, azJon, "x", "2026-11-02T08:00:00Z")}),
		obj("id", 15, "isDeleted", true, "comments", []any{azText(1, azJon, "deleted", "2026-11-02T08:00:00Z")}),
		azVote(16, azJon, 10, "2026-11-03T09:00:00Z"),
		azVote(17, azJon, -5, "2026-11-02T12:00:00Z"),
		azVote(18, azJon, 0, "2026-11-02T13:00:00Z"),
		obj("id", 19, "status", "active", "properties", obj("CodeReviewThreadType", obj("$value", "RefUpdate")), "comments", []any{obj("id", 1, "author", azAne, "content", "Ane updated", "publishedDate", "2026-11-03T08:00:00Z", "commentType", "system")}),
	})
}

func azIterations() map[string]any {
	return obj("value", []any{
		obj("id", 2, "createdDate", "2026-11-03T08:00:00Z", "author", azAne, "sourceRefCommit", obj("commitId", sha40("b")), "commits", []any{obj("commitId", sha40("b"), "comment", "Third"), obj("commitId", sha40("d"), "comment", "Second\n\nbody")}),
		obj("id", 1, "createdDate", "2026-11-02T08:00:00Z", "author", azAne, "sourceRefCommit", obj("commitId", sha40("c")), "commits", []any{obj("commitId", sha40("c"), "comment", "First")}),
	})
}

// azPR is the pull request at head, onto target.
func azPR(head, target string) map[string]any {
	return obj(
		"pullRequestId", 12,
		"status", "active",
		"title", "Saved cards",
		"description", "Cards kept for next time",
		"createdBy", azAne,
		"creationDate", "2026-11-02T08:00:00Z",
		"sourceRefName", "refs/heads/feat/cards",
		"targetRefName", "refs/heads/main",
		"lastMergeSourceCommit", obj("commitId", head),
		"lastMergeTargetCommit", obj("commitId", target),
		"reviewers", []any{
			withKeys(azJon, obj("vote", 10)),
			withKeys(azMe, obj("vote", 0)),
			obj("id", "g-web", "displayName", "[Web]\\Reviewers", "isContainer", true, "vote", 0),
		},
	)
}

func TestWhatAzureDevOpsSaysAboutAReview(t *testing.T) {
	t.Run("maps threads, the conversation, votes, iterations and reviewers", func(t *testing.T) {
		r, ok := shared.AzureReview(shared.AzureReviewAnswers{PR: asJSON(t, azPR(sha40("b"), sha40("a"))), Threads: asJSON(t, azThreads()), Iterations: asJSON(t, azIterations()), Viewer: azViewer})
		if !ok {
			t.Fatal("no review")
		}
		like(t, r.Features, `{"viewed":"adar","multiLine":true,"suggestions":"github"}`)
		same(t, []any{r.HeadSha, r.BaseSha, r.Author, r.Viewer}, `["`+sha40("b")+`","`+sha40("a")+`","Ane","Mikel Garcia"]`)
		same(t, pick(r.Threads, func(th shared.ReviewThread) []any {
			ids := []any{}
			for _, c := range th.Comments {
				ids = append(ids, c.ID)
			}
			return []any{th.ID, th.Path, th.Side, th.Line, th.StartLine, th.Resolved, th.WrittenOn, ids}
		}), `[["11","src/a.ts","RIGHT",12,10,false,"`+sha40("c")+`",[1,2]],["12","src/b.ts","LEFT",4,null,true,null,[1]]]`)
		same(t, pick(r.Comments, func(c shared.ConversationComment) []any { return []any{c.Body} }), `[["Ready for review"]]`)
		same(t, pick(r.Reviews, func(x shared.ReviewSummary) []any { return []any{x.Author, x.Verdict} }), `[["Jon","changes-requested"],["Jon","approved"]]`)
		like(t, r.Timeline, `[{"kind":"commits","author":"Ane","commits":[{"sha":"`+sha40("c")+`","subject":"First"}]},{"kind":"commits","author":"Ane","commits":[{"sha":"`+sha40("d")+`","subject":"Second"},{"sha":"`+sha40("b")+`","subject":"Third"}]}]`)
		same(t, r.Reviewers, `[{"login":"Jon","verdict":"approved"},{"login":"Mikel Garcia","verdict":"requested"}]`)
		if _, ok := shared.AzureReview(shared.AzureReviewAnswers{}); ok {
			t.Error("a review without a pull request")
		}
	})

	t.Run("reads the signed-in user’s part for the dots", func(t *testing.T) {
		threads := obj("value", []any{
			azVote(1, azMe, 10, "2026-11-02T12:00:00Z"),
			azVote(2, azJon, -5, "2026-11-03T09:00:00Z"),
			obj("id", 3, "threadContext", obj("filePath", "/a.ts"), "pullRequestThreadContext", obj("iterationContext", obj("secondComparingIteration", 1)), "comments", []any{azText(1, azMe, "Hmm", "2026-11-02T13:00:00Z")}),
			obj("id", 4, "comments", []any{azText(1, azMe, "Thanks", "2026-11-02T14:00:00Z"), azText(2, azAne, "Welcome", "2026-11-03T10:00:00Z")}),
		})
		commits := obj("value", []any{
			obj("commitId", sha40("b"), "comment", "Merge branch 'main' into feat/cards", "parents", []any{sha40("d"), sha40("a")}, "committer", obj("date", "2026-11-03T07:59:00Z")),
			obj("commitId", sha40("d"), "comment", "Second", "committer", obj("date", "2026-11-03T07:00:00Z")),
		})
		act := shared.AzureActivity(asJSON(t, threads), asJSON(t, azIterations()), asJSON(t, commits), azViewer, "main", 30)
		same(t, act.ViewerReview, `{"commit":"`+sha40("c")+`","at":"2026-11-02T13:00:00Z","verdict":"commented"}`)
		if deref(act.ViewerCommentAt) != "2026-11-02T14:00:00Z" {
			t.Errorf("comment at %v", deref(act.ViewerCommentAt))
		}
		same(t, pick(act.Commits, func(c shared.PullActivityCommit) []any { return []any{c.SHA[:1], c.BaseMerge} }), `[["d",false],["b",true]]`)
		same(t, act.Others, `[{"who":"Jon","at":"2026-11-03T09:00:00Z","kind":"review","verdict":"changes-requested"},{"who":"Ane","at":"2026-11-03T10:00:00Z","kind":"comment"}]`)
	})
}

const (
	azOrg = "https://dev.azure.com/contoso"
	azR   = azOrg + "/Web/_apis/git/repositories/widgets"
	azPRs = azR + "/pullRequests/12"
)

// azV is path with the API version Adar asks for.
func azV(path string) string {
	if strings.Contains(path, "?") {
		return path + "&api-version=7.1"
	}
	return path + "?api-version=7.1"
}

func TestReviewingOnAzureDevOps(t *testing.T) {
	t.Run("places threads on lines, replies, resolves, comments and votes, taking back what a failure left", func(t *testing.T) {
		repo := initRepo(t)
		base := commitFile(t, repo, "src/a.ts", "one\ntwo\n", "first")
		head := commitFile(t, repo, "src/a.ts", "one\ntwo\nthree is longer\n", "second")
		git(t, repo, "remote", "add", "origin", "git@ssh.dev.azure.com:v3/contoso/Web/widgets")
		nextThread, failVote := 30, false
		h := setup(t, nil)
		h.http.fallback = func(c call) (reply, bool) {
			switch key := c.Method + " " + c.URL; key {
			case "GET " + azOrg + "/_apis/connectionData":
				return reply{json: obj("authenticatedUser", obj("id", "u-me", "providerDisplayName", "Mikel Garcia", "properties", obj("Account", obj("$value", "mikel@contoso.com"))))}, true
			case "GET " + azV(strings.Replace(azPRs, "pullRequests", "pullrequests", 1)):
				return reply{json: azPR(head, base)}, true
			case "GET " + azV(azPRs+"/threads"):
				return reply{json: azThreads()}, true
			case "GET " + azV(azPRs+"/iterations?includeCommits=true"):
				return reply{json: azIterations()}, true
			case "GET " + azV(azPRs+"/iterations"):
				return reply{json: obj("value", []any{obj("id", 1), obj("id", 3), obj("id", 2)})}, true
			case "GET " + azV(azPRs+"/iterations/3/changes?$compareTo=0&$top=2000"):
				return reply{json: obj("changeEntries", []any{obj("changeTrackingId", 7, "item", obj("path", "/src/a.ts"))})}, true
			case "POST " + azV(azPRs+"/threads"):
				nextThread++
				return reply{json: obj("id", nextThread-1)}, true
			case "PUT " + azV(azPRs+"/reviewers/u-me"):
				if failVote {
					return reply{status: 400, json: obj("message", "TF401181: The pull request cannot be edited due to its state.")}, true
				}
				return reply{json: obj("vote", 10)}, true
			}
			if c.Method != "GET" {
				return reply{json: obj()}, true
			}
			return reply{}, false
		}
		_, err := h.s.ConnectAzure(shared.AzureConnect{URL: azOrg, Token: strings.Repeat("a", 52)})
		must(t, err)
		h.http.reset()

		review, err := h.s.PullReview(repo, 12)
		must(t, err)
		same(t, []any{review.HeadSha, review.BaseSha, len(review.Threads)}, `["`+head+`","`+base+`",2]`)

		act := func(a shared.ReviewAction) {
			t.Helper()
			must(t, h.s.PullReviewAction(repo, 12, a))
		}
		comment := func(side shared.DiffSide, line, start int, body, commit string) shared.ReviewAction {
			return shared.ReviewAction{Kind: shared.ReviewActionKindComment, Commit: commit, Comment: &shared.DraftComment{Path: "src/a.ts", Side: side, Line: line, StartLine: start, Body: body}}
		}
		// Lines 2–3 of the new side, ending after the last line's 15 characters, on the latest push with the file's tracking id.
		act(comment(shared.DiffSideRight, 3, 2, "Why?", head))
		like(t, h.http.last(), `{"method":"POST","url":"`+azV(azPRs+"/threads")+`"}`)
		same(t, h.http.last().Body, `{"comments":[{"parentCommentId":0,"content":"Why?","commentType":1}],"status":1,"threadContext":{"filePath":"/src/a.ts","rightFileStart":{"line":2,"offset":1},"rightFileEnd":{"line":3,"offset":16}},"pullRequestThreadContext":{"iterationContext":{"firstComparingIteration":3,"secondComparingIteration":3},"changeTrackingId":7}}`)
		act(comment(shared.DiffSideLeft, 1, 0, "Old", head))
		same(t, bodyOf(h.http.last())["threadContext"], `{"filePath":"/src/a.ts","leftFileStart":{"line":1,"offset":1},"leftFileEnd":{"line":1,"offset":4}}`)
		fails(t, h.s.PullReviewAction(repo, 12, comment(shared.DiffSideRight, 1, 0, "x", sha40("e"))), "changed on Azure DevOps")

		act(shared.ReviewAction{Kind: shared.ReviewActionKindReply, ThreadID: "11", CommentID: 2, Body: "Thanks"})
		like(t, h.http.last(), `{"method":"POST","url":"`+azV(azPRs+"/threads/11/comments")+`","body":{"content":"Thanks","parentCommentId":2,"commentType":1}}`)
		act(shared.ReviewAction{Kind: shared.ReviewActionKindResolve, ThreadID: "11", Resolved: true})
		like(t, h.http.last(), `{"method":"PATCH","url":"`+azV(azPRs+"/threads/11")+`","body":{"status":"fixed"}}`)
		act(shared.ReviewAction{Kind: shared.ReviewActionKindResolve, ThreadID: "12", Resolved: false})
		same(t, h.http.last().Body, `{"status":"active"}`)
		fails(t, h.s.PullReviewAction(repo, 12, shared.ReviewAction{Kind: shared.ReviewActionKindResolve, ThreadID: "T_1", Resolved: true}), "Invalid thread")
		act(shared.ReviewAction{Kind: shared.ReviewActionKindConversation, Body: "Looks good"})
		same(t, h.http.last().Body, `{"comments":[{"parentCommentId":0,"content":"Looks good","commentType":1}],"status":1}`)

		// Threads, the summary, then the vote: Waiting for author.
		changes := func() []string {
			out := []string{}
			for _, c := range h.http.all() {
				if c.Method != "GET" {
					out = append(out, c.Method+" "+strings.Replace(c.URL, azPRs, "", 1))
				}
			}
			return out
		}
		h.http.reset()
		draft := shared.DraftComment{Path: "src/a.ts", Side: shared.DiffSideRight, Line: 3, Body: "Rename it"}
		act(shared.ReviewAction{Kind: shared.ReviewActionKindSubmit, Commit: head, Event: shared.ReviewEventRequestChanges, Body: "Two things", Comments: []shared.DraftComment{draft}})
		same(t, changes(), `["POST /threads?api-version=7.1","POST /threads?api-version=7.1","PUT /reviewers/u-me?api-version=7.1"]`)
		same(t, h.http.last().Body, `{"vote":-5,"id":"u-me"}`)

		// Azure DevOps refuses the vote: the threads just made are taken back.
		failVote = true
		h.http.reset()
		err = h.s.PullReviewAction(repo, 12, shared.ReviewAction{Kind: shared.ReviewActionKindSubmit, Commit: head, Event: shared.ReviewEventApprove, Comments: []shared.DraftComment{draft}})
		fails(t, err, "cannot be edited")
		want, _ := json.Marshal([]string{"POST /threads?api-version=7.1", "PUT /reviewers/u-me?api-version=7.1", "DELETE /threads/" + strconv.Itoa(nextThread-1) + "/comments/1?api-version=7.1"})
		same(t, changes(), string(want))
	})
}
