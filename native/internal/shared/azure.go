package shared

import (
	"encoding/json"
	"regexp"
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
	azureHexSHARe       = regexp.MustCompile(`(?i)^[0-9a-f]{40}$`)
	azureHeadsRe        = regexp.MustCompile(`^refs/heads/`)
	azureAnonymousRe    = regexp.MustCompile(`(?i)^anonymous$`)
	azureTFPrefixRe     = regexp.MustCompile(`^TF\d+:\s*`)
	azurePrefixKindRe   = regexp.MustCompile(`(?i)^prefix$`)
	azureTrailSlashRe   = regexp.MustCompile(`/?$`)
	azureLeadingSlashRe = regexp.MustCompile(`^/`)
	azureMergeSubjectRe = regexp.MustCompile(`^Merge`)
)

// AzureUserOf reads who a token belongs to (raw JSON); ok is false for an anonymous answer.
func AzureUserOf(v json.RawMessage) (AzureUser, bool) {
	// not ported
	return AzureUser{}, false
}

// AzureErrorMessage returns what an error answer of Azure DevOps says (raw JSON), without its TF code; else fallback.
func AzureErrorMessage(body json.RawMessage, fallback string) string {
	// not ported
	return ""
}

// AzureRepoOf reads a repository (raw JSON).
func AzureRepoOf(v json.RawMessage) (AzureRepo, bool) {
	// not ported
	return AzureRepo{}, false
}

// AzureChecks reads checks from a pull request's statuses (the latest of each) and its build policies; buildsURL "" when unknown.
func AzureChecks(statuses, evaluations json.RawMessage, buildsURL string) []PullCheck {
	// not ported
	return nil
}

// AzureMergeChecks says why a pull request would not complete (raw JSON).
func AzureMergeChecks(pr, evaluations json.RawMessage) MergeChecks {
	// not ported
	return MergeChecks{}
}

// AzurePull maps a pull request (raw JSON): votes, required reviewers, forks, states and links.
func AzurePull(v json.RawMessage, viewer string, extra AzureExtra, repoURL string) (PullRequest, bool) {
	// not ported
	return PullRequest{}, false
}

// AzureCommits maps a pull request's commits (raw JSON).
func AzureCommits(v json.RawMessage) []PullCommit {
	// not ported
	return nil
}

// AzureMergeMethods reads the merge strategies a branch's policies allow (raw JSON).
func AzureMergeMethods(configurations json.RawMessage, repoID, branch string) []MergeMethod {
	// not ported
	return nil
}

// AzureProtected returns the branches (and prefixes, as name/*) that policies protect (raw JSON).
func AzureProtected(configurations json.RawMessage, repoID string) []string {
	// not ported
	return nil
}

// AzureReview maps Azure DevOps' answers to a review; ok is false without a pull request.
func AzureReview(a AzureReviewAnswers) (PullReviewData, bool) {
	// not ported
	return PullReviewData{}, false
}

// AzureActivity is the signed-in user's part in an Azure DevOps pull request and what others did.
func AzureActivity(threads, iterations, commits any, viewer *AzureUser, baseRef string, maxCommits int) PullActivity {
	// not ported
	return PullActivity{}
}
