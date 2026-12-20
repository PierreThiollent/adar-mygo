package backend

// Conflicts: the versions of a conflicted file, its resolution, and marking files resolved
// (src/main/git/write/conflicts.ts).

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"unicode/utf8"

	gitrun "github.com/PierreThiollent/adar-mygo/native/internal/git"
	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// readEnv reads with literal pathspecs and without the index refresh git status would take index.lock for.
var readEnv = map[string]string{"GIT_LITERAL_PATHSPECS": "1", "GIT_OPTIONAL_LOCKS": "0"}

// symlinkMode is the index mode of a symbolic link.
const symlinkMode = "120000"

// looksBinary reports whether data looks binary: a NUL byte in its first 8000 bytes, as git decides.
func looksBinary(data []byte) bool {
	return bytes.IndexByte(data[:min(len(data), 8000)], 0) >= 0
}

// notUTF8Text reports whether data is text that would not survive a UTF-8 round trip.
func notUTF8Text(data []byte) bool {
	return data != nil && !looksBinary(data) && !utf8.Valid(data)
}

// gitPathForm is a repository path as ls-files and status print it.
func gitPathForm(p string) string {
	return strings.TrimPrefix(path.Clean(filepath.ToSlash(p)), "./")
}

// safeResolve is rel inside repo, refused when it, or the folders on its way (following their links), leaves
// the repository. The last component may be a link: callers remove it rather than follow it.
func safeResolve(repo, rel string) (string, error) {
	abs := filepath.Join(repo, rel)
	if !filepath.IsLocal(rel) || !IsInside(repo, abs) {
		return "", invalidArgument("Path is outside the repository: " + rel)
	}
	root, err := filepath.EvalSymlinks(repo)
	if err != nil {
		return "", err
	}
	for dir := filepath.Dir(abs); ; {
		if real, err := filepath.EvalSymlinks(dir); err == nil {
			if !IsInside(root, real) {
				return "", invalidArgument("Path escapes the repository through a symbolic link: " + rel)
			}
			break
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return abs, nil
}

// worktreeVersion is a file of the working tree read without following a link: a link's target stands for its
// content. data is nil when there is no file or link there.
type worktreeVersion struct {
	data    []byte
	symlink bool
}

func readWorktree(repo, rel string) worktreeVersion {
	abs, err := safeResolve(repo, rel)
	if err != nil {
		return worktreeVersion{}
	}
	fi, err := os.Lstat(abs)
	switch {
	case err != nil:
		return worktreeVersion{}
	case fi.Mode()&fs.ModeSymlink != 0:
		target, err := os.Readlink(abs)
		if err != nil {
			return worktreeVersion{}
		}
		return worktreeVersion{data: []byte(target), symlink: true}
	case !fi.Mode().IsRegular():
		return worktreeVersion{}
	}
	data, err := readNoFollow(abs)
	if err != nil {
		return worktreeVersion{}
	}
	return worktreeVersion{data: data}
}

// stagesOf are the index stages of a conflicted path (1 base, 2 ours, 3 theirs).
func (b *Backend) stagesOf(repo, rel string) (map[int]UnmergedEntry, error) {
	r, err := b.git(repo, []string{"ls-files", "-u", "-z", "--", rel}, gitrun.RunOptions{Env: readEnv})
	if err != nil {
		return nil, err
	}
	want := gitPathForm(rel)
	out := map[int]UnmergedEntry{}
	for _, e := range ParseUnmergedEntries(r.Stdout) {
		if e.Path == want {
			out[e.Stage] = e
		}
	}
	return out, nil
}

// readStage is the content of an index stage, nil when there is none.
func (b *Backend) readStage(repo string, e UnmergedEntry, ok bool) []byte {
	if !ok {
		return nil
	}
	// Submodule conflicts hold commits, not blobs.
	if e.Mode == "160000" {
		return []byte("Subproject commit " + e.SHA + "\n")
	}
	r, err := b.git(repo, []string{"cat-file", "blob", e.SHA}, gitrun.RunOptions{AllowFailure: true})
	if err != nil || r.Code != 0 {
		return nil
	}
	return []byte(r.Stdout)
}

var (
	nameMu    sync.Mutex
	nameCache = map[string]string{}
	remoteURL = regexp.MustCompile(`^remote\.(.+)\.url (.*)$`)
)

// nameRev is a short name for a commit: a local branch, a remote one or a tag at it, else what name-rev finds
// ("main~2"); "" for none.
func (b *Backend) nameRev(repo, sha string) string {
	key := repo + "\x00" + sha
	nameMu.Lock()
	name, ok := nameCache[key]
	nameMu.Unlock()
	if ok {
		return name
	}
	if r, err := b.git(repo, []string{"for-each-ref", "--points-at=" + sha, "--format=%(refname)", "refs/heads", "refs/remotes", "refs/tags"}, gitrun.RunOptions{AllowFailure: true}); err == nil && r.Code == 0 {
		refs := strings.Fields(r.Stdout)
	found:
		for _, prefix := range []string{"refs/heads/", "refs/remotes/", "refs/tags/"} {
			for _, ref := range refs {
				if strings.HasPrefix(ref, prefix) && !strings.HasSuffix(ref, "/HEAD") {
					name = strings.TrimPrefix(ref, prefix)
					break found
				}
			}
		}
	}
	if name == "" {
		for _, pattern := range []string{"refs/heads/*", "refs/remotes/*"} {
			r, err := b.git(repo, []string{"name-rev", "--name-only", "--no-undefined", "--refs=" + pattern, sha}, gitrun.RunOptions{AllowFailure: true})
			if out := strings.TrimSpace(r.Stdout); err == nil && r.Code == 0 && out != "" && out != "undefined" {
				name = strings.TrimSuffix(strings.TrimPrefix(out, "remotes/"), "^0")
				break
			}
		}
	}
	nameMu.Lock()
	if len(nameCache) > 200 {
		clear(nameCache)
	}
	nameCache[key] = name
	nameMu.Unlock()
	return name
}

// shortSHA is the short sha of rev, "" when it resolves to nothing.
func (b *Backend) shortSHA(repo, rev string) string {
	r, err := b.git(repo, []string{"rev-parse", "--verify", "--quiet", "--short", rev}, gitrun.RunOptions{AllowFailure: true})
	if err != nil || r.Code != 0 {
		return ""
	}
	return strings.TrimSpace(r.Stdout)
}

// remoteForURL is the remote whose URL is url, "" for none.
func (b *Backend) remoteForURL(repo, url string) string {
	r, err := b.git(repo, []string{"config", "--get-regexp", `^remote\..*\.url$`}, gitrun.RunOptions{AllowFailure: true})
	if err != nil {
		return ""
	}
	// fmt-merge-msg drops a trailing ".git" or "/" from the URL.
	norm := func(u string) string {
		u = strings.TrimRight(strings.TrimSpace(u), "/")
		return strings.TrimRight(strings.TrimSuffix(u, ".git"), "/")
	}
	for _, line := range strings.Split(r.Stdout, "\n") {
		if m := remoteURL.FindStringSubmatch(strings.TrimSpace(line)); m != nil && norm(m[2]) == norm(url) {
			return m[1]
		}
	}
	return ""
}

// readGitFile reads a file of the git dir, "" when it is not there.
func (b *Backend) readGitFile(repo, rel string) string {
	dir, err := b.gitDir(repo)
	if err != nil {
		return ""
	}
	data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
	if err != nil {
		return ""
	}
	return string(data)
}

// conflictLabels names the two sides of the conflicts of the operation in progress.
func (b *Backend) conflictLabels(repo string) (ours, theirs string) {
	head := b.currentBranch(repo)
	if head == "" {
		head = b.shortSHA(repo, "HEAD")
	}
	if head == "" {
		head = "HEAD"
	}
	or := func(v, fallback string) string {
		if v == "" {
			return fallback
		}
		return v
	}
	switch b.repoState(repo) {
	case shared.RepoOperationStateMerge:
		msg := b.readGitFile(repo, "MERGE_MSG")
		from, ok := MergeSourceFromMessage(msg)
		// git pull writes "Merge branch 'main' of <url>": shown as <remote>/main.
		if url, isPull := MergeSourceURL(msg); ok && isPull {
			if remote := b.remoteForURL(repo, url); remote != "" {
				from = remote + "/" + from
			}
		}
		if !ok {
			if mergeHead, _, _ := strings.Cut(b.readGitFile(repo, "MERGE_HEAD"), "\n"); strings.TrimSpace(mergeHead) != "" {
				mergeHead = strings.TrimSpace(mergeHead)
				from = or(b.nameRev(repo, mergeHead), mergeHead[:min(7, len(mergeHead))])
			}
		}
		return head, or(from, "Incoming")
	case shared.RepoOperationStateRebase, shared.RepoOperationStateRebaseInteractive:
		onto := strings.TrimSpace(or(b.readGitFile(repo, "rebase-merge/onto"), b.readGitFile(repo, "rebase-apply/onto")))
		ours = "Upstream"
		if onto != "" {
			ours = or(b.nameRev(repo, onto), onto[:min(7, len(onto))]) + " (upstream)"
		}
		theirs = b.describeCommit(repo, "REBASE_HEAD")
		if theirs == "" {
			name := strings.TrimPrefix(strings.TrimSpace(b.readGitFile(repo, "rebase-merge/head-name")), "refs/heads/")
			if name == "" || name == "detached HEAD" {
				name = "Commit being rebased"
			}
			theirs = name
		}
		return ours, theirs
	case shared.RepoOperationStateCherryPick:
		return head, or(b.describeCommit(repo, "CHERRY_PICK_HEAD"), "Cherry-picked commit")
	case shared.RepoOperationStateRevert:
		if s := b.shortSHA(repo, "REVERT_HEAD"); s != "" {
			return head, "revert of " + s
		}
		return head, "Revert"
	}
	return head, "Incoming"
}

// ConflictVersions returns the versions of a conflicted file: base, ours, theirs and the working tree's, with
// the names of the two sides. Binary files, text that is not UTF-8 and symbolic links can only be resolved by
// taking a whole side: their versions are "" (present) or nil (absent).
func (b *Backend) ConflictVersions(repo, p string) (shared.ConflictVersions, error) {
	paths, err := RepoPaths(repo, []string{p})
	if err != nil {
		return shared.ConflictVersions{}, err
	}
	rel := paths[0]
	stages, err := b.stagesOf(repo, rel)
	if err != nil {
		return shared.ConflictVersions{}, err
	}
	if len(stages) == 0 {
		return shared.ConflictVersions{}, notFound(rel+" is not in conflict", "")
	}
	stage := func(n int) []byte { e, ok := stages[n]; return b.readStage(repo, e, ok) }
	base, ours, theirs := stage(1), stage(2), stage(3)
	wt := readWorktree(repo, rel)
	kind, ok := shared.ConflictKind(""), false
	if st, err := b.git(repo, []string{"status", "--porcelain=v2", "-z", "--untracked-files=no", "--", rel}, gitrun.RunOptions{Env: readEnv, AllowFailure: true}); err == nil {
		if xy, found := UnmergedXY(st.Stdout, gitPathForm(rel)); found {
			kind, ok = KindFromXY(xy)
		}
	}
	if !ok {
		present := map[int]bool{}
		for n := range stages {
			present[n] = true
		}
		kind = KindFromStages(present)
	}
	versions := [][]byte{base, ours, theirs, wt.data}
	anyBinary, anyNotUTF8 := false, false
	for _, v := range versions {
		anyBinary = anyBinary || v != nil && looksBinary(v)
		anyNotUTF8 = anyNotUTF8 || notUTF8Text(v)
	}
	nonUTF8 := !anyBinary && anyNotUTF8
	symlink := wt.symlink
	for _, e := range stages {
		symlink = symlink || e.Mode == symlinkMode
	}
	binary := nonUTF8 || symlink || anyBinary
	text := func(v []byte) *string {
		if v == nil {
			return nil
		}
		s := string(v)
		if binary {
			s = ""
		}
		return &s
	}
	oursLabel, theirsLabel := b.conflictLabels(repo)
	return shared.ConflictVersions{
		Path: rel, Kind: kind, Base: text(base), Ours: text(ours), Theirs: text(theirs), Merged: text(wt.data),
		OursLabel: oursLabel, TheirsLabel: theirsLabel, Binary: binary, NonUTF8: nonUTF8, Symlink: symlink,
	}, nil
}

// ResolveConflict resolves a conflicted file: with one side, with edited content (refused when the file changed
// on disk since the editor read it), or by deleting it.
func (b *Backend) ResolveConflict(repo, p string, res shared.ConflictResolution) error {
	paths, err := RepoPaths(repo, []string{p})
	if err != nil {
		return err
	}
	rel := paths[0]
	literal := gitrun.RunOptions{Env: literalPathspecs}
	return exclusive(repo, func() error {
		switch res.Kind {
		case shared.ResolveOurs, shared.ResolveTheirs:
			stages, err := b.stagesOf(repo, rel)
			if err != nil {
				return err
			}
			if len(stages) == 0 {
				return notFound(rel+" is not in conflict", "")
			}
			side := 2
			if res.Kind == shared.ResolveTheirs {
				side = 3
			}
			if _, ok := stages[side]; !ok {
				// That side deleted the file.
				_, err := b.git(repo, []string{"rm", "-q", "-f", "--", rel}, literal)
				return err
			}
			if _, err := b.git(repo, []string{"checkout", "--" + string(res.Kind), "--", rel}, literal); err != nil {
				return err
			}
			_, err = b.git(repo, []string{"add", "--", rel}, literal)
			return err
		case shared.ResolveContent:
			return b.resolveWithContent(repo, rel, res)
		case shared.ResolveDelete:
			_, err := b.git(repo, []string{"rm", "-q", "-f", "--", rel}, literal)
			return err
		}
		return invalidArgument("Invalid conflict resolution: " + string(res.Kind))
	})
}

func (b *Backend) resolveWithContent(repo, rel string, res shared.ConflictResolution) error {
	abs, err := safeResolve(repo, rel)
	if err != nil {
		return err
	}
	stages, err := b.stagesOf(repo, rel)
	if err != nil {
		return err
	}
	for _, e := range stages {
		if e.Mode == symlinkMode {
			return invalidArgument(rel + " is a symbolic link in this conflict: resolve it by choosing one side")
		}
	}
	cur := readWorktree(repo, rel)
	var curText []byte
	if !cur.symlink {
		curText = cur.data
	}
	// Text decoded from bytes that are not UTF-8 carries U+FFFD in their place: writing it back would replace
	// every such byte of the file.
	if strings.ContainsRune(res.Content, utf8.RuneError) {
		sources := [][]byte{curText}
		for _, e := range stages {
			sources = append(sources, b.readStage(repo, e, true))
		}
		for _, s := range sources {
			if notUTF8Text(s) {
				return invalidArgument(rel + " is not UTF-8 text: saving edited text would replace its bytes. Choose a whole side instead.")
			}
		}
	}
	// The editor made the content from what it read: refused when the file was edited elsewhere since.
	if res.Expected != nil || res.ExpectedAbsent {
		same := cur.data == nil
		if res.Expected != nil {
			same = curText != nil && bytes.Equal(curText, []byte(*res.Expected))
		}
		if !same {
			return &shared.AdarError{AdarErrorPayload: shared.AdarErrorPayload{Message: rel + " changed on disk since it was loaded. Reload it before saving the resolution.", Code: shared.CodeConflict}}
		}
	}
	if fi, err := os.Lstat(abs); err == nil {
		switch {
		case fi.IsDir():
			return invalidArgument(rel + " is a directory")
		case fi.Mode()&fs.ModeSymlink != 0:
			// Never write through a link.
			if err := os.Remove(abs); err != nil {
				return err
			}
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return err
	}
	if err := writeNoFollow(abs, []byte(res.Content)); err != nil {
		return err
	}
	_, err = b.git(repo, []string{"add", "--", rel}, gitrun.RunOptions{Env: literalPathspecs})
	return err
}

// MarkResolved stages files as they are, which marks their conflicts resolved.
func (b *Backend) MarkResolved(repo string, paths []string) error {
	list, err := RepoPaths(repo, paths)
	if err != nil || len(list) == 0 {
		return err
	}
	return exclusive(repo, func() error {
		_, err := b.git(repo, []string{"add", "-A", "--pathspec-from-file=-", "--pathspec-file-nul"}, gitrun.RunOptions{Input: []byte(strings.Join(list, "\x00")), Env: literalPathspecs})
		return err
	})
}
