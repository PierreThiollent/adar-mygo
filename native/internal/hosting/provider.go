package hosting

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"

	gitcmd "github.com/PierreThiollent/adar-mygo/native/internal/git"
	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

type provider interface {
	list() (*shared.RepoPullRequests, error)
	commits(int) ([]shared.PullCommit, error)
	create(shared.CreatePullOptions) (shared.PullRequest, error)
	merge(int, shared.MergePullOptions) error
	source(int) (pullSource, error)
	mergeChecks(int) (*shared.MergeChecks, error)
	protectedBranches() ([]string, bool, error)
}

type reviewProvider interface {
	review(int) (shared.PullReviewData, error)
	reviewAction(int, shared.ReviewAction, string) error
}

type avatarProvider interface {
	avatars([]shared.AuthorAsk) (map[string]string, error)
}

type imageProvider interface{ image(string) (string, error) }

type pullSource struct {
	head      string
	from, ref string
}

type repository struct {
	shared.HostingRemote
	provider
	dir, remoteURL string
}

func invalid(message string) error { return hostingError(shared.CodeInvalidArgument, message) }

func changedSinceLooked(service, noun string) error {
	return invalid("The " + noun + " changed on " + service + " since Adar last looked. Check it again before merging.")
}

func unlessRefused(err error) error {
	var e *shared.AdarError
	if errors.As(err, &e) && (e.Code == shared.CodeInvalidArgument || e.Code == shared.CodeNotFound) {
		return nil
	}
	return err
}

func runGit(repo string, allowFailure bool, args ...string) (gitcmd.Result, error) {
	return gitcmd.RunGit(context.Background(), args, gitcmd.RunOptions{Dir: repo, AllowFailure: allowFailure})
}

func assertRepo(repo string) error {
	if !filepath.IsAbs(repo) {
		return hostingError(shared.CodeNotARepo, "Repository path is required")
	}
	res, err := runGit(repo, true, "rev-parse", "--git-dir")
	if err != nil {
		return err
	}
	if res.Code != 0 {
		return hostingError(shared.CodeNotARepo, "Not a Git repository")
	}
	return nil
}

var preferredRemote = regexp.MustCompile(`(?m)^remote\.(.+)\.gh-resolved base$`)

func remoteOf(repo string, settings shared.AppSettings) (repository, error) {
	if err := assertRepo(repo); err != nil {
		return repository{}, err
	}
	urls, err := runGit(repo, true, "config", "--get-regexp", `^remote\..*\.url$`)
	if err != nil {
		return repository{}, err
	}
	resolved, err := runGit(repo, true, "config", "--get-regexp", `^remote\..*\.gh-resolved$`)
	if err != nil {
		return repository{}, err
	}
	preferred := ""
	if m := preferredRemote.FindStringSubmatch(resolved.Stdout); m != nil {
		preferred = m[1]
	}
	remotes := ParseRemoteURLs(urls.Stdout)
	servers := shared.KnownServers{
		Github:    settings.GithubServers,
		Gitlab:    settings.GitlabServers,
		Bitbucket: settings.BitbucketServers,
	}
	at, ok := shared.PickHostingRemote(remotes, servers, preferred)
	if !ok {
		return repository{}, nil
	}
	if !shared.IsSafeBranchName(at.Remote) {
		return repository{}, invalid("Invalid remote name")
	}
	r := repository{HostingRemote: at, dir: repo}
	for _, remote := range remotes {
		if remote.Name == at.Remote {
			r.remoteURL = remote.URL
			break
		}
	}
	return r, nil
}

func (s *Service) providerFor(repo string) (repository, error) {
	settings, err := s.deps.Settings.Settings()
	if err != nil {
		return repository{}, err
	}
	r, err := remoteOf(repo, settings)
	if err != nil {
		return r, err
	}
	switch r.Provider {
	case shared.HostingProviderBitbucketCloud, shared.HostingProviderBitbucketServer:
		r.provider, err = s.bitbucketFor(r, settings)
		return r, err
	case shared.HostingProviderAzure:
		r.provider, err = s.azureFor(r.HostingRemote, settings.AzureServers)
		return r, err
	case "gitlab":
		r.provider, err = s.gitlabFor(r.HostingRemote, settings.GitlabServers)
		return r, err
	case shared.HostingProviderGithub:
		m := shared.GithubAuthMethod(settings.GithubAuth)
		if r.Server != "" {
			m = ""
			for _, server := range settings.GithubServers {
				if server.URL == r.Server {
					m = githubMethod(server)
					break
				}
			}
		}
		if m == "" {
			return r, nil
		}
		token, err := s.githubToken(r.Server, m)
		if err != nil {
			return r, err
		}
		r.provider = &githubProvider{
			githubClient: s.githubClient(r.Server, token),
			at:           r.HostingRemote,
			path:         githubRepoPath(r.HostingRemote),
			viewer:       s.knownLogin(r.Server, m),
		}
	}
	return r, nil
}

func (s *Service) requireProvider(repo string) (repository, error) {
	r, err := s.providerFor(repo)
	if err != nil {
		return r, err
	}
	if r.Remote == "" {
		return r, invalid("This repository has no GitHub, GitLab, Bitbucket or Azure DevOps remote")
	}
	if r.provider == nil {
		return r, invalid("Pull requests are off for this repository. Turn them on in Settings → Integrations.")
	}
	return r, nil
}

func (s *Service) forPull(repo string, n int) (repository, error) {
	if n <= 0 || int64(n) > 1<<53-1 {
		return repository{}, invalid("Invalid pull request number")
	}
	return s.requireProvider(repo)
}

func (r repository) fetch(from, ref string) error {
	if from == "" || strings.HasPrefix(from, "-") || strings.HasPrefix(ref, "-") {
		return invalid("Invalid fork address")
	}
	if from != r.Remote && !strings.HasPrefix(from, "git@bitbucket.org:") {
		u, err := url.Parse(from)
		if err != nil || u.Scheme != "https" || u.User != nil {
			return invalid("Invalid fork address")
		}
		if u.Host != "bitbucket.org" && !azureForkHost(u.Hostname()) {
			return invalid("Invalid fork address")
		}
	}
	_, err := runGit(r.dir, false, "fetch", from, ref)
	return err
}

func (r repository) tracking(branch string) string { return "refs/remotes/" + r.Remote + "/" + branch }

func (r repository) fetchBranch(branch string) error {
	return r.fetch(r.Remote, "+refs/heads/"+branch+":"+r.tracking(branch))
}

func (r repository) makeBranch(n int, src pullSource) (string, error) {
	if !shared.IsSafeBranchName(src.head) {
		return "", invalid("The pull request has an unusable branch name")
	}
	branch := src.head
	err := gitcmd.Exclusive(r.dir, func() error {
		if src.from == "" {
			exists, err := runGit(r.dir, true, "show-ref", "--verify", "--quiet", "refs/heads/"+branch)
			if err != nil || exists.Code == 0 {
				return err
			}
			if err := r.fetchBranch(branch); err != nil {
				return err
			}
			_, err = runGit(r.dir, false, "branch", "--track", branch, r.tracking(branch))
			return err
		}
		branch = fmt.Sprintf("pr/%d", n)
		if r.Provider == "gitlab" {
			branch = fmt.Sprintf("mr/%d", n)
		}
		head, err := runGit(r.dir, true, "symbolic-ref", "--quiet", "--short", "HEAD")
		if err != nil {
			return err
		}
		if head.Code == 0 && strings.TrimSpace(head.Stdout) == branch {
			if err := r.fetch(src.from, src.ref); err != nil {
				return err
			}
			_, err = runGit(r.dir, false, "merge", "--ff-only", "FETCH_HEAD")
			return err
		}
		err = r.fetch(src.from, src.ref+":refs/heads/"+branch)
		var e *shared.AdarError
		if errors.As(err, &e) {
			text := strings.ToLower(e.Stderr + e.Message)
			if strings.Contains(text, "non-fast-forward") || strings.Contains(text, "rejected") {
				return invalid(branch + " has commits that are not in the pull request. Rename or delete " + branch + " to check it out again.")
			}
		}
		return err
	})
	if err != nil {
		return "", err
	}
	return branch, nil
}
