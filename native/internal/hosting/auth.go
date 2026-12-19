package hosting

// IsPlausibleToken reports whether token looks like a personal access token: printable, no spaces, a sensible length.
func IsPlausibleToken(token string) bool {
	// not ported
	return false
}

// GhConfigDir is gh's config folder: GH_CONFIG_DIR, XDG_CONFIG_HOME/gh, %AppData%\GitHub CLI or ~/.config/gh.
func GhConfigDir(env map[string]string, goos, home string) string {
	// not ported
	return ""
}

// GhUserFromHosts returns the user: of a host's entry ("" for github.com) in gh's hosts.yml; ok is false when there is
// none.
func GhUserFromHosts(yaml, host string) (user string, ok bool) {
	// not ported
	return "", false
}

// GlabStatusToken returns the token in `glab auth status --show-token` ("✓ Token: glpat-…", on stderr), never a
// masked one; ok is false when there is none.
func GlabStatusToken(stdout, stderr string) (token string, ok bool) {
	// not ported
	return "", false
}

// TokenStore is a token kept in the keychain under a name of its own (github-token, bitbucket-token…).
type TokenStore struct {
	keychain Keychain
	name     string
}

// NewTokenStore returns the store of the token called name; keychain nil keeps nothing.
func NewTokenStore(keychain Keychain, name string) *TokenStore {
	return &TokenStore{keychain: keychain, name: name}
}

// Available reports whether the system has somewhere to keep the token.
func (s *TokenStore) Available() bool {
	// not ported
	return false
}

// Read returns the token kept; ok is false when there is none (or what is kept is no token).
func (s *TokenStore) Read() (token string, ok bool) {
	// not ported
	return "", false
}

// Write keeps the token; it fails when the system offers no protected storage.
func (s *TokenStore) Write(token string) error {
	// not ported
	return nil
}

// Clear forgets the token.
func (s *TokenStore) Clear() error {
	// not ported
	return nil
}
