package hosting

import (
	"cmp"
	"encoding/base64"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

const maxImageBytes = 256 << 10

var atlassianAvatar = regexp.MustCompile(`^avatar-management--avatars\.[a-z0-9-]+\.prod\.public\.atl-paas\.net$`)

type avatarEntry struct {
	data string
	at   time.Time
}

func imageData(res *http.Response) string {
	if res.StatusCode < 200 || res.StatusCode >= 300 || res.ContentLength > maxImageBytes {
		return ""
	}
	media, _, _ := strings.Cut(res.Header.Get("Content-Type"), ";")
	media = strings.ToLower(strings.TrimSpace(media))
	switch media {
	case "image/png", "image/jpeg", "image/gif", "image/webp":
	default:
		return ""
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, maxImageBytes+1))
	if err != nil || len(data) == 0 || len(data) > maxImageBytes {
		return ""
	}
	return "data:" + media + ";base64," + base64.StdEncoding.EncodeToString(data)
}

func (a *apiClient) fetchImage(address string, signed bool) string {
	req, err := http.NewRequest("GET", address, nil)
	if err != nil || req.URL.User != nil || req.URL.Scheme != "https" {
		return ""
	}
	req.Header.Set("Accept", "image/*")
	req.Header.Set("User-Agent", a.userAgent)
	if signed {
		req.Header.Set("Authorization", a.auth)
	}
	res, err := a.client.Do(req)
	if err != nil {
		return ""
	}
	defer res.Body.Close()
	// A provider may keep images in a bucket. Follow once, with a fresh
	// unsigned request even if the storage URL is on a related domain.
	if signed && res.StatusCode >= 300 && res.StatusCode < 400 {
		if next, err := res.Location(); err == nil {
			return a.fetchImage(next.String(), false)
		}
	}
	return imageData(res)
}

func (g *githubProvider) avatarClient() *apiClient    { return g.api }
func (g *gitlabProvider) avatarClient() *apiClient    { return g.apiClient }
func (b *bitbucketProvider) avatarClient() *apiClient { return b.apiClient }

func (a *apiClient) avatar(address, server string) string {
	u, err := url.Parse(address)
	if err != nil || u.Host == "" || u.User != nil || u.Scheme != "https" {
		return ""
	}
	if _, ok := onHost(address, a.base); ok && a.base != shared.BitbucketAPI {
		return a.fetchImage(address, true)
	}
	host := strings.ToLower(u.Hostname())
	public := host == "avatars.githubusercontent.com" || atlassianAvatar.MatchString(host)
	if origin, err := url.Parse(server); err == nil && origin.Hostname() != "" {
		public = public || host == "avatars."+origin.Hostname()
	}
	if !public {
		return ""
	}
	return a.fetchImage(address, false)
}

func uniqueAuthors(authors []shared.AuthorAsk) []shared.AuthorAsk {
	seen := make(map[string]bool)
	var asks []shared.AuthorAsk
	for _, author := range authors {
		email := strings.ToLower(strings.TrimSpace(author.Email))
		sha := fullSHA(author.SHA)
		if seen[email] || !accountEmail.MatchString(email) || sha == "" {
			continue
		}
		seen[email] = true
		asks = append(asks, shared.AuthorAsk{Email: email, SHA: sha})
	}
	return asks
}

func (s *Service) pictures(r repository, p avatarProvider, asks []shared.AuthorAsk) map[string]string {
	prefix := cmp.Or(r.Server, r.Host) + "|"
	missKey := func(ask shared.AuthorAsk) string {
		if r.Provider == shared.HostingProviderGithub {
			// A commit can be missing on GitHub while another from this author
			// is published. Don't let that miss hide the author's account.
			return prefix + r.dir + "|" + ask.Email + "|" + ask.SHA
		}
		return prefix + ask.Email
	}
	out := make(map[string]string)
	var missing []shared.AuthorAsk
	for _, ask := range asks {
		if hit, ok := s.avatars.get(prefix + ask.Email); ok && hit.data != "" {
			out[ask.Email] = hit.data
			continue
		}
		if hit, ok := s.avatars.get(missKey(ask)); len(missing) < MaxAvatarAsks && (!ok || time.Since(hit.at) > 30*time.Minute) {
			missing = append(missing, ask)
		}
	}
	if len(missing) == 0 {
		return out
	}
	addresses, err := p.avatars(missing)
	if err != nil {
		return out // Offline or rate limited: retry rather than caching a miss.
	}
	images := make([]string, len(missing))
	parallel(len(missing), 6, func(i int) {
		email := missing[i].Email
		if address := addresses[email]; address != "" {
			images[i] = p.avatarClient().avatar(address, r.Server)
		}
		key := prefix + email
		if images[i] == "" {
			key = missKey(missing[i])
		}
		s.avatars.set(key, avatarEntry{data: images[i], at: time.Now()})
	})
	for i, data := range images {
		if data != "" {
			out[missing[i].Email] = data
		}
	}
	return out
}
