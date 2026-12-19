package backend

// ConfigEntry is an entry of git config --list -z: a key and its value (nil for a key given without one).
type ConfigEntry struct {
	Key   string
	Value *string
}

// ParseConfigList reads git config --list -z ("key\nvalue\0").
func ParseConfigList(out string) []ConfigEntry {
	// not ported
	return nil
}

// CommandRunningConfig returns, as "key = value", the entries of a repository's own config that make git run a
// command (fsmonitor hooks, credential helpers, filters, textconv, upload-pack, shell aliases, protocol.ext,
// includes, hooksPath, signing programs, ssh commands): what keeps an unseen repository from opening untrusted.
func CommandRunningConfig(entries []ConfigEntry) []string {
	// not ported
	return nil
}

// IsDotGitName reports whether a folder name resolves to .git on common file systems (case, trailing dots and
// spaces, 8.3 names, NTFS streams, characters that do not show).
func IsDotGitName(name string) bool {
	// not ported
	return false
}
