package backend

import (
	gitrun "github.com/PierreThiollent/adar-mygo/native/internal/git"
	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// ListFiles combines the index with untracked and ignored paths.
func (b *Backend) ListFiles(repo string) (shared.FileListing, error) {
	var l shared.FileListing
	if _, e := b.assertRepo(repo); e != nil {
		return l, e
	}
	var lists [][]string
	for _, args := range [][]string{{"--stage"}, {"--deleted"}, {"--others", "--exclude-standard"}, {"--others", "--ignored", "--exclude-standard", "--directory"}, {"--others", "--exclude-standard", "--directory"}} {
		r, e := b.git(repo, append([]string{"ls-files", "-z"}, args...), gitrun.RunOptions{Env: map[string]string{"GIT_OPTIONAL_LOCKS": "0"}})
		if e != nil {
			return l, e
		}
		lists = append(lists, strings.Split(strings.TrimSuffix(r.Stdout, "\x00"), "\x00"))
	}
	skip := map[string]bool{}
	closed := map[string]bool{}
	for _, name := range lists[1] {
		skip[name] = true
	}
	add := func(p string) {
		if p == "" || skip[p] {
			return
		}
		skip[p] = true
		if len(l.Files) >= shared.MaxListedFiles {
			l.Truncated = true
			return
		}
		l.Files = append(l.Files, p)
	}
	nested := func(p string) {
		if !closed[p] {
			closed[p] = true
			l.Repositories = append(l.Repositories, p)
		}
	}
	for _, row := range lists[0] {
		meta, p, ok := strings.Cut(row, "\t")
		if !ok || skip[p] {
			continue
		}
		if strings.HasPrefix(meta, "160000 ") {
			nested(p)
		} else {
			add(p)
		}
	}
	for _, p := range lists[2] {
		if n, ok := strings.CutSuffix(p, "/"); ok {
			nested(n)
		} else {
			add(p)
		}
	}
	parents := map[string]bool{}
	for i, p := range lists[3] {
		if p == "" {
			continue
		}
		if i >= shared.MaxListedIgnored {
			l.Truncated = true
			break
		}
		if n, ok := strings.CutSuffix(p, "/"); ok {
			closed[n] = true
			l.Folders = append(l.Folders, n)
			p = n
		} else {
			l.Ignored = append(l.Ignored, p)
		}
		for j := strings.LastIndexByte(p, '/'); j > 0; j = strings.LastIndexByte(p, '/') {
			p = p[:j]
			parents[p] = true
		}
	}
	l.Repositories = slices.DeleteFunc(l.Repositories, func(n string) bool { return slices.Contains(l.Folders, n) })
	l.Folders = slices.DeleteFunc(l.Folders, func(n string) bool { return parents[n] })
	var q []string
	for _, p := range lists[4] {
		if n, ok := strings.CutSuffix(p, "/"); ok && !closed[n] && !shared.IsGitInternal(n) {
			q = append(q, n)
		}
	}
	for i := 0; i < len(q) && i < shared.MaxListedEmpty*4 && len(l.Empty) < shared.MaxListedEmpty; i++ {
		n := q[i]
		p := filepath.Join(repo, n)
		fi, e := os.Lstat(p)
		if e != nil || !fi.IsDir() {
			continue
		}
		entries, e := os.ReadDir(p)
		if e != nil {
			continue
		}
		if len(entries) == 0 {
			l.Empty = append(l.Empty, n)
		}
		if slices.ContainsFunc(entries, func(d os.DirEntry) bool { return shared.IsGitInternal(d.Name()) }) {
			continue
		}
		for _, d := range entries {
			child := n + "/" + d.Name()
			if d.IsDir() && !closed[child] {
				q = append(q, child)
			}
		}
	}
	return l, nil
}

// ListFolder expands a real directory only, without following links.
func (b *Backend) ListFolder(repo, dir string) ([]shared.FolderEntry, error) {
	if _, e := b.assertRepo(repo); e != nil {
		return nil, e
	}
	if shared.CheckNewPath(dir) != "" {
		return nil, invalidArgument("Invalid folder")
	}
	p := repo
	for _, part := range strings.Split(filepath.ToSlash(dir), "/") {
		p = filepath.Join(p, part)
		fi, e := os.Lstat(p)
		if e != nil {
			return nil, notFound("Folder not found", "")
		}
		if !fi.IsDir() {
			return nil, invalidArgument("Not a folder")
		}
	}
	entries, e := os.ReadDir(p)
	if e != nil {
		return nil, e
	}
	var out []shared.FolderEntry
	for _, d := range entries {
		if shared.IsGitInternal(d.Name()) {
			continue
		}
		k := shared.EntryOther
		switch {
		case d.IsDir():
			k = shared.EntryFolder
		case d.Type().IsRegular():
			k = shared.EntryFile
		case d.Type()&os.ModeSymlink != 0:
			k = shared.EntryLink
		}
		out = append(out, shared.FolderEntry{Name: d.Name(), Kind: k})
		if len(out) >= shared.MaxFolderEntries {
			break
		}
	}
	return out, nil
}
func (b *Backend) createEntry(repo, name string, folder bool) error {
	if _, e := b.assertRepo(repo); e != nil {
		return e
	}
	if msg := shared.CheckNewPath(name); msg != "" {
		return invalidArgument(msg)
	}
	return exclusive(repo, func() error {
		base, e := filepath.EvalSymlinks(repo)
		if e != nil {
			return e
		}
		root, e := os.OpenRoot(base)
		if e != nil {
			return e
		}
		defer root.Close()
		dir := "."
		name = strings.TrimRight(strings.TrimSpace(name), "/")
		if shared.IsGitInternal(name) {
			return invalidArgument("Cannot create Git’s own files")
		}
		parts := strings.Split(name, "/")
		for i, part := range parts {
			p := filepath.Join(dir, part)
			fi, e := root.Lstat(p)
			if e != nil && !os.IsNotExist(e) {
				return e
			}
			if i == len(parts)-1 {
				if fi != nil {
					parent := filepath.Base(dir)
					if dir == "." {
						parent = "the repository’s folder"
					}
					return invalidArgument(part + " is already in " + parent)
				}
				if folder {
					return root.Mkdir(p, 0755)
				}
				f, e := root.OpenFile(p, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0666)
				if e != nil {
					return e
				}
				return f.Close()
			}
			if fi == nil {
				if e := root.Mkdir(p, 0755); e != nil {
					return e
				}
			} else if fi.Mode()&os.ModeSymlink != 0 {
				real, e := filepath.EvalSymlinks(filepath.Join(base, p))
				if e != nil || !IsInside(base, real) || shared.IsGitInternal(real) {
					return invalidArgument(part + " leads out of the repository")
				}
				p, e = filepath.Rel(base, real)
				if e != nil {
					return e
				}
			} else if !fi.IsDir() {
				return invalidArgument(part + " is a file, not a folder")
			}
			dir = p
		}
		return nil
	})
}

// CreateFile creates an empty file without replacing anything.
func (b *Backend) CreateFile(repo, path string) error { return b.createEntry(repo, path, false) }

// CreateFolder creates a directory and any missing ancestors.
func (b *Backend) CreateFolder(repo, path string) error { return b.createEntry(repo, path, true) }
