package system

import "github.com/PierreThiollent/adar-mygo/native/internal/shared"

// MaxRecents is how many recent repositories are kept.
const MaxRecents = 30

// SanitizeSettings applies a patch (decoded JSON) to base: unknown keys and values of the wrong type are ignored,
// nested objects merged, settings of features that are gone dropped, legacy values mapped onto today's.
func SanitizeSettings(base shared.AppSettings, patch any) shared.AppSettings {
	// not ported
	return base
}

// SettingsStore keeps the settings (settings.json), the recent repositories (recents.json) and the trusted ones
// (trusted.json) in a folder, written atomically.
type SettingsStore struct {
	dir string
}

// NewSettingsStore keeps them in dir.
func NewSettingsStore(dir string) *SettingsStore {
	return &SettingsStore{dir: dir}
}

// Settings reads the settings (the defaults for a missing or corrupt file).
func (s *SettingsStore) Settings() (shared.AppSettings, error) {
	// not ported
	return shared.AppSettings{}, nil
}

// UpdateSettings applies a patch and writes the result.
func (s *SettingsStore) UpdateSettings(patch map[string]any) (shared.AppSettings, error) {
	// not ported
	return shared.AppSettings{}, nil
}

// RecentRepos lists the recent repositories, most recent first.
func (s *SettingsStore) RecentRepos() ([]shared.RecentRepo, error) {
	// not ported
	return nil, nil
}

// AddRecentRepo puts path first among the recents (once, at most MaxRecents).
func (s *SettingsStore) AddRecentRepo(path string) error {
	// not ported
	return nil
}

// RemoveRecentRepo forgets path.
func (s *SettingsStore) RemoveRecentRepo(path string) error {
	// not ported
	return nil
}

// IsTrustedRepo reports whether one of paths is trusted.
func (s *SettingsStore) IsTrustedRepo(paths []string) (bool, error) {
	// not ported
	return false, nil
}

// TrustRepo trusts path (absolute paths only).
func (s *SettingsStore) TrustRepo(path string) error {
	// not ported
	return nil
}

// Flush waits for what is being written.
func (s *SettingsStore) Flush() error {
	// not ported
	return nil
}

// NormalizeServerURL returns a hosting server's address as Adar keeps it: https (loopback http with
// allowLoopbackHTTP), lower-case host, no credentials, query or final slash; ok is false for anything else.
func NormalizeServerURL(raw string, allowLoopbackHTTP bool) (string, bool) {
	// not ported
	return "", false
}

// SanitizeServers keeps the well-formed servers of a settings value, each once, with its well-formed hosts.
func SanitizeServers(v any) []shared.HostingServer {
	// not ported
	return nil
}
