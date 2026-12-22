package shared

import "testing"

// The TS test also refuses null and 42: Go's types rule those out.
func TestMarkdownFiles(t *testing.T) {
	t.Run("knows them by their extension", func(t *testing.T) {
		for _, p := range []string{"README.md", "/a/b/PLAN.MD", "notes.markdown", "page.mdx", `C:\docs\plan.md`} {
			if !IsMarkdownPath(p) {
				t.Errorf("IsMarkdownPath(%q) = false, want true", p)
			}
		}
		for _, p := range []string{"README", "a.md.bak", "a.mdb", "md", ""} {
			if IsMarkdownPath(p) {
				t.Errorf("IsMarkdownPath(%q) = true, want false", p)
			}
		}
	})
}
