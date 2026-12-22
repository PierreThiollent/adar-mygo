package main

import "testing"

// TestEscapeGitignore covers escapeGitignore.
func TestEscapeGitignore(t *testing.T) {
	t.Run("escapes glob metacharacters, leading # / ! and trailing spaces", func(t *testing.T) {
		eq(t, "a*b?c[d].txt", escapeGitignore("a*b?c[d].txt"), "a\\*b\\?c\\[d\\].txt")
		eq(t, "#notes", escapeGitignore("#notes"), "\\#notes")
		eq(t, "!important", escapeGitignore("!important"), "\\!important")
		eq(t, "trailing  ", escapeGitignore("trailing  "), "trailing\\ \\ ")
		eq(t, "back\\slash", escapeGitignore("back\\slash"), "back\\\\slash")
		eq(t, "plain/path.txt", escapeGitignore("plain/path.txt"), "plain/path.txt")
	})
}

// TestFileExtension covers fileExtension.
func TestFileExtension(t *testing.T) {
	t.Run("returns the last extension, ignoring dotfiles", func(t *testing.T) {
		eq(t, "app.log", fileExtension("app.log"), "log")
		eq(t, "archive.tar.gz", fileExtension("archive.tar.gz"), "gz")
		eq(t, ".env", fileExtension(".env"), "")
		eq(t, "Makefile", fileExtension("Makefile"), "")
		eq(t, "weird.", fileExtension("weird."), "")
	})
}

// TestIgnoreOptions covers ignoreOptions.
func TestIgnoreOptions(t *testing.T) {
	t.Run("offers the file, its extension and its folder", func(t *testing.T) {
		eq(t, "options", ignoreOptions("logs/today/app.log"), []ignoreOption{{"Ignore app.log", "/logs/today/app.log"}, {"Ignore all *.log files", "*.log"}, {"Ignore folder logs/today/", "/logs/today/"}})
	})
	t.Run("omits extension and folder options when not applicable", func(t *testing.T) {
		eq(t, "options", ignoreOptions(".env"), []ignoreOption{{"Ignore .env", "/.env"}})
	})
	t.Run("treats a trailing slash as an untracked folder", func(t *testing.T) {
		eq(t, "options", ignoreOptions("build/out/"), []ignoreOption{{"Ignore folder build/out/", "/build/out/"}, {"Ignore folder build/", "/build/"}})
	})
	t.Run("escapes special characters in patterns", func(t *testing.T) {
		options := ignoreOptions("notes/[draft].md")
		if len(options) == 0 {
			t.Fatal("missing option")
		}
		eq(t, "pattern", options[0].pattern, `/notes/\[draft\].md`)
	})
	t.Run("returns nothing for an empty path", func(t *testing.T) {
		for _, path := range []string{"", "/"} {
			eq(t, "empty", len(ignoreOptions(path)), 0)
		}
	})
}
