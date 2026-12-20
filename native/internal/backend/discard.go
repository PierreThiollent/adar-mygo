package backend

import (
	"errors"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	gitrun "github.com/PierreThiollent/adar-mygo/native/internal/git"
)

// DiscardAll restores the index versions and removes untracked, non-ignored files.
func (b *Backend) DiscardAll(repo string) error {
	return b.changeWorktree(repo, func() error {
		args := []string{"restore", "--worktree", "--ignore-unmerged", "--", "."}
		r, err := b.git(repo, args, gitrun.RunOptions{Env: literalPathspecs})
		// A new repository may have no tracked files yet.
		if err != nil && !strings.Contains(strings.ToLower(r.Stderr), "did not match any file") {
			return err
		}
		_, err = b.git(repo, []string{"clean", "-f", "-d", "-q"}, gitrun.RunOptions{})
		return err
	})
}

// DiscardFiles restores tracked files from the index, not HEAD, keeping staged edits.
func (b *Backend) DiscardFiles(repo string, paths []string) error {
	list, err := RepoPaths(repo, paths)
	if err != nil || len(list) == 0 {
		return err
	}
	return b.changeWorktree(repo, func() error {
		untracked, err := b.listPaths(repo, list, "--others", "--exclude-standard")
		if err != nil {
			return err
		}
		tracked, err := b.listPaths(repo, list, "--cached")
		if err != nil {
			return err
		}
		root, err := os.OpenRoot(repo)
		if err != nil {
			return err
		}
		defer root.Close()
		// Check all candidates before touching any tracked or untracked file.
		files, dirs, err := discardTargets(root, list, untracked)
		if err != nil {
			return err
		}
		if err := b.runPaths(repo, tracked, "restore", "--worktree"); err != nil {
			return err
		}
		for _, name := range files {
			if err := root.Remove(name); err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
		}
		// Children sort after parents. Leave directories containing ignored files alone.
		for _, dir := range slices.Backward(dirs) {
			if info, err := root.Lstat(dir); err == nil && info.IsDir() {
				_ = root.Remove(dir) // Best effort: not empty or already gone.
			}
		}
		return nil
	})
}

// listPaths batches arguments for ls-files, which has no --pathspec-from-file.
func (b *Backend) listPaths(repo string, paths []string, flags ...string) ([]string, error) {
	args := append([]string{"ls-files", "-z"}, flags...)
	args = append(args, "--")
	var names []string
	seen := map[string]bool{}
	for len(paths) > 0 {
		// Leave room for quoting and Git's global options on Windows.
		n, size := 0, 0
		for n < len(paths) && size < 12000 {
			size += len(paths[n]) + 3
			n++
		}
		r, err := b.git(repo, append(args, paths[:n]...), gitrun.RunOptions{Env: literalPathspecs})
		if err != nil {
			return nil, err
		}
		for name := range strings.SplitSeq(r.Stdout, "\x00") {
			if name != "" && !seen[name] {
				seen[name] = true
				names = append(names, name)
			}
		}
		paths = paths[n:]
	}
	return names, nil
}

// discardTargets confines removals to the open root. Only prune empty folders
// within a requested directory, never parents of an individually chosen file.
func discardTargets(root *os.Root, specs, untracked []string) (files, dirs []string, err error) {
	selected := map[string]bool{}
	for _, spec := range specs {
		selected[path.Clean(filepath.ToSlash(spec))] = true
	}
	prune := map[string]bool{}
	for _, name := range untracked {
		if strings.HasSuffix(name, "/") {
			continue // Embedded repository.
		}
		if !filepath.IsLocal(name) {
			return nil, nil, invalidArgument("Path is outside the repository: " + name)
		}
		info, err := root.Lstat(name)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, nil, invalidArgument("Cannot safely discard: " + name)
		}
		if info.IsDir() {
			continue
		}
		files = append(files, name)
		parent := path.Dir(name)
		limit := parent
		for limit != "." && !selected[limit] {
			limit = path.Dir(limit)
		}
		if !selected[limit] {
			continue
		}
		for dir := parent; dir != "."; dir = path.Dir(dir) {
			prune[dir] = true
			if dir == limit && !selected["."] {
				break
			}
		}
	}
	return files, slices.Sorted(maps.Keys(prune)), nil
}
