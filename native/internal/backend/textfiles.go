package backend

import (
	"crypto/sha256"
	"fmt"
	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// editorPath permits links among directories, but never a link at the file.
func editorPath(p, root string) (string, os.FileInfo, error) {
	if !filepath.IsAbs(p) || strings.ContainsRune(p, 0) {
		return "", nil, invalidArgument("Expected a full path")
	}
	if shared.IsGitInternal(p) {
		return "", nil, invalidArgument("Cannot edit Git's own files")
	}
	dir, e := filepath.EvalSymlinks(filepath.Dir(p))
	if e != nil {
		return "", nil, notFound("Folder not found", "")
	}
	real := filepath.Join(dir, filepath.Base(p))
	if shared.IsGitInternal(real) {
		return "", nil, invalidArgument("Cannot edit Git's own files")
	}
	if root != "" {
		base, e := filepath.EvalSymlinks(root)
		if e != nil || !filepath.IsAbs(root) || !IsInside(root, p) || !IsInside(base, real) {
			return "", nil, invalidArgument("File outside repository")
		}
	}
	fi, e := os.Lstat(real)
	if os.IsNotExist(e) {
		return real, nil, nil
	}
	if e != nil {
		return "", nil, e
	}
	if fi.Mode()&os.ModeSymlink != 0 {
		target, _ := os.Readlink(real)
		return "", nil, invalidArgument(p + " is a link to " + target)
	}
	if fi.IsDir() {
		return "", nil, invalidArgument(p + " is a folder")
	}
	if !fi.Mode().IsRegular() {
		return "", nil, invalidArgument("Not a regular file")
	}
	if fi.Size() > shared.MaxEditBytes {
		return "", nil, invalidArgument("File too large to edit")
	}
	return real, fi, nil
}
func seenFile(fi os.FileInfo) string {
	return fmt.Sprintf(".%d.%d", fi.Size(), fi.ModTime().UnixMilli())
}
func fileVersion(data []byte, fi os.FileInfo) string {
	return fmt.Sprintf("%.16x", sha256.Sum256(data)) + seenFile(fi)
}
func editorBytes(f *os.File, fi os.FileInfo) ([]byte, error) {
	now, e := f.Stat()
	if e != nil {
		return nil, e
	}
	if !os.SameFile(fi, now) || !now.Mode().IsRegular() {
		return nil, invalidArgument("File replaced")
	}
	data, e := io.ReadAll(io.LimitReader(f, shared.MaxEditBytes+1))
	if len(data) > shared.MaxEditBytes {
		return nil, invalidArgument("File too large")
	}
	return data, e
}

// ReadTextFile reads a regular UTF-8 file and tracks its content and metadata.
func (b *Backend) ReadTextFile(path string, opts shared.ReadTextFileOptions) (*shared.TextFile, error) {
	real, fi, e := editorPath(path, opts.Root)
	if e != nil {
		return nil, e
	}
	if fi == nil {
		return nil, notFound("File not found", "")
	}
	if strings.HasSuffix(opts.Unless, seenFile(fi)) {
		return nil, nil
	}
	f, e := os.Open(real)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	data, e := editorBytes(f, fi)
	if e != nil {
		return nil, e
	}
	if !utf8.Valid(data) {
		return nil, invalidArgument("File is not UTF-8 text")
	}
	s := string(data)
	if strings.ContainsRune(s, 0) {
		return nil, invalidArgument("This is not a text file")
	}
	s, bom := strings.CutPrefix(s, "\ufeff")
	return &shared.TextFile{Path: path, Real: real, Text: s, BOM: bom, Size: fi.Size(), Version: fileVersion(data, fi)}, nil
}
func fileConflict(msg string) error {
	return &shared.AdarError{AdarErrorPayload: shared.AdarErrorPayload{Message: msg, Code: shared.CodeConflict}}
}

// SaveTextFile checks the content on the same descriptor that it writes.
func (b *Backend) SaveTextFile(path string, save shared.TextFileSave) (shared.SavedFile, error) {
	var result shared.SavedFile
	if len(save.Text) > shared.MaxEditBytes || !utf8.ValidString(save.Text) || strings.ContainsRune(save.Text, 0) {
		return result, invalidArgument("Invalid text")
	}
	write := func() error {
		real, fi, e := editorPath(path, save.Root)
		if e != nil {
			return e
		}
		flag := os.O_RDWR
		if fi == nil {
			if save.Expected != nil {
				return fileConflict("File is no longer there")
			}
			flag |= os.O_CREATE | os.O_EXCL
		} else if save.Expected == nil {
			return fileConflict("File changed on disk")
		}
		root, e := os.OpenRoot(filepath.Dir(real))
		if e != nil {
			return e
		}
		defer root.Close()
		f, e := root.OpenFile(filepath.Base(real), flag, 0666)
		if e != nil {
			return e
		}
		defer f.Close()
		if fi != nil {
			data, e := editorBytes(f, fi)
			if e != nil {
				return e
			}
			if shared.ContentOf(*save.Expected) != shared.ContentOf(fileVersion(data, fi)) {
				return fileConflict("File changed on disk")
			}
			if e = f.Truncate(0); e != nil {
				return e
			}
		}
		data := []byte(save.Text)
		if _, e = f.WriteAt(data, 0); e != nil {
			return e
		}
		fi, e = f.Stat()
		if e != nil {
			return e
		}
		result = shared.SavedFile{Version: fileVersion(data, fi), Size: fi.Size()}
		return nil
	}
	key := save.Root
	if key == "" {
		key = path
	}
	e := exclusive(key, write)
	return result, e
}

// PathKind classifies an externally opened path.
func (b *Backend) PathKind(path string) (shared.PathKind, error) {
	if !filepath.IsAbs(path) {
		return shared.PathMissing, nil
	}
	fi, e := os.Stat(path)
	if e != nil {
		return shared.PathMissing, nil
	}
	if fi.IsDir() {
		return shared.PathFolder, nil
	}
	if !fi.Mode().IsRegular() {
		return shared.PathMissing, nil
	}
	if shared.IsMarkdownPath(path) {
		return shared.PathMarkdown, nil
	}
	return shared.PathFile, nil
}
