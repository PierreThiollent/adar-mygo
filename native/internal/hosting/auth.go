package hosting

import (
	"errors"
	"path/filepath"
	"regexp"
	"strings"
)

var (
	tokenPattern = regexp.MustCompile(`^[!-~]{20,255}$`)
	hostPattern  = regexp.MustCompile(`^"?([^"]+?)"?:\s*$`)
	userPattern  = regexp.MustCompile(`^\s+user:\s*"?([A-Za-z0-9-]{1,39})"?\s*$`)
	glabToken    = regexp.MustCompile(`(?i)\bToken(?: found)?:\s*(\S+)`)
)

// IsPlausibleToken reports whether token looks like a personal access token: printable, no spaces, a sensible length.
func IsPlausibleToken(token string) bool {
	return tokenPattern.MatchString(token)
}

// GhConfigDir is gh's config folder: GH_CONFIG_DIR, XDG_CONFIG_HOME/gh, %AppData%\GitHub CLI or ~/.config/gh.
func GhConfigDir(env map[string]string, goos, home string) string {
	if dir := env["GH_CONFIG_DIR"]; dir != "" {
		return dir
	}
	if dir := env["XDG_CONFIG_HOME"]; dir != "" {
		return filepath.Join(dir, "gh")
	}
	if dir := env["AppData"]; (goos == "windows" || goos == "win32") && dir != "" {
		return filepath.Join(dir, "GitHub CLI")
	}
	return filepath.Join(home, ".config", "gh")
}

// GhUserFromHosts returns the user: of a host's entry ("" for github.com) in gh's hosts.yml; ok is false when there is
// none.
func GhUserFromHosts(yaml, host string) (user string, ok bool) {
	if host == "" {
		host = "github.com"
	}
	inHost := false
	for line := range strings.SplitSeq(yaml, "\n") {
		trim := strings.TrimSpace(line)
		if trim == "" || strings.HasPrefix(trim, "#") {
			continue
		}
		if line[0] != ' ' && line[0] != '\t' {
			m := hostPattern.FindStringSubmatch(line)
			inHost = m != nil && m[1] == host
			continue
		}
		if inHost {
			if m := userPattern.FindStringSubmatch(line); m != nil {
				return m[1], true
			}
		}
	}
	return "", false
}

// GlabStatusToken returns the token in `glab auth status --show-token` ("✓ Token: glpat-…", on stderr), never a
// masked one; ok is false when there is none.
func GlabStatusToken(stdout, stderr string) (token string, ok bool) {
	m := glabToken.FindStringSubmatch(stderr + "\n" + stdout)
	if m == nil || !IsPlausibleToken(m[1]) || strings.Trim(m[1], "*") == "" {
		return "", false
	}
	return m[1], true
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
	return s.keychain != nil
}

// Read returns the token kept; ok is false when there is none (or what is kept is no token).
func (s *TokenStore) Read() (token string, ok bool) {
	if !s.Available() {
		return "", false
	}
	b, err := s.keychain.Get(s.name)
	if err != nil || !IsPlausibleToken(string(b)) {
		return "", false
	}
	return string(b), true
}

// Write keeps the token; it fails when the system offers no protected storage.
func (s *TokenStore) Write(token string) error {
	if !s.Available() || s.keychain.Set(s.name, []byte(token)) != nil {
		return errors.New("this computer offers no protected storage for the token")
	}
	return nil
}

// Clear forgets the token.
func (s *TokenStore) Clear() error {
	if !s.Available() {
		return nil
	}
	if err := s.keychain.Delete(s.name); err != nil && !errors.Is(err, ErrNoSecret) {
		return errors.New("could not remove the token from protected storage")
	}
	return nil
}
