package markdown

import (
	"encoding/base64"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"

	"github.com/PierreThiollent/adar-mygo/internal/shared"
)

// markdown.test.ts. The refusals over the HTTP bridge have no counterpart: the native app has no bridge.

var png1 = []byte{0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a, 0x00, 0x00, 0x00, 0x0d, 0x49, 0x48, 0x44, 0x52, 0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01, 0x08, 0x06, 0x00, 0x00, 0x00, 0x1f, 0x15, 0xc4, 0x89, 0x00, 0x00, 0x00, 0x0d, 0x49, 0x44, 0x41, 0x54, 0x78, 0x9c, 0x63, 0x60, 0x00, 0x00, 0x00, 0x02, 0x00, 0x01, 0xe2, 0x21, 0xbc, 0x33, 0x00, 0x00, 0x00, 0x00, 0x49, 0x45, 0x4e, 0x44, 0xae, 0x42, 0x60, 0x82}

func code(err error) shared.AdarErrorCode {
	var e *shared.AdarError
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

func setup(t *testing.T) (at func(...string) string) {
	t.Helper()
	dir, _ := filepath.EvalSymlinks(t.TempDir())
	at = func(name ...string) string { return filepath.Join(append([]string{dir}, name...)...) }
	do := func(err error) {
		if err != nil {
			t.Fatal(err)
		}
	}
	do(os.MkdirAll(at("repo", ".git"), 0o755))
	do(os.MkdirAll(at("repo", "docs", "img"), 0o755))
	do(os.WriteFile(at("repo", "README.md"), []byte("\xef\xbb\xbf# Hello\n"), 0o644))
	do(os.WriteFile(at("repo", "docs", "guide.md"), []byte("# Guide\n"), 0o644))
	do(os.WriteFile(at("repo", "docs", "img", "a b.png"), png1, 0o644))
	do(os.WriteFile(at("repo", "logo.png"), png1, 0o644))
	do(os.WriteFile(at("repo", "run.sh"), []byte("#!/bin/sh\n"), 0o755))
	do(os.WriteFile(at("secret.txt"), []byte("secret"), 0o644))
	// A link named like a document that leads to something else.
	if err := os.Symlink(at("secret.txt"), at("repo", "trap.md")); err != nil {
		t.Skip("no symbolic links:", err)
	}
	do(os.Symlink(at("repo", "README.md"), at("repo", "link.md")))
	do(os.Mkdir(at("repo", "folder.md"), 0o755))
	f, err := os.Create(at("huge.md"))
	do(err)
	do(f.Truncate(shared.MaxMarkdownBytes + 1))
	f.Close()
	return at
}

func TestAMarkdownFileToPreview(t *testing.T) {
	at := setup(t)
	readme := at("repo", "README.md")

	t.Run("is read as text, and not again while it is the same", func(t *testing.T) {
		file, err := ReadFile(readme, "")
		if err != nil || file == nil || file.Path != readme || file.Text != "# Hello\n" || file.Size != 11 {
			t.Fatalf("got %+v, %v", file, err)
		}
		if again, err := ReadFile(readme, file.Version); err != nil || again != nil {
			t.Errorf("unchanged: %+v, %v", again, err)
		}
		os.WriteFile(readme, []byte("# Hello again\n"), 0o644)
		if changed, err := ReadFile(readme, file.Version); err != nil || changed == nil || changed.Text != "# Hello again\n" {
			t.Errorf("changed: %+v, %v", changed, err)
		}
		if linked, err := ReadFile(at("repo", "link.md"), ""); err != nil || linked == nil || linked.Path != at("repo", "link.md") || linked.Text != "# Hello again\n" {
			t.Errorf("link: %+v, %v", linked, err)
		}
	})

	t.Run("is nothing but a Markdown file", func(t *testing.T) {
		if _, err := ReadFile(at("repo", "missing.md"), ""); code(err) != shared.CodeNotFound {
			t.Errorf("missing: %v", err)
		}
		for _, p := range []string{at("repo", "trap.md"), at("repo", "folder.md"), at("secret.txt"), at("repo", "run.sh"), at("huge.md"), "README.md", "", readme + "\x00"} {
			if _, err := ReadFile(p, ""); code(err) != shared.CodeInvalidArgument {
				t.Errorf("%s: %v", p, err)
			}
		}
	})
}

func TestWhatADocumentRefersTo(t *testing.T) {
	at := setup(t)
	readme, guide := at("repo", "README.md"), at("repo", "docs", "guide.md")
	home, _ := os.UserHomeDir()

	t.Run("is read beside the document, from its repository or from the home", func(t *testing.T) {
		// A Windows path has its drive after the slash: file:///C:/…
		fileURL := (&url.URL{Scheme: "file", Path: "/" + strings.TrimPrefix(filepath.ToSlash(readme), "/")}).String()
		for ref, want := range map[string]Reference{
			"img/a%20b.png":       {Path: at("repo", "docs", "img", "a b.png")},
			"../README.md#set-up": {Path: readme, Anchor: "set-up"},
			"#top":                {Path: guide, Anchor: "top"},
			"/logo.png?raw=true":  {Path: at("repo", "logo.png")}, // as GitHub reads it: from the repository's root
			"~/notes.md":          {Path: filepath.Join(home, "notes.md")},
			fileURL + "#usage":    {Path: readme, Anchor: "usage"},
		} {
			if got, ok := ResolveReference(guide, ref); !ok || got != want {
				t.Errorf("%s: %+v, %v; want %+v", ref, got, ok, want)
			}
		}
	})

	t.Run("is never the web or another scheme", func(t *testing.T) {
		for _, ref := range []string{"https://example.com/a.png", "mailto:me@example.com", "javascript:alert(1)", "data:image/png;base64,AAAA", "//example.com/a.png", "file://server/share/a.png", "", " ", "a\x00b"} {
			if got, ok := ResolveReference(guide, ref); ok {
				t.Errorf("%q: %+v", ref, got)
			}
		}
		if got, ok := ResolveReference("guide.md", "a.png"); ok {
			t.Errorf("a relative document: %+v", got)
		}
	})

	t.Run("shows pictures only", func(t *testing.T) {
		want := "data:image/png;base64," + base64.StdEncoding.EncodeToString(png1)
		for _, src := range []string{"img/a%20b.png", "/logo.png"} {
			if got, ok := ReadImage(guide, src); !ok || got != want {
				t.Errorf("%s: %v", src, ok)
			}
		}
		for _, src := range []string{"../README.md", "../run.sh", "../../secret.txt", "missing.png", "https://example.com/a.png"} {
			if _, ok := ReadImage(guide, src); ok {
				t.Errorf("%s was read", src)
			}
		}
	})

	t.Run("tells documents from other files, and what is not there", func(t *testing.T) {
		check := func(href string, want *shared.MarkdownLink) {
			t.Helper()
			got, err := ResolveLink(guide, href)
			if err != nil || (got == nil) != (want == nil) || got != nil && *got != *want {
				t.Errorf("%s: %+v, %v; want %+v", href, got, err, want)
			}
		}
		check("../README.md#usage", &shared.MarkdownLink{Path: readme, Markdown: true, Anchor: "usage"})
		check("../run.sh", &shared.MarkdownLink{Path: at("repo", "run.sh")})
		check("img", &shared.MarkdownLink{Path: at("repo", "docs", "img")})
		// Named like a document, but something else behind the link, or a folder.
		check("../trap.md", &shared.MarkdownLink{Path: at("repo", "trap.md")})
		check("../folder.md", &shared.MarkdownLink{Path: at("repo", "folder.md")})
		check("missing.md", nil)
		check("https://example.com", nil)
	})
}

func TestTheAppMarkdownFilesOpenWith(t *testing.T) {
	t.Run("is read from macOS", func(t *testing.T) {
		if runtime.GOOS != "darwin" {
			t.Skip("macOS only")
		}
		// A bundle id such as com.apple.dt.Xcode, or "" when no app opens them.
		if id, err := Handler(); err != nil || !regexp.MustCompile(`^[A-Za-z0-9.-]*$`).MatchString(id) {
			t.Errorf("got %q, %v", id, err)
		}
	})

	t.Run("is never set to something that is no bundle id", func(t *testing.T) {
		if err := SetHandler(`dev.adar"; rm -rf`); code(err) != shared.CodeInvalidArgument {
			t.Errorf("got %v", err)
		}
	})
}
