package backend

import (
	"encoding/base64"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	gitrun "github.com/PierreThiollent/adar-mygo/native/internal/git"
	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

const (
	maxBinaryBytes = 10 << 20
	maxTextBytes   = 5 << 20
)

var blobHeader = regexp.MustCompile(`^([0-9a-f]{7,64}) blob (\d+)$`)

// FileContent reads a regular file or the text of a symbolic link, not its target.
func (b *Backend) FileContent(repo, path string, rev shared.ContentRev) (shared.FileContent, error) {
	if _, err := b.assertRepo(repo); err != nil {
		return shared.FileContent{}, err
	}
	rel, err := validateRelPath(path, "path")
	if err != nil {
		return shared.FileContent{}, err
	}
	c := shared.FileContent{Path: path, Rev: rev}
	if rev == shared.ContentRevWorktree {
		return worktreeContent(repo, rel, c)
	}
	// Stage zero is explicit: "1:x" is a file name, not a conflict stage.
	spec := ":0:" + rel
	if rev != shared.ContentRevIndex {
		r, err := validateRev(string(rev), "revision")
		if err != nil {
			return shared.FileContent{}, err
		}
		spec = r + ":" + rel
	}
	check, err := b.git(repo, []string{"cat-file", "--batch-check"}, gitrun.RunOptions{Input: []byte(spec + "\n"), AllowFailure: true})
	if err != nil {
		return c, err
	}
	m := blobHeader.FindStringSubmatch(strings.TrimSpace(check.Stdout))
	if check.Code != 0 || m == nil {
		return c, nil
	}
	size, err := strconv.ParseInt(m[2], 10, 64)
	if err != nil {
		return c, err
	}
	if size > maxBinaryBytes {
		return contentFromBytes(c, nil, size), nil
	}
	// Read by object ID so a concurrent checkout cannot change the measured blob.
	r, err := b.git(repo, []string{"cat-file", "blob", m[1]}, gitrun.RunOptions{AllowFailure: true, MaxBuffer: maxBinaryBytes})
	if err != nil || r.Code != 0 || r.Truncated {
		return c, err
	}
	return contentFromBytes(c, []byte(r.Stdout), size), nil
}

func contentFromBytes(c shared.FileContent, data []byte, size int64) shared.FileContent {
	c.Exists, c.Size = true, size
	switch {
	case size > maxBinaryBytes:
		c.Binary = true
	case gitrun.LooksBinary(data, 8000):
		c.Binary = true
		c.Base64 = new(base64.StdEncoding.EncodeToString(data))
	case size > maxTextBytes:
		c.Binary = true
	default:
		c.Text = new(strings.ToValidUTF8(string(data), "\uFFFD"))
	}
	return c
}

// openRegular checks the opened handle against the preceding Lstat. Root
// confines parent traversal and SameFile detects a replacement before use.
func openRegular(root *os.Root, rel string, info os.FileInfo, flags int) (*os.File, error) {
	if !info.Mode().IsRegular() {
		return nil, invalidArgument("Not a regular file: " + rel)
	}
	f, err := root.OpenFile(rel, flags|nonblockingFile, 0)
	if err != nil {
		return nil, err
	}
	actual, err := f.Stat()
	if err != nil || !os.SameFile(info, actual) {
		f.Close()
		if err != nil {
			return nil, err
		}
		return nil, invalidArgument("File changed while opening: " + rel)
	}
	return f, nil
}

func worktreeContent(repo, rel string, c shared.FileContent) (shared.FileContent, error) {
	root, err := os.OpenRoot(repo)
	if err != nil {
		return c, err
	}
	defer root.Close()
	rel = filepath.Clean(rel)
	// Resolve an absolute parent link only if it still names a folder in this repo.
	if dir := filepath.Dir(rel); dir != "." {
		parent, err := filepath.EvalSymlinks(filepath.Join(repo, dir))
		if errors.Is(err, os.ErrNotExist) {
			return c, nil
		}
		if err != nil {
			return c, err
		}
		real, err := filepath.EvalSymlinks(repo)
		if err != nil {
			return c, err
		}
		local, err := filepath.Rel(real, parent)
		if err != nil || !filepath.IsLocal(local) {
			return c, invalidArgument("Path is outside the repository")
		}
		rel = filepath.Join(local, filepath.Base(rel))
	}
	info, err := root.Lstat(rel)
	if err != nil {
		return c, nil
	}
	if info.Mode()&os.ModeSymlink != 0 {
		target, err := root.Readlink(rel)
		if err != nil {
			return c, err
		}
		return contentFromBytes(c, []byte(target), int64(len(target))), nil
	}
	if !info.Mode().IsRegular() {
		return c, nil
	}
	if info.Size() > maxBinaryBytes {
		return contentFromBytes(c, nil, info.Size()), nil
	}
	f, err := openRegular(root, rel, info, os.O_RDONLY)
	if err != nil {
		return c, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxBinaryBytes+1))
	if err != nil {
		return c, err
	}
	return contentFromBytes(c, data, int64(len(data))), nil
}
