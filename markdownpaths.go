package main

// Where an address written in a document of a repository leads inside it (src/renderer/src/components/markdown/
// paths.ts): the diff view reads a document, its pictures and the documents it links to from the revision it shows.

import (
	"net/url"
	"regexp"
	"strings"
)

var markdownScheme = regexp.MustCompile(`(?i)^[a-z][a-z0-9+.-]*:`)

// markdownReference identifies a document or image inside the repository.
type markdownReference struct{ path, anchor string }

// normalizeRepoPath resolves "." and ".." in a repository path; ok is false when it climbs out of the repository.
func normalizeRepoPath(p string) (string, bool) {
	var parts []string
	for _, part := range strings.Split(p, "/") {
		switch part {
		case "", ".":
		case "..":
			if len(parts) == 0 {
				return "", false
			}
			parts = parts[:len(parts)-1]
		default:
			parts = append(parts, part)
		}
	}
	return strings.Join(parts, "/"), true
}

// repoReference resolves a document-relative reference without crossing the repository boundary: beside the
// document, or from the repository's root when it starts with "/"; nil for the web, any other scheme and anything
// outside the repository.
func repoReference(doc, ref string) *markdownReference {
	target := strings.TrimSpace(ref)
	if target == "" || strings.ContainsAny(target, "\x00\\") || markdownScheme.MatchString(target) || strings.HasPrefix(target, "//") || strings.HasPrefix(target, "~") {
		return nil
	}
	anchor := ""
	if i := strings.IndexByte(target, '#'); i >= 0 {
		target, anchor = target[:i], target[i+1:]
	}
	if i := strings.IndexByte(target, '?'); i >= 0 {
		target = target[:i]
	}
	// Not percent-encoded: read as written.
	if t, err := url.PathUnescape(target); err == nil {
		if a, err := url.PathUnescape(anchor); err == nil {
			target, anchor = t, a
		}
	}
	if target == "" {
		return &markdownReference{path: doc, anchor: anchor}
	}
	dir := ""
	if i := strings.LastIndexByte(doc, '/'); i >= 0 {
		dir = doc[:i]
	}
	if !strings.HasPrefix(target, "/") {
		target = dir + "/" + target
	}
	p, ok := normalizeRepoPath(target)
	if !ok || p == "" {
		return nil
	}
	return &markdownReference{path: p, anchor: anchor}
}
