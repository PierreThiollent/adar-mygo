package shared

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// GitlabTokenScope is the scope a personal access token needs: reading and writing merge requests goes through api.
const GitlabTokenScope = "api"

// GitlabUser is a GitLab user as the API names them.
type GitlabUser struct {
	Username string `json:"username"`
	Name     string `json:"name"`
}

// GitlabPipeline is a merge request's head pipeline: its status and its jobs.
type GitlabPipeline struct {
	Status string      `json:"status"`
	Jobs   []PullCheck `json:"jobs"`
}

// GitlabExtra is what Adar read besides the merge request itself.
type GitlabExtra struct {
	// Approvers are who approved it (GET …/approvals), or nil when not read.
	Approvers []GitlabUser `json:"approvers"`
	// Pipeline is its head pipeline, or nil when not read or there is none.
	Pipeline *GitlabPipeline `json:"pipeline"`
	// Fork is group/project of the fork it comes from, when it does and the fork could be read; nil otherwise.
	Fork *string `json:"fork"`
}

// gitlabSettled holds the detailed_merge_status values that do not block a merge (yet).
var gitlabSettled = map[string]bool{"mergeable": true, "checking": true, "unchecked": true, "preparing": true, "approvals_syncing": true, "": true}

// gitlabUnknown holds the detailed_merge_status values that do not tell whether it merges cleanly.
var gitlabUnknown = map[string]bool{"checking": true, "unchecked": true, "preparing": true, "approvals_syncing": true, "": true}

// gitlabBlockers says why GitLab would not merge it now (detailed_merge_status), in a few words each; base is the
// target branch.
var gitlabBlockers = map[string]func(base string) string{
	"ci_must_pass":                   func(string) string { return "The pipeline must succeed first" },
	"ci_still_running":               func(string) string { return "The pipeline is still running" },
	"discussions_not_resolved":       func(string) string { return "All threads must be resolved" },
	"draft_status":                   func(string) string { return "It is a draft" },
	"not_approved":                   func(string) string { return "It needs approval" },
	"requested_changes":              func(string) string { return "A reviewer requested changes" },
	"need_rebase":                    func(base string) string { return "It needs a rebase onto " + base },
	"conflict":                       func(base string) string { return "It conflicts with " + base },
	"merge_request_blocked":          func(string) string { return "Another merge request blocks it" },
	"jira_association_missing":       func(string) string { return "Its title or description must mention a Jira issue" },
	"status_checks_must_pass":        func(string) string { return "External status checks must pass" },
	"external_status_checks":         func(string) string { return "External status checks must pass" },
	"security_policy_violations":     func(string) string { return "Security policies must be satisfied" },
	"security_policy_pipeline_check": func(string) string { return "The pipelines of its last commit must succeed" },
	"locked_paths":                   func(string) string { return "Paths locked by others must be unlocked" },
	"locked_lfs_files":               func(string) string { return "LFS files locked by others must be unlocked" },
	"title_regex":                    func(string) string { return "Its title must match the project’s rule" },
	"merge_time":                     func(string) string { return "It cannot be merged before its scheduled time" },
	"commits_status":                 func(string) string { return "Its source branch must exist and have commits" },
	"not_open":                       func(string) string { return "It is not open" },
}

// GitlabFeatures is what a review on GitLab can do: GitLab keeps no Viewed marks Adar can read (Adar keeps them), comments span lines, suggestions are ```suggestion:-N+0.
var GitlabFeatures = ReviewFeatures{
	Viewed:      ReviewFeaturesViewedAdar,
	MultiLine:   true,
	Suggestions: func() *ReviewFeaturesSuggestions { s := ReviewFeaturesSuggestionsGitlab; return &s }(),
	Events:      []ReviewEvent{ReviewEventComment, ReviewEventApprove, ReviewEventRequestChanges},
}

// GitlabReviewAnswers is what Adar reads to show a merge request's review. Each answer is decoded JSON (any).
type GitlabReviewAnswers struct {
	// MR is GET /projects/:id/merge_requests/:iid.
	MR any `json:"mr"`
	// Discussions is GET …/discussions: line threads, the conversation and GitLab's system notes.
	Discussions any `json:"discussions"`
	// Reviewers is GET …/reviewers: each reviewer's state.
	Reviewers any `json:"reviewers"`
	// Approvals is GET …/approvals.
	Approvals any `json:"approvals"`
	// Drafts is GET …/draft_notes: the signed-in user's comments of a review started on GitLab's website.
	Drafts any `json:"drafts"`
	// Commits is GET …/commits (newest first): the commits system notes name by their short id.
	Commits any `json:"commits"`
	// Viewer is the signed-in user, or nil.
	Viewer *GitlabUser `json:"viewer"`
}

// GitlabActivityAnswers is what Adar reads of an open merge request for its dots: GET …/notes (newest first),
// …/commits and …/versions, each as decoded JSON.
type GitlabActivityAnswers struct {
	Notes    any `json:"notes"`
	Commits  any `json:"commits"`
	Versions any `json:"versions"`
}

var (
	gitlabApprovedRe      = regexp.MustCompile(`(?i)^approved this merge request$`)
	gitlabChangesRe       = regexp.MustCompile(`(?i)^requested changes\b`)
	gitlabReadyRe         = regexp.MustCompile(`(?i)^marked this merge request as \*\*ready\*\*$`)
	gitlabAskedRe         = regexp.MustCompile(`(?i)^requested review from (.+)$`)
	gitlabReviewerSplitRe = regexp.MustCompile(`,\s*|\s+and\s+`)
	gitlabReviewerNameRe  = regexp.MustCompile(`^[\w.-]+$`)
	gitlabAddedCommitsRe  = regexp.MustCompile(`(?i)^added \d+ (?:new )?commits?\b`)
	gitlabNoteCommitRe    = regexp.MustCompile(`<li>([0-9a-f]{7,40}) - (.*?)</li>`)
)

// GitlabUserOf reads a user of GitLab's answer (raw JSON).
func GitlabUserOf(v json.RawMessage) (GitlabUser, bool) {
	u := labUser(obj(v))
	return u, u.Username != ""
}

// labUser uses the username when GitLab provides no display name.
func labUser(u object) GitlabUser {
	name := u.s("username")
	if name == "" {
		return GitlabUser{}
	}
	return GitlabUser{Username: name, Name: cmp.Or(u.s("name"), name)}
}

// labMine matches the signed-in user by username, not display name.
func labMine(viewer *GitlabUser, name string) bool {
	return viewer != nil && name != "" && strings.EqualFold(name, viewer.Username)
}

// labApprovers unwraps the users in GitLab’s approvals response.
func labApprovers(o object) []GitlabUser {
	out := []GitlabUser{}
	for _, a := range o.list("approved_by") {
		if u := labUser(a.o("user")); u.Username != "" {
			out = append(out, u)
		}
	}
	return out
}

// labSubject uses the first message line when the title is absent.
func labSubject(c object) string {
	return shortText(cmp.Or(c.s("title"), firstLine(c.s("message"))), 300)
}

// messageFields preserves the server's field order in a validation error.
func messageFields(body json.RawMessage) []string {
	var b struct {
		Message json.RawMessage `json:"message"`
	}
	if json.Unmarshal(body, &b) != nil {
		return nil
	}
	dec := json.NewDecoder(bytes.NewReader(b.Message))
	if _, err := dec.Token(); err != nil {
		return nil
	}
	var fields []string
	for dec.More() {
		key, err := dec.Token()
		if err != nil {
			return nil
		}
		var value json.RawMessage
		if dec.Decode(&value) != nil {
			return nil
		}
		fields = append(fields, str(key))
	}
	return fields
}

// joinStrings joins only string entries in an error response.
func joinStrings(list []any, sep string) string {
	var parts []string
	for _, v := range list {
		if s, ok := v.(string); ok {
			parts = append(parts, s)
		}
	}
	return strings.Join(parts, sep)
}

// labVerdict recognises verdicts in GitLab system notes.
func labVerdict(body string) ReviewVerdict {
	line := strings.TrimSpace(firstLine(body))
	if gitlabApprovedRe.MatchString(line) {
		return "approved"
	}
	if gitlabChangesRe.MatchString(line) {
		return "changes-requested"
	}
	return ""
}

// labEvent maps system notes and attributes known commits to their push.
func labEvent(d *PullReviewData, n object, known []object, pushed map[string]bool) {
	body, at, who := n.s("body"), n.s("created_at"), n.o("author").s("username")
	line := strings.TrimSpace(firstLine(body))
	if v := labVerdict(body); v != "" {
		d.Reviews = append(d.Reviews, ReviewSummary{ID: fmt.Sprintf("note-%d", n.n("id")), Author: who, Verdict: v, SubmittedAt: at})
		return
	}
	if gitlabReadyRe.MatchString(line) {
		d.Timeline = append(d.Timeline, TimelineEvent{Kind: "ready", At: at, Actor: who})
		return
	}
	if m := gitlabAskedRe.FindStringSubmatch(line); m != nil {
		for _, part := range gitlabReviewerSplitRe.Split(m[1], -1) {
			name := strings.TrimPrefix(strings.TrimSpace(part), "@")
			if gitlabReviewerNameRe.MatchString(name) {
				d.Timeline = append(d.Timeline, TimelineEvent{Kind: "review-requested", At: at, Actor: who, Reviewer: name})
			}
		}
		return
	}
	if !gitlabAddedCommitsRe.MatchString(line) {
		return
	}
	event := TimelineEvent{Kind: "commits", At: at, Author: who}
	for _, m := range gitlabNoteCommitRe.FindAllStringSubmatch(body, -1) {
		for _, c := range known {
			sha := fullSHA(c.s("id"))
			if strings.HasPrefix(sha, m[1]) {
				subject := labSubject(c)
				if subject == "" {
					subject = shortText(strings.NewReplacer("&lt;", "<", "&gt;", ">", "&quot;", "\"", "&#39;", "'", "&amp;", "&").Replace(m[2]), 300)
				}
				event.Commits = append(event.Commits, TimelineCommit{SHA: sha, Subject: subject})
				pushed[sha] = true
				break
			}
		}
	}
	if len(event.Commits) > 0 {
		d.Timeline = append(d.Timeline, event)
	}
}

// GitlabErrorMessage returns what an error answer of GitLab says (raw JSON, its message a string, a list or fields),
// in words for a token that is wrong or lacks its scope; else fallback.
func GitlabErrorMessage(body json.RawMessage, fallback string) string {
	b := obj(body)
	if b.s("error") == "insufficient_scope" {
		return "the token lacks the " + cmp.Or(b.s("scope"), GitlabTokenScope) + " scope. Create a personal access token with the api scope."
	}
	m := b["message"]
	text := str(m)
	if text == "401 Unauthorized" {
		return "the token is wrong, expired or revoked"
	}
	if list := array(m); list != nil {
		text = joinStrings(list, "; ")
	}
	if fields := obj(m); fields != nil {
		var parts []string
		for _, field := range messageFields(body) {
			v := fields[field]
			said := str(v)
			if list := array(v); list != nil {
				said = joinStrings(list, ", ")
			}
			if field != "base" {
				said = strings.ReplaceAll(field, "_", " ") + " " + said
			}
			if said != "" {
				parts = append(parts, said)
			}
		}
		text = strings.Join(parts, "; ")
	}
	return cmp.Or(shortText(cmp.Or(text, b.s("error_description"), b.s("error")), 300), fallback)
}

// GitlabJobs maps a pipeline's jobs (raw JSON): allowed failures and manual jobs count as skipped, listed last.
func GitlabJobs(v json.RawMessage) []PullCheck {
	out := []PullCheck{}
	for _, j := range objects(v) {
		state := PullCheckState("running")
		switch j.s("status") {
		case "success":
			state = "passed"
		case "failed":
			state = "failed"
			if j.b("allow_failure") {
				state = "skipped"
			}
		case "canceled", "canceling":
			state = "failed"
		case "manual", "skipped":
			state = "skipped"
		}
		out = append(out, PullCheck{Name: cmp.Or(j.s("name"), "Job"), State: state, URL: webLink(j.s("web_url"))})
	}
	return out
}

// GitlabPull maps a merge request (raw JSON) with what other calls added; ok is false for what cannot be trusted.
func GitlabPull(v json.RawMessage, viewer *GitlabUser, extra GitlabExtra, repoURL string) (PullRequest, bool) {
	r := obj(v)
	p := emptyPull("gitlab")
	p.Number = r.n("iid")
	p.HeadRef = r.s("source_branch")
	p.BaseRef = r.s("target_branch")
	if p.Number == 0 || !IsSafeBranchName(p.HeadRef) || !IsSafeBranchName(p.BaseRef) {
		return PullRequest{}, false
	}
	p.Title = shortText(r.s("title"), MaxTitle*4)
	p.URL = fmt.Sprintf("%s/-/merge_requests/%d", repoURL, p.Number)
	p.State = "open"
	switch r.s("state") {
	case "merged", "closed":
		p.State = PullState(r.s("state"))
	default:
		if r.b("draft") || r.b("work_in_progress") {
			p.State = "draft"
		}
	}
	author := labUser(r.o("author"))
	p.Author = author.Username
	p.AuthorName = ptr(author.Name)
	p.ViewerIsAuthor = labMine(viewer, p.Author)
	p.HeadSha = fullSHA(r.s("sha"))
	if id := r.n("source_project_id"); id != 0 && id != r.n("target_project_id") {
		p.HeadFork = extra.Fork
		if p.HeadFork == nil {
			p.HeadFork = new("fork")
		}
	}
	p.CreatedAt = r.s("created_at")
	p.UpdatedAt = r.s("updated_at")
	approved := map[string]bool{}
	me := false
	for _, u := range extra.Approvers {
		approved[u.Username] = true
		me = me || labMine(viewer, u.Username)
		p.ApprovedBy = append(p.ApprovedBy, u.Name)
	}
	p.ApprovedBy = uniqueNames(p.ApprovedBy)
	status := r.s("detailed_merge_status")
	if r.b("has_conflicts") || status == "conflict" {
		p.Mergeable = "conflicts"
	} else if !gitlabUnknown[status] {
		p.Mergeable = "clean"
	}
	if p.State == "closed" || p.State == "merged" {
		p.ClosedAt = ptr(cmp.Or(r.s("merged_at"), r.s("closed_at"), p.UpdatedAt))
		return p, true
	}
	p.Body = shortText(r.s("description"), MaxBody)
	for _, n := range r.list("reviewers") {
		u := labUser(n)
		if u.Username == "" {
			continue
		}
		if !approved[u.Username] {
			p.ReviewRequests = append(p.ReviewRequests, u.Name)
		}
		if labMine(viewer, u.Username) && !me {
			p.ReviewRequested = true
		}
	}
	p.ReviewRequests = uniqueNames(p.ReviewRequests)
	if pipe := extra.Pipeline; pipe != nil {
		overall := "PENDING"
		switch pipe.Status {
		case "success":
			overall = "SUCCESS"
		case "failed", "canceled":
			overall = "FAILURE"
		case "skipped", "manual", "":
			overall = ""
		}
		p.Checks, p.CheckRuns = SummarizeChecks(pipe.Jobs, overall)
	}
	switch {
	case status == "requested_changes":
		p.Review = "changes-requested"
	case len(p.ApprovedBy) > 0:
		p.Review = "approved"
	case len(p.ReviewRequests) > 0 || status == "not_approved":
		p.Review = "review-required"
	}
	p.MergeBlocked = !gitlabSettled[status] && status != "conflict" && status != "draft_status"
	return p, true
}

// GitlabApprovers reads who approved a merge request (raw JSON).
func GitlabApprovers(v json.RawMessage) []GitlabUser {
	return labApprovers(obj(v))
}

// GitlabMergeMethods reads the merge methods a project allows (raw JSON).
func GitlabMergeMethods(project json.RawMessage) []MergeMethod {
	p := obj(project)
	base := MergeMethod("merge")
	if p.s("merge_method") == "ff" {
		base = "fast-forward"
	}
	switch p.s("squash_option") {
	case "always":
		return []MergeMethod{"squash"}
	case "default_on":
		return []MergeMethod{"squash", base}
	case "never":
		return []MergeMethod{base}
	}
	return []MergeMethod{base, "squash"}
}

// GitlabCommits maps a merge request's commits (raw JSON), dropping those without a full SHA.
func GitlabCommits(v json.RawMessage) []PullCommit {
	out := []PullCommit{}
	for _, c := range objects(v) {
		if sha := fullSHA(c.s("id")); sha != "" {
			out = append(out, PullCommit{SHA: sha, Subject: labSubject(c), Author: c.s("author_name")})
		}
	}
	return out
}

// GitlabMergeChecks says why a merge request cannot be merged yet (raw JSON).
func GitlabMergeChecks(mr json.RawMessage) MergeChecks {
	r := obj(mr)
	status := r.s("detailed_merge_status")
	reasons := []string{}
	if r.o("user")["can_merge"] == false {
		reasons = append(reasons, "You do not have permission to merge it")
	}
	if !gitlabSettled[status] {
		msg := "It cannot be merged yet"
		if blocker := gitlabBlockers[status]; blocker != nil {
			msg = blocker(cmp.Or(r.s("target_branch"), "the target branch"))
		}
		reasons = append(reasons, msg)
	}
	return MergeChecks{Blocked: len(reasons) > 0, Reasons: reasons, Conflicts: new(r.b("has_conflicts") || status == "conflict")}
}

// GitlabProtected returns the protected branches in GitLab's answer (raw JSON), valid names only.
func GitlabProtected(v json.RawMessage) []string {
	return protectedNames(v)
}

// GitlabReview maps GitLab's answers to a review; ok is false without a merge request.
func GitlabReview(a GitlabReviewAnswers) (PullReviewData, bool) {
	r := obj(a.MR)
	if r.n("iid") == 0 {
		return PullReviewData{}, false
	}
	d := emptyReview(GitlabFeatures)
	d.Number = r.n("iid")
	d.NodeID = strconv.Itoa(cmp.Or(r.n("id"), d.Number))
	d.Author = r.o("author").s("username")
	if a.Viewer != nil {
		d.Viewer = a.Viewer.Username
	}
	refs := r.o("diff_refs")
	d.HeadSha = cmp.Or(fullSHA(refs.s("head_sha")), fullSHA(r.s("sha")))
	d.BaseSha = cmp.Or(fullSHA(refs.s("start_sha")), fullSHA(refs.s("base_sha")))
	d.Title = r.s("title")
	d.Body = shortText(r.s("description"), MaxText)
	known := objects(a.Commits)
	pushed := map[string]bool{}
	for _, discussion := range objects(a.Discussions) {
		notes := discussion.list("notes")
		id := discussion.s("id")
		if len(notes) == 0 || id == "" {
			continue
		}
		first := notes[0]
		if first.b("system") {
			labEvent(&d, first, known, pushed)
			continue
		}
		var comments []ReviewComment
		for _, n := range notes {
			if n.b("system") || n.n("id") <= 0 {
				continue
			}
			who := n.o("author").s("username")
			comments = append(comments, ReviewComment{ID: n.n("id"), Author: who, Body: shortText(n.s("body"), MaxText), CreatedAt: n.s("created_at"), ViewerDidAuthor: labMine(a.Viewer, who)})
		}
		if first.s("type") != "DiffNote" {
			for _, c := range comments {
				d.Comments = append(d.Comments, ConversationComment(c))
			}
			continue
		}
		pos := first.o("position")
		path := cmp.Or(pos.s("new_path"), pos.s("old_path"))
		if cmp.Or(pos.s("position_type"), "text") != "text" || !IsSafePath(path) || len(comments) == 0 {
			continue
		}
		th := ReviewThread{ID: id, Path: path, Side: "RIGHT", Resolved: first.b("resolved"), CanResolve: first.b("resolvable"), CanReply: true, Comments: comments}
		field := "new_line"
		if positiveID(pos[field]) == nil {
			field = "old_line"
			th.Side = "LEFT"
		}
		th.OriginalLine = positiveID(pos[field])
		th.Outdated = d.HeadSha != "" && fullSHA(pos.s("head_sha")) != d.HeadSha
		if !th.Outdated {
			th.Line = th.OriginalLine
			if start := positiveID(pos.o("line_range").o("start")[field]); start != nil && th.Line != nil && *start < *th.Line {
				th.StartLine = start
			}
		}
		d.Threads = append(d.Threads, th)
	}
	opening := TimelineEvent{Kind: "commits", Author: d.Author, At: r.s("created_at")}
	for _, c := range slices.Backward(known) {
		if sha := fullSHA(c.s("id")); sha != "" && !pushed[sha] {
			if len(opening.Commits) == 0 {
				opening.At = cmp.Or(opening.At, c.s("created_at"), c.s("committed_date"))
			}
			opening.Commits = append(opening.Commits, TimelineCommit{SHA: sha, Subject: labSubject(c)})
		}
	}
	if len(opening.Commits) > 0 {
		d.Timeline = append(d.Timeline, opening)
	}
	d.sortReview()
	for _, u := range objects(a.Reviewers) {
		who := u.o("user").s("username")
		if who == "" || who == d.Author {
			continue
		}
		v := ReviewVerdict("requested")
		switch u.s("state") {
		case "approved":
			v = "approved"
		case "requested_changes":
			v = "changes-requested"
		case "reviewed":
			v = "commented"
		}
		d.setReviewer(who, v)
	}
	for _, u := range labApprovers(obj(a.Approvals)) {
		if u.Username != d.Author {
			d.setReviewer(u.Username, "approved")
		}
	}
	if count := len(objects(a.Drafts)); count > 0 {
		d.PendingOnService = &PullReviewPending{ID: "drafts", Comments: count}
	}
	return d, true
}

// GitlabActivity is the signed-in user's part in a merge request and what others said.
func GitlabActivity(a GitlabActivityAnswers, viewer *GitlabUser, baseRef string) PullActivity {
	out := emptyActivity()
	versions := objects(a.Versions)
	for _, n := range objects(a.Notes) {
		who, at := n.o("author").s("username"), n.s("created_at")
		if who == "" || at == "" {
			continue
		}
		mine := labMine(viewer, who)
		var v ReviewVerdict
		var sha string
		if n.b("system") {
			v = labVerdict(n.s("body"))
			if v == "" {
				continue
			}
		} else if mine && n.s("type") == "DiffNote" {
			v = "commented"
			sha = fullSHA(n.o("position").s("head_sha"))
		}
		if mine && v != "" && sha == "" {
			var latest string
			for _, ver := range versions {
				when := ver.s("created_at")
				if id := fullSHA(ver.s("head_commit_sha")); id != "" && when > latest && when <= at {
					latest, sha = when, id
				}
			}
		}
		out.record(who, at, mine, v, sha)
	}
	for _, c := range objects(a.Commits) {
		sha := fullSHA(c.s("id"))
		if sha == "" {
			continue
		}
		if len(out.Commits) >= MaxActivityCommits {
			out.MoreCommits = true
			break
		}
		out.Commits = append(out.Commits, PullActivityCommit{SHA: sha, At: cmp.Or(c.s("committed_date"), c.s("created_at")), BaseMerge: len(array(c["parent_ids"])) > 1 && IsBaseMerge(labSubject(c), baseRef)})
	}
	slices.Reverse(out.Commits)
	out.sortOthers()
	return out
}
