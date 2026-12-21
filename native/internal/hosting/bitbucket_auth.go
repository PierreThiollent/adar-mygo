package hosting

import (
	"encoding/base64"
	"regexp"
	"strings"
	"sync"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
	"github.com/PierreThiollent/adar-mygo/native/internal/system"
)

var accountEmail = regexp.MustCompile(`^[^\s@:]{1,100}@[^\s@:]{1,200}$`)
var serverUser = regexp.MustCompile(`^[^\s<>]{1,100}$`)

type bitbucketCaches struct {
	users    sync.Map
	pulls    cache[object]
	builds   cache[[]shared.PullCheck]
	activity cache[shared.PullActivity]
}

func basicAuth(user, token string) string {
	return "Basic " + base64.StdEncoding.EncodeToString([]byte(user+":"+token))
}

func (s *Service) bbStore(server string) *TokenStore {
	if server == "" {
		return NewTokenStore(s.deps.Keychain, "bitbucket-token")
	}
	return s.serverStore("bitbucket", server)
}

func (s *Service) bbClient(server, email, token string) (*apiClient, error) {
	if token == "" {
		var ok bool
		token, ok = s.bbStore(server).Read()
		if !ok {
			return nil, hostingError(shared.CodeAuthFailed, "No Bitbucket token is stored on this computer. Sign in again.")
		}
	}
	base, auth := server, "Bearer "+token
	if server == "" {
		base, auth = shared.BitbucketAPI, basicAuth(email, token)
	}
	api := newAPIClient(s.deps, base, "Bitbucket", auth)
	api.errorMessage = shared.BitbucketErrorMessage
	api.onUnauthorized = func() { s.bb.users.Delete(server + email) }
	return api, nil
}

func serverWho(api *apiClient) (string, error) {
	res, err := api.call("GET", "/rest/api/1.0/application-properties", nil)
	if err != nil {
		return "", err
	}
	if name := res.headers.Get("X-AUSERNAME"); name != "" && name == api.redact(name) {
		return name, nil
	}
	who, err := api.call("GET", "/plugins/servlet/applinks/whoami", nil)
	if name := strings.TrimSpace(who.text); err == nil && serverUser.MatchString(name) && name == api.redact(name) {
		return name, nil
	}
	return "", hostingError(shared.CodeAuthFailed, "Bitbucket did not say who the token belongs to")
}

func (s *Service) bbWho(api *apiClient, server, email string) (*shared.CloudViewer, error) {
	key := server + email
	if v, ok := s.bb.users.Load(key); ok {
		return v.(*shared.CloudViewer), nil
	}
	var user shared.CloudViewer
	if server != "" {
		name, err := serverWho(api)
		if err != nil {
			return nil, err
		}
		user.Name = name
	} else {
		b, err := api.get("/user")
		if err != nil {
			return nil, err
		}
		var ok bool
		user, ok = shared.CloudViewerOf(b)
		if !ok || user.Name != api.redact(user.Name) {
			return nil, hostingError(shared.CodeAuthFailed, "Bitbucket did not say who is signed in")
		}
	}
	s.bb.users.Store(key, &user)
	return &user, nil
}

func (s *Service) bbLogin(server, email string) (login, problem *string) {
	api, err := s.bbClient(server, email, "")
	if err != nil {
		return nil, new(err.Error())
	}
	who, err := s.bbWho(api, server, email)
	if err != nil {
		return nil, new(err.Error())
	}
	return new(who.Name), nil
}

func (s *Service) bbConnections() (shared.BitbucketConnections, error) {
	out := shared.BitbucketConnections{
		Servers:       []shared.BitbucketConnectionsServer{},
		CanStoreToken: s.deps.Keychain != nil,
	}
	settings, err := s.deps.Settings.Settings()
	if err != nil {
		return out, err
	}
	if settings.BitbucketAuth != "" {
		out.Cloud = &shared.BitbucketConnectionsCloud{Email: settings.BitbucketEmail}
		out.Cloud.Login, out.Cloud.Error = s.bbLogin("", settings.BitbucketEmail)
	}
	for _, server := range settings.BitbucketServers {
		item := shared.BitbucketConnectionsServer{URL: server.URL, Host: serverHost(server.URL)}
		item.Login, item.Error = s.bbLogin(server.URL, "")
		out.Servers = append(out.Servers, item)
	}
	return out, nil
}

func (s *Service) connectBitbucket(o shared.BitbucketConnect) error {
	token := strings.TrimSpace(o.Token)
	if !IsPlausibleToken(token) {
		return invalid("That does not look like a Bitbucket token")
	}
	if s.deps.Keychain == nil {
		return invalid("This computer offers no protected storage for a token.")
	}
	var server, email string
	switch o.Kind {
	case "cloud":
		email = strings.TrimSpace(o.Email)
		if !accountEmail.MatchString(email) {
			return invalid("Enter the email of your Atlassian account")
		}
	case "server":
		var ok bool
		server, ok = system.NormalizeServerURL(o.URL, false)
		if !ok {
			return invalid("Use the https address of your Bitbucket server, such as https://bitbucket.example.com")
		}
	default:
		return invalid("Unknown Bitbucket")
	}
	api, err := s.bbClient(server, email, token)
	if err != nil {
		return err
	}
	s.bb.users.Delete(server + email)
	if _, err = s.bbWho(api, server, email); err != nil {
		return err
	}
	if err = s.bbStore(server).Write(token); err != nil {
		return err
	}
	if server == "" {
		_, err = s.deps.Settings.UpdateSettings(map[string]any{"bitbucketAuth": "token", "bitbucketEmail": email})
		return err
	}
	settings, err := s.deps.Settings.Settings()
	if err != nil {
		return err
	}
	return s.updateServers("bitbucketServers", settings.BitbucketServers, server, o.RemoteHost, "token")
}

func (s *Service) disconnectBitbucket(t shared.BitbucketTarget) error {
	settings, err := s.deps.Settings.Settings()
	if err != nil {
		return err
	}
	switch t.Kind {
	case "cloud":
		s.bb.users.Delete(settings.BitbucketEmail)
		if err = s.bbStore("").Clear(); err != nil {
			return err
		}
		_, err = s.deps.Settings.UpdateSettings(map[string]any{"bitbucketAuth": ""})
		return err
	case "server":
		if t.URL != "" {
			s.bb.users.Delete(t.URL)
			if err = s.bbStore(t.URL).Clear(); err != nil {
				return err
			}
			return s.updateServers("bitbucketServers", settings.BitbucketServers, t.URL, "", "")
		}
	}
	return invalid("Unknown Bitbucket")
}
