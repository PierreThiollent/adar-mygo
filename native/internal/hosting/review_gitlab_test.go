package hosting

// Reviewing GitLab merge requests in Adar: where a line sits on both sides of a diff (against real repositories),
// what GitLab's answers become, and the review's calls against a fake GitLab (positions, draft notes, approvals).

import (
	"crypto/sha1"
	"encoding/hex"
	"strings"
	"testing"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// numbered is n lines, each f of its number.
func numbered(n int, f func(i int) string) string {
	var b strings.Builder
	for i := 1; i <= n; i++ {
		b.WriteString(f(i) + "\n")
	}
	return b.String()
}

// reviewRepo is a repository whose base has src/a.ts l1…l10 and old.txt, and whose head changes line 3, adds two
// lines after line 6, and renames old.txt with a change.
func reviewRepo(t *testing.T) (repo, base, head string) {
	t.Helper()
	repo = initRepo(t)
	writeFile(t, repo, "old.txt", numbered(5, func(i int) string { return "o" + itoa(i) }))
	git(t, repo, "add", "old.txt")
	base = commitFile(t, repo, "src/a.ts", numbered(10, func(i int) string { return "l" + itoa(i) }), "first")
	git(t, repo, "mv", "old.txt", "new.txt")
	writeFile(t, repo, "new.txt", numbered(5, func(i int) string {
		if i == 2 {
			return "O2"
		}
		return "o" + itoa(i)
	}))
	git(t, repo, "add", "-A")
	head = commitFile(t, repo, "src/a.ts", "l1\nl2\nL3\nl4\nl5\nl6\nn1\nn2\nl7\nl8\nl9\nl10\n", "change a")
	return repo, base, head
}

func lineOf(p *int) any {
	if p == nil {
		return nil
	}
	return *p
}

func TestWhereALineSitsOnBothSides(t *testing.T) {
	t.Run("reads -U0 hunks and places added, removed and kept lines", func(t *testing.T) {
		hunks := HunksOf("diff --git a/x b/x\n@@ -3 +3 @@\n-l3\n+L3\n@@ -6,0 +7,2 @@ l6\n+n1\n+n2\n@@ -9,2 +11,0 @@\n-a\n-b\n")
		same(t, hunks, `[{"oldStart":3,"oldCount":1,"newStart":3,"newCount":1},{"oldStart":6,"oldCount":0,"newStart":7,"newCount":2},{"oldStart":9,"oldCount":2,"newStart":11,"newCount":0}]`)
		at := func(side shared.DiffSide, line int, want string) {
			t.Helper()
			p := PlaceLine(hunks, side, line, "x", "x")
			same(t, []any{lineOf(p.OldLine), lineOf(p.NewLine), p.OldPos, p.NewPos}, want)
		}
		at(shared.DiffSideRight, 3, `[null,3,4,3]`) // changed: the new version is an added line
		at(shared.DiffSideLeft, 3, `[3,null,3,3]`)
		at(shared.DiffSideRight, 8, `[null,8,7,8]`) // added after old line 6
		at(shared.DiffSideRight, 5, `[5,5,5,5]`)
		at(shared.DiffSideRight, 10, `[8,10,8,10]`) // kept, two lines further down
		at(shared.DiffSideLeft, 8, `[8,10,8,10]`)
		at(shared.DiffSideLeft, 10, `[10,null,10,12]`) // removed at the end
		at(shared.DiffSideLeft, 12, `[12,12,12,12]`)
	})

	t.Run("asks the repository, following a rename", func(t *testing.T) {
		repo, base, head := reviewRepo(t)
		a, err := ReadFileLines(repo, base, head, "src/a.ts")
		must(t, err)
		like(t, a.At(shared.DiffSideRight, 10), `{"oldPath":"src/a.ts","newPath":"src/a.ts","oldLine":8,"newLine":10}`)
		like(t, a.At(shared.DiffSideLeft, 9), `{"oldLine":9,"newLine":11}`)
		renamed, err := ReadFileLines(repo, base, head, "new.txt")
		must(t, err)
		if renamed.OldPath != "old.txt" {
			t.Errorf("old path %q", renamed.OldPath)
		}
		like(t, renamed.At(shared.DiffSideRight, 2), `{"oldPath":"old.txt","newPath":"new.txt","oldLine":null,"newLine":2}`)
		like(t, renamed.At(shared.DiffSideRight, 4), `{"oldLine":4,"newLine":4}`)
		_, err = ReadFileLines(repo, "-x", head, "new.txt")
		fails(t, err, "Invalid commit")
	})
}

// ── What GitLab says ──────────────────────────────────────────────────────────

var glHead = sha40("b")

const (
	glDiscussions = `[{"id":"dddddddddddddddddddddddddddddddddddddddd","individual_note":false,"notes":[{"id":101,"type":"DiffNote","body":"Ask git once","author":{"username":"mikel","name":"Mikel"},"created_at":"2026-11-03T10:00:00Z","system":false,"resolvable":true,"resolved":false,"position":{"position_type":"text","base_sha":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","start_sha":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","head_sha":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb","old_path":"src/a.ts","new_path":"src/a.ts","new_line":3,"old_line":null,"line_range":{"start":{"new_line":2,"type":null},"end":{"new_line":3,"type":"new"}}}},{"id":102,"type":"DiffNote","body":"Done","author":{"username":"ane","name":"Ane"},"created_at":"2026-11-04T10:00:00Z","system":false,"resolvable":true,"resolved":false,"position":{"position_type":"text","base_sha":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","start_sha":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","head_sha":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb","old_path":"src/a.ts","new_path":"src/a.ts","new_line":3,"old_line":null}}]},{"id":"eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee","individual_note":false,"notes":[{"id":103,"type":"DiffNote","body":"Old","author":{"username":"jon","name":"Jon"},"created_at":"2026-11-05T10:00:00Z","system":false,"resolvable":true,"resolved":true,"position":{"position_type":"text","base_sha":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","start_sha":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","head_sha":"ffffffffffffffffffffffffffffffffffffffff","old_path":"src/a.ts","new_path":"src/a.ts","old_line":4,"new_line":null}}]},{"id":"x1","individual_note":false,"notes":[{"id":104,"type":"DiffNote","body":"An image","author":{"username":"jon","name":"Jon"},"created_at":"2026-11-06T10:00:00Z","system":false,"resolvable":true,"resolved":false,"position":{"position_type":"image","base_sha":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","start_sha":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","head_sha":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb","old_path":"src/a.ts","new_path":"src/a.ts"}}]},{"id":"s201","individual_note":true,"notes":[{"id":201,"body":"approved this merge request","author":{"username":"jon","name":"Jon"},"created_at":"2026-11-03T09:00:00Z","system":true}]},{"id":"s202","individual_note":true,"notes":[{"id":202,"body":"added 1 commit\n\n<ul><li>bbbbbbbb - Change a</li></ul>\n\n[Compare with previous version](/acme/widgets/-/merge_requests/7/diffs?diff_id=2)","author":{"username":"ane","name":"Ane"},"created_at":"2026-11-03T07:00:00Z","system":true}]},{"id":"s203","individual_note":true,"notes":[{"id":203,"body":"requested review from @mikel and @jon","author":{"username":"ane","name":"Ane"},"created_at":"2026-11-02T08:00:00Z","system":true}]},{"id":"s204","individual_note":true,"notes":[{"id":204,"body":"marked this merge request as **ready**","author":{"username":"ane","name":"Ane"},"created_at":"2026-11-02T07:59:00Z","system":true}]},{"id":"s205","individual_note":true,"notes":[{"id":205,"body":"changed the description","author":{"username":"ane","name":"Ane"},"created_at":"2026-11-02T07:58:00Z","system":true}]},{"id":"s206","individual_note":true,"notes":[{"id":206,"type":null,"body":"Ready for review","author":{"username":"ane","name":"Ane"},"created_at":"2026-11-02T08:01:00Z","system":false}]},{"id":"gggggggggggggggggggggggggggggggggggggggg","individual_note":false,"notes":[{"id":207,"type":"DiscussionNote","body":"Why a new table?","author":{"username":"jon","name":"Jon"},"created_at":"2026-11-02T09:00:00Z","system":false,"resolvable":true},{"id":208,"type":"DiscussionNote","body":"Speed","author":{"username":"ane","name":"Ane"},"created_at":"2026-11-02T09:30:00Z","system":false,"resolvable":true}]}]`
	glMR          = `{"id":9007,"iid":7,"title":"Workspaces","description":"A dashboard per tab group","state":"opened","author":{"username":"ane","name":"Ane"},"sha":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb","created_at":"2026-11-01T08:00:00Z","source_branch":"feat/workspaces","target_branch":"main","diff_refs":{"base_sha":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","start_sha":"cccccccccccccccccccccccccccccccccccccccc","head_sha":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"}}`
	glCommits     = `[{"id":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb","title":"Change a","author_name":"Ane","created_at":"2026-11-03T06:00:00Z","parent_ids":["9999999999999999999999999999999999999999"]},{"id":"9999999999999999999999999999999999999999","title":"Start","author_name":"Ane","created_at":"2026-11-01T07:00:00Z","parent_ids":["aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"]}]`
)

func glUser(name string) *shared.GitlabUser {
	return &shared.GitlabUser{Username: name, Name: strings.ToUpper(name[:1]) + name[1:]}
}

func TestWhatGitlabSaysAboutAReview(t *testing.T) {
	t.Run("maps threads, approvals, reviewers, the conversation and the timeline", func(t *testing.T) {
		r, ok := shared.GitlabReview(shared.GitlabReviewAnswers{
			MR:          decode(t, glMR),
			Discussions: decode(t, glDiscussions),
			Reviewers:   decode(t, `[{"user":{"username":"mikel","name":"Mikel"},"state":"unreviewed"},{"user":{"username":"jon","name":"Jon"},"state":"approved"},{"user":{"username":"ane","name":"Ane"},"state":"reviewed"}]`),
			Approvals:   decode(t, `{"approved_by":[{"user":{"username":"jon","name":"Jon"}},{"user":{"username":"leire","name":"Leire"}}]}`),
			Drafts:      decode(t, `[{"id":1}]`),
			Commits:     decode(t, glCommits),
			Viewer:      glUser("mikel"),
		})
		if !ok {
			t.Fatal("no review")
		}
		like(t, r.Features, `{"viewed":"adar","suggestions":"gitlab"}`)
		same(t, []any{r.Number, r.Author, r.HeadSha, r.BaseSha, r.Viewer}, `[7,"ane","`+glHead+`","`+sha40("c")+`","mikel"]`)
		same(t, pick(r.Threads, func(th shared.ReviewThread) []any {
			ids := []any{}
			for _, c := range th.Comments {
				ids = append(ids, c.ID)
			}
			return []any{th.ID[:1], th.Side, th.Line, th.StartLine, th.OriginalLine, th.Outdated, th.Resolved, th.CanResolve, ids}
		}), `[["d","RIGHT",3,2,3,false,false,true,[101,102]],["e","LEFT",null,null,4,true,true,true,[103]]]`)
		if len(r.Threads) > 0 && len(r.Threads[0].Comments) > 0 {
			like(t, r.Threads[0].Comments[0], `{"author":"mikel","viewerDidAuthor":true}`)
		}
		same(t, r.Reviews, `[{"id":"note-201","author":"jon","verdict":"approved","body":"","submittedAt":"2026-11-03T09:00:00Z","commit":null,"comments":0}]`)
		// The author is no reviewer of their own; an approval counts for someone not asked too.
		same(t, r.Reviewers, `[{"login":"mikel","verdict":"requested"},{"login":"jon","verdict":"approved"},{"login":"leire","verdict":"approved"}]`)
		same(t, pick(r.Comments, func(c shared.ConversationComment) []any { return []any{c.ID, c.Author} }), `[[206,"ane"],[207,"jon"],[208,"ane"]]`)
		same(t, pick(r.Timeline, func(e shared.TimelineEvent) []any { return []any{e.Kind} }), `[["commits"],["ready"],["review-requested"],["review-requested"],["commits"]]`)
		if len(r.Timeline) == 5 {
			like(t, r.Timeline[0], `{"at":"2026-11-01T08:00:00Z","author":"ane","commits":[{"sha":"`+sha40("9")+`","subject":"Start"}]}`)
			like(t, r.Timeline[2], `{"actor":"ane","reviewer":"mikel"}`)
			like(t, r.Timeline[4], `{"author":"ane","commits":[{"sha":"`+glHead+`","subject":"Change a"}]}`)
		}
		same(t, r.PendingOnService, `{"id":"drafts","comments":1}`)
		if _, ok := shared.GitlabReview(shared.GitlabReviewAnswers{}); ok {
			t.Error("a review without a merge request")
		}
	})

	t.Run("reads the signed-in user’s part and what others did, for the dots", func(t *testing.T) {
		answers := decode(t, `{"notes":[{"id":9,"body":"approved this merge request","system":true,"author":{"username":"jon","name":"Jon"},"created_at":"2026-11-04T09:00:00Z"},{"id":8,"body":"Fixed","system":false,"author":{"username":"ane","name":"Ane"},"created_at":"2026-11-04T08:00:00Z"},{"id":7,"body":"approved this merge request","system":true,"author":{"username":"mikel","name":"Mikel"},"created_at":"2026-11-03T12:00:00Z"},{"id":6,"type":"DiffNote","body":"Hmm","system":false,"author":{"username":"mikel","name":"Mikel"},"created_at":"2026-11-02T12:00:00Z","position":{"head_sha":"9999999999999999999999999999999999999999"}},{"id":5,"type":null,"body":"Thanks","system":false,"author":{"username":"mikel","name":"Mikel"},"created_at":"2026-11-02T13:00:00Z"}],"commits":[{"id":"dddddddddddddddddddddddddddddddddddddddd","title":"Merge branch 'main' into feat/workspaces","parent_ids":["bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb","cccccccccccccccccccccccccccccccccccccccc"],"committed_date":"2026-11-04T07:00:00Z"},{"id":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb","title":"Change a","author_name":"Ane","created_at":"2026-11-03T06:00:00Z","parent_ids":["9999999999999999999999999999999999999999"],"committed_date":"2026-11-03T06:00:00Z"},{"id":"9999999999999999999999999999999999999999","title":"Start","author_name":"Ane","created_at":"2026-11-01T07:00:00Z","parent_ids":["aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"],"committed_date":"2026-11-01T07:00:00Z"}],"versions":[{"head_commit_sha":"dddddddddddddddddddddddddddddddddddddddd","created_at":"2026-11-04T07:05:00Z"},{"head_commit_sha":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb","created_at":"2026-11-03T06:05:00Z"},{"head_commit_sha":"9999999999999999999999999999999999999999","created_at":"2026-11-01T07:05:00Z"}]}`).(map[string]any)
		act := shared.GitlabActivity(shared.GitlabActivityAnswers{Notes: answers["notes"], Commits: answers["commits"], Versions: answers["versions"]}, glUser("mikel"), "main")
		// The approval was of the head GitLab had then; the line comment was on its own version.
		same(t, act.ViewerReview, `{"commit":"`+glHead+`","at":"2026-11-03T12:00:00Z","verdict":"approved"}`)
		if deref(act.ViewerCommentAt) != "2026-11-02T13:00:00Z" {
			t.Errorf("comment at %v", deref(act.ViewerCommentAt))
		}
		same(t, pick(act.Commits, func(c shared.PullActivityCommit) []any { return []any{c.SHA[:1], c.BaseMerge} }), `[["9",false],["b",false],["d",true]]`)
		if act.MoreCommits {
			t.Error("more commits")
		}
		same(t, act.Others, `[{"who":"ane","at":"2026-11-04T08:00:00Z","kind":"comment"},{"who":"jon","at":"2026-11-04T09:00:00Z","kind":"review","verdict":"approved"}]`)
	})

	t.Run("writes suggested changes the way each service reads them", func(t *testing.T) {
		for _, c := range []struct {
			kind  shared.ReviewFeaturesSuggestions
			lines []string
			want  string
		}{
			{shared.ReviewFeaturesSuggestionsGithub, []string{"a", "b"}, "```suggestion\na\nb\n```"},
			{shared.ReviewFeaturesSuggestionsGitlab, []string{"a", "b"}, "```suggestion:-1+0\na\nb\n```"},
			{shared.ReviewFeaturesSuggestionsGitlab, []string{"a"}, "```suggestion:-0+0\na\n```"},
		} {
			if got := shared.SuggestionBlock(c.kind, c.lines); got != c.want {
				t.Errorf("SuggestionBlock(%s, %q) = %q, want %q", c.kind, c.lines, got, c.want)
			}
		}
	})
}

// ── Against a fake GitLab ─────────────────────────────────────────────────────

const (
	glServer = "https://gitlab.example.com"
	glAPI    = glServer + "/api/v4"
	glP      = glAPI + "/projects/acme%2Fwidgets"
	glMRURL  = glP + "/merge_requests/7"
)

var glToken = "glpat-" + strings.Repeat("g", 26)

// glSetup is a service against a fake GitLab that answers its sign-in, and answer for the rest (ok false: 404).
func glSetup(t *testing.T, answer func(c call) (reply, bool)) *harness {
	t.Helper()
	h := setup(t, map[string]route{"GET " + glAPI + "/user": ok(obj("username", "mikel", "name", "Mikel Garcia"))})
	h.http.fallback = answer
	return h
}

func TestReviewingOnGitlab(t *testing.T) {
	t.Run("reads the review, places comments by both line numbers, replies, resolves and submits through draft notes", func(t *testing.T) {
		repo, base, head := reviewRepo(t)
		git(t, repo, "remote", "add", "origin", "git@gitlab.example.com:acme/widgets.git")
		drafts := []any{}
		nextDraft, failDraftAt := 50, 0
		mr := decode(t, glMR).(map[string]any)
		mr["sha"] = head
		mr["diff_refs"] = obj("base_sha", base, "start_sha", base, "head_sha", head)
		h := glSetup(t, func(c call) (reply, bool) {
			switch key := c.Method + " " + c.URL; {
			case key == "GET "+glMRURL:
				return reply{json: mr}, true
			case key == "GET "+glMRURL+"/discussions?per_page=100&page=1":
				return reply{json: decode(t, glDiscussions)}, true
			case key == "GET "+glMRURL+"/reviewers":
				return reply{json: []any{}}, true
			case key == "GET "+glMRURL+"/approvals":
				return reply{json: obj("approved_by", []any{})}, true
			case key == "GET "+glMRURL+"/draft_notes?per_page=100":
				return reply{json: drafts}, true
			case key == "GET "+glMRURL+"/commits?per_page=100":
				return reply{json: []any{}}, true
			case key == "POST "+glMRURL+"/draft_notes":
				if failDraftAt != 0 && nextDraft == failDraftAt {
					return reply{status: 400, json: obj("message", obj("base", []any{"Note is invalid"}))}, true
				}
				nextDraft++
				return reply{status: 201, json: obj("id", nextDraft-1)}, true
			case c.Method == "DELETE" && strings.HasPrefix(c.URL, glMRURL+"/draft_notes/"):
				return reply{status: 204, json: nil}, true
			case c.Method == "POST" || c.Method == "PUT":
				return reply{status: 201, json: obj("id", 1)}, true
			}
			return reply{}, false
		})
		_, err := h.s.ConnectGitlab(shared.GitlabConnect{URL: glServer, Token: glToken, RemoteHost: "gitlab.example.com"})
		must(t, err)
		h.http.reset()

		review, err := h.s.PullReview(repo, 7)
		must(t, err)
		// Both threads were written on other versions than this head: outdated here.
		same(t, pick(review.Threads, func(th shared.ReviewThread) []any { return []any{th.Outdated} }), `[[true],[true]]`)
		if review.HeadSha != head {
			t.Errorf("head %q", review.HeadSha)
		}

		act := func(a shared.ReviewAction) {
			t.Helper()
			must(t, h.s.PullReviewAction(repo, 7, a))
		}
		comment := func(path string, side shared.DiffSide, line, start int, body, commit string) shared.ReviewAction {
			return shared.ReviewAction{Kind: shared.ReviewActionKindComment, Commit: commit, Comment: &shared.DraftComment{Path: path, Side: side, Line: line, StartLine: start, Body: body}}
		}
		position := func() map[string]any {
			p, _ := bodyOf(h.http.last())["position"].(map[string]any)
			return p
		}
		// A kept line (new 10, old 8), then two lines from a kept one to an added one.
		sum := sha1.Sum([]byte("src/a.ts"))
		fileHash := hex.EncodeToString(sum[:])
		act(comment("src/a.ts", shared.DiffSideRight, 10, 0, "Why?", head))
		like(t, h.http.last(), `{"method":"POST","url":"`+glMRURL+`/discussions","auth":"Bearer `+glToken+`","body":{"body":"Why?","position":{"base_sha":"`+base+`","start_sha":"`+base+`","head_sha":"`+head+`","position_type":"text","old_path":"src/a.ts","new_path":"src/a.ts","old_line":8,"new_line":10}}}`)
		act(comment("src/a.ts", shared.DiffSideRight, 8, 6, "Both", head))
		same(t, position(), `{"base_sha":"`+base+`","start_sha":"`+base+`","head_sha":"`+head+`","position_type":"text","old_path":"src/a.ts","new_path":"src/a.ts","new_line":8,"line_range":{"start":{"line_code":"`+fileHash+`_6_6","type":"old","old_line":6,"new_line":6},"end":{"line_code":"`+fileHash+`_7_8","type":"new","new_line":8}}}`)
		// A removed line, in a renamed file.
		act(comment("new.txt", shared.DiffSideLeft, 2, 0, "Gone", head))
		like(t, position(), `{"old_path":"old.txt","new_path":"new.txt","old_line":2}`)
		if _, has := position()["new_line"]; has {
			t.Error("a removed line with a new line")
		}
		// Comments written on another version are not placed on this one.
		fails(t, h.s.PullReviewAction(repo, 7, comment("src/a.ts", shared.DiffSideRight, 3, 0, "x", sha40("e"))), "changed on GitLab")

		thread := strings.Repeat("d", 40)
		act(shared.ReviewAction{Kind: shared.ReviewActionKindReply, ThreadID: thread, CommentID: 102, Body: "Thanks"})
		like(t, h.http.last(), `{"method":"POST","url":"`+glMRURL+`/discussions/`+thread+`/notes","body":{"body":"Thanks"}}`)
		act(shared.ReviewAction{Kind: shared.ReviewActionKindResolve, ThreadID: thread, Resolved: true})
		like(t, h.http.last(), `{"method":"PUT","url":"`+glMRURL+`/discussions/`+thread+`","body":{"resolved":true}}`)
		act(shared.ReviewAction{Kind: shared.ReviewActionKindConversation, Body: "Looks good"})
		like(t, h.http.last(), `{"method":"POST","url":"`+glMRURL+`/notes","body":{"body":"Looks good"}}`)
		fails(t, h.s.PullReviewAction(repo, 7, shared.ReviewAction{Kind: shared.ReviewActionKindViewed, Path: "src/a.ts", Viewed: true}), "Adar keeps them")

		// Request changes: the summary and the comments as draft notes, published together with the reviewer state.
		h.http.reset()
		draft := shared.DraftComment{Path: "src/a.ts", Side: shared.DiffSideRight, Line: 3, Body: "Rename it"}
		act(shared.ReviewAction{Kind: shared.ReviewActionKindSubmit, Commit: head, Event: shared.ReviewEventRequestChanges, Body: "Two things", Comments: []shared.DraftComment{draft}})
		calls := h.http.all()
		same(t, paths(calls, glMRURL), `["GET ","GET /draft_notes?per_page=100","POST /draft_notes","POST /draft_notes","POST /draft_notes/bulk_publish"]`)
		if len(calls) == 5 {
			same(t, calls[2].Body, `{"note":"Two things"}`)
			like(t, calls[3].Body, `{"note":"Rename it","position":{"new_line":3,"old_path":"src/a.ts"}}`)
			if p, _ := bodyOf(calls[3])["position"].(map[string]any); p != nil {
				if _, has := p["old_line"]; has {
					t.Error("an added line with an old line")
				}
			}
			same(t, calls[4].Body, `{"reviewer_state":"requested_changes"}`)
		}

		// Approving with nothing to say: only the approval, of the head Adar showed.
		h.http.reset()
		act(shared.ReviewAction{Kind: shared.ReviewActionKindSubmit, Commit: head, Event: shared.ReviewEventApprove})
		calls = h.http.all()
		same(t, paths(calls, glMRURL), `["GET ","GET /draft_notes?per_page=100","POST /approve"]`)
		if len(calls) == 3 {
			same(t, calls[2].Body, `{"sha":"`+head+`"}`)
		}
		// …with a review started on GitLab's website: it is published first.
		drafts = []any{obj("id", 3)}
		h.http.reset()
		act(shared.ReviewAction{Kind: shared.ReviewActionKindSubmit, Commit: head, Event: shared.ReviewEventApprove})
		same(t, paths(h.http.all(), glMRURL), `["GET ","GET /draft_notes?per_page=100","POST /draft_notes/bulk_publish","POST /approve"]`)

		// A comment GitLab refuses: the drafts already made are taken back, nothing is published.
		drafts = []any{}
		failDraftAt = nextDraft + 1
		h.http.reset()
		err = h.s.PullReviewAction(repo, 7, shared.ReviewAction{Kind: shared.ReviewActionKindSubmit, Commit: head, Event: shared.ReviewEventComment, Body: "Summary", Comments: []shared.DraftComment{draft}})
		fails(t, err, "Note is invalid")
		same(t, paths(h.http.all(), glMRURL), `["GET ","GET /draft_notes?per_page=100","POST /draft_notes","POST /draft_notes","DELETE /draft_notes/`+itoa(failDraftAt-1)+`"]`)
	})

	t.Run("reads each open merge request’s activity once until it changes", func(t *testing.T) {
		repo := githubRepo(t, "git@gitlab.example.com:acme/widgets.git")
		updated := "2026-11-04T10:00:00Z"
		myState := "unreviewed"
		listed := func() map[string]any {
			m := decode(t, glMR).(map[string]any)
			m["updated_at"], m["user_notes_count"], m["detailed_merge_status"] = updated, 2, "mergeable"
			m["reviewers"] = []any{obj("username", "mikel", "name", "Mikel")}
			return m
		}
		h := glSetup(t, func(c call) (reply, bool) {
			switch key := c.Method + " " + c.URL; {
			case key == "GET "+glP:
				return reply{json: obj("default_branch", "main", "merge_method", "merge")}, true
			case key == "GET "+glP+"/merge_requests?state=opened&order_by=updated_at&sort=desc&per_page=50":
				return reply{json: []any{listed()}}, true
			case strings.HasPrefix(c.URL, glP+"/merge_requests?state="):
				return reply{json: []any{}}, true
			case key == "GET "+glMRURL:
				return reply{json: listed()}, true
			case key == "GET "+glMRURL+"/approvals":
				return reply{json: obj("approved_by", []any{})}, true
			case key == "GET "+glMRURL+"/notes?sort=desc&order_by=created_at&per_page=100":
				return reply{json: []any{obj("id", 1, "body", "Fixed", "system", false, "author", obj("username", "ane", "name", "Ane"), "created_at", "2026-11-04T09:00:00Z")}}, true
			case key == "GET "+glMRURL+"/commits?per_page=31":
				return reply{json: decode(t, glCommits)}, true
			case key == "GET "+glMRURL+"/versions":
				return reply{json: []any{obj("head_commit_sha", glHead, "created_at", "2026-11-03T06:05:00Z")}}, true
			case key == "GET "+glMRURL+"/reviewers":
				return reply{json: []any{obj("user", obj("username", "mikel", "name", "Mikel"), "state", myState)}}, true
			}
			return reply{}, false
		})
		_, err := h.s.ConnectGitlab(shared.GitlabConnect{URL: glServer, Token: glToken, RemoteHost: "gitlab.example.com"})
		must(t, err)
		first, err := h.s.PullRequests(repo)
		must(t, err)
		if first == nil || len(first.Pulls) == 0 {
			t.Fatalf("pulls %+v", first)
		}
		like(t, first.Pulls[0].Activity, `{"viewerReview":null,"others":[{"who":"ane","kind":"comment"}],"commits":[{"sha":"`+sha40("9")+`"},{"sha":"`+glHead+`"}]}`)
		if !first.Pulls[0].ReviewRequested {
			t.Error("review not requested")
		}
		notesAsked := func() int {
			n := 0
			for _, c := range h.http.all() {
				if strings.Contains(c.URL, "/notes?") {
					n++
				}
			}
			return n
		}
		if n := notesAsked(); n != 1 {
			t.Errorf("notes asked %d times", n)
		}
		_, err = h.s.PullRequests(repo)
		must(t, err)
		if n := notesAsked(); n != 1 {
			t.Errorf("notes asked %d times", n)
		}
		// Reviewed: no longer waiting for the user, until GitLab asks them again.
		updated = "2026-11-04T11:00:00Z"
		myState = "requested_changes"
		again, err := h.s.PullRequests(repo)
		must(t, err)
		if again != nil && len(again.Pulls) > 0 && again.Pulls[0].ReviewRequested {
			t.Error("still waiting for the user")
		}
		if n := notesAsked(); n != 2 {
			t.Errorf("notes asked %d times", n)
		}
	})
}
