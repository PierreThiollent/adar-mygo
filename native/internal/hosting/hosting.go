// Package hosting connects Adar to the services that host repositories (GitHub and GitHub Enterprise, GitLab,
// Bitbucket Cloud and Data Center, Azure DevOps): signing in, the authors' pictures, pull requests (reading, creating,
// merging, checking out) and their reviews. Tokens are kept in the system's credential store (MyGo's Secrets), never
// logged, sent to the UI or written in clear. It mirrors src/main/hosting.
package hosting

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf16"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
	"github.com/PierreThiollent/adar-mygo/native/internal/system"
)

// Keychain keeps secrets in the system's credential store, as MyGo's SecretsModule does.
type Keychain interface {
	// Get returns the secret kept under key, ErrNoSecret when there is none.
	Get(key string) ([]byte, error)
	// Set keeps value under key; it fails where the system has no credential store.
	Set(key string, value []byte) error
	Delete(key string) error
}

// ErrNoSecret is what Keychain.Get fails with when nothing is kept under the key.
var ErrNoSecret = errors.New("no secret kept under that name")

// GhCLI is the GitHub CLI's sign-in, asked for each time and never stored by Adar. A host "" is github.com.
type GhCLI interface {
	// Token is gh's token for host; ok is false when gh is missing or signed out there.
	Token(host string) (token string, ok bool)
	// Login is gh's user on host ("" when gh is signed in but does not say who); ok is false when it is not signed in.
	Login(host string) (login string, ok bool)
	Forget(host string)
}

// GlabCLI is the GitLab CLI's sign-in, cached briefly in memory and never written by Adar.
type GlabCLI interface {
	Token(host string) (token string, ok bool)
	Forget(host string)
}

// OAuth is the OAuth app Adar signs in to GitHub from the browser with.
type OAuth struct {
	// ClientID is the app's; "" offers no sign-in from the browser.
	ClientID string
	// Now is the clock the device flow waits by (time.Now when nil).
	Now func() time.Time
}

// Deps is what the service needs.
type Deps struct {
	// UserDataDir is where Adar keeps its files.
	UserDataDir string
	Settings    *system.SettingsStore
	// HTTP makes the requests to the services (http.DefaultClient when nil).
	HTTP *http.Client
	// Keychain keeps the tokens; nil where the system has no credential store (tokens cannot be kept).
	Keychain Keychain
	// GH and Glab are the CLIs' sign-ins (the gh and glab commands when nil).
	GH   GhCLI
	Glab GlabCLI
	// GithubOAuth is the app for signing in from the browser (Adar's own when nil).
	GithubOAuth *OAuth
	// Notify shows a notification about a pull request of repo.
	Notify     func(repo string, notice shared.PullNotice)
	AppVersion string
}

// Service serves the hosting part of shared.API. Its methods may be called from any goroutine.
type Service struct {
	deps     Deps
	authMu   sync.Mutex
	logins   sync.Map // server URL to githubIdentity
	deviceMu sync.Mutex
	pending  []*pendingCode
	gitlab   gitlabCaches
	bb       bitbucketCaches
	azure    azureCaches
	avatars  cache[avatarEntry]
}

// NewService returns a service with what it needs.
func NewService(deps Deps) *Service {
	if deps.Glab == nil {
		deps.Glab = &glabCLI{now: time.Now, read: readGlabToken}
	}
	if deps.GH == nil {
		deps.GH = ghCLI{}
	}
	return &Service{deps: deps}
}

var shortSHA = regexp.MustCompile(`^[0-9a-fA-F]{7,40}$`)
var remoteLine = regexp.MustCompile(`^remote\.(.+)\.url (.+)$`)

// ParseRemoteURLs reads the output of `git config --get-regexp ^remote\..*\.url$`: each remote with its address.
func ParseRemoteURLs(lines string) []shared.RemoteURL {
	out := []shared.RemoteURL{}
	for line := range strings.SplitSeq(lines, "\n") {
		if m := remoteLine.FindStringSubmatch(strings.TrimSpace(line)); m != nil {
			out = append(out, shared.RemoteURL{Name: m[1], URL: m[2]})
		}
	}
	return out
}

// GithubConnection says how Adar is signed in to GitHub and its servers; DetectGh also asks gh who it is signed in as.
func (s *Service) GithubConnection(opts shared.GithubConnectionOptions) (shared.GithubConnection, error) {
	s.authMu.Lock()
	defer s.authMu.Unlock()
	return s.connection(opts)
}

// ConnectGithub signs in to GitHub (server nil) or a GitHub Enterprise server, with a token (checked, then kept in the keychain) or with gh.
func (s *Service) ConnectGithub(method shared.GithubAuthMethod, token string, server *shared.GithubServerTarget) (shared.GithubConnection, error) {
	if method != shared.GithubAuthMethodGH && method != shared.GithubAuthMethodToken {
		return shared.GithubConnection{}, invalid("Unknown sign-in method")
	}
	s.authMu.Lock()
	defer s.authMu.Unlock()
	return s.signIn(method, token, server)
}

// DisconnectGithub signs out of GitHub (server "") or of a server, forgetting its token.
func (s *Service) DisconnectGithub(server string) (shared.GithubConnection, error) {
	s.authMu.Lock()
	defer s.authMu.Unlock()
	if server != "" {
		var ok bool
		server, ok = system.NormalizeServerURL(server, false)
		if !ok {
			return shared.GithubConnection{}, invalid("Invalid server address")
		}
	}
	s.logins.Delete(server)
	s.deps.GH.Forget(serverHost(server))
	if err := s.githubStore(server).Clear(); err != nil {
		return shared.GithubConnection{}, err
	}
	if err := s.saveGithub(server, "", ""); err != nil {
		return shared.GithubConnection{}, err
	}
	return s.connection(shared.GithubConnectionOptions{})
}

// AuthorAvatars returns the authors' pictures (data: URLs by lower-case email) the repository's hosting service keeps, while its pull requests are on.
func (s *Service) AuthorAvatars(repo string, authors []shared.AuthorAsk) (map[string]string, error) {
	if err := assertRepo(repo); err != nil {
		return nil, err
	}
	settings, err := s.deps.Settings.Settings()
	if err != nil {
		return nil, err
	}
	if !settings.ProviderAvatars {
		return map[string]string{}, nil
	}
	asks := uniqueAuthors(authors)
	if len(asks) == 0 {
		return map[string]string{}, nil
	}
	r, err := s.providerFor(repo)
	p, ok := r.provider.(avatarProvider)
	if err != nil || !ok {
		return map[string]string{}, nil
	}
	return s.pictures(r, p, asks), nil
}

// StartGithubSignIn starts signing in from the browser (GitHub's device flow): the code to type on GitHub's page.
func (s *Service) StartGithubSignIn() (shared.GithubDeviceCode, error) {
	return s.startDevice()
}

// CheckGithubSignIn asks GitHub whether the code was entered, no more often than it allows: the connection once it was, nil until then.
func (s *Service) CheckGithubSignIn(id string) (*shared.GithubConnection, error) {
	token, err := s.pollDevice(id)
	if err != nil || token == "" {
		return nil, err
	}
	s.authMu.Lock()
	defer s.authMu.Unlock()
	conn, err := s.signIn(shared.GithubAuthMethodBrowser, token, nil)
	if err != nil {
		return nil, err
	}
	return &conn, nil
}

// CancelGithubSignIn gives up a sign-in from the browser.
func (s *Service) CancelGithubSignIn(id string) error {
	s.deviceMu.Lock()
	defer s.deviceMu.Unlock()
	s.forgetCode(id)
	return nil
}

// BitbucketConnections says how Adar is signed in to Bitbucket Cloud and Data Center servers.
func (s *Service) BitbucketConnections() (shared.BitbucketConnections, error) {
	s.authMu.Lock()
	defer s.authMu.Unlock()
	return s.bbConnections()
}

// ConnectBitbucket signs in to Bitbucket Cloud (an email and an API token) or a Data Center server (an HTTP access token).
func (s *Service) ConnectBitbucket(opts shared.BitbucketConnect) (shared.BitbucketConnections, error) {
	s.authMu.Lock()
	defer s.authMu.Unlock()
	if err := s.connectBitbucket(opts); err != nil {
		return shared.BitbucketConnections{}, err
	}
	return s.bbConnections()
}

// DisconnectBitbucket signs out of Bitbucket Cloud or a server.
func (s *Service) DisconnectBitbucket(target shared.BitbucketTarget) (shared.BitbucketConnections, error) {
	s.authMu.Lock()
	defer s.authMu.Unlock()
	if err := s.disconnectBitbucket(target); err != nil {
		return shared.BitbucketConnections{}, err
	}
	return s.bbConnections()
}

// GitlabConnections says how Adar is signed in to GitLab servers; Detect also says which sign-ins glab and git have for that server.
func (s *Service) GitlabConnections(opts shared.GitlabConnectionsOptions) (shared.GitlabConnections, error) {
	s.authMu.Lock()
	defer s.authMu.Unlock()
	return s.gitlabConnections(opts.Detect)
}

// ConnectGitlab signs in to a GitLab server with a personal access token, glab's sign-in or the token git keeps.
func (s *Service) ConnectGitlab(opts shared.GitlabConnect) (shared.GitlabConnections, error) {
	s.authMu.Lock()
	defer s.authMu.Unlock()
	if err := s.connectGitlab(opts); err != nil {
		return shared.GitlabConnections{}, err
	}
	return s.gitlabConnections("")
}

// DisconnectGitlab signs out of a GitLab server.
func (s *Service) DisconnectGitlab(url string) (shared.GitlabConnections, error) {
	s.authMu.Lock()
	defer s.authMu.Unlock()
	var empty shared.GitlabConnections
	s.gitlab.users.Delete(url)
	if err := s.serverStore("gitlab", url).Clear(); err != nil {
		return empty, err
	}
	settings, err := s.deps.Settings.Settings()
	if err != nil {
		return empty, err
	}
	if err = s.updateServers("gitlabServers", settings.GitlabServers, url, "", ""); err != nil {
		return empty, err
	}
	return s.gitlabConnections("")
}

// AzureConnections says which Azure DevOps organizations Adar is signed in to.
func (s *Service) AzureConnections() (shared.AzureConnections, error) {
	s.authMu.Lock()
	defer s.authMu.Unlock()
	return s.azureConnections()
}

// ConnectAzure signs in to an Azure DevOps organization with a personal access token.
func (s *Service) ConnectAzure(opts shared.AzureConnect) (shared.AzureConnections, error) {
	s.authMu.Lock()
	defer s.authMu.Unlock()
	if err := s.connectAzure(opts); err != nil {
		return shared.AzureConnections{}, err
	}
	return s.azureConnections()
}

// DisconnectAzure signs out of an Azure DevOps organization.
func (s *Service) DisconnectAzure(url string) (shared.AzureConnections, error) {
	s.authMu.Lock()
	defer s.authMu.Unlock()
	s.azure.users.Delete(url)
	if err := s.serverStore("azure", url).Clear(); err != nil {
		return shared.AzureConnections{}, err
	}
	if err := s.saveOrganization(url, false); err != nil {
		return shared.AzureConnections{}, err
	}
	return s.azureConnections()
}

// PullRequests returns the pull requests of the repository's hosting remote; nil when it has none or its service is off.
func (s *Service) PullRequests(repo string) (*shared.RepoPullRequests, error) {
	r, err := s.providerFor(repo)
	if err != nil || r.provider == nil {
		return nil, err
	}
	return r.list()
}

// PullRequestCommits returns the commits of a pull request.
func (s *Service) PullRequestCommits(repo string, number int) ([]shared.PullCommit, error) {
	r, err := s.forPull(repo, number)
	if err != nil {
		return nil, err
	}
	return r.commits(number)
}

// PullRequestMergeChecks says what keeps a pull request from merging, for services that say so (nil for others).
func (s *Service) PullRequestMergeChecks(repo string, number int) (*shared.MergeChecks, error) {
	r, err := s.forPull(repo, number)
	if err != nil {
		return nil, err
	}
	return r.mergeChecks(number)
}

// ProtectedBranches returns the branches and patterns the hosting service protects (Clean up branches keeps them); known is false when the sign-in may not see them.
func (s *Service) ProtectedBranches(repo string) (branches []string, known bool, err error) {
	r, err := s.requireProvider(repo)
	if err != nil {
		return nil, false, err
	}
	return r.protectedBranches()
}

// CreatePullRequest opens a pull request, its input checked first.
func (s *Service) CreatePullRequest(repo string, opts shared.CreatePullOptions) (shared.PullRequest, error) {
	var empty shared.PullRequest
	opts.Title = strings.TrimSpace(opts.Title)
	switch {
	case opts.Title == "":
		return empty, invalid("The pull request needs a title")
	case len(utf16.Encode([]rune(opts.Title))) > shared.MaxTitle:
		return empty, invalid(fmt.Sprintf("The title is longer than %d characters", shared.MaxTitle))
	case len(utf16.Encode([]rune(opts.Body))) > shared.MaxBody*3:
		return empty, invalid("The description is too long")
	case !shared.IsSafeBranchName(opts.Head) || !shared.IsSafeBranchName(opts.Base):
		return empty, invalid("Invalid branch name")
	case opts.Head == opts.Base:
		return empty, invalid("Choose two different branches")
	}
	r, err := s.requireProvider(repo)
	if err != nil {
		return empty, err
	}
	return r.create(opts)
}

// MergePullRequest merges a pull request, only at the commit the user saw (HeadSHA).
func (s *Service) MergePullRequest(repo string, number int, opts shared.MergePullOptions) error {
	switch opts.Method {
	case shared.MergeMethodMerge, shared.MergeMethodRebase, shared.MergeMethodSquash, shared.MergeMethodFastForward:
	default:
		return invalid("Unknown merge method")
	}
	if !shortSHA.MatchString(opts.HeadSHA) {
		return invalid("Invalid commit")
	}
	opts.HeadSHA = strings.ToLower(opts.HeadSHA)
	r, err := s.forPull(repo, number)
	if err != nil {
		return err
	}
	return r.merge(number, opts)
}

// PullRequestBranch makes or fast-forwards the local branch of a pull request (its own name, or pr/<n> / mr/<n> for a fork's) and returns it; local commits are never overwritten.
func (s *Service) PullRequestBranch(repo string, number int) (string, error) {
	r, err := s.forPull(repo, number)
	if err != nil {
		return "", err
	}
	src, err := r.source(number)
	if err != nil {
		return "", err
	}
	return r.makeBranch(number, src)
}

// PullReview returns what a review of a pull request shows: its files, threads and comments.
func (s *Service) PullReview(repo string, number int) (shared.PullReviewData, error) {
	r, err := s.forPull(repo, number)
	if err != nil {
		return shared.PullReviewData{}, err
	}
	p, ok := r.provider.(reviewProvider)
	if !ok {
		return shared.PullReviewData{}, invalid("This provider does not support reviews yet")
	}
	return p.review(number)
}

// PullReviewAction comments on, approves or asks for changes on a pull request.
func (s *Service) PullReviewAction(repo string, number int, action shared.ReviewAction) error {
	b, err := json.Marshal(action)
	if err != nil {
		return err
	}
	if action.Kind == "submit" && len(action.Comments) == 0 {
		v := asObject(decoded(b))
		v["comments"] = []shared.DraftComment{}
		b = encoded(v)
	}
	a, ok := shared.ParseReviewAction(b)
	if !ok {
		return invalid("Invalid review action")
	}
	r, err := s.forPull(repo, number)
	if err != nil {
		return err
	}
	p, ok := r.provider.(reviewProvider)
	if !ok {
		return invalid("This provider does not support reviews yet")
	}
	return p.reviewAction(number, a, repo)
}

// PreparePullReview fetches what a review of a pull request compares, and returns the range to show.
func (s *Service) PreparePullReview(repo string, number int, opts shared.PreparePullReviewOptions) (shared.ReviewRange, error) {
	var empty shared.ReviewRange
	head := fullSHA(opts.Head)
	if head == "" {
		return empty, invalid("Invalid commit")
	}
	if !shared.IsSafeBranchName(opts.BaseRef) {
		return empty, invalid("Invalid branch name")
	}
	var since, base string
	if opts.Since != nil {
		since = fullSHA(*opts.Since)
		if since == "" {
			return empty, invalid("Invalid commit")
		}
	}
	if opts.BaseSHA != nil {
		base = fullSHA(*opts.BaseSHA)
		if base == "" {
			return empty, invalid("Invalid commit")
		}
	}
	r, err := s.forPull(repo, number)
	if err != nil {
		return empty, err
	}
	return r.prepareReview(number, head, opts.BaseRef, base, since)
}

// NotifyPullRequest shows a notification about a pull request, cleaned first.
func (s *Service) NotifyPullRequest(repo string, notice shared.PullNotice) error {
	if err := assertRepo(repo); err != nil {
		return err
	}
	b, err := json.Marshal(notice)
	if err != nil {
		return err
	}
	clean, ok := shared.ParsePullNotice(b)
	if !ok {
		return invalid("Invalid notification")
	}
	if s.deps.Notify != nil {
		s.deps.Notify(repo, clean)
	}
	return nil
}
