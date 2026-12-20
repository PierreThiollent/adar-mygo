package backend

import (
	"regexp"
	"strings"
)

var (
	cloneQueryRe   = regexp.MustCompile(`[?#].*$`)
	trailSlashesRe = regexp.MustCompile(`[\\/]+$`)
	dotGitSuffixRe = regexp.MustCompile(`(?i)\.git$`)
	bundleRe       = regexp.MustCompile(`(?i)\.bundle$`)
	lastPartRe     = regexp.MustCompile(`[^/\\:]+$`)
	badNameCharsRe = regexp.MustCompile(`[\x00<>:"|?*]`)
)

// DeriveCloneDirName derives the folder a clone goes in from its URL, as git does; ok is false when the URL names
// none.
func DeriveCloneDirName(url string) (string, bool) {
	s := strings.TrimSpace(url)
	s = cloneQueryRe.ReplaceAllString(s, "")
	s = trailSlashesRe.ReplaceAllString(s, "")
	s = dotGitSuffixRe.ReplaceAllString(s, "")
	s = trailSlashesRe.ReplaceAllString(s, "")
	s = bundleRe.ReplaceAllString(s, "")
	name := strings.TrimSpace(badNameCharsRe.ReplaceAllString(lastPartRe.FindString(s), "-"))
	if name == "" || name == "." || name == ".." || IsDotGitName(name) {
		return "", false
	}
	return name, true
}
