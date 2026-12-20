package shared

import (
	"encoding/json"
	"regexp"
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

// bitbucketServerRoot is a thread's first comment and where it sits (nil: on the pull request).
type bitbucketServerRoot struct {
	Comment map[string]any
	Anchor  map[string]any
}

// bitbucketServerComments is every comment of a Data Center pull request's activities: the thread roots and each
// root's replies, by the root's id.
type bitbucketServerComments struct {
	Roots   []bitbucketServerRoot
	Replies map[int][]map[string]any
}

var (
	bitbucketHexSHARe       = regexp.MustCompile(`(?i)^[0-9a-f]{7,40}$`)
	bitbucketFullSHARe      = regexp.MustCompile(`(?i)^[0-9a-f]{40}$`)
	bitbucketNoScopesRe     = regexp.MustCompile(`(?i)no bitbucket scopes`)
	bitbucketScopeRe        = regexp.MustCompile(`^[\w:.-]{1,60}$`)
	bitbucketFinalDotRe     = regexp.MustCompile(`\.?$`)
	bitbucketRawEmailRe     = regexp.MustCompile(`\s*<[^>]*>$`)
	bitbucketHeadsRe        = regexp.MustCompile(`^refs/heads/`)
	bitbucketCloudWrittenRe = regexp.MustCompile(`(?i):([0-9a-f]{7,40})(?:%0D|\r)`)
)

// BitbucketErrorMessage returns what an error answer of Bitbucket says (raw JSON), with how to make the right token when it lacks scopes; else fallback.
func BitbucketErrorMessage(body json.RawMessage, fallback string) string {
	// not ported
	return ""
}

// BuildRuns maps the build statuses of a commit (raw JSON page).
func BuildRuns(v json.RawMessage) []PullCheck {
	// not ported
	return nil
}

// CloudViewerOf reads the signed-in user of Bitbucket Cloud (raw JSON).
func CloudViewerOf(v json.RawMessage) (CloudViewer, bool) {
	// not ported
	return CloudViewer{}, false
}

// CloudPull maps a Bitbucket Cloud pull request (raw JSON); builds nil when unknown.
func CloudPull(v json.RawMessage, viewer *CloudViewer, builds []PullCheck) (PullRequest, bool) {
	// not ported
	return PullRequest{}, false
}

// CloudMergeMethods lists a branch's merge strategies, the default first, with Bitbucket's ids.
func CloudMergeMethods(branch json.RawMessage) BitbucketMergeMethods {
	// not ported
	return BitbucketMergeMethods{}
}

// CloudCommits maps a page of commits (raw JSON), newest first.
func CloudCommits(v json.RawMessage) []PullCommit {
	// not ported
	return nil
}

// ServerPull maps a Bitbucket Data Center pull request (raw JSON).
func ServerPull(v json.RawMessage, viewer string, builds []PullCheck, repoURL string) (PullRequest, bool) {
	// not ported
	return PullRequest{}, false
}

// ServerMergeMethods reads a Data Center repository's merge strategies (raw JSON), the default first.
func ServerMergeMethods(v json.RawMessage) BitbucketMergeMethods {
	// not ported
	return BitbucketMergeMethods{}
}

// ServerCommits maps a page of Data Center commits (raw JSON).
func ServerCommits(v json.RawMessage) []PullCommit {
	// not ported
	return nil
}

// ServerMergeChecks says why a Data Center pull request cannot be merged (raw JSON).
func ServerMergeChecks(v json.RawMessage) MergeChecks {
	// not ported
	return MergeChecks{}
}

// CloudProtected returns Bitbucket Cloud's protected branches (raw JSON).
func CloudProtected(v json.RawMessage) []string {
	// not ported
	return nil
}

// ServerProtected returns Data Center's protected branches (raw JSON).
func ServerProtected(v json.RawMessage) []string {
	// not ported
	return nil
}

// CloudReview maps Bitbucket Cloud's answers to a review; ok is false without a pull request.
func CloudReview(a CloudReviewAnswers) (PullReviewData, bool) {
	// not ported
	return PullReviewData{}, false
}

// CloudActivity is the signed-in user's part in a Bitbucket Cloud pull request and what others did.
func CloudActivity(activity, commitsNewestFirst []map[string]any, viewer *CloudViewer, baseRef string, maxCommits int) PullActivity {
	// not ported
	return PullActivity{}
}

// ServerReview maps Bitbucket Data Center's answers to a review; ok is false without a pull request.
func ServerReview(a ServerReviewAnswers) (PullReviewData, bool) {
	// not ported
	return PullReviewData{}, false
}

// ServerActivity is the signed-in user's part in a Bitbucket Data Center pull request and what others did.
func ServerActivity(activities, commitsNewestFirst []map[string]any, viewer, baseRef string, maxCommits int) PullActivity {
	// not ported
	return PullActivity{}
}
