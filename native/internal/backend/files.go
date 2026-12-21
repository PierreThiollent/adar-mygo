package backend

import (
	"crypto/sha256"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
)

// DraftsFolder is where the drafts of the repository at repo are kept: <userData>/drafts/<name>-<hash of its path>,
// never inside a repository.
func DraftsFolder(userData, repo string) string {
	p := filepath.Clean(repo)
	label := strings.TrimLeft(regexp.MustCompile("[^A-Za-z0-9._-]+").ReplaceAllString(filepath.Base(p), "-"), ".-")
	if label == "" {
		label = "repository"
	}
	return filepath.Join(userData, "drafts", fmt.Sprintf("%.40s-%.8x", label, sha256.Sum256([]byte(p))))
}

// exclusive runs fn when nothing else of Adar's changes repo, one at a time.
func (b *Backend) exclusive(repo string, fn func() error) error {
	return exclusive(repo, fn)
}
