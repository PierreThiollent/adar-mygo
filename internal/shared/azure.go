package shared

import (
	"cmp"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// AzureTokenScope is the scope a personal access token needs: Code, read and write.
const AzureTokenScope = "Code (Read & write)"

// AzureAPIVersion is the Azure Repos REST API version Adar asks for.
const AzureAPIVersion = "7.1"

// AzureUser is who a token belongs to (GET {org}/_apis/connectionData).
type AzureUser struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Login is the sign-in name (usually an email).
	Login string `json:"login"`
}

// AzureRepo is the repository (GET {org}/{project}/_apis/git/repositories/{repo}).
type AzureRepo struct {
	ID            string `json:"id"`
	ProjectID     string `json:"projectId"`
	DefaultBranch string `json:"defaultBranch"`
	// WebURL is the repository's web page (https only), or nil.
	WebURL *string `json:"webUrl"`
}

// AzureExtra is what Adar read besides the pull request itself.
type AzureExtra struct {
	// Checks are the statuses and build policies, or nil when not read.
	Checks []PullCheck `json:"checks"`
	// Evaluations are its policies' evaluations (decoded JSON), or nil when not read.
	Evaluations json.RawMessage `json:"evaluations"`
}

// AzureMergeStrategy is how Adar's merge methods are asked for (completionOptions.mergeStrategy).
var AzureMergeStrategy = map[MergeMethod]string{
	MergeMethodMerge:  "noFastForward",
	MergeMethodSquash: "squash",
	MergeMethodRebase: "rebase",
}

// azureScope is a branch a policy applies to ({ refName, matchKind: exact | prefix, repositoryId }).
type azureScope struct {
	Pattern string
	Applies func(repoID, branch string) bool
}

// AzureFeatures is what a review on Azure DevOps can do: it keeps no Viewed marks Adar can read, comments span lines, suggested changes are ```suggestion.
var AzureFeatures = ReviewFeatures{
	Viewed:      ReviewFeaturesViewedAdar,
	MultiLine:   true,
	Suggestions: func() *ReviewFeaturesSuggestions { s := ReviewFeaturesSuggestionsGithub; return &s }(),
	Events:      []ReviewEvent{ReviewEventComment, ReviewEventApprove, ReviewEventRequestChanges},
}

// AzureVotes are the votes Adar casts: Approved, and Waiting for author for changes.
var AzureVotes = map[ReviewEvent]int{
	ReviewEventApprove:        10,
	ReviewEventRequestChanges: -5,
}

// AzureReviewAnswers is what Adar reads to show a pull request's review. Each answer is decoded JSON (any).
type AzureReviewAnswers struct {
	// PR is GET …/pullrequests/{id}.
	PR any `json:"pr"`
	// Threads is GET …/pullRequests/{id}/threads.
	Threads any `json:"threads"`
	// Iterations is GET …/pullRequests/{id}/iterations?includeCommits=true: each push, with its commits.
	Iterations any `json:"iterations"`
	// Viewer is the signed-in user, or nil.
	Viewer *AzureUser `json:"viewer"`
}

// azureResolved holds the thread states that count as resolved (fixed, won't fix, closed, by design).
var azureResolved = map[string]bool{"fixed": true, "wontFix": true, "closed": true, "byDesign": true, "2": true, "3": true, "4": true, "5": true}

// azureIterationCommit is a commit of an iteration.
type azureIterationCommit struct {
	SHA     string
	Subject string
}

// azureIteration is an iteration (push): when, by whom, its head and its commits.
type azureIteration struct {
	ID      int
	At      string
	Author  string
	Head    string
	Commits []azureIterationCommit
}

var (
	azureAnonymousRe  = regexp.MustCompile(`(?i)^anonymous$`)
	azureTFPrefixRe   = regexp.MustCompile(`^TF\d+:\s*`)
	azurePrefixKindRe = regexp.MustCompile(`(?i)^prefix$`)
)

// AzureUserOf reads who a token belongs to (raw JSON); ok is false for an anonymous answer.
func AzureUserOf(v json.RawMessage) (AzureUser, bool) {
	u := obj(v).o("authenticatedUser")
	login := u.o("properties").o("Account").s("$value")
	name := cmp.Or(u.s("providerDisplayName"), login)
	if u.s("id") == "" || login == "" || azureAnonymousRe.MatchString(name) {
		return AzureUser{}, false
	}
	return AzureUser{ID: u.s("id"), Name: name, Login: login}, true
}

// azureValues accepts a list or an Azure page wrapped in value.
func azureValues(v any) []object {
	if raw, ok := v.(json.RawMessage); ok {
		v = decode(raw)
	}
	if o := obj(v); o != nil {
		v = o["value"]
	}
	return objects(v)
}

// branchName removes the local ref namespace.
func branchName(ref string) string { return strings.TrimPrefix(ref, "refs/heads/") }

// azureWho uses the account name if no display name is available.
func azureWho(u object) string { return cmp.Or(u.s("displayName"), u.s("uniqueName")) }

// azureMine matches Azure identities by ID.
func azureMine(v *AzureUser, u object) bool { return v != nil && strings.EqualFold(v.ID, u.s("id")) }

// azureVerdict maps positive and negative votes to verdicts.
func azureVerdict(vote int) ReviewVerdict {
	if vote >= 5 {
		return "approved"
	}
	if vote <= -5 {
		return "changes-requested"
	}
	return ""
}

// azureThreadIteration identifies the version of the diff on which a comment was made.
func azureThreadIteration(t object) int {
	return t.o("pullRequestThreadContext").o("iterationContext").n("secondComparingIteration")
}

// azureThreadVote reads vote updates from system thread properties.
func azureThreadVote(t object) ReviewVerdict {
	props := t.o("properties")
	if props.o("CodeReviewThreadType").s("$value") != "VoteUpdate" {
		return ""
	}
	vote, _ := strconv.Atoi(idText(props.o("CodeReviewVoteResult")["$value"]))
	return azureVerdict(vote)
}

// azureNotes drops deleted threads and comments.
func azureNotes(t object, requireID bool) []object {
	if t.b("isDeleted") {
		return nil
	}
	return slices.DeleteFunc(azureValues(t["comments"]), func(n object) bool { return n.b("isDeleted") || requireID && n.n("id") <= 0 })
}

// azureIterations orders pushes by iteration and their commits chronologically.
func azureIterations(v any) []azureIteration {
	var out []azureIteration
	for _, r := range azureValues(v) {
		if r.n("id") <= 0 {
			continue
		}
		i := azureIteration{ID: r.n("id"), At: r.s("createdDate"), Author: azureWho(r.o("author")), Head: fullSHA(r.o("sourceRefCommit").s("commitId"))}
		for _, c := range azureValues(r["commits"]) {
			if sha := fullSHA(c.s("commitId")); sha != "" {
				i.Commits = append(i.Commits, azureIterationCommit{SHA: sha, Subject: shortText(firstLine(c.s("comment")), 300)})
			}
		}
		slices.Reverse(i.Commits)
		out = append(out, i)
	}
	slices.SortStableFunc(out, func(a, b azureIteration) int { return cmp.Compare(a.ID, b.ID) })
	return out
}

// azureScopes limits policy scopes to this repository and local branches.
func azureScopes(settings object, repoID string) []azureScope {
	var out []azureScope
	for _, s := range azureValues(settings["scope"]) {
		repo := s.s("repositoryId")
		name, ok := strings.CutPrefix(s.s("refName"), "refs/heads/")
		if !ok || repo != "" && repo != repoID {
			continue
		}
		prefix := azurePrefixKindRe.MatchString(s.s("matchKind"))
		pattern := name
		if prefix {
			pattern = strings.TrimSuffix(name, "/") + "/*"
		}
		out = append(out, azureScope{Pattern: pattern, Applies: func(id, branch string) bool {
			return (repo == "" || id == repo) && (name == branch || prefix && strings.HasPrefix(branch, name))
		}})
	}
	return out
}

// azureChecksFor combines blocking policies, votes and conflicts.
func azureChecksFor(p object, eval any) MergeChecks {
	var reasons []string
	for _, e := range azureValues(eval) {
		reasons = append(reasons, policyReason(e))
	}
	reasons = uniqueNames(reasons)
	if p.b("isDraft") {
		reasons = append([]string{"It is a draft"}, reasons...)
	}
	for _, u := range azureValues(p["reviewers"]) {
		if u.n("vote") == -10 {
			reasons = append(reasons, "A reviewer rejected it")
			break
		}
	}
	conflicts := p.s("mergeStatus") == "conflicts"
	if conflicts {
		reasons = append(reasons, "It conflicts with "+cmp.Or(branchName(p.s("targetRefName")), "the target branch"))
	}
	return MergeChecks{Blocked: len(reasons) > 0, Reasons: reasons, Conflicts: &conflicts}
}

// policyReason explains a blocking policy that has not passed.
func policyReason(e object) string {
	c, status := e.o("configuration"), e.s("status")
	if c["isEnabled"] == false || c["isBlocking"] == false || status == "approved" || status == "notApplicable" {
		return ""
	}
	kind, name := c.o("type").s("displayName"), c.o("settings").s("displayName")
	switch kind {
	case "Minimum number of reviewers":
		return "It needs more approvals"
	case "Required reviewers":
		return "Required reviewers have not approved it"
	case "Comment requirements":
		return "All comments must be resolved"
	case "Work item linking":
		return "It must be linked to a work item"
	case "Build":
		name = cmp.Or(name, "The build")
		if status == "rejected" || status == "broken" {
			return name + " failed"
		}
		return name + " must succeed first"
	case "Status":
		return cmp.Or(name, "A required status") + " must succeed first"
	case "Require a merge strategy":
		return ""
	case "":
		return "A branch policy is not met yet"
	default:
		return kind + ": not met yet"
	}
}

// AzureErrorMessage returns what an error answer of Azure DevOps says (raw JSON), without its TF code; else fallback.
func AzureErrorMessage(body json.RawMessage, fallback string) string {
	return cmp.Or(shortText(azureTFPrefixRe.ReplaceAllString(obj(body).s("message"), ""), 300), fallback)
}

// AzureRepoOf reads a repository (raw JSON).
func AzureRepoOf(v json.RawMessage) (AzureRepo, bool) {
	r := obj(v)
	id, project := r.s("id"), r.o("project").s("id")
	if id == "" || project == "" {
		return AzureRepo{}, false
	}
	return AzureRepo{ID: id, ProjectID: project, DefaultBranch: cmp.Or(branchName(r.s("defaultBranch")), "main"), WebURL: webLink(r.s("webUrl"))}, true
}

// AzureChecks reads checks from a pull request's statuses (the latest of each) and its build policies; buildsURL "" when unknown.
func AzureChecks(statuses, evaluations json.RawMessage, buildsURL string) []PullCheck {
	out := []PullCheck{}
	byName := map[string]int{}
	put := func(c PullCheck) {
		if i, ok := byName[c.Name]; ok {
			out[i] = c
			return
		}
		byName[c.Name] = len(out)
		out = append(out, c)
	}
	for _, s := range azureValues(statuses) {
		c := s.o("context")
		name := strings.Trim(c.s("genre")+"/"+c.s("name"), "/")
		state := PullCheckState("running")
		switch s.s("state") {
		case "succeeded":
			state = "passed"
		case "failed", "error":
			state = "failed"
		case "notApplicable":
			state = "skipped"
		}
		put(PullCheck{Name: cmp.Or(name, s.s("description"), "Status"), State: state, URL: webLink(s.s("targetUrl"))})
	}
	for _, e := range azureValues(evaluations) {
		config := e.o("configuration")
		if config["isEnabled"] == false || config.o("type").s("displayName") != "Build" {
			continue
		}
		c := PullCheck{Name: cmp.Or(config.o("settings").s("displayName"), "Build"), State: "running"}
		switch e.s("status") {
		case "approved":
			c.State = "passed"
		case "rejected", "broken":
			c.State = "failed"
		case "notApplicable":
			c.State = "skipped"
		}
		if id := e.o("context").n("buildId"); id != 0 && buildsURL != "" {
			c.URL = ptr(fmt.Sprintf("%s?buildId=%d", buildsURL, id))
		}
		put(c)
	}
	return out
}

// AzureMergeChecks says why a pull request would not complete (raw JSON).
func AzureMergeChecks(pr, evaluations json.RawMessage) MergeChecks {
	return azureChecksFor(obj(pr), evaluations)
}

// AzurePull maps a pull request (raw JSON): votes, required reviewers, forks, states and links.
func AzurePull(v json.RawMessage, viewer string, extra AzureExtra, repoURL string) (PullRequest, bool) {
	r := obj(v)
	p := emptyPull("azure")
	p.Number = r.n("pullRequestId")
	p.HeadRef = branchName(r.s("sourceRefName"))
	p.BaseRef = branchName(r.s("targetRefName"))
	if p.Number == 0 || !IsSafeBranchName(p.HeadRef) || !IsSafeBranchName(p.BaseRef) {
		return PullRequest{}, false
	}
	p.Title = shortText(r.s("title"), MaxTitle*4)
	p.URL = fmt.Sprintf("%s/pullrequest/%d", repoURL, p.Number)
	p.State = "open"
	switch r.s("status") {
	case "completed":
		p.State = "merged"
	case "abandoned":
		p.State = "closed"
	default:
		if r.b("isDraft") {
			p.State = "draft"
		}
	}
	author := r.o("createdBy")
	p.Author = author.s("uniqueName")
	p.AuthorName = ptr(author.s("displayName"))
	p.ViewerIsAuthor = viewer != "" && strings.EqualFold(viewer, author.s("id"))
	p.HeadSha = fullSHA(r.o("lastMergeSourceCommit").s("commitId"))
	fork := r.o("forkSource").o("repository")
	if fork.s("name") != "" {
		p.HeadFork = ptr(cmp.Or(fork.o("project").s("name"), "fork") + "/" + fork.s("name"))
	}
	p.CreatedAt = r.s("creationDate")
	p.UpdatedAt = cmp.Or(r.s("closedDate"), p.CreatedAt)
	switch r.s("mergeStatus") {
	case "conflicts":
		p.Mergeable = "conflicts"
	case "succeeded":
		p.Mergeable = "clean"
	}
	open := p.State == "open" || p.State == "draft"
	required := false
	for _, u := range azureValues(r["reviewers"]) {
		if u.b("isContainer") {
			continue
		}
		name, vote := azureWho(u), u.n("vote")
		required = required || u.b("isRequired") && vote < 5
		switch {
		case vote >= 5:
			p.ApprovedBy = append(p.ApprovedBy, name)
		case vote <= -5:
			p.ChangesRequestedBy = append(p.ChangesRequestedBy, name)
		case vote == 0 && open:
			p.ReviewRequests = append(p.ReviewRequests, name)
			if viewer != "" && strings.EqualFold(viewer, u.s("id")) {
				p.ReviewRequested = true
			}
		}
	}
	p.ApprovedBy = uniqueNames(p.ApprovedBy)
	p.ChangesRequestedBy = uniqueNames(p.ChangesRequestedBy)
	p.ReviewRequests = uniqueNames(p.ReviewRequests)
	if !open {
		p.ClosedAt = ptr(r.s("closedDate"))
		return p, true
	}
	p.Body = shortText(r.s("description"), MaxBody)
	p.Checks, p.CheckRuns = SummarizeChecks(extra.Checks, "")
	if eval := decode(extra.Evaluations); eval != nil {
		p.MergeBlocked = azureChecksFor(r, eval).Blocked
	}
	switch {
	case len(p.ChangesRequestedBy) > 0:
		p.Review = "changes-requested"
	case len(p.ApprovedBy) > 0 && !required:
		p.Review = "approved"
	case len(p.ReviewRequests) > 0:
		p.Review = "review-required"
	case len(p.ApprovedBy) > 0:
		p.Review = "approved"
	}
	return p, true
}

// AzureCommits maps a pull request's commits (raw JSON).
func AzureCommits(v json.RawMessage) []PullCommit {
	out := []PullCommit{}
	for _, c := range azureValues(v) {
		if sha := fullSHA(c.s("commitId")); sha != "" {
			out = append(out, PullCommit{SHA: sha, Author: c.o("author").s("name"), Subject: shortText(firstLine(c.s("comment")), 300)})
		}
	}
	return out
}

// AzureMergeMethods reads the merge strategies a branch's policies allow (raw JSON).
func AzureMergeMethods(configurations json.RawMessage, repoID, branch string) []MergeMethod {
	for _, c := range azureValues(configurations) {
		if c["isEnabled"] == false || c.o("type").s("displayName") != "Require a merge strategy" {
			continue
		}
		s := c.o("settings")
		for _, scope := range azureScopes(s, repoID) {
			if !scope.Applies(repoID, branch) {
				continue
			}
			var methods []MergeMethod
			if s.b("allowNoFastForward") {
				methods = append(methods, "merge")
			}
			if s.b("allowSquash") || s.b("useSquashMerge") {
				methods = append(methods, "squash")
			}
			if s.b("allowRebase") {
				methods = append(methods, "rebase")
			}
			if len(methods) > 0 {
				return methods
			}
		}
	}
	return []MergeMethod{"merge", "squash", "rebase"}
}

// AzureProtected returns the branches (and prefixes, as name/*) that policies protect (raw JSON).
func AzureProtected(configurations json.RawMessage, repoID string) []string {
	var patterns []string
	for _, c := range azureValues(configurations) {
		if c["isEnabled"] == false || c["isBlocking"] == false {
			continue
		}
		for _, s := range azureScopes(c.o("settings"), repoID) {
			patterns = append(patterns, s.Pattern)
		}
	}
	return KeepPatterns(patterns, 200)
}

// AzureReview maps Azure DevOps' answers to a review; ok is false without a pull request.
func AzureReview(a AzureReviewAnswers) (PullReviewData, bool) {
	p := obj(a.PR)
	if p.n("pullRequestId") == 0 {
		return PullReviewData{}, false
	}
	d := emptyReview(AzureFeatures)
	d.Number = p.n("pullRequestId")
	d.NodeID = strconv.Itoa(d.Number)
	if a.Viewer != nil {
		d.Viewer = a.Viewer.Name
	}
	d.Author = azureWho(p.o("createdBy"))
	d.Title = p.s("title")
	d.Body = shortText(p.s("description"), MaxText)
	d.HeadSha = fullSHA(p.o("lastMergeSourceCommit").s("commitId"))
	d.BaseSha = fullSHA(p.o("lastMergeTargetCommit").s("commitId"))
	heads := map[int]string{}
	for _, i := range azureIterations(a.Iterations) {
		heads[i.ID] = i.Head
		if len(i.Commits) > 0 {
			e := TimelineEvent{Kind: "commits", At: i.At, Author: i.Author}
			for _, c := range i.Commits {
				e.Commits = append(e.Commits, TimelineCommit(c))
			}
			d.Timeline = append(d.Timeline, e)
		}
	}
	for _, t := range azureValues(a.Threads) {
		notes := azureNotes(t, true)
		if t.n("id") == 0 || len(notes) == 0 {
			continue
		}
		first := notes[0]
		if first.s("commentType") == "system" {
			if v := azureThreadVote(t); v != "" && first.s("publishedDate") != "" {
				d.Reviews = append(d.Reviews, ReviewSummary{ID: "t" + idText(t["id"]), Author: azureWho(first.o("author")), Verdict: v, SubmittedAt: first.s("publishedDate")})
			}
			continue
		}
		ctx := t.o("threadContext")
		path := strings.TrimPrefix(ctx.s("filePath"), "/")
		if path != "" && !IsSafePath(path) {
			continue
		}
		side, key := DiffSide("LEFT"), "leftFile"
		if ctx.o("rightFileStart") != nil {
			side, key = "RIGHT", "rightFile"
		}
		start := positiveID(ctx.o(key + "Start")["line"])
		end := cmp.Or(positiveID(ctx.o(key + "End")["line"]), start)
		var comments []ReviewComment
		for _, n := range notes {
			u := n.o("author")
			c := ReviewComment{ID: n.n("id"), Author: azureWho(u), Body: shortText(n.s("content"), MaxText), CreatedAt: n.s("publishedDate"), ViewerDidAuthor: azureMine(a.Viewer, u)}
			if path == "" || end == nil {
				d.Comments = append(d.Comments, ConversationComment(c))
			} else {
				comments = append(comments, c)
			}
		}
		if len(comments) == 0 {
			continue
		}
		if start != nil && *start >= *end {
			start = nil
		}
		th := ReviewThread{
			ID:           idText(t["id"]),
			Path:         path,
			Side:         side,
			Line:         end,
			OriginalLine: end,
			StartLine:    start,
			Resolved:     azureResolved[t.s("status")],
			CanResolve:   true,
			CanReply:     true,
			Comments:     comments,
		}
		if head, ok := heads[azureThreadIteration(t)]; ok {
			th.WrittenOn = &head
		}
		d.Threads = append(d.Threads, th)
	}
	for _, u := range azureValues(p["reviewers"]) {
		name := azureWho(u)
		if !u.b("isContainer") && name != "" && name != d.Author {
			d.Reviewers = append(d.Reviewers, PullReviewer{Login: name, Verdict: cmp.Or(azureVerdict(u.n("vote")), "requested")})
		}
	}
	d.sortReview()
	sortComments(d.Comments)
	return d, true
}

// AzureActivity is the signed-in user's part in an Azure DevOps pull request and what others did.
func AzureActivity(threads, iterations, commits any, viewer *AzureUser, baseRef string, maxCommits int) PullActivity {
	out := emptyActivity()
	its := azureIterations(iterations)
	for _, t := range azureValues(threads) {
		notes := azureNotes(t, false)
		if len(notes) == 0 {
			continue
		}
		system := notes[0].s("commentType") == "system"
		if system {
			notes = notes[:1]
		}
		for _, c := range notes {
			at := c.s("publishedDate")
			if at == "" {
				continue
			}
			u := c.o("author")
			mine := azureMine(viewer, u)
			var v ReviewVerdict
			sha := ""
			if system {
				v = azureThreadVote(t)
				if v == "" {
					continue
				}
			} else if mine && t.o("threadContext").s("filePath") != "" {
				v = "commented"
				for _, i := range its {
					if i.ID == azureThreadIteration(t) {
						sha = i.Head
					}
				}
			}
			if mine && v != "" && sha == "" {
				for _, i := range its {
					if i.At <= at {
						sha = i.Head
					}
				}
			}
			out.record(azureWho(u), at, mine, v, sha)
		}
	}
	for _, c := range azureValues(commits) {
		sha := fullSHA(c.s("commitId"))
		if sha == "" {
			continue
		}
		if len(out.Commits) >= maxCommits {
			out.MoreCommits = true
			break
		}
		parents := array(c["parents"])
		out.Commits = append(out.Commits, PullActivityCommit{
			SHA:       sha,
			At:        cmp.Or(c.o("committer").s("date"), c.o("author").s("date")),
			BaseMerge: (parents == nil || len(parents) > 1) && IsBaseMerge(firstLine(c.s("comment")), baseRef),
		})
	}
	slices.Reverse(out.Commits)
	out.sortOthers()
	return out
}
