package backend

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	gitrun "github.com/PierreThiollent/adar-mygo/native/internal/git"
	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// validateCloneURL refuses an empty URL, one git would read as an option, and control characters.
func validateCloneURL(url string) (string, error) {
	u := strings.TrimSpace(url)
	if u == "" {
		return "", invalidArgument("Repository URL is required")
	}
	if strings.HasPrefix(u, "-") || strings.ContainsAny(u, "\x00\n\r") {
		return "", invalidArgument(fmt.Sprintf("Invalid repository URL: %q", u))
	}
	return u, nil
}

// validateDirName checks a folder name chosen for a clone.
func validateDirName(name string) (string, error) {
	n := strings.TrimSpace(name)
	if n == "" || n == "." || n == ".." || strings.ContainsAny(n, "\\/\x00") {
		return "", invalidArgument(fmt.Sprintf("Invalid folder name: %q", name))
	}
	if IsDotGitName(n) {
		return "", invalidArgument(fmt.Sprintf("A folder cannot be named %q (it would be treated as a Git directory)", n))
	}
	return n, nil
}

// emptiness says whether a folder is missing, empty, holds files, or is a file.
func emptiness(p string) string {
	fi, err := os.Stat(p)
	switch {
	case err != nil:
		return "missing"
	case !fi.IsDir():
		return "file"
	}
	entries, err := os.ReadDir(p)
	if err == nil && len(entries) == 0 {
		return "empty"
	}
	return "non-empty"
}

// CloneRepo clones url into a new folder of parentDir (named after the URL unless opts names it), reporting its
// progress, then opens it as a repository Adar made (trusted).
func (b *Backend) CloneRepo(url, parentDir string, opts shared.CloneOptions) (shared.RepoInfo, error) {
	u, err := validateCloneURL(url)
	if err != nil {
		return shared.RepoInfo{}, err
	}
	if strings.TrimSpace(parentDir) == "" {
		return shared.RepoInfo{}, invalidArgument("Choose where to clone the repository")
	}
	parent, err := filepath.Abs(expandHome(strings.TrimSpace(parentDir)))
	if err != nil {
		return shared.RepoInfo{}, invalidArgument(err.Error())
	}
	var name string
	if strings.TrimSpace(opts.DirName) != "" {
		if name, err = validateDirName(opts.DirName); err != nil {
			return shared.RepoInfo{}, err
		}
	} else if n, ok := DeriveCloneDirName(u); ok {
		name = n
	} else {
		return shared.RepoInfo{}, invalidArgument(fmt.Sprintf("Cannot derive a folder name from %q. Enter a folder name.", u))
	}
	target := filepath.Join(parent, name)
	if err := assertNoDotGitComponent(target); err != nil {
		return shared.RepoInfo{}, err
	}
	if e := emptiness(target); e == "file" || e == "non-empty" {
		return shared.RepoInfo{}, invalidArgument(fmt.Sprintf("%q already exists and is not an empty folder. Choose another name or location.", target))
	}
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return shared.RepoInfo{}, err
	}
	args := []string{"clone", "--progress"}
	if opts.Depth > 0 {
		args = append(args, "--depth", strconv.Itoa(min(opts.Depth, 1_000_000_000)))
	}
	args = append(args, "--", u, target)
	progress := func(line string) {
		if opts.OpID == "" || b.opts.Emit == nil {
			return
		}
		ev := shared.AdarEvent{Type: shared.EventProgress, OpID: opts.OpID, Message: line}
		if p, ok := gitrun.ParseProgressPercent(line); ok {
			f := float64(p)
			ev.Percent = &f
		}
		b.opts.Emit(ev)
	}
	_, err = gitrun.RunGit(context.Background(), args, gitrun.RunOptions{Dir: parent, Timeout: -1, OnProgress: progress})
	if opts.OpID != "" && b.opts.Emit != nil {
		b.opts.Emit(shared.AdarEvent{Type: shared.EventProgress, OpID: opts.OpID, Done: true})
	}
	if err != nil {
		return shared.RepoInfo{}, err
	}
	created, _ := filepath.EvalSymlinks(target)
	return b.openRepoAt(target, created)
}
