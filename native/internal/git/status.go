package git

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var gitVersionPattern = regexp.MustCompile(`(?i)git version\s+([^\r\n]+)`)

// ParseGitVersion reads git --version's output.
func ParseGitVersion(out string) string {
	m := gitVersionPattern.FindStringSubmatch(strings.TrimSpace(out))
	if m == nil {
		return ""
	}
	return strings.TrimSpace(m[1])
}

// WorktreeSignature fingerprints status and the first 2000 dirty files' timestamps
// and sizes. The latter change even when git still reports the same status.
func WorktreeSignature(dir string) (string, bool) {
	if dir == "" {
		return "", false
	}
	r, err := RunGit(context.Background(), []string{"status", "--porcelain=v2", "-z", "--untracked-files=all", "--ignore-submodules=dirty"}, RunOptions{
		Dir: dir, Env: map[string]string{"GIT_OPTIONAL_LOCKS": "0"}, Timeout: 30 * time.Second,
	})
	if err != nil || r.Code != 0 || r.Truncated {
		return "", false
	}
	hash := sha1.New()
	hash.Write([]byte(r.Stdout))
	st := ParseStatusV2(r.Stdout)
	seen := map[string]bool{}
	stamp := func(path string) {
		if seen[path] || len(seen) >= 2000 || !filepath.IsLocal(path) {
			return
		}
		seen[path] = true
		info, err := os.Stat(filepath.Join(dir, path))
		if err != nil {
			fmt.Fprintf(hash, "%s\x00-", path)
			return
		}
		// Match Node's mtimeMs including its fractional milliseconds.
		mod := info.ModTime()
		ms := float64(mod.Unix())*1000 + float64(mod.Nanosecond())/1e6
		fmt.Fprintf(hash, "%s\x00%s\x00%d", path, strconv.FormatFloat(ms, 'f', -1, 64), info.Size())
	}
	for _, f := range st.Unstaged {
		stamp(f.Path)
	}
	for _, f := range st.Conflicted {
		stamp(f.Path)
	}
	return hex.EncodeToString(hash.Sum(nil)), true
}

// IgnoredPaths returns the worktree paths ignored by git, excluding tracked files.
func IgnoredPaths(repo string, paths []string) map[string]bool {
	ignored := map[string]bool{}
	if repo == "" || len(paths) == 0 {
		return ignored
	}
	r, err := RunGit(context.Background(), []string{"check-ignore", "-z", "--stdin"}, RunOptions{
		Dir: repo, Env: map[string]string{"GIT_OPTIONAL_LOCKS": "0"}, Input: []byte(strings.Join(paths, "\x00")), AllowFailure: true, Timeout: 10 * time.Second,
	})
	if err != nil || r.Code != 0 || r.Truncated {
		return ignored
	}
	for path := range strings.SplitSeq(r.Stdout, "\x00") {
		if path != "" {
			ignored[path] = true
		}
	}
	return ignored
}
