package shared

import (
	"regexp"
	"strings"
)

// MarkdownExtensions are the extensions of the files Adar previews as Markdown.
var MarkdownExtensions = []string{"md", "markdown", "mdown", "mkd", "mkdn", "mdx"}

// markdownPath matches a path with one of MarkdownExtensions.
var markdownPath = regexp.MustCompile(`(?i)\.(?:` + strings.Join(MarkdownExtensions, "|") + `)$`)

// MaxMarkdownBytes is the largest document read to preview (bytes).
const MaxMarkdownBytes = 4 * 1024 * 1024

// MarkdownFile is a Markdown file as read for the preview.
type MarkdownFile struct {
	// Path is its path as it was asked for.
	Path string `json:"path"`
	Text string `json:"text"`
	Size int64  `json:"size"`
	// Version changes whenever the file does (its time and size): asked again with it, an unchanged file is not read.
	Version string `json:"version"`
}

// MarkdownLink is where a link of a document leads, when it is a file on this machine.
type MarkdownLink struct {
	Path string `json:"path"`
	// Markdown: another Markdown document, which Adar shows.
	Markdown bool `json:"markdown"`
	// Anchor is the part after #, without it ("" when there is none).
	Anchor string `json:"anchor"`
}

// IsMarkdownPath reports whether a path names a Markdown file (by its extension).
func IsMarkdownPath(p string) bool {
	return markdownPath.MatchString(p)
}
