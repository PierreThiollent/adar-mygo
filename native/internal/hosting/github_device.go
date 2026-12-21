package hosting

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

var clientIDPattern = regexp.MustCompile(`^[A-Za-z0-9._-]{8,64}$`)
var userCodePattern = regexp.MustCompile(`^[A-Za-z0-9-]{4,16}$`)

type pendingCode struct {
	id, code      string
	interval      int
	next, expires int64
	busy          bool
}

type deviceResponse struct {
	Device      string `json:"device_code"`
	User        string `json:"user_code"`
	URI         string `json:"verification_uri"`
	Interval    int    `json:"interval"`
	Expires     int    `json:"expires_in"`
	Token       string `json:"access_token"`
	Error       string `json:"error"`
	Description string `json:"error_description"`
}

func (d deviceResponse) message(fallback string, secrets ...string) string {
	text := strings.TrimSpace(d.Description)
	if text == "" || len(text) >= 300 {
		return fallback
	}
	for _, secret := range append(secrets, d.Device, d.Token) {
		if secret != "" && strings.Contains(text, secret) {
			return fallback
		}
	}
	return "GitHub: " + text
}

func (s *Service) browserAvailable() bool {
	return s.deps.GithubOAuth != nil && clientIDPattern.MatchString(s.deps.GithubOAuth.ClientID)
}

func (s *Service) now() int64 {
	if f := s.deps.GithubOAuth.Now; f != nil {
		return f().UnixMilli()
	}
	return time.Now().UnixMilli()
}

func (s *Service) devicePost(path string, form url.Values) (deviceResponse, error) {
	var d deviceResponse
	form.Set("client_id", s.deps.GithubOAuth.ClientID)
	req, err := http.NewRequest("POST", "https://github.com/login/"+path, strings.NewReader(form.Encode()))
	if err != nil {
		return d, invalid("Invalid sign-in request")
	}
	api := newAPIClient(s.deps, "https://github.com", "GitHub", "")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", api.userAgent)
	res, err := api.client.Do(req)
	if err != nil {
		return d, hostingError(shared.CodeNetwork, "Could not reach GitHub. Check the connection and try again.")
	}
	defer res.Body.Close()
	if res.StatusCode >= 500 || res.StatusCode == 429 {
		return d, hostingError(shared.CodeNetwork, "GitHub is not answering right now. Try again in a moment.")
	}
	if json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&d) != nil {
		d = deviceResponse{}
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		fallback := fmt.Sprintf("GitHub refused the sign-in (HTTP %d)", res.StatusCode)
		return d, hostingError(shared.CodeAuthFailed, d.message(fallback, form.Get("device_code")))
	}
	return d, nil
}

func (s *Service) startDevice() (shared.GithubDeviceCode, error) {
	var empty shared.GithubDeviceCode
	if !s.githubStore("").Available() {
		return empty, invalid(noStorage)
	}
	if !s.browserAvailable() {
		return empty, invalid("Signing in from the browser is not available in this version of Adar")
	}
	d, err := s.devicePost("device/code", url.Values{"scope": {"repo"}})
	if err != nil {
		return empty, err
	}
	u, err := url.Parse(d.URI)
	trustedPage := err == nil && u.Scheme == "https" && strings.EqualFold(u.Host, "github.com") && u.User == nil
	validCode := d.Device != "" && userCodePattern.MatchString(d.User)
	if !trustedPage || !validCode || strings.Contains(d.URI, d.Device) || d.User == d.Device {
		return empty, hostingError(shared.CodeUnknown, d.message("GitHub did not give a code to sign in with"))
	}
	if d.Interval == 0 {
		d.Interval = 5
	}
	if d.Expires == 0 {
		d.Expires = 900
	}
	now := s.now()
	interval := min(60, max(1, d.Interval))
	p := &pendingCode{
		id:       rand.Text(),
		code:     d.Device,
		interval: interval,
		next:     now + int64(interval)*1000,
		expires:  now + int64(min(1800, max(60, d.Expires)))*1000,
	}
	s.deviceMu.Lock()
	defer s.deviceMu.Unlock()
	s.pending = slices.DeleteFunc(s.pending, func(p *pendingCode) bool { return p.expires <= now })
	if len(s.pending) >= 4 {
		s.pending = slices.Delete(s.pending, 0, 1)
	}
	s.pending = append(s.pending, p)
	return shared.GithubDeviceCode{ID: p.id, UserCode: d.User, VerificationURI: d.URI, Interval: interval, ExpiresAt: p.expires}, nil
}

func (s *Service) forgetCode(id string) {
	s.pending = slices.DeleteFunc(s.pending, func(p *pendingCode) bool { return p.id == id })
}

func (s *Service) pollDevice(id string) (string, error) {
	over := hostingError(shared.CodeCancelled, "This sign-in is over. Start again.")
	expired := hostingError(shared.CodeAuthFailed, "The code expired before it was entered on GitHub. Start again.")
	s.deviceMu.Lock()
	idx := slices.IndexFunc(s.pending, func(p *pendingCode) bool { return p.id == id })
	if idx < 0 {
		s.deviceMu.Unlock()
		return "", over
	}
	p := s.pending[idx]
	now := s.now()
	if now >= p.expires {
		s.forgetCode(id)
		s.deviceMu.Unlock()
		return "", expired
	}
	if p.busy || now < p.next {
		s.deviceMu.Unlock()
		return "", nil
	}
	p.busy = true
	p.next = now + int64(p.interval)*1000
	s.deviceMu.Unlock()
	d, err := s.devicePost("oauth/access_token", url.Values{"device_code": {p.code}, "grant_type": {"urn:ietf:params:oauth:grant-type:device_code"}})
	s.deviceMu.Lock()
	defer s.deviceMu.Unlock()
	p.busy = false
	if !slices.Contains(s.pending, p) {
		return "", over
	}
	if err != nil {
		return "", err
	}
	if IsPlausibleToken(d.Token) {
		s.forgetCode(id)
		return d.Token, nil
	}
	switch d.Error {
	case "authorization_pending":
		return "", nil
	case "slow_down":
		if d.Interval == 0 {
			d.Interval = p.interval + 5
		}
		p.interval = min(60, max(p.interval, d.Interval))
		p.next = now + int64(p.interval)*1000
		return "", nil
	}
	s.forgetCode(id)
	switch d.Error {
	case "access_denied":
		return "", hostingError(shared.CodeCancelled, "The sign-in was cancelled on GitHub.")
	case "expired_token":
		return "", expired
	}
	return "", hostingError(shared.CodeAuthFailed, d.message("GitHub did not finish the sign-in", p.code))
}
