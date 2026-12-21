package backend

import (
	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var draftName = regexp.MustCompile("^[0-9a-z]{6,12}-[0-9a-f]{8}[.]txt$")

func (b *Backend) draftFolder(repo string) (string, error) {
	if _, e := b.assertRepo(repo); e != nil {
		return "", e
	}
	data := b.opts.UserDataDir
	folder := DraftsFolder(data, repo)
	if !filepath.IsAbs(data) || IsInside(realFolder(repo), realFolder(data)) {
		return "", invalidArgument("Invalid drafts folder")
	}
	for _, p := range []string{filepath.Dir(folder), folder} {
		if e := os.Mkdir(p, 0700); e != nil && !os.IsExist(e) {
			return "", e
		}
		fi, e := os.Lstat(p)
		if e != nil || !fi.IsDir() {
			return "", invalidArgument("Invalid drafts folder")
		}
	}
	return folder, nil
}

// ListDrafts reads the first few bytes for each title.
func (b *Backend) ListDrafts(repo string) ([]shared.DraftInfo, error) {
	folder, e := b.draftFolder(repo)
	if e != nil {
		return nil, e
	}
	entries, e := os.ReadDir(folder)
	if e != nil {
		return nil, e
	}
	var out []shared.DraftInfo
	for _, d := range entries {
		if !draftName.MatchString(d.Name()) || !d.Type().IsRegular() {
			continue
		}
		p := filepath.Join(folder, d.Name())
		f, e := os.Open(p)
		if e != nil {
			continue
		}
		fi, e := f.Stat()
		if e != nil || !fi.Mode().IsRegular() {
			f.Close()
			continue
		}
		data, e := io.ReadAll(io.LimitReader(f, shared.DraftTitleBytes))
		f.Close()
		if e != nil {
			continue
		}
		out = append(out, shared.DraftInfo{Path: p, Title: shared.DraftTitle(string(data)), Size: fi.Size()})
		if len(out) >= shared.MaxRepoDrafts {
			break
		}
	}
	return out, nil
}

// CreateDraft uses increasing timestamps to preserve creation order.
func (b *Backend) CreateDraft(repo string) (shared.DraftInfo, error) {
	var out shared.DraftInfo
	e := exclusive(repo, func() error {
		folder, e := b.draftFolder(repo)
		if e != nil {
			return e
		}
		list, e := b.ListDrafts(repo)
		if e != nil {
			return e
		}
		if len(list) >= shared.MaxRepoDrafts {
			return invalidArgument("Too many drafts")
		}
		now := time.Now().UnixMilli()
		if len(list) > 0 {
			s, _, _ := strings.Cut(filepath.Base(list[len(list)-1].Path), "-")
			if last, e := strconv.ParseInt(s, 36, 64); e == nil {
				now = max(now, last+1)
			}
		}
		p := filepath.Join(folder, strconv.FormatInt(now, 36)+"-"+randomID()[:8]+".txt")
		f, e := os.OpenFile(p, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if e != nil {
			return e
		}
		out.Path = p
		return f.Close()
	})
	return out, e
}

// DeleteDraft accepts only a regular draft of this repository.
func (b *Backend) DeleteDraft(repo, path string) error {
	folder, e := b.draftFolder(repo)
	if e != nil {
		return e
	}
	if !draftName.MatchString(filepath.Base(path)) || path != filepath.Join(folder, filepath.Base(path)) {
		return invalidArgument("Not a draft")
	}
	fi, e := os.Lstat(path)
	if os.IsNotExist(e) {
		return nil
	}
	if e != nil {
		return e
	}
	if !fi.Mode().IsRegular() {
		return invalidArgument("Not a draft")
	}
	return os.Remove(path)
}
