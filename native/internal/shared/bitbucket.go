package shared

import (
	"cmp"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// CloudTokenScopes are the scopes a Bitbucket Cloud API token needs for Adar's pull requests.
var CloudTokenScopes = []string{"read:user:bitbucket", "read:repository:bitbucket", "read:pullrequest:bitbucket", "write:pullrequest:bitbucket"}

// bitbucketScopedTokenHowto says how to make a token Bitbucket Cloud accepts (Atlassian's plain "Create API token"
// makes one without scopes). It names CloudTokenScopes in words.
const bitbucketScopedTokenHowto = "Create a new one with “Create API token with scopes”: choose Bitbucket and select read:user:bitbucket, read:repository:bitbucket, read:pullrequest:bitbucket and write:pullrequest:bitbucket."

// CloudViewer is the signed-in Cloud user, as GET /2.0/user answers.
type CloudViewer struct {
	UUID      string `json:"uuid"`
	AccountID string `json:"accountId"`
	Name      string `json:"name"`
}

// bitbucketCloudMethods maps Cloud's merge strategies onto Adar's merge methods.
var bitbucketCloudMethods = map[string]MergeMethod{
	"merge_commit":        MergeMethodMerge,
	"squash":              MergeMethodSquash,
	"fast_forward":        MergeMethodFastForward,
	"rebase_merge":        MergeMethodRebase,
	"rebase_fast_forward": MergeMethodRebase,
	"squash_fast_forward": MergeMethodSquash,
}

// BitbucketMergeMethods is the answer of CloudMergeMethods and ServerMergeMethods: the merge methods, the default
// first, and Bitbucket's id for each.
type BitbucketMergeMethods struct {
	Methods []MergeMethod          `json:"methods"`
	IDs     map[MergeMethod]string `json:"ids"`
}

// bitbucketServerMethods maps Data Center's merge strategies onto Adar's merge methods.
var bitbucketServerMethods = map[string]MergeMethod{
	"no-ff":          MergeMethodMerge,
	"ff":             MergeMethodMerge,
	"ff-only":        MergeMethodFastForward,
	"squash":         MergeMethodSquash,
	"squash-ff-only": MergeMethodSquash,
	"rebase-no-ff":   MergeMethodRebase,
	"rebase-ff-only": MergeMethodRebase,
}

// CloudFeatures is what a review on Bitbucket Cloud can do: it keeps no Viewed marks Adar can read, places comments on several lines and has no suggested changes.
var CloudFeatures = ReviewFeatures{
	Viewed:      ReviewFeaturesViewedAdar,
	MultiLine:   true,
	Suggestions: nil,
	Events:      []ReviewEvent{ReviewEventComment, ReviewEventApprove, ReviewEventRequestChanges},
}

// ServerFeatures is what a review on Bitbucket Data Center can do: one line per comment, suggested changes as ```suggestion.
var ServerFeatures = ReviewFeatures{
	Viewed:      ReviewFeaturesViewedAdar,
	MultiLine:   false,
	Suggestions: func() *ReviewFeaturesSuggestions { s := ReviewFeaturesSuggestionsGithub; return &s }(),
	Events:      []ReviewEvent{ReviewEventComment, ReviewEventApprove, ReviewEventRequestChanges},
}

// CloudReviewAnswers is what Adar reads to show a Cloud pull request's review.
type CloudReviewAnswers struct {
	// PR is GET …/pullrequests/{id}, as decoded JSON.
	PR any `json:"pr"`
	// Comments are GET …/comments, every page's values.
	Comments []map[string]any `json:"comments"`
	// Activity is GET …/activity values (approvals, changes requested).
	Activity []map[string]any `json:"activity"`
	// Commits are GET …/commits values, newest first.
	Commits []map[string]any `json:"commits"`
	// Viewer is the signed-in user, or nil.
	Viewer *CloudViewer `json:"viewer"`
}

// ServerReviewAnswers is what Adar reads to show a Data Center pull request's review.
type ServerReviewAnswers struct {
	// PR is GET …/pull-requests/{id}, as decoded JSON.
	PR any `json:"pr"`
	// Activities are GET …/activities values, newest first, every page read.
	Activities []map[string]any `json:"activities"`
	// Commits are GET …/commits values, newest first.
	Commits []map[string]any `json:"commits"`
	// Pending is GET …/review values: the signed-in user's comments of a review not finished yet, or nil when the
	// server has no reviews.
	Pending []map[string]any `json:"pending"`
	// Viewer is the signed-in user's name.
	Viewer string `json:"viewer"`
}

var (
	bitbucketHexSHARe       = regexp.MustCompile(`(?i)^[0-9a-f]{7,40}$`)
	bitbucketNoScopesRe     = regexp.MustCompile(`(?i)no bitbucket scopes`)
	bitbucketScopeRe        = regexp.MustCompile(`^[\w:.-]{1,60}$`)
	bitbucketRawEmailRe     = regexp.MustCompile(`\s*<[^>]*>$`)
	bitbucketCloudWrittenRe = regexp.MustCompile(`(?i):([0-9a-f]{7,40})(?:%0D|\r)`)
)

// BitbucketErrorMessage returns what an error answer of Bitbucket says (raw JSON), with how to make the right token when it lacks scopes; else fallback.
func BitbucketErrorMessage(body json.RawMessage, fallback string) string {
	r := obj(body)
	cloud := r.o("error")
	msg := shortText(strings.TrimSpace(cmp.Or(cloud.s("message"), r.s("message"))), 200)
	if bitbucketNoScopesRe.MatchString(msg) {
		return "this API token has no Bitbucket scopes. " + bitbucketScopedTokenHowto
	}
	var scopes []string
	for _, v := range array(cloud.o("detail")["required"]) {
		if s := str(v); bitbucketScopeRe.MatchString(s) {
			scopes = append(scopes, s)
			if len(scopes) == 6 {
				break
			}
		}
	}
	if len(scopes) > 0 {
		list := scopes[0]
		if n := len(scopes); n > 1 {
			list = strings.Join(scopes[:n-1], ", ") + " and " + scopes[n-1]
		}
		return strings.TrimSuffix(msg, ".") + ". It needs " + list + ". " + bitbucketScopedTokenHowto
	}
	var errors []string
	for _, e := range r.list("errors") {
		if m := e.s("message"); m != "" {
			errors = append(errors, m)
		}
	}
	text := cloud.s("message")
	if detail := cloud.s("detail"); detail != "" {
		if text != "" {
			text += ": "
		}
		text += detail
	}
	return cmp.Or(shortText(cmp.Or(text, strings.Join(errors, "; "), r.s("message")), 300), fallback)
}

// bbSHA accepts the short hashes returned by Bitbucket Cloud.
func bbSHA(s string) string {
	if bitbucketHexSHARe.MatchString(s) {
		return strings.ToLower(s)
	}
	return ""
}

// cloudName falls back to the public nickname.
func cloudName(u object) string { return cmp.Or(u.s("display_name"), u.s("nickname")) }

// cloudMine matches either stable identifier, never the display name.
func cloudMine(u object, v *CloudViewer) bool {
	return v != nil && (v.UUID != "" && v.UUID == u.s("uuid") || v.AccountID != "" && v.AccountID == u.s("account_id"))
}

// serverName falls back to the server login.
func serverName(u object) string { return cmp.Or(u.s("displayName"), u.s("name")) }

// serverMine matches a Data Center login or slug.
func serverMine(u object, v string) bool {
	return v != "" && (strings.EqualFold(v, u.s("name")) || strings.EqualFold(v, u.s("slug")))
}

// serverRepoKey identifies a repository across forks.
func serverRepoKey(ref object) string {
	r := ref.o("repository")
	return strings.ToLower(r.o("project").s("key") + "/" + r.s("slug"))
}

// finishBitbucket applies the common review and build rules to a Bitbucket request.
func finishBitbucket(p *PullRequest, r object, builds []PullCheck) {
	p.Title = shortText(r.s("title"), MaxTitle*4)
	p.State = "open"
	p.ApprovedBy = uniqueNames(p.ApprovedBy)
	p.ChangesRequestedBy = uniqueNames(p.ChangesRequestedBy)
	p.ReviewRequests = uniqueNames(p.ReviewRequests)
	switch {
	case r.s("state") == "MERGED":
		p.State = "merged"
	case r.s("state") == "DECLINED" || p.Provider == "bitbucket-cloud" && r.s("state") == "SUPERSEDED":
		p.State = "closed"
	case r.b("draft"):
		p.State = "draft"
	}
	if p.State == "merged" || p.State == "closed" {
		p.ClosedAt = ptr(p.UpdatedAt)
		if p.Provider == "bitbucket-server" {
			p.ClosedAt = ptr(cmp.Or(isoMillis(r.n("closedDate")), p.UpdatedAt))
		}
		p.ReviewRequested = false
		return
	}
	p.Body = shortText(r.s("description"), MaxBody)
	p.Checks, p.CheckRuns = SummarizeChecks(builds, "")
	switch {
	case len(p.ChangesRequestedBy) > 0:
		p.Review = "changes-requested"
	case len(p.ApprovedBy) > 0:
		p.Review = "approved"
	case len(p.ReviewRequests) > 0:
		p.Review = "review-required"
	}
}

// bbMethods prefers the configured strategy when several IDs implement one method.
func bbMethods(names []string, def string, methods map[string]MergeMethod) BitbucketMergeMethods {
	out := BitbucketMergeMethods{Methods: []MergeMethod{}, IDs: map[MergeMethod]string{}}
	if slices.Contains(names, def) {
		names = append([]string{def}, names...)
	}
	for _, name := range names {
		if method := methods[name]; method != "" && out.IDs[method] == "" {
			out.IDs[method] = name
			out.Methods = append(out.Methods, method)
		}
	}
	return out
}

// cloudAuthor omits the email from a raw commit author.
func cloudAuthor(u object) string {
	return cmp.Or(cloudName(u.o("user")), bitbucketRawEmailRe.ReplaceAllString(u.s("raw"), ""))
}

// bbCommits keeps only commits with complete IDs.
func bbCommits(list []object, cloud bool) []PullCommit {
	out := []PullCommit{}
	for _, c := range list {
		id, author := c.s("id"), serverName(c.o("author"))
		if cloud {
			id = c.s("hash")
			author = cloudAuthor(c.o("author"))
		}
		if sha := fullSHA(id); sha != "" {
			out = append(out, PullCommit{SHA: sha, Author: author, Subject: shortText(firstLine(c.s("message")), 300)})
		}
	}
	return out
}

// BuildRuns maps the build statuses of a commit (raw JSON page).
func BuildRuns(v json.RawMessage) []PullCheck {
	out := []PullCheck{}
	for _, b := range obj(v).list("values") {
		state := PullCheckState("failed")
		switch b.s("state") {
		case "SUCCESSFUL":
			state = "passed"
		case "INPROGRESS":
			state = "running"
		case "STOPPED":
			state = "skipped"
		}
		out = append(out, PullCheck{Name: cmp.Or(b.s("name"), b.s("key"), "Build"), State: state, URL: webLink(b.s("url"))})
	}
	return out
}

// CloudViewerOf reads the signed-in user of Bitbucket Cloud (raw JSON).
func CloudViewerOf(v json.RawMessage) (CloudViewer, bool) {
	u := obj(v)
	if u.s("uuid") == "" && u.s("account_id") == "" {
		return CloudViewer{}, false
	}
	return CloudViewer{UUID: u.s("uuid"), AccountID: u.s("account_id"), Name: cloudName(u)}, true
}

// CloudPull maps a Bitbucket Cloud pull request (raw JSON); builds nil when unknown.
func CloudPull(v json.RawMessage, viewer *CloudViewer, builds []PullCheck) (PullRequest, bool) {
	r := obj(v)
	p := emptyPull("bitbucket-cloud")
	src, dst := r.o("source"), r.o("destination")
	p.Number = r.n("id")
	p.URL, _ = HTTPSURL(r.o("links").o("html").s("href"))
	p.HeadRef = src.o("branch").s("name")
	p.BaseRef = dst.o("branch").s("name")
	if p.Number == 0 || p.URL == "" || !IsSafeBranchName(p.HeadRef) || !IsSafeBranchName(p.BaseRef) {
		return PullRequest{}, false
	}
	head, base := src.o("repository").s("full_name"), dst.o("repository").s("full_name")
	if head != "" && base != "" && head != base {
		p.HeadFork = &head
	}
	p.HeadSha = bbSHA(src.o("commit").s("hash"))
	p.CreatedAt = r.s("created_on")
	p.UpdatedAt = r.s("updated_on")
	p.OpenTasks = r.n("task_count")
	author := r.o("author")
	p.Author = cmp.Or(author.s("nickname"), cloudName(author))
	p.AuthorName = ptr(cloudName(author))
	p.ViewerIsAuthor = cloudMine(author, viewer)
	answered := false
	for _, item := range r.list("participants") {
		u := item.o("user")
		name := cloudName(u)
		if item.b("approved") || item.s("state") == "approved" {
			p.ApprovedBy = append(p.ApprovedBy, name)
		}
		if item.s("state") == "changes_requested" {
			p.ChangesRequestedBy = append(p.ChangesRequestedBy, name)
		}
		if cloudMine(u, viewer) && (item.b("approved") || item.s("state") != "") {
			answered = true
		}
	}
	for _, u := range r.list("reviewers") {
		name := cloudName(u)
		if !slices.Contains(p.ApprovedBy, name) && !slices.Contains(p.ChangesRequestedBy, name) {
			p.ReviewRequests = append(p.ReviewRequests, name)
		}
		if !answered && cloudMine(u, viewer) {
			p.ReviewRequested = true
		}
	}
	finishBitbucket(&p, r, builds)
	return p, true
}

// CloudMergeMethods lists a branch's merge strategies, the default first, with Bitbucket's ids.
func CloudMergeMethods(branch json.RawMessage) BitbucketMergeMethods {
	r := obj(branch)
	var names []string
	for _, v := range array(r["merge_strategies"]) {
		if s, ok := v.(string); ok {
			names = append(names, s)
		}
	}
	if len(names) == 0 {
		names = []string{"merge_commit", "squash", "fast_forward"}
	}
	return bbMethods(names, r.s("default_merge_strategy"), bitbucketCloudMethods)
}

// CloudCommits maps a page of commits (raw JSON), newest first.
func CloudCommits(v json.RawMessage) []PullCommit {
	return bbCommits(obj(v).list("values"), true)
}

// ServerPull maps a Bitbucket Data Center pull request (raw JSON).
func ServerPull(v json.RawMessage, viewer string, builds []PullCheck, repoURL string) (PullRequest, bool) {
	r := obj(v)
	p := emptyPull("bitbucket-server")
	p.Number = r.n("id")
	from, to := r.o("fromRef"), r.o("toRef")
	p.HeadRef = from.s("displayId")
	p.BaseRef = to.s("displayId")
	if p.Number == 0 || !IsSafeBranchName(p.HeadRef) || !IsSafeBranchName(p.BaseRef) {
		return PullRequest{}, false
	}
	p.URL = fmt.Sprintf("%s/pull-requests/%d", repoURL, p.Number)
	p.HeadSha = bbSHA(from.s("latestCommit"))
	if key := serverRepoKey(from); key != serverRepoKey(to) {
		p.HeadFork = &key
	}
	p.CreatedAt = isoMillis(r.n("createdDate"))
	p.UpdatedAt = isoMillis(r.n("updatedDate"))
	props := r.o("properties")
	p.OpenTasks = props.n("openTaskCount")
	switch props.o("mergeResult").s("outcome") {
	case "CLEAN":
		p.Mergeable = "clean"
	case "CONFLICTED":
		p.Mergeable = "conflicts"
	}
	author := r.o("author").o("user")
	p.Author = author.s("name")
	p.AuthorName = ptr(author.s("displayName"))
	p.ViewerIsAuthor = serverMine(author, viewer)
	for _, item := range r.list("reviewers") {
		u := item.o("user")
		name := serverName(u)
		switch item.s("status") {
		case "APPROVED":
			p.ApprovedBy = append(p.ApprovedBy, name)
		case "NEEDS_WORK":
			p.ChangesRequestedBy = append(p.ChangesRequestedBy, name)
		case "UNAPPROVED":
			p.ReviewRequests = append(p.ReviewRequests, name)
			p.ReviewRequested = p.ReviewRequested || serverMine(u, viewer)
		}
	}
	finishBitbucket(&p, r, builds)
	return p, true
}

// ServerMergeMethods reads a Data Center repository's merge strategies (raw JSON), the default first.
func ServerMergeMethods(v json.RawMessage) BitbucketMergeMethods {
	c := obj(v).o("mergeConfig")
	var names []string
	for _, s := range c.list("strategies") {
		if s["enabled"] != false {
			names = append(names, s.s("id"))
		}
	}
	out := bbMethods(names, c.o("defaultStrategy").s("id"), bitbucketServerMethods)
	if len(out.Methods) == 0 {
		out.Methods = []MergeMethod{"merge"}
		out.IDs["merge"] = "no-ff"
	}
	return out
}

// ServerCommits maps a page of Data Center commits (raw JSON).
func ServerCommits(v json.RawMessage) []PullCommit {
	return bbCommits(obj(v).list("values"), false)
}

// ServerMergeChecks says why a Data Center pull request cannot be merged (raw JSON).
func ServerMergeChecks(v json.RawMessage) MergeChecks {
	m := obj(v)
	var reasons []string
	for _, o := range m.list("vetoes") {
		reasons = append(reasons, cmp.Or(o.s("summaryMessage"), o.s("detailedMessage")))
	}
	out := MergeChecks{Blocked: m["canMerge"] == false, Reasons: uniqueNames(reasons)}
	if m.b("conflicted") || m.s("outcome") == "CONFLICTED" {
		out.Conflicts = new(true)
	} else if m["conflicted"] == false {
		out.Conflicts = new(false)
	}
	return out
}

// CloudProtected returns Bitbucket Cloud's protected branches (raw JSON).
func CloudProtected(v json.RawMessage) []string {
	var names []string
	for _, r := range obj(v).list("values") {
		if r.s("branch_match_kind") != "branching_model" {
			names = append(names, r.s("pattern"))
		}
	}
	return KeepPatterns(names, 200)
}

// ServerProtected returns Data Center's protected branches (raw JSON).
func ServerProtected(v json.RawMessage) []string {
	var names []string
	for _, r := range obj(v).list("values") {
		m := r.o("matcher")
		kind := m.o("type").s("id")
		if m["active"] != false && (kind == "BRANCH" || kind == "PATTERN") {
			names = append(names, branchName(m.s("id")))
		}
	}
	return KeepPatterns(names, 200)
}

// CloudReview maps Bitbucket Cloud's answers to a review; ok is false without a pull request.
func CloudReview(a CloudReviewAnswers) (PullReviewData, bool) {
	p := obj(a.PR)
	if p.n("id") == 0 {
		return PullReviewData{}, false
	}
	d := bbReview(p, CloudFeatures)
	d.Author = cloudName(p.o("author"))
	if a.Viewer != nil {
		d.Viewer = a.Viewer.Name
	}
	known := cloudHashes(a.Commits)
	d.HeadSha = expandHash(p.o("source").o("commit").s("hash"), known)
	live := map[int]object{}
	var order []int
	for _, c := range objects(a.Comments) {
		id := c.n("id")
		if id > 0 && !c.b("deleted") && !c.b("pending") {
			live[id] = c
			order = append(order, id)
		}
	}
	parents := map[int]int{}
	for id, c := range live {
		if parent := c.o("parent").n("id"); live[parent] != nil {
			parents[id] = parent
		}
	}
	roots, replies := commentGroups(order, live, parents)
	for _, root := range roots {
		id := root.n("id")
		inline := root.o("inline")
		path := inline.s("path")
		if inline != nil && !IsSafePath(path) {
			continue
		}
		list := replies[id]
		slices.SortStableFunc(list, func(a, b object) int { return strings.Compare(a.s("created_on"), b.s("created_on")) })
		var comments []ReviewComment
		for _, c := range append([]object{root}, list...) {
			u := c.o("user")
			note := ReviewComment{ID: c.n("id"), Author: cloudName(u), Body: shortText(c.o("content").s("raw"), MaxText), CreatedAt: c.s("created_on"), ViewerDidAuthor: cloudMine(u, a.Viewer)}
			if inline == nil {
				d.Comments = append(d.Comments, ConversationComment(note))
			} else {
				comments = append(comments, note)
			}
		}
		if inline == nil {
			continue
		}
		side, key := DiffSide("RIGHT"), "to"
		if positiveID(inline[key]) == nil {
			side, key = "LEFT", "from"
		}
		line := positiveID(inline[key])
		th := ReviewThread{
			ID:           idText(root["id"]),
			Path:         path,
			Side:         side,
			OriginalLine: line,
			Resolved:     root.o("resolution") != nil,
			Outdated:     inline.b("outdated") || line == nil,
			CanReply:     true,
			CanResolve:   true,
			Comments:     comments,
		}
		if !th.Outdated {
			th.Line = line
			if start := positiveID(inline["start_"+key]); start != nil && *start < *line {
				th.StartLine = start
			}
		}
		if written := cloudWritten(root); written != "" {
			th.WrittenOn = ptr(cmp.Or(expandHash(written, known), written))
		}
		d.Threads = append(d.Threads, th)
	}
	for _, e := range objects(a.Activity) {
		r, v := cloudVote(e)
		if at := r.s("date"); v != "" && at != "" {
			d.Reviews = append(d.Reviews, ReviewSummary{ID: string(v) + "-" + at, Author: cloudName(r.o("user")), Verdict: v, SubmittedAt: at})
		}
	}
	for _, u := range p.list("reviewers") {
		if name := cloudName(u); name != d.Author {
			d.setReviewer(name, "requested")
		}
	}
	for _, r := range p.list("participants") {
		name := cloudName(r.o("user"))
		if name == d.Author {
			continue
		}
		if r.b("approved") || r.s("state") == "approved" {
			d.setReviewer(name, "approved")
		} else if r.s("state") == "changes_requested" {
			d.setReviewer(name, "changes-requested")
		}
	}
	var commits []CommitAt
	for _, c := range slices.Backward(objects(a.Commits)) {
		if sha := fullSHA(c.s("hash")); sha != "" {
			commits = append(commits, CommitAt{SHA: sha, At: c.s("date"), Author: cloudAuthor(c.o("author")), Subject: firstLine(c.s("message"))})
		}
	}
	d.Timeline = CommitsTimeline(commits)
	d.sortReview()
	sortComments(d.Comments)
	return d, true
}

// bbReview initialises the shared fields of both Bitbucket review formats.
func bbReview(p object, features ReviewFeatures) PullReviewData {
	d := emptyReview(features)
	d.Number = p.n("id")
	d.NodeID = idText(p["id"])
	d.Title = p.s("title")
	d.Body = shortText(p.s("description"), MaxText)
	return d
}

// cloudHashes collects full IDs for resolving short hashes.
func cloudHashes(list []map[string]any) []string {
	var known []string
	for _, c := range list {
		if sha := fullSHA(str(c["hash"])); sha != "" {
			known = append(known, sha)
		}
	}
	return known
}

// expandHash resolves a prefix only among the request’s known commits.
func expandHash(prefix string, known []string) string {
	if len(prefix) >= 7 {
		for _, sha := range known {
			if strings.HasPrefix(sha, strings.ToLower(prefix)) {
				return sha
			}
		}
	}
	return ""
}

// cloudWritten reads the revision attached to a Cloud inline comment.
func cloudWritten(c object) string {
	m := bitbucketCloudWrittenRe.FindStringSubmatch(c.o("links").o("code").s("href"))
	if m == nil {
		return ""
	}
	return strings.ToLower(m[1])
}

// cloudVote recognises approvals and change requests in Cloud activity.
func cloudVote(e object) (object, ReviewVerdict) {
	if v := e.o("approval"); v != nil {
		return v, "approved"
	}
	if v := e.o("changes_requested"); v != nil {
		return v, "changes-requested"
	}
	return nil, ""
}

// serverVote translates Data Center review events.
func serverVote(action string) ReviewVerdict {
	switch action {
	case "APPROVED":
		return "approved"
	case "REVIEWED":
		return "changes-requested"
	case "REVIEW_FINISHED":
		return "commented"
	}
	return ""
}

// headAt finds the last known head at the time of a review.
func headAt(heads map[string]string, at string) string {
	var latest string
	for t := range heads {
		if t <= at && t > latest {
			latest = t
		}
	}
	return heads[latest]
}

// serverPush orders commits oldest first and omits those already assigned to a push.
func serverPush(list []object, skip map[string]bool) []TimelineCommit {
	var out []TimelineCommit
	for _, c := range slices.Backward(list) {
		if sha := fullSHA(c.s("id")); sha != "" && !skip[sha] {
			out = append(out, TimelineCommit{SHA: sha, Subject: shortText(firstLine(c.s("message")), 300)})
		}
	}
	return out
}

// bbActivity retains the latest commits and orders the displayed activity.
func bbActivity(out PullActivity, list []map[string]any, base string, limit int, cloud bool) PullActivity {
	for _, c := range objects(list) {
		sha := fullSHA(c.s("id"))
		at := isoMillis(cmp.Or(c.n("committerTimestamp"), c.n("authorTimestamp")))
		if cloud {
			sha = fullSHA(c.s("hash"))
			at = c.s("date")
		}
		if sha == "" {
			continue
		}
		if len(out.Commits) >= limit {
			out.MoreCommits = true
			break
		}
		out.Commits = append(out.Commits, PullActivityCommit{SHA: sha, At: at, BaseMerge: len(c.list("parents")) > 1 && IsBaseMerge(firstLine(c.s("message")), base)})
	}
	slices.Reverse(out.Commits)
	out.sortOthers()
	return out
}

// Follow parent links with a bound even if a service returns a cycle.
func commentGroups(order []int, notes map[int]object, parents map[int]int) ([]object, map[int][]object) {
	var roots []object
	replies := map[int][]object{}
	for _, id := range order {
		root := id
		for i := 0; i < 50 && parents[root] != 0; i++ {
			root = parents[root]
		}
		if root == id {
			roots = append(roots, notes[id])
		} else {
			replies[root] = append(replies[root], notes[id])
		}
	}
	return roots, replies
}

// serverThreads reconciles nested replies with comments also listed as separate events.
func serverThreads(d *PullReviewData, events []object, viewer string) {
	notes, anchors := map[int]object{}, map[int]object{}
	parents := map[int]int{}
	var order []int
	var walk func(object, int)
	walk = func(c object, parent int) {
		id := c.n("id")
		if id == 0 {
			return
		}
		if notes[id] == nil {
			notes[id] = c
			order = append(order, id)
		}
		if parent != 0 {
			parents[id] = parent
		}
		for _, child := range c.list("comments") {
			walk(child, id)
		}
	}
	for _, e := range events {
		if e.s("action") != "COMMENTED" {
			continue
		}
		c := e.o("comment")
		id := c.n("id")
		walk(c, c.o("parent").n("id"))
		if anchors[id] == nil {
			anchors[id] = e.o("commentAnchor")
			if anchors[id] == nil {
				anchors[id] = c.o("anchor")
			}
		}
	}
	roots, replies := commentGroups(order, notes, parents)
	for _, r := range roots {
		if r.s("state") == "PENDING" {
			continue
		}
		id := r.n("id")
		a := anchors[id]
		if a == nil {
			a = r.o("anchor")
		}
		path := cmp.Or(a.s("path"), a.o("path").s("toString"))
		if a != nil && !IsSafePath(path) {
			continue
		}
		line := positiveID(a["line"])
		list := replies[id]
		slices.SortStableFunc(list, func(x, y object) int { return cmp.Compare(x.n("createdDate"), y.n("createdDate")) })
		var comments []ReviewComment
		for _, c := range append([]object{r}, list...) {
			if c.s("state") == "PENDING" {
				continue
			}
			u := c.o("author")
			note := ReviewComment{ID: c.n("id"), Author: serverName(u), Body: shortText(c.s("text"), MaxText), CreatedAt: isoMillis(c.n("createdDate")), ViewerDidAuthor: serverMine(u, viewer)}
			if line == nil {
				d.Comments = append(d.Comments, ConversationComment(note))
			} else {
				comments = append(comments, note)
			}
		}
		if line == nil {
			continue
		}
		th := ReviewThread{ID: idText(r["id"]), Path: path, Side: "RIGHT", OriginalLine: line, Resolved: r.b("threadResolved"), CanResolve: true, CanReply: true, Comments: comments}
		if a.s("fileType") == "FROM" || a.s("lineType") == "REMOVED" {
			th.Side = "LEFT"
		}
		th.Outdated = a.b("orphaned") || r["anchored"] == false || cmp.Or(a.s("diffType"), "EFFECTIVE") != "EFFECTIVE"
		if !th.Outdated {
			th.Line = line
		}
		d.Threads = append(d.Threads, th)
	}
}

// CloudActivity is the signed-in user's part in a Bitbucket Cloud pull request and what others did.
func CloudActivity(activity, commitsNewestFirst []map[string]any, viewer *CloudViewer, baseRef string, maxCommits int) PullActivity {
	out := emptyActivity()
	known := cloudHashes(commitsNewestFirst)
	heads := map[string]string{}
	for _, e := range objects(activity) {
		u := e.o("update")
		if sha := expandHash(u.o("source").o("commit").s("hash"), known); sha != "" && u.s("date") != "" {
			heads[u.s("date")] = sha
		}
	}
	for _, e := range objects(activity) {
		r, v := cloudVote(e)
		if v != "" {
			if at := r.s("date"); at != "" {
				u := r.o("user")
				out.record(cloudName(u), at, cloudMine(u, viewer), v, headAt(heads, at))
			}
			continue
		}
		c := e.o("comment")
		at := c.s("created_on")
		if c.n("id") == 0 || at == "" || c.b("deleted") || c.b("pending") {
			continue
		}
		u := c.o("user")
		mine := cloudMine(u, viewer)
		sha := ""
		if mine && c.o("inline") != nil {
			v = "commented"
			sha = cmp.Or(expandHash(cloudWritten(c), known), headAt(heads, at))
		}
		out.record(cloudName(u), at, mine, v, sha)
	}
	return bbActivity(out, commitsNewestFirst, baseRef, maxCommits, true)
}

// ServerReview maps Bitbucket Data Center's answers to a review; ok is false without a pull request.
func ServerReview(a ServerReviewAnswers) (PullReviewData, bool) {
	p := obj(a.PR)
	if p.n("id") == 0 {
		return PullReviewData{}, false
	}
	d := bbReview(p, ServerFeatures)
	d.Author = serverName(p.o("author").o("user"))
	d.Viewer = a.Viewer
	d.HeadSha = fullSHA(p.o("fromRef").s("latestCommit"))
	d.BaseSha = fullSHA(p.o("toRef").s("latestCommit"))
	serverThreads(&d, objects(a.Activities), a.Viewer)
	pushed := map[string]bool{}
	for _, e := range objects(a.Activities) {
		at, who := isoMillis(e.n("createdDate")), serverName(e.o("user"))
		if at == "" {
			continue
		}
		action := e.s("action")
		switch action {
		case "APPROVED", "REVIEWED":
			d.Reviews = append(d.Reviews, ReviewSummary{ID: fmt.Sprintf("a%d", e.n("id")), Author: who, Verdict: serverVote(action), SubmittedAt: at})
		case "RESCOPED":
			added := serverPush(e.o("added").list("commits"), nil)
			for _, c := range added {
				pushed[c.SHA] = true
			}
			if len(added) > 0 {
				d.Timeline = append(d.Timeline, TimelineEvent{Kind: "commits", At: at, Author: who, Commits: added})
			} else if len(e.o("removed").list("commits")) > 0 {
				d.Timeline = append(d.Timeline, TimelineEvent{Kind: "force-push", At: at, Actor: who, Before: ptr(bbSHA(e.s("previousFromHash"))), After: ptr(bbSHA(e.s("fromHash")))})
			}
		case "UPDATED":
			for _, r := range e.list("addedReviewers") {
				d.Timeline = append(d.Timeline, TimelineEvent{Kind: "review-requested", At: at, Actor: who, Reviewer: serverName(r)})
			}
		case "MERGED", "DECLINED", "REOPENED":
			kind := TimelineEventKind(strings.ToLower(action))
			if action == "DECLINED" {
				kind = "closed"
			}
			d.Timeline = append(d.Timeline, TimelineEvent{Kind: kind, At: at, Actor: who})
		}
	}
	if opening := serverPush(objects(a.Commits), pushed); len(opening) > 0 {
		d.Timeline = append(d.Timeline, TimelineEvent{Kind: "commits", At: isoMillis(p.n("createdDate")), Author: d.Author, Commits: opening})
	}
	for _, r := range p.list("reviewers") {
		u := r.o("user")
		name := serverName(u)
		if serverMine(u, a.Viewer) && name != "" {
			d.Viewer = name
		}
		if name == "" || name == d.Author {
			continue
		}
		v := ReviewVerdict("requested")
		switch r.s("status") {
		case "APPROVED":
			v = "approved"
		case "NEEDS_WORK":
			v = "changes-requested"
		}
		d.Reviewers = append(d.Reviewers, PullReviewer{Login: name, Verdict: v})
	}
	pending := 0
	for _, t := range objects(a.Pending) {
		root := t.o("comment")
		if root == nil {
			root = t
		}
		for _, c := range append([]object{root}, root.list("comments")...) {
			if c.s("state") == "PENDING" {
				pending++
			}
		}
	}
	if pending > 0 {
		d.PendingOnService = &PullReviewPending{ID: "review", Comments: pending}
	}
	d.sortReview()
	sortComments(d.Comments)
	return d, true
}

// ServerActivity is the signed-in user's part in a Bitbucket Data Center pull request and what others did.
func ServerActivity(activities, commitsNewestFirst []map[string]any, viewer, baseRef string, maxCommits int) PullActivity {
	out := emptyActivity()
	heads := map[string]string{}
	for _, e := range objects(activities) {
		if action := e.s("action"); action == "RESCOPED" || action == "OPENED" {
			if sha := fullSHA(e.s("fromHash")); sha != "" {
				heads[isoMillis(e.n("createdDate"))] = sha
			}
		}
	}
	for _, e := range objects(activities) {
		at := isoMillis(e.n("createdDate"))
		if at == "" {
			continue
		}
		u := e.o("user")
		mine := serverMine(u, viewer)
		v := serverVote(e.s("action"))
		sha := ""
		if v != "" {
			if !mine && v == "commented" {
				continue
			}
			sha = headAt(heads, at)
		} else {
			if e.s("action") != "COMMENTED" || cmp.Or(e.s("commentAction"), "ADDED") != "ADDED" || e.o("comment").s("state") == "PENDING" {
				continue
			}
			if anchor := e.o("commentAnchor"); mine && positiveID(anchor["line"]) != nil {
				v = "commented"
				sha = cmp.Or(fullSHA(anchor.s("toHash")), headAt(heads, at))
			}
		}
		out.record(serverName(u), at, mine, v, sha)
	}
	return bbActivity(out, commitsNewestFirst, baseRef, maxCommits, false)
}
