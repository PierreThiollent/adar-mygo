package backend

import (
	"bufio"
	"io"
	"os"
	"strings"
	"unicode/utf8"

	gitrun "github.com/PierreThiollent/adar-mygo/native/internal/git"
	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// ParseApplyNumstatZ includes both sides of renames, once each, in encounter order.
func ParseApplyNumstatZ(out string) []string {
	paths := []string{}
	seen := map[string]bool{}
	for _, e := range gitrun.ParseNumstatZ(out) {
		for _, p := range []string{e.OldPath, e.Path} {
			if p != "" && !seen[p] {
				paths = append(paths, p)
				seen[p] = true
			}
		}
	}
	return paths
}

// ApplyPatch applies a partial change in the requested direction without normalising CRLF.
func (b *Backend) ApplyPatch(repo, patch string, opts shared.PatchApplyOptions) error {
	if strings.TrimSpace(patch) == "" {
		return invalidArgument("Empty patch")
	}
	if !strings.HasSuffix(patch, "\n") {
		patch += "\n"
	}
	args := []string{"apply"}
	if opts.Cached {
		args = append(args, "--cached")
	}
	if opts.Reverse {
		args = append(args, "--reverse")
	}
	args = append(args, "--whitespace=nowarn", "--recount", "-")
	return b.changeWorktree(repo, func() error {
		input := []byte(patch)
		if strings.Contains(patch, "\uFFFD") {
			if err := b.checkPatchEncoding(repo, input); err != nil {
				return err
			}
		}
		_, err := b.git(repo, args, gitrun.RunOptions{Input: input})
		return err
	})
}

// checkPatchEncoding distinguishes a real replacement character from one introduced
// by decoding legacy text. Forward and reverse numstat can name different paths.
func (b *Backend) checkPatchEncoding(repo string, input []byte) error {
	var paths []string
	for _, reverse := range []bool{false, true} {
		args := []string{"apply", "--numstat", "-z", "--recount"}
		if reverse {
			args = append(args, "--reverse")
		}
		r, err := b.git(repo, append(args, "-"), gitrun.RunOptions{Input: input, AllowFailure: true})
		if err != nil {
			return err
		}
		if r.Truncated {
			return invalidArgument("Too many files to check patch encoding")
		}
		if r.Code != 0 {
			// Let the actual apply diagnose a malformed patch.
			return nil
		}
		paths = append(paths, ParseApplyNumstatZ(r.Stdout)...)
	}
	paths, err := RepoPaths(repo, paths)
	if err != nil {
		return err
	}
	root, err := os.OpenRoot(repo)
	if err != nil {
		return err
	}
	defer root.Close()
	var bad []string
	for _, p := range paths {
		lossy := nonUTF8File(root, p)
		for _, prefix := range []string{":0:", "HEAD:"} {
			if lossy {
				break
			}
			r, err := b.git(repo, []string{"cat-file", "blob", prefix + p}, gitrun.RunOptions{AllowFailure: true})
			if err != nil {
				return err
			}
			lossy = r.Truncated || r.Code == 0 && !utf8.ValidString(r.Stdout)
		}
		if lossy {
			bad = append(bad, p)
		}
	}
	if len(bad) > 0 {
		return invalidArgument("Cannot apply part of " + strings.Join(bad, ", ") + ": the file is not UTF-8 text, so its other bytes would be replaced. Stage, unstage or discard the whole file instead.")
	}
	return nil
}

// nonUTF8File tests regular worktree files only. Missing paths and symlinks are Git's to handle.
func nonUTF8File(root *os.Root, p string) bool {
	info, err := root.Lstat(p)
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	f, err := openRegular(root, p, info, os.O_RDONLY)
	if err != nil {
		return false
	}
	defer f.Close()
	// A genuine U+FFFD consumes three bytes; a decoding failure consumes one.
	reader := bufio.NewReader(f)
	for {
		r, size, err := reader.ReadRune()
		if err != nil {
			return err != io.EOF
		}
		if r == utf8.RuneError && size == 1 {
			return true
		}
	}
}
