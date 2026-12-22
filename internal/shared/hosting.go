package shared

import (
	"cmp"
	"encoding/json"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

// Pull requests (opt-in) from GitHub, GitLab (merge requests), Bitbucket Cloud, Bitbucket Data Center and Azure
// DevOps: types shared by the backend and the UI, GitHub's GraphQL query and the pure mapping of its answer.
// Bitbucket's answers are mapped in bitbucket.go, GitLab's in gitlab.go, Azure DevOps' in azure.go. Reviewing one in
// Adar: review.go.

// GithubAPI is the address of github.com's API.
const GithubAPI = "https://api.github.com"

// BitbucketAPI is the address of Bitbucket Cloud's API.
const BitbucketAPI = "https://api.bitbucket.org/2.0"

// GitlabCom is gitlab.com's web address.
const GitlabCom = "https://gitlab.com"

// AzureDevops is where each Azure DevOps organization's API and web pages live: https://dev.azure.com/<organization>.
const AzureDevops = "https://dev.azure.com"

// HostingProvider says where a repository's pull requests live.
type HostingProvider string

// The hosting providers.
const (
	HostingProviderGithub          HostingProvider = "github"
	HostingProviderGitlab          HostingProvider = "gitlab"
	HostingProviderBitbucketCloud  HostingProvider = "bitbucket-cloud"
	HostingProviderBitbucketServer HostingProvider = "bitbucket-server"
	HostingProviderAzure           HostingProvider = "azure"
)

// ProviderNames is the name people know each provider by.
var ProviderNames = map[HostingProvider]string{
	HostingProviderGithub:          "GitHub",
	HostingProviderGitlab:          "GitLab",
	HostingProviderBitbucketCloud:  "Bitbucket",
	HostingProviderBitbucketServer: "Bitbucket",
	HostingProviderAzure:           "Azure DevOps",
}

// GithubAuthMethod is how Adar signs in to github.com: gh's sign-in, a personal access token, or a token from
// signing in from the browser (Adar's OAuth app).
type GithubAuthMethod string

// The ways of signing in to GitHub.
const (
	GithubAuthMethodGH      GithubAuthMethod = "gh"
	GithubAuthMethodToken   GithubAuthMethod = "token"
	GithubAuthMethodBrowser GithubAuthMethod = "browser"
)

// PullState is the state of a pull request.
type PullState string

// The pull request states.
const (
	PullStateOpen   PullState = "open"
	PullStateDraft  PullState = "draft"
	PullStateMerged PullState = "merged"
	PullStateClosed PullState = "closed"
)

// ChecksState is the combined state of a pull request's checks (GitHub Actions, status checks).
type ChecksState string

// The combined check states.
const (
	ChecksStatePassed  ChecksState = "passed"
	ChecksStateFailed  ChecksState = "failed"
	ChecksStateRunning ChecksState = "running"
	ChecksStateNone    ChecksState = "none"
)

// ReviewState is where a pull request's reviews stand.
type ReviewState string

// The review states.
const (
	ReviewStateApproved         ReviewState = "approved"
	ReviewStateChangesRequested ReviewState = "changes-requested"
	ReviewStateReviewRequired   ReviewState = "review-required"
	ReviewStateNone             ReviewState = "none"
)

// MergeMethod is a way of merging, whatever each provider calls it (Bitbucket: merge commit, squash, fast-forward…).
type MergeMethod string

// The ways of merging.
const (
	MergeMethodSquash      MergeMethod = "squash"
	MergeMethodMerge       MergeMethod = "merge"
	MergeMethodRebase      MergeMethod = "rebase"
	MergeMethodFastForward MergeMethod = "fast-forward"
)

// PullCheckState is the state of one check (TS: PullCheck['state']).
type PullCheckState string

// The states of one check.
const (
	PullCheckStatePassed  PullCheckState = "passed"
	PullCheckStateFailed  PullCheckState = "failed"
	PullCheckStateRunning PullCheckState = "running"
	PullCheckStateSkipped PullCheckState = "skipped"
)

// PullCheck is one check of a pull request's last commit.
type PullCheck struct {
	Name  string         `json:"name"`
	State PullCheckState `json:"state"`
	// URL is the web page of the check (https only), or nil.
	URL *string `json:"url"`
}

// PullRequestMergeable says whether a pull request conflicts with its base branch (TS: PullRequest['mergeable']).
type PullRequestMergeable string

// The mergeable states; unknown while GitHub works it out.
const (
	PullRequestMergeableClean     PullRequestMergeable = "clean"
	PullRequestMergeableConflicts PullRequestMergeable = "conflicts"
	PullRequestMergeableUnknown   PullRequestMergeable = "unknown"
)

// PullRequest is a pull request (or merge request) as Adar lists it, whatever the provider.
type PullRequest struct {
	Provider HostingProvider `json:"provider"`
	Number   int             `json:"number"`
	Title    string          `json:"title"`
	// Body is the Markdown description, cut to MaxBody characters ("" for merged and closed ones).
	Body       string    `json:"body"`
	URL        string    `json:"url"`
	State      PullState `json:"state"`
	Author     string    `json:"author"`
	AuthorName *string   `json:"authorName"`
	// HeadRef is the branch in the head repository.
	HeadRef string `json:"headRef"`
	// HeadSha is the last commit: the full sha, or Bitbucket Cloud's 12-character one (compare with SameCommit);
	// "" when unknown.
	HeadSha string `json:"headSha"`
	// HeadFork is owner/name of the head repository when it is a fork, else nil.
	HeadFork  *string `json:"headFork"`
	BaseRef   string  `json:"baseRef"`
	CreatedAt string  `json:"createdAt"`
	UpdatedAt string  `json:"updatedAt"`
	// ClosedAt is when it was merged or closed.
	ClosedAt    *string     `json:"closedAt"`
	Additions   int         `json:"additions"`
	Deletions   int         `json:"deletions"`
	CommitCount int         `json:"commitCount"`
	Checks      ChecksState `json:"checks"`
	// CheckRuns lists failed checks first, then running ones, then the rest (at most MaxChecks).
	CheckRuns          []PullCheck `json:"checkRuns"`
	Review             ReviewState `json:"review"`
	ApprovedBy         []string    `json:"approvedBy"`
	ChangesRequestedBy []string    `json:"changesRequestedBy"`
	// ReviewRequests names users and teams asked to review who have not reviewed yet.
	ReviewRequests []string `json:"reviewRequests"`
	// ReviewRequested says the signed-in user is asked to review it.
	ReviewRequested bool `json:"reviewRequested"`
	// Mergeable says whether it conflicts with the base branch.
	Mergeable PullRequestMergeable `json:"mergeable"`
	// MergeBlocked says branch protection does not allow merging yet (required checks or reviews missing).
	MergeBlocked   bool `json:"mergeBlocked"`
	ViewerIsAuthor bool `json:"viewerIsAuthor"`
	// OpenTasks counts open tasks (Bitbucket); 0 elsewhere.
	OpenTasks int `json:"openTasks"`
	// Activity is the signed-in user's part in it and what others did (GitHub's open ones); nil elsewhere.
	Activity *PullActivity `json:"activity,omitempty"`
}

// PullCommit is a commit of a pull request, as the provider lists it.
type PullCommit struct {
	SHA     string `json:"sha"`
	Subject string `json:"subject"`
	Author  string `json:"author"`
}

// RepoPullRequests is a repository's pull requests and what its provider allows.
type RepoPullRequests struct {
	Provider HostingProvider `json:"provider"`
	// Host is github.com, gitlab.com, bitbucket.org or the server's host.
	Host string `json:"host"`
	// Owner is the owner, GitLab group path ("group/subgroup"), Bitbucket workspace or Data Center project key.
	Owner string `json:"owner"`
	Name  string `json:"name"`
	// Remote is the git remote the repository was found through ("origin").
	Remote string `json:"remote"`
	WebURL string `json:"webUrl"`
	// Viewer is the signed-in user.
	Viewer        string `json:"viewer"`
	DefaultBranch string `json:"defaultBranch"`
	// MergeMethods lists the ways of merging the repository allows, the provider's default first (GitHub: in its order).
	MergeMethods []MergeMethod `json:"mergeMethods"`
	// DeleteBranchOnMerge says the provider deletes head branches after a merge.
	DeleteBranchOnMerge bool `json:"deleteBranchOnMerge"`
	// CanMerge says the signed-in user can merge (write access or more).
	CanMerge bool `json:"canMerge"`
	// ReportsConflicts says the provider tells whether a pull request conflicts (Bitbucket Cloud does not).
	ReportsConflicts bool `json:"reportsConflicts"`
	// MergeChecks says to ask for the merge checks before merging (Bitbucket Data Center's merge checks, GitLab's
	// merge status).
	MergeChecks bool `json:"mergeChecks"`
	// Pulls lists open and draft pull requests (most recently updated first), then recently merged and closed ones.
	Pulls []PullRequest `json:"pulls"`
}

// MergeChecks is what stands between a pull request and merging it, as the provider says (Bitbucket Data Center,
// GitLab).
type MergeChecks struct {
	// Blocked says the provider would refuse to merge now.
	Blocked bool `json:"blocked"`
	// Reasons are its reasons, in its words ("Requires 2 approvals").
	Reasons []string `json:"reasons"`
	// Conflicts says it conflicts with the base branch (nil: not said).
	Conflicts *bool `json:"conflicts"`
}

// ServerAuth is how Adar signs in to a server: a token it keeps encrypted, or one it asks a tool for each time
// (never stored).
type ServerAuth string

// The ways of signing in to a server.
const (
	ServerAuthToken ServerAuth = "token"
	ServerAuthGH    ServerAuth = "gh"
	ServerAuthGlab  ServerAuth = "glab"
	ServerAuthGit   ServerAuth = "git"
)

// HostingServer is a server pull requests are on for (settings.bitbucketServers, gitlabServers, githubServers,
// azureServers).
type HostingServer struct {
	// URL is the web address, https://host[:port][/context], without a trailing slash.
	URL string `json:"url"`
	// Hosts are the hosts of remotes that live on it (the SSH host may differ from the web one).
	Hosts []string `json:"hosts"`
	// Auth is how Adar signs in to it; a stored token when empty.
	Auth ServerAuth `json:"auth,omitempty"`
}

// GithubServer is a GitHub Enterprise Server pull requests are on for.
type GithubServer = HostingServer

// AzureOrganization is an Azure DevOps organization pull requests are on for: https://dev.azure.com/<organization>.
type AzureOrganization = HostingServer

// BitbucketServer is a Bitbucket Data Center server pull requests are on for.
type BitbucketServer = HostingServer

// GitlabServer is a GitLab instance merge requests are on for (gitlab.com included, as https://gitlab.com).
type GitlabServer = HostingServer

// AuthorAsk is an author whose picture is asked of the provider: the email, and a commit of theirs it knows them by.
type AuthorAsk struct {
	Email string `json:"email"`
	SHA   string `json:"sha"`
}

// KnownServers lists the servers pull requests are on for, by provider: they tell their remotes apart from other
// hosts.
type KnownServers struct {
	Bitbucket []HostingServer `json:"bitbucket,omitempty"`
	Gitlab    []HostingServer `json:"gitlab,omitempty"`
	Github    []HostingServer `json:"github,omitempty"`
}

// GitlabConnectionsServer is a GitLab instance merge requests are on for, how Adar signs in to it (ServerAuthToken,
// ServerAuthGlab or ServerAuthGit) and who is signed in.
type GitlabConnectionsServer struct {
	URL    string     `json:"url"`
	Host   string     `json:"host"`
	Method ServerAuth `json:"method"`
	Login  *string    `json:"login"`
	Error  *string    `json:"error"`
}

// GitlabConnectionsFound says, for the server the sign-in dialog asked about, whether glab is signed in to it and
// whether git's credential helper keeps a token for it.
type GitlabConnectionsFound struct {
	Glab bool `json:"glab"`
	Git  bool `json:"git"`
}

// GitlabConnections is how Adar is signed in to GitLab.
type GitlabConnections struct {
	// Servers are each GitLab instance merge requests are on for.
	Servers []GitlabConnectionsServer `json:"servers"`
	// Found is what was found for the server the sign-in dialog asked about, or nil.
	Found *GitlabConnectionsFound `json:"found"`
	// CanStoreToken says tokens can be kept encrypted on this computer.
	CanStoreToken bool `json:"canStoreToken"`
}

// AzureConnectionsOrganization is an Azure DevOps organization pull requests are on for, and who is signed in.
type AzureConnectionsOrganization struct {
	URL   string  `json:"url"`
	Name  string  `json:"name"`
	Login *string `json:"login"`
	Error *string `json:"error"`
}

// AzureConnections is how Adar is signed in to Azure DevOps.
type AzureConnections struct {
	// Organizations are each Azure DevOps organization pull requests are on for.
	Organizations []AzureConnectionsOrganization `json:"organizations"`
	// CanStoreToken says tokens can be kept encrypted on this computer.
	CanStoreToken bool `json:"canStoreToken"`
}

// BitbucketConnectionsCloud is Bitbucket Cloud's sign-in: the Atlassian account's email and who it is.
type BitbucketConnectionsCloud struct {
	Email string  `json:"email"`
	Login *string `json:"login"`
	Error *string `json:"error"`
}

// BitbucketConnectionsServer is a Bitbucket Data Center server pull requests are on for, and who is signed in.
type BitbucketConnectionsServer struct {
	URL   string  `json:"url"`
	Host  string  `json:"host"`
	Login *string `json:"login"`
	Error *string `json:"error"`
}

// BitbucketConnections is how Adar is signed in to Bitbucket.
type BitbucketConnections struct {
	// Cloud is Bitbucket Cloud's sign-in when it is on, else nil.
	Cloud   *BitbucketConnectionsCloud   `json:"cloud"`
	Servers []BitbucketConnectionsServer `json:"servers"`
	// CanStoreToken says tokens can be kept encrypted on this computer.
	CanStoreToken bool `json:"canStoreToken"`
}

// GithubConnectionServer is a GitHub Enterprise server pull requests are on for, how Adar signs in to it and who it is.
type GithubConnectionServer struct {
	URL    string           `json:"url"`
	Host   string           `json:"host"`
	Method GithubAuthMethod `json:"method"`
	Login  *string          `json:"login"`
	Error  *string          `json:"error"`
}

// GithubConnection is how Adar is signed in to GitHub.
type GithubConnection struct {
	// Method is how Adar signs in to github.com, or nil when pull requests are off there.
	Method *GithubAuthMethod `json:"method"`
	// Login is the signed-in user, once checked.
	Login *string `json:"login"`
	// Error says why the sign-in does not work (revoked token, gh signed out…).
	Error *string `json:"error"`
	// GhLogin is gh's user when gh is installed and signed in to github.com (or to the server asked about); "" when
	// gh does not say, nil otherwise (or not asked).
	GhLogin *string `json:"ghLogin"`
	// Servers are the GitHub Enterprise servers pull requests are on for.
	Servers []GithubConnectionServer `json:"servers"`
	// CanStoreToken says a personal access token can be kept encrypted on this computer.
	CanStoreToken bool `json:"canStoreToken"`
	// CanUseBrowser says signing in to github.com from the browser is offered (this build has Adar's OAuth app, and
	// a token can be kept).
	CanUseBrowser bool `json:"canUseBrowser"`
}

// GithubDeviceCode is a sign-in from the browser waiting for its code to be entered on GitHub (the device code
// itself stays in the backend).
type GithubDeviceCode struct {
	ID string `json:"id"`
	// UserCode is what to type on the verification page ("ABCD-1234").
	UserCode string `json:"userCode"`
	// VerificationURI is https://github.com/login/device.
	VerificationURI string `json:"verificationUri"`
	// Interval is the number of seconds between checks.
	Interval int `json:"interval"`
	// ExpiresAt is when the code stops working (ms since the epoch).
	ExpiresAt int64 `json:"expiresAt"`
}

// CreatePullOptions is what creating a pull request takes.
type CreatePullOptions struct {
	// Head is the branch on the pull request's remote.
	Head  string `json:"head"`
	Base  string `json:"base"`
	Title string `json:"title"`
	Body  string `json:"body"`
	Draft bool   `json:"draft"`
}

// Limits on what is kept of a pull request.
const (
	// MaxBody is the longest description kept, in characters.
	MaxBody = 20_000
	// MaxChecks is the most checks kept per pull request.
	MaxChecks = 30
	// MaxTitle is the longest title, in characters.
	MaxTitle = 256
)

// ── GraphQL ──────────────────────────────────────────────────────────────────

const hostingPullFields = `
  number title url state isDraft createdAt updatedAt mergedAt closedAt
  author { login ... on User { name } }
  headRefName headRefOid isCrossRepository
  headRepository { nameWithOwner }
  baseRefName
  viewerDidAuthor`

// PullsQuery is GitHub's GraphQL query for a repository's pull requests.
const PullsQuery = `query AdarPulls($owner: String!, $name: String!) {
  viewer { login }
  repository(owner: $owner, name: $name) {
    url viewerPermission
    squashMergeAllowed mergeCommitAllowed rebaseMergeAllowed deleteBranchOnMerge
    defaultBranchRef { name }
    open: pullRequests(states: OPEN, first: 50, orderBy: { field: UPDATED_AT, direction: DESC }) {
      nodes {
        ` + hostingPullFields + `
        body additions deletions reviewDecision mergeable mergeStateStatus
        commits(last: 1) {
          totalCount
          nodes { commit { statusCheckRollup { state contexts(first: 50) { nodes {
            __typename
            ... on CheckRun { name status conclusion detailsUrl }
            ... on StatusContext { context state targetUrl }
          } } } } }
        }
        reviewRequests(first: 20) { nodes { requestedReviewer { __typename ... on User { login } ... on Team { name } ... on Bot { login } } } }
        latestReviews(first: 30) { nodes { author { login } state } }` + ActivityFields + `
      }
    }
    done: pullRequests(states: [MERGED, CLOSED], first: 30, orderBy: { field: UPDATED_AT, direction: DESC }) {
      nodes { ` + hostingPullFields + ` }
    }
  }
}`

// ── Mapping (pure; the answer is untrusted data) ─────────────────────────────

// hostingCheckOrder sorts checks: failed first, then running, passed, skipped.
var hostingCheckOrder = map[PullCheckState]int{
	PullCheckStateFailed:  0,
	PullCheckStateRunning: 1,
	PullCheckStatePassed:  2,
	PullCheckStateSkipped: 3,
}

// SameCommit reports whether two SHAs name the same commit (a short one matches the start of a full one); empty
// never matches.
func SameCommit(a, b string) bool {
	if len(a) < 7 || len(b) < 7 {
		return false
	}
	n := min(len(a), len(b))
	return strings.EqualFold(a[:n], b[:n])
}

// protectedNames extracts valid branch names from a list of name objects.
func protectedNames(v any) []string {
	var names []string
	for _, r := range objects(v) {
		names = append(names, r.s("name"))
	}
	return KeepPatterns(names, 200)
}

// fullSHA rejects abbreviated or malformed commit IDs.
func fullSHA(s string) string {
	if reviewSHA.MatchString(s) {
		return strings.ToLower(s)
	}
	return ""
}

// githubChecks combines check runs with legacy commit statuses.
func githubChecks(r object) (ChecksState, []PullCheck) {
	var runs []PullCheck
	for _, c := range r.nodes("contexts") {
		run := PullCheck{State: "failed"}
		switch c.s("__typename") {
		case "CheckRun":
			run.Name = c.s("name")
			run.URL = webLink(c.s("detailsUrl"))
			if status := c.s("status"); status != "" && status != "COMPLETED" {
				run.State = "running"
			} else {
				switch c.s("conclusion") {
				case "SUCCESS":
					run.State = "passed"
				case "NEUTRAL", "SKIPPED", "STALE":
					run.State = "skipped"
				case "":
					run.State = "running"
				}
			}
		case "StatusContext":
			run.Name = c.s("context")
			run.URL = webLink(c.s("targetUrl"))
			switch c.s("state") {
			case "SUCCESS":
				run.State = "passed"
			case "EXPECTED", "PENDING":
				run.State = "running"
			}
		default:
			continue
		}
		runs = append(runs, run)
	}
	return SummarizeChecks(runs, r.s("state"))
}

// githubPull maps both GraphQL nodes and normalised REST requests.
func githubPull(n object, viewer string) (PullRequest, bool) {
	p := emptyPull("github")
	p.Number = n.n("number")
	p.URL, _ = HTTPSURL(n.s("url"))
	p.HeadRef = n.s("headRefName")
	p.BaseRef = n.s("baseRefName")
	if p.Number == 0 || p.URL == "" || !IsSafeBranchName(p.HeadRef) || !IsSafeBranchName(p.BaseRef) {
		return PullRequest{}, false
	}
	p.State = "open"
	switch n.s("state") {
	case "MERGED":
		p.State = "merged"
	case "CLOSED":
		p.State = "closed"
	default:
		if n.b("isDraft") {
			p.State = "draft"
		}
	}
	p.Title = shortText(n.s("title"), MaxTitle*4)
	p.Author = n.o("author").s("login")
	p.AuthorName = ptr(n.o("author").s("name"))
	p.HeadSha = fullSHA(n.s("headRefOid"))
	if n.b("isCrossRepository") {
		p.HeadFork = ptr(cmp.Or(n.o("headRepository").s("nameWithOwner"), "a fork"))
	}
	p.CreatedAt = n.s("createdAt")
	p.UpdatedAt = n.s("updatedAt")
	p.ClosedAt = ptr(cmp.Or(n.s("mergedAt"), n.s("closedAt")))
	p.Additions = n.n("additions")
	p.Deletions = n.n("deletions")
	p.CommitCount = n.o("commits").n("totalCount")
	if p.State == "open" || p.State == "draft" {
		p.Body = shortText(n.s("body"), MaxBody)
		p.Checks, p.CheckRuns = githubChecks(firstObj(n.nodes("commits")).o("commit").o("statusCheckRollup"))
		switch n.s("reviewDecision") {
		case "APPROVED":
			p.Review = "approved"
		case "CHANGES_REQUESTED":
			p.Review = "changes-requested"
		case "REVIEW_REQUIRED":
			p.Review = "review-required"
		}
		if n.has("recent") || n.has("viewerLatestReview") {
			p.Activity = new(githubActivity(n, viewer, p.BaseRef))
		}
	}
	for _, r := range n.nodes("latestReviews") {
		who := r.o("author").s("login")
		switch r.s("state") {
		case "APPROVED":
			p.ApprovedBy = append(p.ApprovedBy, who)
		case "CHANGES_REQUESTED":
			p.ChangesRequestedBy = append(p.ChangesRequestedBy, who)
		}
	}
	p.ApprovedBy = uniqueNames(p.ApprovedBy)
	p.ChangesRequestedBy = uniqueNames(p.ChangesRequestedBy)
	for _, r := range n.nodes("reviewRequests") {
		who := r.o("requestedReviewer")
		if name := cmp.Or(who.s("login"), who.s("name")); name != "" {
			p.ReviewRequests = append(p.ReviewRequests, name)
		}
		if viewer != "" && who.s("__typename") == "User" && strings.EqualFold(viewer, who.s("login")) {
			p.ReviewRequested = true
		}
	}
	switch n.s("mergeable") {
	case "MERGEABLE":
		p.Mergeable = "clean"
	case "CONFLICTING":
		p.Mergeable = "conflicts"
	}
	p.MergeBlocked = n.s("mergeStateStatus") == "BLOCKED"
	p.ViewerIsAuthor = n.b("viewerDidAuthor") || viewer != "" && strings.EqualFold(viewer, p.Author)
	return p, true
}

// HTTPSURL returns v when it is an https URL without credentials.
func HTTPSURL(v string) (string, bool) {
	u, err := url.Parse(strings.TrimSpace(v))
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil {
		return "", false
	}
	if port := u.Port(); port != "" {
		n, err := strconv.Atoi(port)
		if err != nil || n > 65535 {
			return "", false
		}
		if n == 443 {
			u.Host = strings.TrimSuffix(u.Host, ":"+port)
		}
	}
	u.Host = strings.ToLower(u.Host)
	if u.Path == "" {
		u.Path = "/"
	}
	return u.String(), true
}

// IsSafeBranchName reports whether a branch name read from a service can be handed to git: a valid ref name that
// no option could be read from.
func IsSafeBranchName(name string) bool {
	if name == "" || len(name) > 255 {
		return false
	}
	for _, r := range name {
		if r <= ' ' || r == 0x7f || strings.ContainsRune("~^:?*[\\", r) {
			return false
		}
	}
	if strings.HasPrefix(name, "-") || strings.HasPrefix(name, "/") || strings.HasSuffix(name, "/") || strings.HasSuffix(name, ".") || strings.HasSuffix(name, ".lock") {
		return false
	}
	if strings.Contains(name, "..") || strings.Contains(name, "//") || strings.Contains(name, "@{") {
		return false
	}
	for _, part := range strings.Split(name, "/") {
		if strings.HasPrefix(part, ".") {
			return false
		}
	}
	return true
}

// IsKeepPattern reports whether p is a branch name or a pattern with * that "Never clean up" may keep.
func IsKeepPattern(p string) bool {
	return IsSafeBranchName(strings.ReplaceAll(p, "*", "x"))
}

// KeepPatterns returns the valid patterns among names, once each, at most max.
func KeepPatterns(names []string, max int) []string {
	out := []string{}
	for _, n := range names {
		if IsKeepPattern(n) && !slices.Contains(out, n) && len(out) < max {
			out = append(out, n)
		}
	}
	return out
}

// SummarizeChecks sums up check runs (failed beats running beats passed), failed ones listed first.
func SummarizeChecks(list []PullCheck, overall string) (ChecksState, []PullCheck) {
	runs := append([]PullCheck{}, list...)
	slices.SortStableFunc(runs, func(a, b PullCheck) int {
		if d := hostingCheckOrder[a.State] - hostingCheckOrder[b.State]; d != 0 {
			return d
		}
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	state := ChecksState("none")
	switch {
	case overall == "FAILURE" || overall == "ERROR" || len(runs) > 0 && runs[0].State == "failed":
		state = "failed"
	case overall == "PENDING" || overall == "EXPECTED" || len(runs) > 0 && runs[0].State == "running":
		state = "running"
	case len(runs) > 0 || overall == "SUCCESS":
		state = "passed"
	}
	return state, runs[:min(len(runs), MaxChecks)]
}

// ChecksOf reads GitHub's statusCheckRollup (raw JSON, null for none).
func ChecksOf(rollup json.RawMessage) (ChecksState, []PullCheck) {
	return githubChecks(obj(rollup))
}

// PullFromNode maps a pull request node of GitHub's GraphQL answer (raw JSON); ok is false for what cannot be
// trusted (a URL that is not GitHub's, an unsafe branch name, no number).
func PullFromNode(node json.RawMessage, viewer string) (PullRequest, bool) {
	return githubPull(obj(node), viewer)
}

// PullsAt is the repository a pull request list query was made for.
type PullsAt struct {
	Owner  string
	Name   string
	Remote string
	// Host is the GitHub Enterprise server's host ("" for github.com).
	Host string
}

// PullsFromQuery reads the whole GraphQL answer (raw JSON): open pull requests first, merge methods, permissions;
// ok is false when the repository is missing.
func PullsFromQuery(data json.RawMessage, at PullsAt) (RepoPullRequests, bool) {
	root := obj(data)
	r := root.o("repository")
	if r == nil {
		return RepoPullRequests{}, false
	}
	host := cmp.Or(at.Host, "github.com")
	web, _ := HTTPSURL(r.s("url"))
	branch := r.o("defaultBranchRef").s("name")
	if !IsSafeBranchName(branch) {
		branch = "main"
	}
	out := RepoPullRequests{
		Provider:            "github",
		Host:                host,
		Name:                at.Name,
		Owner:               at.Owner,
		Remote:              at.Remote,
		Viewer:              root.o("viewer").s("login"),
		DefaultBranch:       branch,
		WebURL:              cmp.Or(web, "https://"+host+"/"+at.Owner+"/"+at.Name),
		DeleteBranchOnMerge: r.b("deleteBranchOnMerge"),
		ReportsConflicts:    true,
		Pulls:               []PullRequest{},
	}
	switch r.s("viewerPermission") {
	case "ADMIN", "MAINTAIN", "WRITE":
		out.CanMerge = true
	}
	if r.b("squashMergeAllowed") {
		out.MergeMethods = append(out.MergeMethods, "squash")
	}
	if r.b("mergeCommitAllowed") {
		out.MergeMethods = append(out.MergeMethods, "merge")
	}
	if r.b("rebaseMergeAllowed") {
		out.MergeMethods = append(out.MergeMethods, "rebase")
	}
	if len(out.MergeMethods) == 0 {
		out.MergeMethods = []MergeMethod{"merge"}
	}
	seen := map[int]bool{}
	for _, n := range append(r.nodes("open"), r.nodes("done")...) {
		if p, ok := githubPull(n, out.Viewer); ok && !seen[p.Number] {
			seen[p.Number] = true
			out.Pulls = append(out.Pulls, p)
		}
	}
	return out, true
}

// PullFromRest maps a pull request of GitHub's REST API (raw JSON).
func PullFromRest(v json.RawMessage, viewer string) (PullRequest, bool) {
	r := obj(v)
	head, base := r.o("head"), r.o("base")
	a, b := head.o("repo").s("full_name"), base.o("repo").s("full_name")
	state := "OPEN"
	if r.s("merged_at") != "" {
		state = "MERGED"
	} else if r.s("state") == "closed" {
		state = "CLOSED"
	}
	return githubPull(object{
		"number":            r["number"],
		"title":             r["title"],
		"body":              r["body"],
		"url":               r["html_url"],
		"state":             state,
		"isDraft":           r["draft"],
		"createdAt":         r["created_at"],
		"updatedAt":         r["updated_at"],
		"mergedAt":          r["merged_at"],
		"closedAt":          r["closed_at"],
		"author":            object{"login": r.o("user")["login"]},
		"headRefName":       head["ref"],
		"headRefOid":        head["sha"],
		"isCrossRepository": a != "" && b != "" && a != b,
		"headRepository":    object{"nameWithOwner": a},
		"baseRefName":       base["ref"],
		"additions":         r["additions"],
		"deletions":         r["deletions"],
		"commits":           object{"totalCount": r["commits"]},
	}, viewer)
}

// PullCommitsFromRest maps a REST list of a pull request's commits (oldest first) to the list shown, newest first.
func PullCommitsFromRest(v json.RawMessage) []PullCommit {
	out := []PullCommit{}
	for _, c := range objects(v) {
		if sha := fullSHA(c.s("sha")); sha != "" {
			commit := c.o("commit")
			out = append(out, PullCommit{SHA: sha, Subject: shortText(firstLine(commit.s("message")), 300), Author: commit.o("author").s("name")})
		}
	}
	slices.Reverse(out)
	return out
}

// GithubErrorMessage returns what an error answer of GitHub says (raw JSON), else fallback.
func GithubErrorMessage(body json.RawMessage, fallback string) string {
	r := obj(body)
	var details []string
	for _, v := range array(r["errors"]) {
		e := obj(v)
		msg := cmp.Or(str(v), e.s("message"), strings.TrimSpace(e.s("field")+" "+e.s("code")))
		if msg != "" {
			details = append(details, msg)
		}
	}
	return cmp.Or(shortText(cmp.Or(strings.Join(details, "; "), r.s("message")), 300), fallback)
}

// GithubProtected returns the protected branches in GitHub's answer (raw JSON), valid names only, once each.
func GithubProtected(v json.RawMessage) []string {
	return protectedNames(v)
}

// PullHistoryPage is one on-demand page. An empty Next marks the end, even if a filter hid the whole page.
type PullHistoryPage struct {
	Pulls []PullRequest
	Next  string
}

// PullHistoryQuery fetches light rows without the checks and review activity used by periodic refreshes.
const PullHistoryQuery = `query AdarPullHistory($owner: String!, $name: String!, $states: [PullRequestState!], $cursor: String, $limit: Int!) {
 viewer { login }
 repository(owner: $owner, name: $name) {
  pullRequests(states: $states, first: $limit, after: $cursor, orderBy: {field: UPDATED_AT, direction: DESC}) {
   pageInfo { hasNextPage endCursor }
   nodes { ` + hostingPullFields + ` body additions deletions mergeable mergeStateStatus commits(last: 1) { totalCount } }
  }
 }
}`

// PullHistoryFromQuery maps one GitHub page and keeps pagination based on server rows, not draft filtering.
func PullHistoryFromQuery(data json.RawMessage, state PullState, cursor string) (PullHistoryPage, bool) {
	root := obj(data)
	list := root.o("repository").o("pullRequests")
	if list == nil {
		return PullHistoryPage{}, false
	}
	var page PullHistoryPage
	info := list.o("pageInfo")
	if info.b("hasNextPage") {
		page.Next = info.s("endCursor")
		if page.Next == "" || page.Next == cursor {
			return PullHistoryPage{}, false
		}
	}
	for _, n := range objects(list["nodes"]) {
		pr, ok := githubPull(n, root.o("viewer").s("login"))
		if ok && (state == "" || pr.State == state) {
			page.Pulls = append(page.Pulls, pr)
		}
	}
	return page, true
}
