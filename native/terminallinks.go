package main

// Links in a terminal, pure (src/renderer/src/components/terminal/links.ts): the paths of pictures, Markdown documents,
// web pages, PDFs and files of text or code in a line of output, and where a link goes, read against the terminal's
// folder. The TS reads them with a regular expression with lookarounds, which RE2 has not: a small scanner does
// the same.

import (
	"net/url"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// linkTextExt are the endings of text and code, which Adar opens to edit.
const linkTextExt = `tsx?|jsx?|[mc][jt]s|jsonc?|json5|ya?ml|toml|ini|cfg|conf|env|properties|xml|css|scss|sass|less|vue|svelte|astro|py|rb|go|rs|java|kts?|swift|[ch]|cc|[ch]pp|cs|php|sh|bash|zsh|fish|sql|graphql|gql|proto|lua|dart|scala|exs?|tf|hcl|gradle|txt|log|csv|tsv|lock|patch|diff|plist`

// linkNamedText are the files of text that have no such ending.
const linkNamedText = `\.env(?:\.[\p{L}\p{N}_-]+)?|\.gitignore|\.gitattributes|\.npmrc|\.editorconfig|Dockerfile|Makefile`

var (
	linkImage    = regexp.MustCompile(`(?i)\.(png|jpe?g|gif|webp|svg|bmp|avif|ico)$`)
	linkPage     = regexp.MustCompile(`(?i)\.(html?|pdf|tiff?|heic)$`)
	linkMarkdown = regexp.MustCompile(`(?i)\.(md|markdown|mdx)$`)
	// linkExt is the ending of what Adar shows or hands to an app, and of text and code.
	linkExt           = regexp.MustCompile(`(?i)^(?:png|jpe?g|gif|webp|svg|bmp|avif|ico|html?|pdf|tiff?|heic|md|markdown|mdx|` + linkTextExt + `)$`)
	linkNamed         = regexp.MustCompile(`(?i)^(?:` + linkNamedText + `)$`)
	linkCode          = regexp.MustCompile(`(?i)(?:\.(?:` + linkTextExt + `)|(?:^|/)(?:` + linkNamedText + `))$`)
	linkScheme        = regexp.MustCompile(`(?i)^[a-z][a-z0-9+.-]*:`)
	linkSchemeSlashes = regexp.MustCompile(`(?i)^[a-z][a-z0-9+.-]*://`)
	linkWeb           = regexp.MustCompile(`(?i)^https?://\S+$`)
)

// terminalPath locates a path within a terminal line.
type terminalPath struct {
	start, end int
	text       string
}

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

// isWordRune is a letter of any alphabet, a digit, a mark or an underscore.
func isWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.IsMark(r) || r == '_'
}

// inPathRun is a character a path is made of (a space only after a backslash).
func inPathRun(r rune) bool { return isWordRune(r) || strings.ContainsRune("-.+@%=~,/", r) }

// findPaths locates file links in terminal output: an optional file://, then the characters a path is made of,
// ending in the extension of what Adar opens (or the name of a file of text without one), with the line and column
// a program may write after it; never in the middle of a word, of a web address or of a longer name.
func findPaths(text string) []terminalPath {
	rs := []rune(text)
	off := make([]int, len(rs)+1)
	for i, b := 0, 0; i < len(rs); i++ {
		off[i] = b
		b += utf8.RuneLen(rs[i])
		off[i+1] = b
	}
	out := []terminalPath{}
	for i := 0; i < len(rs); {
		if i > 0 && (isWordRune(rs[i-1]) || strings.ContainsRune("-.+@%=~/\\:", rs[i-1])) {
			i++
			continue
		}
		if end, ok := pathAt(rs, i); ok {
			out = append(out, terminalPath{start: off[i], end: off[end], text: string(rs[i:end])})
			i = end
			continue
		}
		i++
	}
	return out
}

// pathAt is the end of the shortest path starting at i, as the TS pattern's lazy match finds it.
func pathAt(rs []rune, i int) (int, bool) {
	start := i
	if len(rs)-i >= 7 && strings.EqualFold(string(rs[i:i+7]), "file://") {
		start = i + 7
	}
	// The ends one may stop at along the run of path characters (not inside a "\ ").
	var stops []int
	for j := start; j < len(rs); {
		switch {
		case rs[j] == '\\' && j+1 < len(rs) && rs[j+1] == ' ':
			j += 2
		case inPathRun(rs[j]):
			j++
		default:
			j = len(rs) + 1
			continue
		}
		stops = append(stops, j)
	}
	for _, e := range stops {
		if !pathEnding(rs, i, start, e) {
			continue
		}
		for _, end := range positionEnds(rs, e) {
			if pathFollows(rs, end) {
				return end, true
			}
		}
	}
	return 0, false
}

// pathEnding reports whether rs[from:e] ends as a path: an extension after a name, or a named file at the start
// of a name.
func pathEnding(rs []rune, i, from, e int) bool {
	seg := rs[from:e]
	if dot := lastRune(seg, '.'); dot > 0 {
		before := seg[dot-1]
		if (isWordRune(before) || strings.ContainsRune("-+@%=~", before)) && linkExt.MatchString(string(seg[dot+1:])) {
			return true
		}
	}
	for k := from; k < e; k++ {
		if k > i && (isWordRune(rs[k-1]) || strings.ContainsRune("-.+@%=~", rs[k-1])) {
			continue
		}
		if linkNamed.MatchString(string(rs[k:e])) {
			return true
		}
	}
	return false
}

// positionEnds are where a path may end after e: with ":line:column", ":line", or nothing, the longest first.
func positionEnds(rs []rune, e int) []int {
	digits := func(from, most int) int {
		n := 0
		for from+n < len(rs) && n < most && rs[from+n] >= '0' && rs[from+n] <= '9' {
			n++
		}
		return n
	}
	var ends []int
	if e < len(rs) && rs[e] == ':' {
		if n := digits(e+1, 7); n > 0 {
			line := e + 1 + n
			if line < len(rs) && rs[line] == ':' {
				if m := digits(line+1, 5); m > 0 {
					ends = append(ends, line+1+m)
				}
			}
			ends = append(ends, line)
		}
	}
	return append(ends, e)
}

// pathFollows reports whether a path may end at e: not before more of a name.
func pathFollows(rs []rune, e int) bool {
	more := func(k int) bool {
		return k < len(rs) && (isWordRune(rs[k]) || rs[k] == '-' || rs[k] == '/')
	}
	if more(e) {
		return false
	}
	return !(e < len(rs) && rs[e] == '.' && more(e+1))
}

// lastRune is the index of the last r in rs, -1 when there is none.
func lastRune(rs []rune, r rune) int {
	for k := len(rs) - 1; k >= 0; k-- {
		if rs[k] == r {
			return k
		}
	}
	return -1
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
