package hosting

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// The CLI owns its credentials. Ask again for each operation instead of copying them.
type ghCLI struct{}

var githubHost = regexp.MustCompile(`^[a-zA-Z0-9.-]{1,200}(:[0-9]{1,5})?$`)

func (ghCLI) Forget(string) {}

func (ghCLI) Token(host string) (string, bool) {
	if host == "" {
		host = "github.com"
	}
	if !githubHost.MatchString(host) {
		return "", false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "gh", "auth", "token", "--hostname", host)
	cmd.Env = append(os.Environ(), "GH_PROMPT_DISABLED=1", "GH_NO_UPDATE_NOTIFIER=1")
	b, err := cmd.Output()
	token := strings.TrimSpace(string(b))
	if err != nil || !IsPlausibleToken(token) {
		return "", false
	}
	return token, true
}

func (g ghCLI) Login(host string) (string, bool) {
	token, ok := g.Token(host)
	if !ok {
		return "", false
	}
	env := map[string]string{}
	for _, k := range []string{"GH_CONFIG_DIR", "XDG_CONFIG_HOME", "AppData"} {
		env[k] = os.Getenv(k)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", true
	}
	b, err := os.ReadFile(filepath.Join(GhConfigDir(env, runtime.GOOS, home), "hosts.yml"))
	if err != nil {
		return "", true
	}
	user, _ := GhUserFromHosts(string(b), host)
	if user == token {
		return "", true
	}
	return user, true
}

type githubClient struct {
	api    *apiClient
	prefix string
}

func (s *Service) githubClient(server, token string) *githubClient {
	base, prefix := shared.GithubAPI, ""
	if server != "" {
		base, prefix = server+"/api", "/v3"
	}
	api := newAPIClient(s.deps, base, "GitHub", "Bearer "+token)
	api.accept = "application/vnd.github+json"
	api.headers = http.Header{"X-GitHub-Api-Version": {"2022-11-28"}}
	api.errorMessage = shared.GithubErrorMessage
	api.onUnauthorized = func() {
		s.logins.Delete(server)
		s.deps.GH.Forget(serverHost(server))
	}
	return &githubClient{api, prefix}
}

func (c *githubClient) rest(method, path string, body any) (json.RawMessage, error) {
	return c.api.json(method, c.prefix+path, body)
}

func (c *githubClient) login() (string, error) {
	data, err := c.rest("GET", "/user", nil)
	if err != nil {
		return "", err
	}
	var user struct{ Login string }
	if json.Unmarshal(data, &user) != nil || user.Login == "" || c.api.redact(user.Login) != user.Login {
		return "", hostingError(shared.CodeAuthFailed, "GitHub did not say who is signed in")
	}
	return user.Login, nil
}

func (c *githubClient) graphql(query string, variables map[string]any) (json.RawMessage, error) {
	raw, err := c.api.json("POST", "/graphql", map[string]any{"query": query, "variables": variables})
	if err != nil {
		return nil, err
	}
	var result struct {
		Data   json.RawMessage
		Errors []struct{ Type string }
	}
	if json.Unmarshal(raw, &result) != nil {
		return nil, hostingError(shared.CodeUnknown, "GitHub could not answer")
	}
	if len(result.Errors) == 0 {
		return result.Data, nil
	}
	mutation := strings.HasPrefix(strings.TrimSpace(query), "mutation")
	code := shared.CodeUnknown
	fallback := "GitHub could not answer"
	if mutation {
		fallback = "GitHub refused the change"
	} else {
		for _, e := range result.Errors {
			if e.Type == "NOT_FOUND" {
				code = shared.CodeNotFound
				break
			}
		}
		if code != shared.CodeNotFound && len(result.Data) > 0 && string(result.Data) != "null" {
			return result.Data, nil
		}
	}
	return nil, hostingError(code, "GitHub: "+c.api.redact(shared.GithubErrorMessage(raw, fallback)))
}

type githubProvider struct {
	*githubClient
	at           shared.HostingRemote
	path, viewer string
}

func (g *githubProvider) variables() map[string]any {
	return map[string]any{"owner": g.at.Owner, "name": g.at.Name}
}

func (g *githubProvider) list() (*shared.RepoPullRequests, error) {
	data, err := g.graphql(shared.PullsQuery, g.variables())
	if err != nil {
		return nil, err
	}
	result, ok := shared.PullsFromQuery(data, shared.PullsAt{
		Owner:  g.at.Owner,
		Name:   g.at.Name,
		Remote: g.at.Remote,
		Host:   g.at.Host,
	})
	if !ok {
		return nil, hostingError(shared.CodeNotFound, "GitHub: "+g.at.Owner+"/"+g.at.Name+" was not found, or this sign-in has no access to it")
	}
	return &result, nil
}

func (g *githubProvider) pull(n int) string { return fmt.Sprintf("%s/pulls/%d", g.path, n) }

func (g *githubProvider) commits(n int) ([]shared.PullCommit, error) {
	data, err := g.rest("GET", g.pull(n)+"/commits?per_page=100", nil)
	if err != nil {
		return nil, err
	}
	return shared.PullCommitsFromRest(data), nil
}

func (g *githubProvider) create(opts shared.CreatePullOptions) (shared.PullRequest, error) {
	data, err := g.rest("POST", g.path+"/pulls", opts)
	if err != nil {
		return shared.PullRequest{}, err
	}
	pr, ok := shared.PullFromRest(data, g.viewer)
	if !ok {
		return pr, hostingError(shared.CodeUnknown, "GitHub created the pull request but its answer could not be read")
	}
	return pr, nil
}

func (g *githubProvider) merge(n int, opts shared.MergePullOptions) error {
	if opts.Method == shared.MergeMethodFastForward {
		return invalid("GitHub does not merge by fast-forwarding")
	}
	if !commitID.MatchString(opts.HeadSHA) {
		return invalid("Invalid commit")
	}
	_, err := g.rest("PUT", g.pull(n)+"/merge", map[string]any{"merge_method": opts.Method, "sha": opts.HeadSHA})
	if err != nil {
		msg := strings.ToLower(err.Error())
		if strings.Contains(msg, "head branch was modified") || strings.Contains(msg, "sha") {
			return changedSinceLooked("GitHub", "pull request")
		}
	}
	return err
}

func (g *githubProvider) source(n int) (pullSource, error) {
	data, err := g.rest("GET", g.pull(n), nil)
	if err != nil {
		return pullSource{}, err
	}
	pr, ok := shared.PullFromRest(data, g.viewer)
	if !ok {
		return pullSource{}, hostingError(shared.CodeUnknown, fmt.Sprintf("Pull request #%d could not be read", n))
	}
	src := pullSource{head: pr.HeadRef}
	if pr.HeadFork != nil {
		src.from = g.at.Remote
		src.ref = fmt.Sprintf("refs/pull/%d/head", n)
	}
	return src, nil
}

func (*githubProvider) mergeChecks(int) (*shared.MergeChecks, error) { return nil, nil }

func (g *githubProvider) protectedBranches() ([]string, bool, error) {
	data, err := g.rest("GET", g.path+"/branches?protected=true&per_page=100", nil)
	if err != nil {
		return nil, false, unlessRefused(err)
	}
	return shared.GithubProtected(data), true, nil
}

func githubRepoPath(at shared.HostingRemote) string {
	return "/repos/" + url.PathEscape(at.Owner) + "/" + url.PathEscape(at.Name)
}
