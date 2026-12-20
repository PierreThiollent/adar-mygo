package backend

import (
	"regexp"
	"strings"
)

// ConfigEntry is an entry of git config --list -z: a key and its value (nil for a key given without one).
type ConfigEntry struct {
	Key   string
	Value *string
}

// ParseConfigList reads git config --list -z ("key\nvalue\0").
func ParseConfigList(out string) []ConfigEntry {
	var entries []ConfigEntry
	for _, rec := range strings.Split(out, "\x00") {
		if rec == "" {
			continue
		}
		key, value, ok := strings.Cut(rec, "\n")
		if !ok {
			entries = append(entries, ConfigEntry{Key: rec})
			continue
		}
		entries = append(entries, ConfigEntry{Key: key, Value: &value})
	}
	return entries
}

// commandKeys are the keys (lower-cased, subsections loosely) whose value makes git run a command. core.editor and
// core.pager never run: Adar sets GIT_EDITOR and git has no terminal; sequence.editor beats GIT_EDITOR.
var commandKeys = []*regexp.Regexp{
	regexp.MustCompile(`^core\.(sshcommand|gitproxy|askpass|hookspath|alternaterefscommand)$`),
	regexp.MustCompile(`^sequence\.editor$`),
	regexp.MustCompile(`^credential\.(.+\.)?helper$`),
	regexp.MustCompile(`^remote\..+\.(uploadpack|receivepack|vcs)$`),
	regexp.MustCompile(`^filter\..+\.(clean|smudge|process)$`),
	regexp.MustCompile(`^diff\.external$`),
	regexp.MustCompile(`^diff\..+\.(command|textconv)$`),
	regexp.MustCompile(`^merge\..+\.driver$`),
	regexp.MustCompile(`^(difftool|mergetool)\..+\.cmd$`),
	regexp.MustCompile(`^gpg\.(.+\.)?program$`),
	regexp.MustCompile(`^gpg\.ssh\.defaultkeycommand$`),
	regexp.MustCompile(`^trailer\..+\.(command|cmd)$`),
	regexp.MustCompile(`^include\.path$`),
	regexp.MustCompile(`^includeif\..+\.path$`),
}

var (
	booleanValueRe = regexp.MustCompile(`(?i)^(true|false|yes|no|on|off|-?\d+)?$`)
	alwaysUserRe   = regexp.MustCompile(`(?i)^(always|user)$`)
	neverRe        = regexp.MustCompile(`(?i)^never$`)
	submoduleUpdRe = regexp.MustCompile(`^submodule\..+\.update$`)
	controlRe      = regexp.MustCompile(`[\x00-\x1f\x7f]+`)
)

// CommandRunningConfig returns, as "key = value", the entries of a repository's own config that make git run a
// command (fsmonitor hooks, credential helpers, filters, textconv, upload-pack, shell aliases, protocol.ext,
// includes, hooksPath, signing programs, ssh commands): what keeps an unseen repository from opening untrusted.
func CommandRunningConfig(entries []ConfigEntry) []string {
	out := []string{}
	for _, e := range entries {
		k := strings.ToLower(e.Key)
		v := ""
		if e.Value != nil {
			v = *e.Value
		}
		var risky bool
		switch {
		case k == "core.fsmonitor":
			risky = e.Value != nil && !booleanValueRe.MatchString(strings.TrimSpace(v))
		case k == "protocol.allow":
			risky = alwaysUserRe.MatchString(strings.TrimSpace(v))
		case k == "protocol.ext.allow":
			risky = !neverRe.MatchString(strings.TrimSpace(v))
		case strings.HasPrefix(k, "alias.") || submoduleUpdRe.MatchString(k):
			risky = strings.HasPrefix(strings.TrimLeft(v, " \t\n\r"), "!")
		default:
			for _, re := range commandKeys {
				if re.MatchString(k) {
					risky = e.Value == nil || strings.TrimSpace(v) != ""
					break
				}
			}
		}
		if !risky {
			continue
		}
		shown := e.Key
		if e.Value != nil {
			shown = e.Key + " = " + controlRe.ReplaceAllString(v, " ")
		}
		if r := []rune(shown); len(r) > 300 {
			shown = string(r[:299]) + "…"
		}
		out = append(out, shown)
	}
	return out
}

var (
	// invisibleRe matches the code points HFS+ ignores in names.
	invisibleRe = regexp.MustCompile(`[\x{200c}-\x{200f}\x{202a}-\x{202e}\x{206a}-\x{206f}\x{feff}]`)
	trailDotsRe = regexp.MustCompile(`[. ]+$`)
	shortGitRe  = regexp.MustCompile(`^git~\d+$`)
)

// IsDotGitName reports whether a folder name resolves to .git on common file systems (case, trailing dots and
// spaces, 8.3 names, NTFS streams, characters that do not show).
func IsDotGitName(name string) bool {
	base := strings.TrimSpace(invisibleRe.ReplaceAllString(name, ""))
	base, _, _ = strings.Cut(base, ":")
	base = strings.ToLower(trailDotsRe.ReplaceAllString(base, ""))
	return base == ".git" || shortGitRe.MatchString(base)
}
