package git

import (
	"regexp"
	"strings"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

var submoduleLine = regexp.MustCompile(`^([0-9a-f]{7,64}) (.+?)(?: \([^()]*\))?$`)
var submoduleKey = regexp.MustCompile(`(?i)^submodule\.(.+)\.(path|url)$`)

// ParseSubmoduleStatus reads git submodule status, preserving spaces inside paths.
func ParseSubmoduleStatus(out string) []SubmoduleStatusEntry {
	result := []SubmoduleStatusEntry{}
	for line := range strings.SplitSeq(out, "\n") {
		if len(line) < 3 {
			continue
		}
		m := submoduleLine.FindStringSubmatch(line[1:])
		if m == nil {
			continue
		}
		e := SubmoduleStatusEntry{Path: m[2], SHA: m[1], Status: shared.SubmoduleStatusInitialized}
		if strings.Trim(e.SHA, "0") == "" {
			e.SHA = ""
		}
		switch line[0] {
		case '-':
			e.Status = shared.SubmoduleStatusUninitialized
		case '+':
			e.Status = shared.SubmoduleStatusModified
		case 'U':
			e.Status = shared.SubmoduleStatusConflict
		}
		result = append(result, e)
	}
	return result
}

// ParseGitmodulesConfig joins path and URL records by submodule name, then
// by path. In both passes a repeated key keeps its position and last value.
func ParseGitmodulesConfig(out string) []GitmodulesEntry {
	entries := []GitmodulesEntry{}
	byName := make(map[string]int)
	for rec := range strings.SplitSeq(out, "\x00") {
		key, value, _ := strings.Cut(rec, "\n")
		m := submoduleKey.FindStringSubmatch(key)
		if m == nil {
			continue
		}
		name := m[1]
		i, ok := byName[name]
		if !ok {
			i = len(entries)
			byName[name] = i
			entries = append(entries, GitmodulesEntry{Path: name})
		}
		if strings.EqualFold(m[2], "path") {
			entries[i].Path = value
		} else {
			entries[i].URL = value
		}
	}
	byPath := make(map[string]int)
	result := entries[:0]
	for _, entry := range entries {
		if i, ok := byPath[entry.Path]; ok {
			result[i].URL = entry.URL
			continue
		}
		byPath[entry.Path] = len(result)
		result = append(result, entry)
	}
	return result
}

// BuildSubmodules uses status as the authoritative list of gitlinks, with
// optional uninitialized entries from .gitmodules when status failed.
func BuildSubmodules(status []SubmoduleStatusEntry, urls []GitmodulesEntry, includeUnlisted bool) []shared.Submodule {
	byPath := make(map[string]string, len(urls))
	for _, e := range urls {
		byPath[e.Path] = e.URL
	}
	result := make([]shared.Submodule, 0, len(status))
	seen := make(map[string]bool)
	for _, e := range status {
		sm := shared.Submodule{Path: e.Path, URL: byPath[e.Path], Status: e.Status}
		if e.SHA != "" {
			sm.SHA = new(e.SHA)
		}
		result = append(result, sm)
		seen[e.Path] = true
	}
	if includeUnlisted {
		for _, e := range urls {
			if !seen[e.Path] {
				result = append(result, shared.Submodule{Path: e.Path, URL: e.URL, Status: shared.SubmoduleStatusUninitialized})
			}
		}
	}
	return result
}
