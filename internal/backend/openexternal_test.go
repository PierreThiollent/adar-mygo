package backend

import "testing"

func TestOpenExternal(t *testing.T) {
	b, _, _ := newBackend(t)
	for _, url := range []string{"https://gitlab.com/acme/app/-/merge_requests/7/commits", "HTTP://example.com", "mailto:ane@example.com"} {
		if err := b.OpenExternal(url); err != nil {
			t.Errorf("OpenExternal(%q) = %v", url, err)
		}
	}
	for _, url := range []string{"file:///etc/passwd", "javascript:alert(1)", "vscode://file/x", "/Applications/Calculator.app", ""} {
		if err := b.OpenExternal(url); err == nil {
			t.Errorf("OpenExternal(%q) opened a non-web URL", url)
		}
	}
}
