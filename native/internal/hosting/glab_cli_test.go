package hosting

import (
	"testing"
	"time"
)

func TestGlabCredentialCache(t *testing.T) {
	now := time.Unix(100, 0)
	probes := map[string]int{}
	g := &glabCLI{
		now: func() time.Time { return now },
		read: func(host string) (string, bool) {
			probes[host]++
			return "test-token-for-" + host, true
		},
	}
	check := func(host string, want int) {
		t.Helper()
		token, ok := g.Token(host)
		if !ok || token != "test-token-for-"+host || probes[host] != want {
			t.Fatalf("lookup for %s: ok=%v, probes=%d; want %d", host, ok, probes[host], want)
		}
	}
	check("gitlab.com", 1)
	check("gitlab.com", 1)
	check("gitlab.example.com", 1)
	g.Forget("gitlab.com")
	check("gitlab.com", 2)
	check("gitlab.example.com", 1)
	now = now.Add(glabCredentialTTL)
	check("gitlab.com", 3)
	if _, ok := g.Token("--invalid host"); ok || probes["--invalid host"] != 0 {
		t.Fatal("invalid host was handed to glab")
	}
}
