package hosting

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

type rateTestTransport func(*http.Request) (*http.Response, error)

func (f rateTestTransport) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestGitlabHonorsRateLimitAcrossClients(t *testing.T) {
	requests := 0
	s := NewService(Deps{HTTP: &http.Client{Transport: rateTestTransport(func(req *http.Request) (*http.Response, error) {
		requests++
		status := http.StatusOK
		header := http.Header{}
		if requests == 1 {
			status = http.StatusTooManyRequests
			header.Set("Retry-After", "90")
		}
		return &http.Response{StatusCode: status, Status: http.StatusText(status), Header: header, Body: io.NopCloser(strings.NewReader("{}"))}, nil
	})}})
	server := "https://gitlab.example.test"
	gitlab := func() *apiClient { return s.gitlabClient(server, "test-fixture") }
	for _, path := range []string{"/user", "/projects/1/merge_requests"} {
		_, err := gitlab().get(path)
		var limitErr *shared.AdarError
		if !errors.As(err, &limitErr) || limitErr.Code != shared.CodeNetwork {
			t.Fatalf("expected rate limit for %s, got %v", path, err)
		}
	}
	if requests != 1 {
		t.Fatalf("a new client retried during the wait: %d requests", requests)
	}
	if _, err := s.gitlabClient("https://other.example.test", "test-fixture").get("/user"); err != nil {
		t.Fatalf("unrelated server was blocked: %v", err)
	}
	value, _ := s.gitlab.limits.Load(server)
	value.(*requestCooldown).until = time.Now().Add(-time.Second)
	if _, err := gitlab().get("/user"); err != nil || requests != 3 {
		t.Fatalf("after the wait: %d requests, %v", requests, err)
	}
}

func TestRetryUntil(t *testing.T) {
	now := time.Unix(1000, 0)
	for _, item := range []struct {
		header, value string
		seconds       int
	}{
		{"Retry-After", "90", 90},
		{"Retry-After", now.Add(30 * time.Second).UTC().Format(http.TimeFormat), 30},
		{"RateLimit-Reset", "1045", 45},
		{"Retry-After", "invalid", 60},
	} {
		headers := http.Header{}
		headers.Set(item.header, item.value)
		if got := retryUntil(headers, now); !got.Equal(now.Add(time.Duration(item.seconds) * time.Second)) {
			t.Errorf("%s=%s: %v", item.header, item.value, got)
		}
	}
}
