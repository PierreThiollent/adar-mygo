package hosting

import (
	"bytes"
	"context"
	"errors"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	gitcmd "github.com/PierreThiollent/adar-mygo/native/internal/git"
	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
	"github.com/PierreThiollent/adar-mygo/native/internal/system"
)

type glabCLI struct {
	hosts sync.Map // host to *glabCredential; the credential stays only in memory.
	now   func() time.Time
	read  func(string) (string, bool)
}

type glabCredential struct {
	mu    sync.Mutex
	token string
	until time.Time
}

const glabCredentialTTL = 5 * time.Minute

func (g *glabCLI) Forget(host string) { g.hosts.Delete(host) }

func (g *glabCLI) Token(host string) (string, bool) {
	if !githubHost.MatchString(host) {
		return "", false
	}
	value, _ := g.hosts.LoadOrStore(host, &glabCredential{})
	entry := value.(*glabCredential)
	entry.mu.Lock()
	defer entry.mu.Unlock()

	if entry.token != "" && g.now().Before(entry.until) {
		return entry.token, true
	}
	entry.token = ""
	token, ok := g.read(host)
	if !ok {
		return "", false
	}
	entry.token, entry.until = token, g.now().Add(glabCredentialTTL)
	return token, true
}

func readGlabToken(host string) (string, bool) {
	run := func(args ...string) (string, string) {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		c := exec.CommandContext(ctx, "glab", args...)
		c.Env = append(os.Environ(), "NO_PROMPT=1", "GLAB_CHECK_UPDATE=false", "NO_COLOR=1")
		var out, diagnostic bytes.Buffer
		c.Stdout = &out
		c.Stderr = &diagnostic
		// Status can still report this host when another host failed.
		if err := c.Run(); err != nil && ctx.Err() != nil {
			return "", ""
		}
		return out.String(), diagnostic.String()
	}
	out, _ := run("config", "get", "token", "--host", host)
	if t := strings.TrimSpace(out); IsPlausibleToken(t) {
		return t, true
	}
	return GlabStatusToken(run("auth", "status", "--hostname", host, "--show-token"))
}

func gitCredential(server string) (string, bool) {
	u, err := url.Parse(server)
	if err != nil {
		return "", false
	}
	input := "protocol=" + u.Scheme + "\nhost=" + u.Host + "\n"
	if path := strings.TrimPrefix(u.EscapedPath(), "/"); path != "" {
		input += "path=" + path + "\n"
	}
	// Do not pick up a credential helper from the working directory's repository.
	args := []string{
		"-c", "core.askPass=",
		"-c", "credential.interactive=false",
		"credential", "fill",
	}
	res, err := gitcmd.RunGit(context.Background(), args, gitcmd.RunOptions{
		Dir:          os.TempDir(),
		Input:        []byte(input + "\n"),
		AllowFailure: true,
		Timeout:      15 * time.Second,
		Env: map[string]string{
			"GIT_ASKPASS":         "",
			"SSH_ASKPASS":         "",
			"GCM_INTERACTIVE":     "never",
			"GIT_TERMINAL_PROMPT": "0",
			"GIT_DIR":             "",
			"GIT_WORK_TREE":       "",
		},
	})
	if err != nil || res.Code != 0 {
		return "", false
	}
	for line := range strings.SplitSeq(res.Stdout, "\n") {
		if t, ok := strings.CutPrefix(line, "password="); ok {
			t = strings.TrimSpace(t)
			if IsPlausibleToken(t) {
				return t, true
			}
		}
	}
	return "", false
}

func (s *Service) gitlabToken(server string, m shared.ServerAuth) (string, error) {
	host := serverHost(server)
	switch m {
	case "glab":
		if t, ok := s.deps.Glab.Token(host); ok && IsPlausibleToken(t) {
			return t, nil
		}
		return "", hostingError(shared.CodeAuthFailed, "The GitLab CLI is not signed in to "+host+".")
	case "git":
		if t, ok := gitCredential(server); ok {
			return t, nil
		}
		return "", hostingError(shared.CodeAuthFailed, "Git has no saved token for "+host+".")
	default:
		if t, ok := s.serverStore("gitlab", server).Read(); ok {
			return t, nil
		}
		return "", hostingError(shared.CodeAuthFailed, "No token for "+host+" is stored on this computer. Sign in again.")
	}
}

func (s *Service) gitlabClient(server, t string) *apiClient {
	api := newAPIClient(s.deps, server+"/api/v4", "GitLab", "Bearer "+t)
	limit, _ := s.gitlab.limits.LoadOrStore(server, &requestCooldown{})
	api.cooldown = limit.(*requestCooldown)
	api.errorMessage = shared.GitlabErrorMessage
	api.onUnauthorized = func() {
		s.gitlab.users.Delete(server)
		s.deps.Glab.Forget(serverHost(server))
	}
	return api
}

func (s *Service) gitlabWho(server string, api *apiClient) (*shared.GitlabUser, error) {
	if v, ok := s.gitlab.users.Load(server); ok {
		return v.(*shared.GitlabUser), nil
	}
	b, err := api.get("/user")
	if err != nil {
		return nil, err
	}
	who, ok := shared.GitlabUserOf(b)
	if !ok || api.redact(who.Name) != who.Name || api.redact(who.Username) != who.Username {
		return nil, hostingError(shared.CodeAuthFailed, "GitLab did not say who is signed in")
	}
	s.gitlab.users.Store(server, &who)
	return &who, nil
}

func (s *Service) gitlabConnections(detect string) (shared.GitlabConnections, error) {
	c := shared.GitlabConnections{Servers: []shared.GitlabConnectionsServer{}, CanStoreToken: s.deps.Keychain != nil}
	settings, err := s.deps.Settings.Settings()
	if err != nil {
		return c, err
	}
	for _, server := range settings.GitlabServers {
		item := shared.GitlabConnectionsServer{URL: server.URL, Host: serverHost(server.URL), Method: server.Auth}
		if item.Method != "glab" && item.Method != "git" {
			item.Method = "token"
		}
		token, err := s.gitlabToken(item.URL, item.Method)
		if err == nil {
			var who *shared.GitlabUser
			who, err = s.gitlabWho(item.URL, s.gitlabClient(item.URL, token))
			if err == nil {
				item.Login = new(who.Name)
			}
		}
		if err != nil {
			item.Error = new(err.Error())
		}
		c.Servers = append(c.Servers, item)
	}
	if server, ok := system.NormalizeServerURL(detect, false); ok {
		_, glab := s.deps.Glab.Token(serverHost(server))
		_, git := gitCredential(server)
		c.Found = &shared.GitlabConnectionsFound{Glab: glab, Git: git}
	}
	return c, nil
}

func (s *Service) connectGitlab(opts shared.GitlabConnect) error {
	if opts.Method == "" {
		opts.Method = "token"
	}
	if opts.Method != "token" && opts.Method != "glab" && opts.Method != "git" {
		return invalid("Unknown sign-in method")
	}
	server, ok := system.NormalizeServerURL(opts.URL, false)
	if !ok {
		return invalid("Use the https address of your GitLab, such as https://gitlab.example.com")
	}
	store := s.serverStore("gitlab", server)
	token := strings.TrimSpace(opts.Token)
	if opts.Method == "token" {
		if !IsPlausibleToken(token) {
			return invalid("That does not look like a GitLab token")
		}
		if !store.Available() {
			return invalid("This computer offers no protected storage for a token.")
		}
	} else {
		s.deps.Glab.Forget(serverHost(server))
		var err error
		token, err = s.gitlabToken(server, opts.Method)
		if err != nil {
			return err
		}
	}
	s.gitlab.users.Delete(server)
	_, err := s.gitlabWho(server, s.gitlabClient(server, token))
	if err != nil {
		var e *shared.AdarError
		if opts.Method == "git" && errors.As(err, &e) && e.Code == shared.CodeAuthFailed {
			msg := "What git keeps for " + serverHost(server) + " is not a token GitLab accepts " +
				"(it may be a password). Use a personal access token."
			return hostingError(shared.CodeAuthFailed, msg)
		}
		return err
	}
	if opts.Method == "token" {
		err = store.Write(token)
	} else {
		err = store.Clear()
	}
	if err != nil {
		return err
	}
	settings, err := s.deps.Settings.Settings()
	if err != nil {
		return err
	}
	return s.updateServers("gitlabServers", settings.GitlabServers, server, opts.RemoteHost, opts.Method)
}
