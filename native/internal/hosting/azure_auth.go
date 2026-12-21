package hosting

import (
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
	"github.com/PierreThiollent/adar-mygo/native/internal/system"
)

const azureRoot = "https://dev.azure.com/"

var azureOrg = regexp.MustCompile(`^https://dev\.azure\.com/[^/]{1,64}$`)

type azureCaches struct {
	users    sync.Map // organization URL to *shared.AzureUser
	activity cache[azureActivity]
}

func (s *Service) azureClient(org, token string) (*apiClient, error) {
	if token == "" {
		var ok bool
		token, ok = s.serverStore("azure", org).Read()
		if !ok {
			name := strings.TrimPrefix(org, "https://")
			return nil, hostingError(shared.CodeAuthFailed, "No token for "+name+" is stored on this computer. Sign in again.")
		}
	}
	api := newAPIClient(s.deps, org, "Azure DevOps", basicAuth("", token))
	api.errorMessage = shared.AzureErrorMessage
	api.onUnauthorized = func() { s.azure.users.Delete(org) }
	return api, nil
}

func (s *Service) azureWho(api *apiClient) (*shared.AzureUser, error) {
	if user, ok := s.azure.users.Load(api.base); ok {
		return user.(*shared.AzureUser), nil
	}
	data, err := api.get("/_apis/connectionData")
	if err != nil {
		return nil, err
	}
	// Invalid credentials can return a sign-in page with status 200.
	user, ok := shared.AzureUserOf(data)
	if !ok || api.redact(user.Login) != user.Login {
		return nil, hostingError(shared.CodeAuthFailed, "Azure DevOps did not accept the token: it is wrong, expired, or not for this organization")
	}
	s.azure.users.Store(api.base, &user)
	return &user, nil
}

func (s *Service) azureConnections() (shared.AzureConnections, error) {
	out := shared.AzureConnections{
		Organizations: []shared.AzureConnectionsOrganization{},
		CanStoreToken: s.deps.Keychain != nil,
	}
	settings, err := s.deps.Settings.Settings()
	if err != nil {
		return out, err
	}
	for _, org := range settings.AzureServers {
		name, err := url.PathUnescape(strings.TrimPrefix(org.URL, azureRoot))
		if err != nil || !azureOrg.MatchString(org.URL) {
			continue
		}
		item := shared.AzureConnectionsOrganization{URL: org.URL, Name: name}
		api, err := s.azureClient(org.URL, "")
		if err == nil {
			var user *shared.AzureUser
			user, err = s.azureWho(api)
			if err == nil {
				item.Login = new(user.Login)
			}
		}
		if err != nil {
			item.Error = new(err.Error())
		}
		out.Organizations = append(out.Organizations, item)
	}
	return out, nil
}

func (s *Service) connectAzure(opts shared.AzureConnect) error {
	token := strings.TrimSpace(opts.Token)
	if !IsPlausibleToken(token) {
		return invalid("That does not look like an Azure DevOps token")
	}
	if s.deps.Keychain == nil {
		return invalid("This computer offers no protected storage for a token.")
	}
	org, ok := system.NormalizeServerURL(opts.URL, false)
	org = strings.ToLower(org)
	if !ok || !azureOrg.MatchString(org) {
		return invalid("Use the address of your organization, such as https://dev.azure.com/contoso")
	}

	s.azure.users.Delete(org)
	api, err := s.azureClient(org, token)
	if err != nil {
		return err
	}
	if _, err := s.azureWho(api); err != nil {
		return err
	}
	if err := s.serverStore("azure", org).Write(token); err != nil {
		return err
	}
	return s.saveOrganization(org, true)
}

func (s *Service) saveOrganization(org string, enabled bool) error {
	settings, err := s.deps.Settings.Settings()
	if err != nil {
		return err
	}
	servers := slices.DeleteFunc(settings.AzureServers, func(v shared.AzureOrganization) bool {
		return v.URL == org
	})
	if enabled {
		name := strings.TrimPrefix(org, azureRoot)
		servers = append(servers, shared.AzureOrganization{
			URL:   org,
			Hosts: []string{"dev.azure.com", "ssh.dev.azure.com", name + ".visualstudio.com"},
		})
	}
	_, err = s.deps.Settings.UpdateSettings(map[string]any{"azureServers": servers})
	return err
}
