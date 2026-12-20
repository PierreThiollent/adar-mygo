package main

import (
	"net/url"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/PierreThiollent/adar-mygo/native/internal/backend"
)

// cloneKind identifies a supported clone transport.
type cloneKind string

const (
	cloneHTTPS cloneKind = "https"
	cloneSSH   cloneKind = "ssh"
	cloneGit   cloneKind = "git"
	cloneFile  cloneKind = "file"
	cloneLocal cloneKind = "local"
)

// isDotGitName recognises names equivalent to Git's private directory.
func isDotGitName(name string) bool {
	return backend.IsDotGitName(name)
}

// repoNameFromURL suggests a safe folder name for a repository.
func repoNameFromURL(raw string) string {
	str := strings.TrimSpace(raw)
	if str == "" {
		return ""
	}
	str = queryFragmentRe.ReplaceAllString(str, "")
	var path string
	if m := protoRestRe.FindStringSubmatch(str); m != nil {
		if strings.EqualFold(m[1], "file") {
			path = m[2]
		} else if i := strings.Index(m[2], "/"); i >= 0 {
			path = m[2][i:]
		}
	} else if isLocalPath(str) {
		path = str
	} else if _, _, p, ok := scpLike(str); ok {
		path = p
	} else {
		path = str
	}
	var parts []string
	for _, p := range strings.FieldsFunc(path, func(r rune) bool { return r == '/' || r == '\\' }) {
		if p = strings.TrimSpace(p); p != "" && p != "." && p != ".." {
			parts = append(parts, p)
		}
	}
	for len(parts) > 0 && strings.EqualFold(parts[len(parts)-1], ".git") {
		parts = parts[:len(parts)-1]
	}
	name := ""
	if len(parts) > 0 {
		name = parts[len(parts)-1]
	}
	if decoded, err := url.PathUnescape(name); err == nil {
		name = decoded
	}
	name = bundleSuffixRe.ReplaceAllString(gitSuffixRe.ReplaceAllString(name, ""), "")
	name = strings.TrimSpace(badFolderCharsRe.ReplaceAllString(name, "-"))
	if name == "." || name == ".." || isDotGitName(name) {
		return ""
	}
	return name
}

var (
	queryFragmentRe  = regexp.MustCompile(`[?#].*$`)
	protoRestRe      = regexp.MustCompile(`(?i)^([a-z][a-z0-9+.-]*)://(.*)$`)
	protoRe          = regexp.MustCompile(`(?i)^([a-z][a-z0-9+.-]*)://`)
	scpRe            = regexp.MustCompile(`^(?:([^@/\s:]+)@)?([^@/\s:]+):(.*)$`)
	gitSuffixRe      = regexp.MustCompile(`(?i)\.git$`)
	bundleSuffixRe   = regexp.MustCompile(`(?i)\.bundle$`)
	badFolderCharsRe = regexp.MustCompile(`[<>:"|?*\x00-\x1f]`)
	driveRe          = regexp.MustCompile(`^[A-Za-z]:[\\/]`)
	credentialsURLRe = regexp.MustCompile(`(?i)^https?://[^/@\s]+:[^/@\s]+@`)
	plainHTTPRe      = regexp.MustCompile(`(?i)^http://`)
	hostRe           = regexp.MustCompile(`(?i)^([a-z][a-z0-9+.-]*)://(?:[^@/]*@)?(\[[^\]]+\]|[^/:?#]+)`)
	shellEscapeRe    = regexp.MustCompile("\\\\([\\s'\"()&;!$#*?\\[\\]{}<>|`~\\\\])")
	fileDriveRe      = regexp.MustCompile(`^/[A-Za-z]:/`)
	remoteBadRe      = regexp.MustCompile(`[~^:?*\[\\\x00-\x1f\x7f]`)
)

// scpLike reads [user@]host:path (git@github.com:org/repo.git), not a URL with ://.
func scpLike(s string) (user, host, path string, ok bool) {
	m := scpRe.FindStringSubmatch(s)
	if m == nil || strings.HasPrefix(m[3], "//") {
		return "", "", "", false
	}
	return m[1], m[2], m[3], true
}

// isLocalPath reports whether s is a path on this machine rather than a URL.
func isLocalPath(s string) bool {
	return strings.HasPrefix(s, "/") || strings.HasPrefix(s, "~/") || strings.HasPrefix(s, "./") || strings.HasPrefix(s, "../") || driveRe.MatchString(s) || strings.HasPrefix(s, "\\\\")
}

// validateCloneURL explains why an address cannot be cloned.
func validateCloneURL(raw string) string {
	u := strings.TrimSpace(raw)
	if u == "" {
		return "Repository URL is required"
	}
	if strings.ContainsFunc(u, unicode.IsSpace) {
		return "The URL cannot contain spaces"
	}
	if m := protoRe.FindStringSubmatch(u); m != nil {
		p := strings.ToLower(m[1])
		switch p {
		case "https", "http", "ssh", "git", "file", "git+ssh", "ssh+git":
		default:
			return "Unsupported protocol \"" + m[1] + "://\""
		}
		if p == "file" {
			if len(u) > len("file://") {
				return ""
			}
			return "Missing path"
		}
		parsed, err := url.Parse(u)
		if err != nil {
			return "Invalid URL"
		}
		if parsed.Hostname() == "" {
			return "Missing host name"
		}
		if path := strings.TrimRight(parsed.Path, "/"); path == "" {
			return "Missing repository path (e.g. /org/repo.git)"
		}
		return ""
	}
	if isLocalPath(u) {
		return ""
	}
	if _, host, path, ok := scpLike(u); ok {
		if len(host) == 1 && unicode.IsLetter(rune(host[0])) {
			return "Invalid URL"
		}
		if path == "" || path == "/" {
			return "Missing repository path (e.g. git@host:org/repo.git)"
		}
		return ""
	}
	return "Enter an HTTPS or SSH URL, e.g. https://host/org/repo.git or git@host:org/repo.git"
}

// cloneURLKind classifies Git addresses and local paths.
func cloneURLKind(raw string) cloneKind {
	u := strings.TrimSpace(raw)
	if u == "" {
		return ""
	}
	if m := protoRe.FindStringSubmatch(u); m != nil {
		switch strings.ToLower(m[1]) {
		case "https", "http":
			return cloneHTTPS
		case "ssh", "git+ssh", "ssh+git":
			return cloneSSH
		case "git":
			return cloneGit
		case "file":
			return cloneFile
		}
		return ""
	}
	if isLocalPath(u) {
		return cloneLocal
	}
	if _, _, _, ok := scpLike(u); ok {
		return cloneSSH
	}
	return ""
}

// cloneURLWarning warns about credentials and insecure transport.
func cloneURLWarning(raw string) string {
	u := strings.TrimSpace(raw)
	switch {
	case credentialsURLRe.MatchString(u):
		return "The URL contains a password or token. It will be stored in plain text in .git/config — prefer a credential helper."
	case plainHTTPRe.MatchString(u):
		return "Plain HTTP is not encrypted. Use HTTPS or SSH when the server supports it."
	}
	return ""
}

// joinPath joins paths in the parent's separator style.
func joinPath(parent, name string) string {
	p := strings.TrimSpace(parent)
	n := strings.TrimLeft(strings.TrimSpace(name), "\\/")
	if p == "" {
		return n
	}
	sep := "/"
	if strings.Contains(p, "\\") && !strings.Contains(p, "/") {
		sep = "\\"
	}
	base := p
	if len(p) > 1 {
		base = strings.TrimRight(p, "\\/")
	}
	if n == "" {
		if base == "" {
			return p
		}
		return base
	}
	if base == "/" {
		return sep + n
	}
	return base + sep + n
}

// expandHome expands the current user's home prefix.
func expandHome(path, homeDir string) string {
	p := strings.TrimSpace(path)
	switch {
	case homeDir == "":
		return p
	case p == "~":
		return homeDir
	case strings.HasPrefix(p, "~/"):
		return joinPath(homeDir, p[2:])
	}
	return p
}

// isAbsolutePath checks for an absolute or home-relative path.
func isAbsolutePath(path string) bool {
	p := strings.TrimSpace(path)
	return strings.HasPrefix(p, "/") || p == "~" || strings.HasPrefix(p, "~/") || driveRe.MatchString(p) || strings.HasPrefix(p, "\\\\")
}

// validateFolderName validates one destination folder component.
func validateFolderName(raw string) string {
	name := strings.TrimSpace(raw)
	switch {
	case name == "":
		return "Folder name is required"
	case strings.ContainsAny(name, "\\/"):
		return "Use a single folder name (no \"/\")"
	case name == "." || name == "..":
		return "Invalid folder name"
	case isDotGitName(name):
		return "A folder cannot be named \".git\""
	case badFolderCharsRe.MatchString(name):
		return "Contains characters not allowed in folder names"
	}
	return ""
}

// validateCloneRemoteName validates a proposed new remote in the clone dialog.
func validateCloneRemoteName(raw string, existing []string) string {
	name := strings.TrimSpace(raw)
	switch {
	case name == "":
		return "Name is required"
	case strings.ContainsFunc(name, unicode.IsSpace):
		return "Spaces are not allowed"
	case remoteBadRe.MatchString(name):
		return "Contains invalid characters"
	case strings.Contains(name, "..") || strings.HasPrefix(name, "-") || strings.HasPrefix(name, "/") || strings.HasSuffix(name, "/") || strings.HasSuffix(name, ".") || strings.HasSuffix(name, ".lock"):
		return "Invalid remote name"
	case slices.Contains(existing, name):
		return "A remote named \"" + name + "\" already exists"
	}
	return ""
}

// urlHost extracts the host from a remote address.
func urlHost(raw string) string {
	u := strings.TrimSpace(raw)
	if m := hostRe.FindStringSubmatch(u); m != nil {
		if strings.EqualFold(m[1], "file") {
			return ""
		}
		return strings.ToLower(m[2])
	}
	if isLocalPath(u) {
		return ""
	}
	if _, host, _, ok := scpLike(u); ok {
		return strings.ToLower(host)
	}
	return ""
}

// normalizePathInput normalises pasted paths and file URLs.
func normalizePathInput(raw string) string {
	p := strings.TrimSpace(raw)
	if len(p) >= 2 && (p[0] == '"' || p[0] == '\'') && p[len(p)-1] == p[0] {
		p = strings.TrimSpace(p[1 : len(p)-1])
	}
	if strings.HasPrefix(strings.ToLower(p), "file://") {
		if u, err := url.Parse(p); err == nil && (u.Host == "" || u.Host == "localhost") {
			p = u.Path
		}
		if fileDriveRe.MatchString(p) {
			p = p[1:]
		}
		return p
	}
	if strings.HasPrefix(p, "/") || strings.HasPrefix(p, "~") {
		p = shellEscapeRe.ReplaceAllString(p, "$1")
	}
	return p
}
