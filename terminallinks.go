package main

// Links in a terminal, pure (src/renderer/src/components/terminal/links.ts): the paths of pictures, Markdown documents,
// web pages, PDFs and files of text or code in a line of output, and where a link goes, read against the terminal's
// folder. The TS reads them with a regular expression with lookarounds, which RE2 has not: a small scanner does
// the same.

import (
	"net/url"
	"regexp"
	"strings"

	"github.com/PierreThiollent/adar-mygo/internal/shared"
)

// linkTextExt are the endings of text and code, which Adar opens to edit.
const linkTextExt = `tsx?|jsx?|[mc][jt]s|jsonc?|json5|ya?ml|toml|ini|cfg|conf|env|properties|xml|css|scss|sass|less|vue|svelte|astro|py|rb|go|rs|java|kts?|swift|[ch]|cc|[ch]pp|cs|php|sh|bash|zsh|fish|sql|graphql|gql|proto|lua|dart|scala|exs?|tf|hcl|gradle|txt|log|csv|tsv|lock|patch|diff|plist`

// linkNamedText are the files of text that have no such ending.
const linkNamedText = `\.env(?:\.[\p{L}\p{N}_-]+)?|\.gitignore|\.gitattributes|\.npmrc|\.editorconfig|Dockerfile|Makefile`

var (
	linkImage    = regexp.MustCompile(`(?i)\.(png|jpe?g|gif|webp|svg|bmp|avif|ico)$`)
	linkPage     = regexp.MustCompile(`(?i)\.(html?|pdf|tiff?|heic)$`)
	linkMarkdown = regexp.MustCompile(`(?i)\.(md|markdown|mdx)$`)

	linkCode          = regexp.MustCompile(`(?i)(?:\.(?:` + linkTextExt + `)|(?:^|/)(?:` + linkNamedText + `))$`)
	linkScheme        = regexp.MustCompile(`(?i)^[a-z][a-z0-9+.-]*:`)
	linkSchemeSlashes = regexp.MustCompile(`(?i)^[a-z][a-z0-9+.-]*://`)
	linkWeb           = regexp.MustCompile(`(?i)^https?://\S+$`)
)

// terminalTargetKind selects the safe handler for a terminal link.
type terminalTargetKind string

const (
	terminalLinkWeb      terminalTargetKind = "web"
	terminalLinkImage    terminalTargetKind = "image"
	terminalLinkPage     terminalTargetKind = "page"
	terminalLinkMarkdown terminalTargetKind = "markdown"
	terminalLinkCode     terminalTargetKind = "code"
	terminalLinkFile     terminalTargetKind = "file"
)

// terminalTarget describes a safe link destination and optional editor position.
type terminalTarget struct {
	kind         terminalTargetKind
	path, url    string
	line, column int
}

// normalizePath resolves "." and ".." in an absolute path: "/a/./b/../c" → "/a/c".
func normalizePath(p string) string {
	var parts []string
	for _, part := range strings.Split(p, "/") {
		switch part {
		case "", ".":
		case "..":
			if len(parts) > 0 {
				parts = parts[:len(parts)-1]
			}
		default:
			parts = append(parts, part)
		}
	}
	return "/" + strings.Join(parts, "/")
}

// linkTarget resolves a link without opening it, read against the terminal's folder and the user's home; nil when
// it is nothing Adar opens (another scheme, a file on another host).
func linkTarget(raw, cwd, home string) *terminalTarget {
	text := strings.TrimSpace(raw)
	if linkWeb.MatchString(text) {
		return &terminalTarget{kind: terminalLinkWeb, url: text}
	}
	// The line and column written after a path are where to go in the file, not part of its name.
	line, column := 0, 0
	if !linkSchemeSlashes.MatchString(text) {
		split := shared.SplitPosition(text)
		if split.Line > 0 && (linkCode.MatchString(split.Path) || linkMarkdown.MatchString(split.Path) || linkImage.MatchString(split.Path) || linkPage.MatchString(split.Path)) {
			text, line, column = split.Path, split.Line, split.Column
		}
	}
	var p string
	switch {
	case len(text) >= 7 && strings.EqualFold(text[:7], "file://"):
		u, err := url.Parse(text)
		if err != nil || u.Host != "" && u.Host != "localhost" {
			return nil
		}
		p = u.Path
	case linkScheme.MatchString(text):
		return nil
	default:
		p = strings.ReplaceAll(text, "\\ ", " ")
		switch {
		case p == "~" || strings.HasPrefix(p, "~/"):
			if home == "" {
				return nil
			}
			p = home + p[1:]
		case !strings.HasPrefix(p, "/"):
			if !strings.HasPrefix(cwd, "/") {
				return nil
			}
			p = cwd + "/" + p
		}
	}
	if !strings.HasPrefix(p, "/") {
		return nil
	}
	p = normalizePath(p)
	switch {
	case linkCode.MatchString(p):
		return &terminalTarget{kind: terminalLinkCode, path: p, line: line, column: column}
	case linkImage.MatchString(p):
		return &terminalTarget{kind: terminalLinkImage, path: p}
	case linkMarkdown.MatchString(p):
		return &terminalTarget{kind: terminalLinkMarkdown, path: p}
	case linkPage.MatchString(p):
		return &terminalTarget{kind: terminalLinkPage, path: p}
	}
	return &terminalTarget{kind: terminalLinkFile, path: p}
}

// terminalFileName extracts the last component of a terminal path: "guide.html" from "/a/b/guide.html".
func terminalFileName(path string) string { return path[strings.LastIndexByte(path, '/')+1:] }
