package hosting

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

func hostingError(code shared.AdarErrorCode, message string) error {
	return &shared.AdarError{AdarErrorPayload: shared.AdarErrorPayload{Code: code, Message: message}}
}

type apiClient struct {
	client                                 http.Client
	base, service, auth, userAgent, accept string
	headers                                http.Header
	errorMessage                           func(json.RawMessage, string) string
	onUnauthorized                         func()
	cooldown                               *requestCooldown
}

func newAPIClient(deps Deps, base, service, auth string) *apiClient {
	client := deps.HTTP
	if client == nil {
		client = http.DefaultClient
	}
	a := &apiClient{client: *client, base: strings.TrimRight(base, "/"), service: service, auth: auth, userAgent: "Adar/" + deps.AppVersion, accept: "application/json"}
	if a.client.Timeout <= 0 || a.client.Timeout > 20*time.Second {
		a.client.Timeout = 20 * time.Second
	}
	// Never forward credentials to a redirect target.
	a.client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return a
}

type apiResponse struct {
	status  int
	headers http.Header
	text    string
	json    json.RawMessage
}

func (a *apiClient) json(method, path string, body any) (json.RawMessage, error) {
	r, err := a.call(method, path, body)
	return r.json, err
}

func (a *apiClient) call(method, path string, body any) (apiResponse, error) {
	if strings.HasPrefix(path, "/") {
		path = a.base + path
	}
	invalid := hostingError(shared.CodeInvalidArgument, a.service+": refusing to call an invalid address")
	if !strings.HasPrefix(path, a.base+"/") {
		return apiResponse{}, invalid
	}
	var input io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return apiResponse{}, hostingError(shared.CodeInvalidArgument, "Invalid JSON request")
		}
		input = bytes.NewReader(data)
	}
	req, err := http.NewRequest(method, path, input)
	if err != nil || req.URL.User != nil {
		return apiResponse{}, invalid
	}
	for part := range strings.SplitSeq(req.URL.Path, "/") {
		if part == ".." {
			return apiResponse{}, invalid
		}
	}
	req.Header.Set("Accept", a.accept)
	req.Header.Set("Authorization", a.auth)
	req.Header.Set("User-Agent", a.userAgent)
	for k, v := range a.headers {
		req.Header[http.CanonicalHeaderKey(k)] = v
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	network := hostingError(shared.CodeNetwork, "Could not reach "+a.service+". Check your connection and try again.")
	if a.cooldown != nil && a.cooldown.active(time.Now()) {
		return apiResponse{}, a.rateLimitError()
	}
	res, err := a.client.Do(req)
	if err != nil {
		return apiResponse{}, network
	}
	defer res.Body.Close()
	if a.cooldown != nil && res.StatusCode == http.StatusTooManyRequests {
		a.cooldown.record(res.Header, time.Now())
		return apiResponse{}, a.rateLimitError()
	}
	data, err := io.ReadAll(res.Body)
	if err != nil {
		return apiResponse{}, network
	}
	r := apiResponse{status: res.StatusCode, headers: res.Header, text: string(data), json: json.RawMessage("null")}
	if json.Valid(data) {
		r.json = data
	}
	if r.status < 200 || r.status >= 300 {
		return apiResponse{}, a.failure(r, res.Status)
	}
	return r, nil
}

// A server can echo the Authorization header in its explanation.
func (a *apiClient) redact(detail string) string {
	scheme, secret, ok := strings.Cut(a.auth, " ")
	if !ok {
		secret = a.auth
	}
	if secret == "" {
		return detail
	}
	detail = strings.ReplaceAll(detail, secret, "[redacted]")
	if strings.EqualFold(scheme, "Basic") {
		if b, err := base64.StdEncoding.DecodeString(secret); err == nil {
			if _, token, ok := strings.Cut(string(b), ":"); ok && token != "" {
				detail = strings.ReplaceAll(detail, token, "[redacted]")
			}
		}
	}
	return detail
}

func (a *apiClient) failure(r apiResponse, detail string) error {
	if a.errorMessage != nil {
		detail = a.errorMessage(r.json, detail)
	}
	detail = a.redact(detail)
	lower := strings.ToLower(detail)
	switch {
	case r.status == 401:
		if a.onUnauthorized != nil {
			a.onUnauthorized()
		}
		return hostingError(shared.CodeAuthFailed, a.service+" did not accept the sign-in: "+detail)
	case r.status == 403 && (strings.Contains(lower, "saml") || strings.Contains(lower, "sso")):
		return hostingError(shared.CodeAuthFailed, a.service+": "+detail+" Authorize the token for this organization.")
	case r.status == 429 || r.status == 403 && r.headers.Get("X-RateLimit-Remaining") == "0":
		return a.rateLimitError()
	case r.status == 404:
		return hostingError(shared.CodeNotFound, a.service+": not found, or this sign-in has no access to it ("+detail+")")
	case r.status >= 500:
		return hostingError(shared.CodeNetwork, a.service+": "+detail)
	}
	return hostingError(shared.CodeInvalidArgument, a.service+": "+detail)
}

func (a *apiClient) rateLimitError() error {
	return hostingError(shared.CodeNetwork, a.service+" rate limit reached. Try again in a few minutes.")
}

// pages lets each provider consume a page and supply the next path or URL.
func (a *apiClient) pages(path string, limit int, consume func(apiResponse) (string, error)) error {
	for range limit {
		if path == "" {
			break
		}
		page, err := a.call(http.MethodGet, path, nil)
		if err != nil {
			return err
		}
		path, err = consume(page)
		if err != nil {
			return err
		}
	}
	return nil
}
