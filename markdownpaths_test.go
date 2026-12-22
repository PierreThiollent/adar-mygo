package main

import "testing"

// TestRepoReference covers repoReference.
func TestRepoReference(t *testing.T) {
	t.Run("reads an address against the document that gives it", func(t *testing.T) {
		for _, tc := range []struct{ doc, ref, path, anchor string }{
			{"docs/guide.md", "img/shot.png", "docs/img/shot.png", ""},
			{"docs/guide.md", "./other.md#set-up", "docs/other.md", "set-up"},
			{"docs/guide.md", "../README.md", "README.md", ""},
			{"README.md", "docs/a%20b.png?raw=true", "docs/a b.png", ""},
			{"docs/guide.md", "/assets/logo.svg", "assets/logo.svg", ""},
			{"docs/guide.md", "#top", "docs/guide.md", "top"},
		} {
			eq(t, tc.ref, repoReference(tc.doc, tc.ref), &markdownReference{tc.path, tc.anchor})
		}
	})
	t.Run("refuses the web, other schemes and anything outside the repository", func(t *testing.T) {
		for _, ref := range []string{"https://example.com/a.png", "mailto:me@example.com", "javascript:alert(1)", "file:///etc/passwd", "//example.com/a.png", "../../secret.md", "~/notes.md", "a\\b.md", "", " ", ".."} {
			eq(t, ref, repoReference("docs/guide.md", ref) == nil, true)
		}
	})
}
