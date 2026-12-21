package hosting

import (
	"net/url"
	"strings"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
	"github.com/PierreThiollent/adar-mygo/native/internal/system"
)

const noStorage = "This computer offers no protected storage for a token. Use the GitHub CLI instead."

func serverHost(server string) string {
	u, err := url.Parse(server)
	if err != nil {
		return ""
	}
	return u.Host
}

func (s *Service) githubStore(server string) *TokenStore {
	if server == "" {
		return NewTokenStore(s.deps.Keychain, "github-token")
	}
	return s.serverStore("github", server)
}

func githubMethod(server shared.HostingServer) shared.GithubAuthMethod {
	if server.Auth == "gh" {
		return shared.GithubAuthMethodGH
	}
	return shared.GithubAuthMethodToken
}

func (s *Service) githubToken(server string, m shared.GithubAuthMethod) (string, error) {
	host := serverHost(server)
	if m == shared.GithubAuthMethodGH {
		if t, ok := s.deps.GH.Token(host); ok && IsPlausibleToken(t) {
			return t, nil
		}
		if host == "" {
			host = "github.com"
		}
		msg := "The GitHub CLI is not signed in to " + host + ". Run “gh auth login --hostname " +
			host + "”, or sign in again in Adar."
		return "", hostingError(shared.CodeAuthFailed, msg)
	}
	if t, ok := s.githubStore(server).Read(); ok {
		return t, nil
	}
	if host == "" {
		return "", hostingError(shared.CodeAuthFailed, "No GitHub token is stored on this computer. Sign in again.")
	}
	return "", hostingError(shared.CodeAuthFailed, "No token for "+host+" is stored on this computer. Sign in again.")
}

type githubIdentity struct {
	method shared.GithubAuthMethod
	login  string
}

func (s *Service) knownLogin(server string, m shared.GithubAuthMethod) string {
	if v, ok := s.logins.Load(server); ok && v.(githubIdentity).method == m {
		return v.(githubIdentity).login
	}
	return ""
}

func (s *Service) identity(server string, m shared.GithubAuthMethod) (login, problem *string) {
	if user := s.knownLogin(server, m); user != "" {
		return &user, nil
	}
	token, err := s.githubToken(server, m)
	if err == nil {
		var user string
		user, err = s.githubClient(server, token).login()
		if err == nil {
			s.logins.Store(server, githubIdentity{m, user})
			return &user, nil
		}
	}
	return nil, new(err.Error())
}

func (s *Service) connection(opts shared.GithubConnectionOptions) (shared.GithubConnection, error) {
	settings, err := s.deps.Settings.Settings()
	if err != nil {
		return shared.GithubConnection{}, err
	}
	store := s.githubStore("").Available()
	c := shared.GithubConnection{
		CanStoreToken: store,
		CanUseBrowser: store && s.browserAvailable(),
		Servers:       []shared.GithubConnectionServer{},
	}
	m := shared.GithubAuthMethod(settings.GithubAuth)
	asked, _ := system.NormalizeServerURL(opts.Server, false)
	if opts.DetectGh || asked == "" && m == shared.GithubAuthMethodGH {
		if login, ok := s.deps.GH.Login(serverHost(asked)); ok {
			c.GhLogin = &login
		}
	}
	if m != "" {
		c.Method = &m
		c.Login, c.Error = s.identity("", m)
	}
	for _, server := range settings.GithubServers {
		item := shared.GithubConnectionServer{URL: server.URL, Host: serverHost(server.URL), Method: githubMethod(server)}
		item.Login, item.Error = s.identity(item.URL, item.Method)
		c.Servers = append(c.Servers, item)
	}
	return c, nil
}

func (s *Service) saveGithub(server, remoteHost string, m shared.GithubAuthMethod) error {
	if server == "" {
		_, err := s.deps.Settings.UpdateSettings(map[string]any{"githubAuth": m})
		return err
	}
	settings, err := s.deps.Settings.Settings()
	if err != nil {
		return err
	}
	return s.updateServers("githubServers", settings.GithubServers, server, remoteHost, shared.ServerAuth(m))
}

func (s *Service) signIn(m shared.GithubAuthMethod, token string, target *shared.GithubServerTarget) (shared.GithubConnection, error) {
	var empty shared.GithubConnection
	server, remote := "", ""
	if target != nil {
		var ok bool
		server, ok = system.NormalizeServerURL(target.URL, false)
		if !ok {
			return empty, invalid("Use the https address of your GitHub Enterprise server, such as https://github.example.com")
		}
		remote = target.RemoteHost
	}
	store := s.githubStore(server)
	if m == shared.GithubAuthMethodGH {
		s.deps.GH.Forget(serverHost(server))
		var err error
		token, err = s.githubToken(server, m)
		if err != nil {
			return empty, err
		}
	} else {
		token = strings.TrimSpace(token)
		if !IsPlausibleToken(token) {
			return empty, invalid("That does not look like a GitHub token")
		}
		if !store.Available() {
			return empty, invalid(noStorage)
		}
	}
	user, err := s.githubClient(server, token).login()
	if err != nil {
		return empty, err
	}
	if m == shared.GithubAuthMethodGH {
		err = store.Clear()
	} else {
		err = store.Write(token)
	}
	if err != nil {
		return empty, err
	}
	if err = s.saveGithub(server, remote, m); err != nil {
		return empty, err
	}
	s.logins.Store(server, githubIdentity{m, user})
	return s.connection(shared.GithubConnectionOptions{})
}
