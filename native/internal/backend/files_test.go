package backend

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// files.test.ts: a repository's files listed, one read for the editor, its text written back, a file or a folder
// made in the repository, and the drafts Adar keeps outside every repository. The refusals outside the desktop app
// have no counterpart: the native app is the desktop app.

func project(t *testing.T) string {
	t.Helper()
	dir := initRepo(t)
	commitFile(t, dir, "README.md", "# Hello\n", "readme")
	commitFile(t, dir, "src/main.ts", "export const a = 1\n", "main")
	commitFile(t, dir, "src/gone.ts", "gone\n", "gone")
	commitFile(t, dir, ".gitignore", ".env\nnode_modules/\n*.log\n", "ignore")
	must(t, os.Remove(filepath.Join(dir, "src/gone.ts")))
	write(t, dir, "src/new.ts", "new\n")
	write(t, dir, ".env", "TOKEN=abc\n")
	write(t, dir, "debug.log", "log\n")
	write(t, dir, "node_modules/pkg/index.js", "module.exports = 1\n")
	write(t, dir, "node_modules/pkg/.git/config", "[core]\n")
	// Another repository inside, which git does not track.
	write(t, dir, "vendor/lib/a.txt", "a\n")
	git(t, filepath.Join(dir, "vendor/lib"), "init", "-q", "--template=", "-b", "main")
	return dir
}

func listing(t *testing.T, b *Backend, dir string) shared.FileListing {
	t.Helper()
	l, err := b.ListFiles(dir)
	must(t, err)
	return l
}

func readText(t *testing.T, b *Backend, path string, opts shared.ReadTextFileOptions) *shared.TextFile {
	t.Helper()
	f, err := b.ReadTextFile(path, opts)
	must(t, err)
	return f
}

func messageOf(t *testing.T, err error, code shared.AdarErrorCode) string {
	t.Helper()
	return expectCode(t, err, code).Message
}

func TestTheFilesOfARepository(t *testing.T) {
	isolateGitConfig(t, true)
	b, _, _ := newBackend(t)

	t.Run("are what git tracks and is there, what it does not know, and what it ignores", func(t *testing.T) {
		l := listing(t, b, project(t))
		if !slices.Equal(sorted(l.Files), []string{".gitignore", "README.md", "src/main.ts", "src/new.ts"}) || !slices.Equal(sorted(l.Ignored), []string{".env", "debug.log"}) ||
			!slices.Equal(l.Folders, []string{"node_modules"}) || !slices.Equal(l.Repositories, []string{"vendor/lib"}) || l.Truncated {
			t.Errorf("got %+v", l)
		}
	})

	t.Run("lists a file in conflict once", func(t *testing.T) {
		dir := initRepo(t)
		commitFile(t, dir, "a.txt", "base\n", "base")
		git(t, dir, "checkout", "-q", "-b", "other")
		commitFile(t, dir, "a.txt", "theirs\n", "theirs")
		git(t, dir, "checkout", "-q", "main")
		commitFile(t, dir, "a.txt", "ours\n", "ours")
		gitConflict(t, dir, "merge", "other")
		if got := listing(t, b, dir).Files; !slices.Equal(got, []string{"a.txt"}) {
			t.Errorf("files %q", got)
		}
	})

	t.Run("is refused for what is not a repository", func(t *testing.T) {
		_, err := b.ListFiles(tempDir(t))
		expectCode(t, err, shared.CodeNotARepo)
	})

	t.Run("lists a folder whose content is all ignored by what it holds, and names alone only the folders git does not look into", func(t *testing.T) {
		dir := project(t)
		// Git calls such a folder ignored too, and then names what is inside it: "gen/" and "gen/schemas/".
		commitFile(t, dir, "desktop/.gitignore", "/gen/schemas\n/out/a/b\n", "more to ignore")
		write(t, dir, "desktop/gen/schemas/acl.json", "{}\n")
		write(t, dir, "desktop/out/a/b/c.txt", "c\n")
		write(t, dir, "logs/today/app.log", "log\n")
		write(t, dir, "tools/node_modules/pkg/index.js", "module.exports = 1\n")
		write(t, dir, "tools/run.sh", "true\n")
		l := listing(t, b, dir)
		if !slices.Equal(sorted(l.Folders), []string{"desktop/gen/schemas", "desktop/out/a/b", "node_modules", "tools/node_modules"}) || !slices.Equal(sorted(l.Ignored), []string{".env", "debug.log", "logs/today/app.log"}) ||
			!slices.Contains(l.Files, "desktop/.gitignore") || !slices.Contains(l.Files, "tools/run.sh") {
			t.Errorf("got %+v", l)
		}
		// Nothing is named inside a folder that is named alone.
		alone := append(slices.Clone(l.Folders), l.Repositories...)
		for _, p := range slices.Concat(l.Files, l.Ignored, l.Folders, l.Repositories, l.Empty) {
			for _, f := range alone {
				if strings.HasPrefix(p, f+"/") {
					t.Errorf("%s is named inside %s", p, f)
				}
			}
		}
	})

	t.Run("reads an ignored folder only when asked, by name and without Git's own files", func(t *testing.T) {
		dir := project(t)
		if got, err := b.ListFolder(dir, "node_modules"); err != nil || !slices.Equal(got, []shared.FolderEntry{{Name: "pkg", Kind: "folder"}}) {
			t.Errorf("node_modules %+v, %v", got, err)
		}
		if got, err := b.ListFolder(dir, "node_modules/pkg"); err != nil || len(got) != 1 || got[0].Name != "index.js" {
			t.Errorf("pkg %+v, %v", got, err)
		}
		for _, p := range []string{"../outside", ".git", "node_modules/pkg/.git", "README.md"} {
			_, err := b.ListFolder(dir, p)
			expectCode(t, err, shared.CodeInvalidArgument)
		}
		_, err := b.ListFolder(dir, "nowhere")
		expectCode(t, err, shared.CodeNotFound)
	})

	t.Run("does not look into a folder that is a link", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("symbolic links")
		}
		dir := project(t)
		outside := tempDir(t)
		write(t, outside, "secret.txt", "secret\n")
		must(t, os.Symlink(outside, filepath.Join(dir, "link")))
		_, err := b.ListFolder(dir, "link")
		expectCode(t, err, shared.CodeInvalidArgument)
	})
}

func TestAFileToEdit(t *testing.T) {
	isolateGitConfig(t, true)
	b, _, _ := newBackend(t)
	windows := runtime.GOOS == "windows"

	t.Run("is read as text with its version, and not again while it is the same", func(t *testing.T) {
		dir := project(t)
		file := filepath.Join(dir, "src/main.ts")
		text := readText(t, b, file, shared.ReadTextFileOptions{Root: dir})
		if text == nil || text.Path != file || text.Real != file || text.Text != "export const a = 1\n" || text.Size != 19 || text.BOM {
			t.Fatalf("got %+v", text)
		}
		if again := readText(t, b, file, shared.ReadTextFileOptions{Root: dir, Unless: text.Version}); again != nil {
			t.Errorf("unchanged %+v", again)
		}
		// Another size: read again, with another version.
		os.WriteFile(file, []byte("export const a = 22\n"), 0o644)
		again := readText(t, b, file, shared.ReadTextFileOptions{Root: dir, Unless: text.Version})
		if again == nil || again.Text != "export const a = 22\n" || shared.ContentOf(again.Version) == shared.ContentOf(text.Version) {
			t.Errorf("changed %+v", again)
		}
	})

	t.Run("names the same content the same whenever it is read", func(t *testing.T) {
		dir := project(t)
		file := filepath.Join(dir, "README.md")
		first := readText(t, b, file, shared.ReadTextFileOptions{})
		old := time.Date(2020, 2, 1, 0, 0, 0, 0, time.Local)
		os.Chtimes(file, old, old)
		second := readText(t, b, file, shared.ReadTextFileOptions{Unless: first.Version})
		if second == nil || second.Version == first.Version || shared.ContentOf(second.Version) != shared.ContentOf(first.Version) {
			t.Errorf("second %+v", second)
		}
	})

	t.Run("keeps a byte order mark apart from the text", func(t *testing.T) {
		dir := project(t)
		write(t, dir, "bom.txt", "\xef\xbb\xbfhello\n")
		if f := readText(t, b, filepath.Join(dir, "bom.txt"), shared.ReadTextFileOptions{}); f == nil || f.Text != "hello\n" || !f.BOM {
			t.Errorf("got %+v", f)
		}
	})

	t.Run("may be anywhere when no repository is given, and must be inside the one that is", func(t *testing.T) {
		dir := project(t)
		outside := tempDir(t)
		write(t, outside, "notes.txt", "notes\n")
		if f := readText(t, b, filepath.Join(outside, "notes.txt"), shared.ReadTextFileOptions{}); f == nil || f.Text != "notes\n" {
			t.Errorf("anywhere %+v", f)
		}
		for _, p := range []string{filepath.Join(outside, "notes.txt"), filepath.Join(dir, "..", filepath.Base(outside), "notes.txt"), dir} {
			_, err := b.ReadTextFile(p, shared.ReadTextFileOptions{Root: dir})
			expectCode(t, err, shared.CodeInvalidArgument)
		}
	})

	t.Run("is refused when it is not text Adar can write back", func(t *testing.T) {
		dir := project(t)
		os.WriteFile(filepath.Join(dir, "image.bin"), []byte{1, 2, 0, 3}, 0o644)
		os.WriteFile(filepath.Join(dir, "latin1.txt"), []byte{0x63, 0x61, 0x66, 0xe9, 0x0a}, 0o644)
		f, _ := os.Create(filepath.Join(dir, "huge.txt"))
		f.Truncate(shared.MaxEditBytes + 1)
		f.Close()
		for p, want := range map[string]string{"image.bin": "not a text file", "latin1.txt": "not UTF-8", "huge.txt": "too large", "src": "is a folder"} {
			_, err := b.ReadTextFile(filepath.Join(dir, p), shared.ReadTextFileOptions{})
			if m := messageOf(t, err, shared.CodeInvalidArgument); !strings.Contains(m, want) {
				t.Errorf("%s: %q", p, m)
			}
		}
		for _, p := range []string{"nowhere.txt", "no/such/folder.txt"} {
			_, err := b.ReadTextFile(filepath.Join(dir, p), shared.ReadTextFileOptions{})
			expectCode(t, err, shared.CodeNotFound)
		}
		for _, p := range []string{"relative.txt", filepath.Join(dir, "a\x00b")} {
			_, err := b.ReadTextFile(p, shared.ReadTextFileOptions{})
			expectCode(t, err, shared.CodeInvalidArgument)
		}
	})

	t.Run("is never one of Git's own files", func(t *testing.T) {
		dir := project(t)
		for _, p := range []string{".git/config", ".git/hooks/pre-commit", ".GIT/config", "node_modules/pkg/.git/config"} {
			_, err := b.ReadTextFile(filepath.Join(dir, p), shared.ReadTextFileOptions{})
			if m := messageOf(t, err, shared.CodeInvalidArgument); !strings.Contains(m, "Git's own files") {
				t.Errorf("%s: %q", p, m)
			}
			_, err = b.SaveTextFile(filepath.Join(dir, p), shared.TextFileSave{Text: "#!/bin/sh\n"})
			expectCode(t, err, shared.CodeInvalidArgument)
		}
		if exists(dir, ".git/hooks/pre-commit") {
			t.Error("a hook was written")
		}
		// A file that only looks like them is a file like any other.
		write(t, dir, ".gitignore", "x\n")
		if f := readText(t, b, filepath.Join(dir, ".gitignore"), shared.ReadTextFileOptions{}); f == nil || f.Text != "x\n" {
			t.Errorf(".gitignore %+v", f)
		}
	})

	t.Run("is never read or written through a link, which names where it leads", func(t *testing.T) {
		if windows {
			t.Skip("symbolic links")
		}
		dir := project(t)
		outside := tempDir(t)
		write(t, outside, "secret.txt", "secret\n")
		must(t, os.Symlink(filepath.Join(outside, "secret.txt"), filepath.Join(dir, "trap.txt")))
		must(t, os.Symlink(filepath.Join(dir, "README.md"), filepath.Join(dir, "inside.md")))
		for _, name := range []string{"trap.txt", "inside.md"} {
			_, err := b.ReadTextFile(filepath.Join(dir, name), shared.ReadTextFileOptions{})
			if m := messageOf(t, err, shared.CodeInvalidArgument); !strings.Contains(m, "is a link to ") {
				t.Errorf("%s: %q", name, m)
			}
			_, err = b.SaveTextFile(filepath.Join(dir, name), shared.TextFileSave{Text: "x\n"})
			expectCode(t, err, shared.CodeInvalidArgument)
		}
		if read(t, outside, "secret.txt") != "secret\n" || read(t, dir, "README.md") != "# Hello\n" {
			t.Error("written through a link")
		}
	})

	t.Run("follows the links among its folders, but not out of its repository", func(t *testing.T) {
		if windows {
			t.Skip("symbolic links")
		}
		dir := project(t)
		outside := tempDir(t)
		write(t, outside, "notes.txt", "notes\n")
		// A folder of the repository that is a link to one outside it.
		must(t, os.Symlink(outside, filepath.Join(dir, "elsewhere")))
		viaLink := filepath.Join(dir, "elsewhere", "notes.txt")
		_, err := b.ReadTextFile(viaLink, shared.ReadTextFileOptions{Root: dir})
		expectCode(t, err, shared.CodeInvalidArgument)
		_, err = b.SaveTextFile(viaLink, shared.TextFileSave{Text: "x\n", Root: dir})
		expectCode(t, err, shared.CodeInvalidArgument)
		// Asked for by its own path, with no repository: the real file is what is edited.
		if f := readText(t, b, viaLink, shared.ReadTextFileOptions{}); f == nil || f.Path != viaLink || f.Real != filepath.Join(outside, "notes.txt") || f.Text != "notes\n" {
			t.Errorf("via link %+v", f)
		}
		// A repository reached through a link is still that repository.
		parent := tempDir(t)
		must(t, os.Symlink(dir, filepath.Join(parent, "repo")))
		through := filepath.Join(parent, "repo")
		if f := readText(t, b, filepath.Join(through, "README.md"), shared.ReadTextFileOptions{Root: through}); f == nil || f.Real != filepath.Join(dir, "README.md") {
			t.Errorf("through %+v", f)
		}
	})
}

func TestSavingAFile(t *testing.T) {
	isolateGitConfig(t, true)
	b, _, _ := newBackend(t)
	save := func(t *testing.T, path, text string, expected *string, root string) shared.SavedFile {
		t.Helper()
		s, err := b.SaveTextFile(path, shared.TextFileSave{Text: text, Expected: expected, Root: root})
		must(t, err)
		return s
	}

	t.Run("writes the text in place and gives the new version", func(t *testing.T) {
		dir := project(t)
		file := filepath.Join(dir, "src/main.ts")
		if runtime.GOOS != "windows" {
			os.Chmod(file, 0o755)
		}
		opened := readText(t, b, file, shared.ReadTextFileOptions{Root: dir})
		saved := save(t, file, "export const a = 2\r\n", &opened.Version, dir)
		if read(t, dir, "src/main.ts") != "export const a = 2\r\n" || saved.Size != 20 || saved.Version != readText(t, b, file, shared.ReadTextFileOptions{}).Version {
			t.Errorf("saved %+v", saved)
		}
		if runtime.GOOS != "windows" {
			if fi, _ := os.Stat(file); fi.Mode()&0o777 != 0o755 {
				t.Errorf("mode %v", fi.Mode())
			}
		}
		// The next save starts from what the last one wrote.
		save(t, file, "export const a = 3\n", &saved.Version, dir)
		if read(t, dir, "src/main.ts") != "export const a = 3\n" {
			t.Error("second save")
		}
	})

	t.Run("writes a byte order mark only when the text starts with one", func(t *testing.T) {
		dir := project(t)
		file := filepath.Join(dir, "bom.txt")
		write(t, dir, "bom.txt", "\xef\xbb\xbfhello\n")
		opened := readText(t, b, file, shared.ReadTextFileOptions{})
		save(t, file, "\xef\xbb\xbfbye\n", &opened.Version, "")
		if got := read(t, dir, "bom.txt"); !strings.HasPrefix(got, "\xef\xbb\xbfb") {
			t.Errorf("got %q", got)
		}
	})

	t.Run("is refused when the file changed since it was opened, until the version that is there is named", func(t *testing.T) {
		dir := project(t)
		file := filepath.Join(dir, "README.md")
		opened := readText(t, b, file, shared.ReadTextFileOptions{Root: dir})
		os.WriteFile(file, []byte("# Written by an agent\n"), 0o644)
		_, err := b.SaveTextFile(file, shared.TextFileSave{Text: "# Mine\n", Expected: &opened.Version, Root: dir})
		if m := messageOf(t, err, shared.CodeConflict); !strings.Contains(m, "changed on disk") || read(t, dir, "README.md") != "# Written by an agent\n" {
			t.Errorf("message %q", m)
		}
		// The user was told and keeps their text: the editor names what is there now.
		now := readText(t, b, file, shared.ReadTextFileOptions{Root: dir})
		save(t, file, "# Mine\n", &now.Version, dir)
		if read(t, dir, "README.md") != "# Mine\n" {
			t.Error("not saved")
		}
	})

	t.Run("does not mind a file that was only touched", func(t *testing.T) {
		dir := project(t)
		file := filepath.Join(dir, "README.md")
		opened := readText(t, b, file, shared.ReadTextFileOptions{})
		old := time.Date(2021, 2, 1, 0, 0, 0, 0, time.Local)
		os.Chtimes(file, old, old)
		save(t, file, "# Hi\n", &opened.Version, "")
		if read(t, dir, "README.md") != "# Hi\n" {
			t.Error("not saved")
		}
	})

	t.Run("is refused when the file is gone, and puts it back when no file is expected", func(t *testing.T) {
		dir := project(t)
		file := filepath.Join(dir, "README.md")
		opened := readText(t, b, file, shared.ReadTextFileOptions{})
		must(t, os.Remove(file))
		_, err := b.SaveTextFile(file, shared.TextFileSave{Text: "# Mine\n", Expected: &opened.Version})
		if m := messageOf(t, err, shared.CodeConflict); !strings.Contains(m, "no longer there") || exists(dir, "README.md") {
			t.Errorf("message %q", m)
		}
		// Kept all the same: there is no file to name, and none must be there.
		save(t, file, "# Mine\n", nil, "")
		if read(t, dir, "README.md") != "# Mine\n" {
			t.Error("not put back")
		}
		// With no file expected, one that appeared meanwhile is not written over.
		_, err = b.SaveTextFile(file, shared.TextFileSave{Text: "# Other\n"})
		expectCode(t, err, shared.CodeConflict)
	})

	t.Run("refuses what is not a save, and text that is no text", func(t *testing.T) {
		dir := project(t)
		file := filepath.Join(dir, "README.md")
		opened := readText(t, b, file, shared.ReadTextFileOptions{})
		// The TS test also refuses a save of null, text 1 and expected 3: Go's types rule those out.
		_, err := b.SaveTextFile(file, shared.TextFileSave{Text: "a\x00b", Expected: &opened.Version})
		expectCode(t, err, shared.CodeInvalidArgument)
		_, err = b.SaveTextFile(filepath.Join(dir, "src"), shared.TextFileSave{Text: "x"})
		expectCode(t, err, shared.CodeInvalidArgument)
		if read(t, dir, "README.md") != "# Hello\n" {
			t.Error("written")
		}
	})

	t.Run("waits for what Adar is doing in the repository", func(t *testing.T) {
		dir := project(t)
		file := filepath.Join(dir, "README.md")
		opened := readText(t, b, file, shared.ReadTextFileOptions{Root: dir})
		var mu sync.Mutex
		var order []string
		add := func(s string) { mu.Lock(); order = append(order, s); mu.Unlock() }
		release := make(chan struct{})
		started := make(chan struct{})
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			b.exclusive(dir, func() error { close(started); <-release; add("checkout"); return nil })
		}()
		<-started
		go func() {
			defer wg.Done()
			b.SaveTextFile(file, shared.TextFileSave{Text: "# Mine\n", Expected: &opened.Version, Root: dir})
			add("save")
		}()
		time.Sleep(30 * time.Millisecond)
		mu.Lock()
		early := len(order)
		mu.Unlock()
		if early != 0 {
			t.Errorf("saved while busy: %q", order)
		}
		close(release)
		wg.Wait()
		if !slices.Equal(order, []string{"checkout", "save"}) {
			t.Errorf("order %q", order)
		}
	})
}

func TestAFolderWithNothingInIt(t *testing.T) {
	isolateGitConfig(t, true)
	b, _, _ := newBackend(t)

	t.Run("is listed apart, however deep, without what git ignores or another repository holds", func(t *testing.T) {
		dir := project(t)
		for _, d := range []string{"src/hollow", "new/deeper/still", "mixed/sub", "node_modules/pkg/void", "vendor/lib/void"} {
			must(t, os.MkdirAll(filepath.Join(dir, d), 0o755))
		}
		write(t, dir, "mixed/u.txt", "u\n")
		write(t, dir, "onlylogs/y.log", "ignored\n")
		l := listing(t, b, dir)
		if !slices.Equal(sorted(l.Empty), []string{"mixed/sub", "new/deeper/still", "src/hollow"}) || !slices.Contains(l.Files, "mixed/u.txt") || !slices.Equal(l.Repositories, []string{"vendor/lib"}) {
			t.Errorf("got %+v", l)
		}
	})

	t.Run("is not looked for in a folder git ignores, wherever that folder is", func(t *testing.T) {
		dir := project(t)
		// A folder git does not track, with an ignored one in it: only the first is looked into.
		write(t, dir, "tools/run.sh", "true\n")
		write(t, dir, "tools/node_modules/pkg/index.js", "module.exports = 1\n")
		must(t, os.MkdirAll(filepath.Join(dir, "tools/node_modules/pkg/void"), 0o755))
		must(t, os.MkdirAll(filepath.Join(dir, "tools/hollow"), 0o755))
		// The same with another repository in it.
		write(t, dir, "tools/clone/a.txt", "a\n")
		git(t, filepath.Join(dir, "tools/clone"), "init", "-q", "--template=", "-b", "main")
		must(t, os.MkdirAll(filepath.Join(dir, "tools/clone/void"), 0o755))
		l := listing(t, b, dir)
		if !slices.Equal(l.Empty, []string{"tools/hollow"}) || !slices.Equal(sorted(l.Folders), []string{"node_modules", "tools/node_modules"}) || !slices.Equal(sorted(l.Repositories), []string{"tools/clone", "vendor/lib"}) {
			t.Errorf("got %+v", l)
		}
	})

	t.Run("is none of them in a repository that has none", func(t *testing.T) {
		if e := listing(t, b, project(t)).Empty; len(e) != 0 {
			t.Errorf("empty %q", e)
		}
	})
}

func TestMakingAFileOrAFolder(t *testing.T) {
	isolateGitConfig(t, true)
	b, _, _ := newBackend(t)

	t.Run("makes an empty file, with the folders on the way, and never replaces anything", func(t *testing.T) {
		dir := project(t)
		must(t, b.CreateFile(dir, "src/lib/format.ts"))
		if read(t, dir, "src/lib/format.ts") != "" {
			t.Error("not empty")
		}
		must(t, b.CreateFile(dir, "  notes/todo.md "))
		if fi, err := os.Stat(filepath.Join(dir, "notes/todo.md")); err != nil || !fi.Mode().IsRegular() {
			t.Error("notes/todo.md")
		}
		if l := listing(t, b, dir); !slices.Contains(l.Files, "src/lib/format.ts") || !slices.Contains(l.Files, "notes/todo.md") {
			t.Errorf("files %q", l.Files)
		}
		for name, want := range map[string]string{
			"README.md":       "README.md is already in the repository’s folder",
			"src/main.ts":     "main.ts is already in src",
			"src":             "src is already in the repository’s folder",
			"README.md/x.txt": "README.md is a file, not a folder",
		} {
			if m := messageOf(t, b.CreateFile(dir, name), shared.CodeInvalidArgument); m != want {
				t.Errorf("%s: %q", name, m)
			}
		}
		if read(t, dir, "README.md") != "# Hello\n" || read(t, dir, "src/main.ts") != "export const a = 1\n" {
			t.Error("replaced")
		}
	})

	t.Run("makes a folder, which is listed while it is empty", func(t *testing.T) {
		dir := project(t)
		must(t, b.CreateFolder(dir, "src/money/eur/"))
		if fi, err := os.Stat(filepath.Join(dir, "src/money/eur")); err != nil || !fi.IsDir() {
			t.Fatal("not made")
		}
		if e := listing(t, b, dir).Empty; !slices.Equal(e, []string{"src/money/eur"}) {
			t.Errorf("empty %q", e)
		}
		if m := messageOf(t, b.CreateFolder(dir, "src/money"), shared.CodeInvalidArgument); m != "money is already in src" {
			t.Errorf("message %q", m)
		}
		expectCode(t, b.CreateFolder(dir, "README.md"), shared.CodeInvalidArgument)
		must(t, b.CreateFile(dir, "src/money/eur/rates.ts"))
		if e := listing(t, b, dir).Empty; len(e) != 0 {
			t.Errorf("empty %q", e)
		}
	})

	t.Run("refuses what is no name, Git's own files and what is outside the repository", func(t *testing.T) {
		dir := project(t)
		// The TS test also refuses 42, null and undefined: Go's types rule those out.
		for _, name := range []string{"", "   ", "../x", "a/../../x", "/etc/x", `C:\x`, `a\b`, "a//b", "x/./y", "a\nb", ".git/hooks/pre-commit", "sub/.git/config", ".GIT/x"} {
			expectCode(t, b.CreateFile(dir, name), shared.CodeInvalidArgument)
			expectCode(t, b.CreateFolder(dir, name), shared.CodeInvalidArgument)
		}
		// Nothing was made beside the repository (where ../x would be), nor in it.
		if exists(filepath.Dir(dir), "x") || exists(dir, "x") || exists(dir, "a") || exists(dir, ".git/hooks/pre-commit") || exists(dir, "sub") {
			t.Error("something was made")
		}
		expectCode(t, b.CreateFile(tempDir(t), "a.txt"), shared.CodeNotARepo)
		expectCode(t, b.CreateFolder("relative", "a"), shared.CodeNotARepo)
	})

	t.Run("does not go out of the repository through a link, and goes through one that stays inside", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("symbolic links")
		}
		dir := project(t)
		outside := tempDir(t)
		must(t, os.Symlink(outside, filepath.Join(dir, "out")))
		must(t, os.Symlink(filepath.Join(dir, "src"), filepath.Join(dir, "inside")))
		if m := messageOf(t, b.CreateFile(dir, "out/x.txt"), shared.CodeInvalidArgument); !strings.Contains(m, "leads out of the repository") {
			t.Errorf("message %q", m)
		}
		expectCode(t, b.CreateFolder(dir, "out/sub/deeper"), shared.CodeInvalidArgument)
		if entries, _ := os.ReadDir(outside); len(entries) != 0 {
			t.Error("written outside")
		}
		must(t, b.CreateFile(dir, "inside/through.ts"))
		if !exists(dir, "src/through.ts") {
			t.Error("not made through the link")
		}
		// A link where the file would be is something that is there: nothing is written through it.
		must(t, os.Symlink(filepath.Join(outside, "target.txt"), filepath.Join(dir, "dangling")))
		if m := messageOf(t, b.CreateFile(dir, "dangling"), shared.CodeInvalidArgument); !strings.Contains(m, "already in") {
			t.Errorf("message %q", m)
		}
		if entries, _ := os.ReadDir(outside); len(entries) != 0 {
			t.Error("written outside")
		}
	})

	t.Run("waits for what Adar is doing in the repository", func(t *testing.T) {
		dir := project(t)
		release := make(chan struct{})
		started := make(chan struct{})
		done := make(chan struct{})
		go b.exclusive(dir, func() error { close(started); <-release; return nil })
		<-started
		go func() { b.CreateFile(dir, "later.txt"); close(done) }()
		time.Sleep(30 * time.Millisecond)
		if exists(dir, "later.txt") {
			t.Error("made while busy")
		}
		close(release)
		<-done
		if !exists(dir, "later.txt") {
			t.Error("not made")
		}
	})
}

func TestDrafts(t *testing.T) {
	isolateGitConfig(t, true)
	b, _, userData := newBackend(t)

	t.Run("are kept in a folder of Adar's own, never in the repository, oldest first and named by their first line", func(t *testing.T) {
		dir := project(t)
		before := git(t, dir, "status", "--porcelain")
		if l, err := b.ListDrafts(dir); err != nil || len(l) != 0 {
			t.Errorf("none %+v, %v", l, err)
		}
		a, err := b.CreateDraft(dir)
		must(t, err)
		bb, err := b.CreateDraft(dir)
		must(t, err)
		if a.Title != "" || a.Size != 0 || filepath.Dir(a.Path) != DraftsFolder(userData, dir) {
			t.Errorf("a %+v", a)
		}
		if rel, _ := filepath.Rel(dir, a.Path); !strings.HasPrefix(rel, "..") {
			t.Error("inside the repository")
		}
		// Read and written as any file is, by its path.
		opened := readText(t, b, a.Path, shared.ReadTextFileOptions{})
		if opened == nil || opened.Text != "" {
			t.Fatalf("opened %+v", opened)
		}
		if _, err := b.SaveTextFile(a.Path, shared.TextFileSave{Text: "\n\n  Check the rate rounding  \n- with Ane\n", Expected: &opened.Version}); err != nil {
			t.Fatal(err)
		}
		list, err := b.ListDrafts(dir)
		must(t, err)
		var paths []string
		for _, d := range list {
			paths = append(paths, d.Path)
		}
		if !slices.Equal(paths, []string{a.Path, bb.Path}) || list[0].Title != "Check the rate rounding" || list[0].Size != 41 || list[1].Title != "" {
			t.Errorf("list %+v", list)
		}
		// Git never hears of them, and another repository has its own.
		if git(t, dir, "status", "--porcelain") != before {
			t.Error("git sees them")
		}
		if l, _ := b.ListDrafts(project(t)); len(l) != 0 {
			t.Errorf("other %+v", l)
		}
	})

	t.Run("have a folder named after the repository's path, whatever it is called", func(t *testing.T) {
		one := DraftsFolder("/data", "/home/me/Projects/My Repo!")
		if filepath.Dir(one) != filepath.Join("/data", "drafts") || !regexp.MustCompile(`^My-Repo--[0-9a-f]{16}$`).MatchString(filepath.Base(one)) {
			t.Errorf("one %s", one)
		}
		if DraftsFolder("/data", "/home/me/Projects/My Repo!/") != one || DraftsFolder("/data", "/home/other/My Repo!") == one {
			t.Error("same path, same folder; another, another")
		}
		if b := filepath.Base(DraftsFolder("/data", "/home/me/..git")); !regexp.MustCompile(`^git-[0-9a-f]{16}$`).MatchString(b) {
			t.Errorf("..git %s", b)
		}
		if b := filepath.Base(DraftsFolder("/data", "/")); !regexp.MustCompile(`^repository-[0-9a-f]{16}$`).MatchString(b) {
			t.Errorf("/ %s", b)
		}
	})

	t.Run("are deleted one at a time, and nothing else is", func(t *testing.T) {
		dir := project(t)
		other := project(t)
		a, err := b.CreateDraft(dir)
		must(t, err)
		folder := filepath.Dir(a.Path)
		must(t, os.WriteFile(filepath.Join(folder, "notes.txt"), []byte("not a draft\n"), 0o644))
		for _, p := range []string{filepath.Join(dir, "README.md"), filepath.Join(folder, "notes.txt"), filepath.Join(folder, "..", filepath.Base(a.Path)), filepath.Base(a.Path)} {
			expectCode(t, b.DeleteDraft(dir, p), shared.CodeInvalidArgument)
		}
		// A draft of this repository is not one of another.
		expectCode(t, b.DeleteDraft(other, a.Path), shared.CodeInvalidArgument)
		if l, _ := b.ListDrafts(dir); len(l) != 1 || read(t, dir, "README.md") != "# Hello\n" || !exists(folder, "notes.txt") {
			t.Error("something else was deleted")
		}
		must(t, b.DeleteDraft(dir, a.Path))
		if l, _ := b.ListDrafts(dir); len(l) != 0 {
			t.Errorf("left %+v", l)
		}
		// Gone already: nothing to do.
		must(t, b.DeleteDraft(dir, a.Path))
	})

	t.Run("are plain files: a link put among them is neither listed nor followed", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("symbolic links")
		}
		dir := project(t)
		a, err := b.CreateDraft(dir)
		must(t, err)
		secret := filepath.Join(tempDir(t), "secret.txt")
		must(t, os.WriteFile(secret, []byte("TOKEN=abc\n"), 0o644))
		link := filepath.Join(filepath.Dir(a.Path), "zzzzzzzz-00000000.txt")
		must(t, os.Symlink(secret, link))
		l, _ := b.ListDrafts(dir)
		if len(l) != 1 || l[0].Path != a.Path {
			t.Errorf("list %+v", l)
		}
		expectCode(t, b.DeleteDraft(dir, link), shared.CodeInvalidArgument)
		if got, _ := os.ReadFile(secret); string(got) != "TOKEN=abc\n" {
			t.Error("followed")
		}
	})

	t.Run("asks where a draft is saved with the system's dialog", func(t *testing.T) {
		dir := project(t)
		var asked []string
		app := New(Options{UserDataDir: tempDir(t), Platform: savingPlatform{asked: &asked, answer: "/chosen/place.txt"}, Emit: func(shared.AdarEvent) {}})
		defer app.Close()
		for _, def := range []string{filepath.Join(dir, "untitled.txt"), "not/a/full/path"} {
			if got, err := app.PickSaveFile(shared.PickFileOptions{DefaultPath: def}); err != nil || got != "/chosen/place.txt" {
				t.Errorf("%s: %q, %v", def, got, err)
			}
		}
		if !slices.Equal(asked, []string{filepath.Join(dir, "untitled.txt"), ""}) {
			t.Errorf("asked %q", asked)
		}
		// No dialog to ask in: nothing is chosen.
		if got, err := b.PickSaveFile(shared.PickFileOptions{}); err != nil || got != "" {
			t.Errorf("no dialog: %q, %v", got, err)
		}
	})
}

type savingPlatform struct {
	fakePlatform
	asked  *[]string
	answer string
}

func (p savingPlatform) PickSaveFile(def string) (string, error) {
	*p.asked = append(*p.asked, def)
	return p.answer, nil
}

func TestWhatAPathGivenToAdarIs(t *testing.T) {
	isolateGitConfig(t, true)
	b, _, _ := newBackend(t)

	t.Run("is a folder, a Markdown document, another file or nothing", func(t *testing.T) {
		dir := project(t)
		for p, want := range map[string]shared.PathKind{
			dir:                               "folder",
			filepath.Join(dir, "README.md"):   "markdown",
			filepath.Join(dir, "src/main.ts"): "file",
			filepath.Join(dir, "nowhere"):     "missing",
			"relative":                        "missing",
			"":                                "missing",
		} {
			if got, err := b.PathKind(p); err != nil || got != want {
				t.Errorf("%s: %s, %v", p, got, err)
			}
		}
	})
	_ = sort.Strings
}
