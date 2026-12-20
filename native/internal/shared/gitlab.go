package shared

import (
	"encoding/json"
	"regexp"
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

// gitlabSystemEventKind is what a system note says happened.
type gitlabSystemEventKind string

const (
	gitlabSystemEventApproved  gitlabSystemEventKind = "approved"
	gitlabSystemEventChanges   gitlabSystemEventKind = "changes"
	gitlabSystemEventReady     gitlabSystemEventKind = "ready"
	gitlabSystemEventRequested gitlabSystemEventKind = "requested"
	gitlabSystemEventCommits   gitlabSystemEventKind = "commits"
)

// gitlabSystemEvent is what a system note says happened, for the conversation (GitLab writes them in English);
// Reviewers is set for gitlabSystemEventRequested only.
type gitlabSystemEvent struct {
	Kind      gitlabSystemEventKind
	Reviewers []string
}

// gitlabNoteCommit is a commit an "added N commits" note lists, or one of the merge request's known commits.
type gitlabNoteCommit struct {
	SHA     string
	Subject string
}

// GitlabActivityAnswers is what Adar reads of an open merge request for its dots: GET …/notes (newest first),
// …/commits and …/versions, each as decoded JSON.
type GitlabActivityAnswers struct {
	Notes    any `json:"notes"`
	Commits  any `json:"commits"`
	Versions any `json:"versions"`
}

var (
	gitlabHexSHARe        = regexp.MustCompile(`(?i)^[0-9a-f]{40}$`)
	gitlabApprovedRe      = regexp.MustCompile(`(?i)^approved this merge request$`)
	gitlabChangesRe       = regexp.MustCompile(`(?i)^requested changes\b`)
	gitlabReadyRe         = regexp.MustCompile(`(?i)^marked this merge request as \*\*ready\*\*$`)
	gitlabAskedRe         = regexp.MustCompile(`(?i)^requested review from (.+)$`)
	gitlabReviewerSplitRe = regexp.MustCompile(`,\s*|\s+and\s+`)
	gitlabAtRe            = regexp.MustCompile(`^@`)
	gitlabReviewerNameRe  = regexp.MustCompile(`^[\w.-]+$`)
	gitlabAddedCommitsRe  = regexp.MustCompile(`(?i)^added \d+ (?:new )?commits?\b`)
	gitlabNoteCommitRe    = regexp.MustCompile(`<li>([0-9a-f]{7,40}) - (.*?)</li>`)
)

// GitlabUserOf reads a user of GitLab's answer (raw JSON).
func GitlabUserOf(v json.RawMessage) (GitlabUser, bool) {
	// not ported
	return GitlabUser{}, false
}

// GitlabErrorMessage returns what an error answer of GitLab says (raw JSON, its message a string, a list or fields),
// in words for a token that is wrong or lacks its scope; else fallback.
func GitlabErrorMessage(body json.RawMessage, fallback string) string {
	// not ported
	return ""
}

// GitlabJobs maps a pipeline's jobs (raw JSON): allowed failures and manual jobs count as skipped, listed last.
func GitlabJobs(v json.RawMessage) []PullCheck {
	// not ported
	return nil
}

// GitlabPull maps a merge request (raw JSON) with what other calls added; ok is false for what cannot be trusted.
func GitlabPull(v json.RawMessage, viewer *GitlabUser, extra GitlabExtra, repoURL string) (PullRequest, bool) {
	// not ported
	return PullRequest{}, false
}

// GitlabApprovers reads who approved a merge request (raw JSON).
func GitlabApprovers(v json.RawMessage) []GitlabUser {
	// not ported
	return nil
}

// GitlabMergeMethods reads the merge methods a project allows (raw JSON).
func GitlabMergeMethods(project json.RawMessage) []MergeMethod {
	// not ported
	return nil
}

// GitlabCommits maps a merge request's commits (raw JSON), dropping those without a full SHA.
func GitlabCommits(v json.RawMessage) []PullCommit {
	// not ported
	return nil
}

// GitlabMergeChecks says why a merge request cannot be merged yet (raw JSON).
func GitlabMergeChecks(mr json.RawMessage) MergeChecks {
	// not ported
	return MergeChecks{}
}

// GitlabProtected returns the protected branches in GitLab's answer (raw JSON), valid names only.
func GitlabProtected(v json.RawMessage) []string {
	// not ported
	return nil
}

// GitlabReview maps GitLab's answers to a review; ok is false without a merge request.
func GitlabReview(a GitlabReviewAnswers) (PullReviewData, bool) {
	// not ported
	return PullReviewData{}, false
}

// GitlabActivity is the signed-in user's part in a merge request and what others said.
func GitlabActivity(a GitlabActivityAnswers, viewer *GitlabUser, baseRef string) PullActivity {
	// not ported
	return PullActivity{}
}
