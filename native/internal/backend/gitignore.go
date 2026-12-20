package backend

import (
	"errors"
	"io"
	"os"
	"strings"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// NormalizeIgnorePattern accepts one nonempty line.
func NormalizeIgnorePattern(p string) (string, bool) {
	p = strings.TrimSpace(p)
	return p, p != "" && !strings.ContainsAny(p, "\r\n\x00")
}

// AppendIgnorePattern keeps existing line endings and skips exact duplicates.
func AppendIgnorePattern(content *string, pattern string) (string, bool) {
	var text string
	if content != nil {
		text = *content
	}
	eol := "\n"
	if strings.Contains(text, "\r\n") {
		eol = "\r\n"
	}
	if text != "" {
		for line := range strings.SplitSeq(text, "\n") {
			if strings.TrimSuffix(line, "\r") == pattern {
				return "", false
			}
		}
		if !strings.HasSuffix(text, "\n") {
			text += eol
		}
	}
	return text + pattern + eol, true
}

// AddToGitignore appends only the new bytes, preserving even non-UTF-8 files.
func (b *Backend) AddToGitignore(repo, pattern string) error {
	p, ok := NormalizeIgnorePattern(pattern)
	if !ok {
		return invalidArgument("Invalid .gitignore pattern")
	}
	return b.changeWorktree(repo, func() error {
		root, err := os.OpenRoot(repo)
		if err != nil {
			return ignoreError("read", err)
		}
		defer root.Close()
		const name = ".gitignore"
		info, err := root.Lstat(name)
		if errors.Is(err, os.ErrNotExist) {
			// Exclusive creation refuses a dangling link or a file installed after Lstat.
			f, err := root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o666)
			if err != nil {
				return ignoreError("write", err)
			}
			return appendIgnoreBytes(f, p+"\n")
		}
		if err != nil {
			return ignoreError("read", err)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return invalidArgument(".gitignore is a symbolic link: Git does not read it, so Adar will not write through it.")
		}
		if !info.Mode().IsRegular() {
			return invalidArgument(".gitignore is not a regular file: Git does not read it, so Adar will not write through it.")
		}
		f, err := openRegular(root, name, info, os.O_RDONLY)
		if err != nil {
			return ignoreError("read", err)
		}
		data, err := io.ReadAll(f)
		f.Close()
		if err != nil {
			return ignoreError("read", err)
		}
		text := string(data)
		next, ok := AppendIgnorePattern(&text, p)
		if !ok {
			return nil
		}
		// Do not open for writing until we know the pattern is missing. Require the same file.
		f, err = openRegular(root, name, info, os.O_WRONLY|os.O_APPEND)
		if err != nil {
			return ignoreError("write", err)
		}
		return appendIgnoreBytes(f, next[len(text):])
	})
}

func appendIgnoreBytes(f *os.File, suffix string) error {
	_, err := f.WriteString(suffix)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return ignoreError("write", err)
	}
	return nil
}

func ignoreError(action string, err error) error {
	if codeOf(err) == shared.CodeInvalidArgument {
		return err
	}
	return &shared.AdarError{AdarErrorPayload: shared.AdarErrorPayload{Code: shared.CodeUnknown, Message: "Could not " + action + " .gitignore: " + err.Error()}}
}
