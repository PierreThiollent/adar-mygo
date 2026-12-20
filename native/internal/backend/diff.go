package backend

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	gitrun "github.com/PierreThiollent/adar-mygo/native/internal/git"
	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

const (
	maxDiffBytes  = 5 << 20
	maxDiffLines  = 20_000
	maxDiffBuffer = 64 << 20
)

// CompareFiles gets paths, rename sources and counts in a single Git walk.
func (b *Backend) CompareFiles(repo, from, to string) ([]shared.FileChange, error) {
	if _, err := b.assertRepo(repo); err != nil {
		return nil, err
	}
	from, err := validateRev(from, "revision")
	if err != nil {
		return nil, err
	}
	to, err = validateRev(to, "revision")
	if err != nil {
		return nil, err
	}
	r, err := b.git(repo, []string{"diff", "--raw", "--numstat", "--no-ext-diff", "--no-textconv", "-M", "-z", from, to, "--"}, gitrun.RunOptions{})
	if err != nil {
		return nil, err
	}
	return gitrun.ParseRawNumstatZ(r.Stdout), nil
}

// diffRequest keeps path filtering and rendering options identical across retries.
type diffRequest struct {
	repo, path, oldPath string
	flags               []string
}

// Diff reads one file, comparing commits with their first parent and stashes with their base.
func (b *Backend) Diff(repo string, target shared.DiffTarget, opts shared.DiffOptions) (shared.FileDiff, error) {
	if _, err := b.assertRepo(repo); err != nil {
		return shared.FileDiff{}, err
	}
	p, err := validateRelPath(target.Path, "path")
	if err != nil {
		return shared.FileDiff{}, err
	}
	context := 3
	if opts.Context != nil {
		context = max(0, min(*opts.Context, 1_000_000))
	}
	q := diffRequest{repo: repo, path: p, flags: []string{"--no-color", "--no-ext-diff", "--no-textconv", "--src-prefix=a/", "--dst-prefix=b/", "-M", "-U" + strconv.Itoa(context)}}
	if opts.IgnoreWhitespace {
		q.flags = append(q.flags, "-w")
	}
	if target.OldPath != "" && (target.Kind == shared.DiffCommit || target.Kind == shared.DiffCompare) {
		q.oldPath, err = validateRelPath(target.OldPath, "oldPath")
		if err != nil {
			return shared.FileDiff{}, err
		}
	}
	d, err := b.targetDiff(q, target)
	if err == nil && d.Status == "" {
		d.Status = shared.FileStatusModified
	}
	return d, err
}

func (b *Backend) targetDiff(q diffRequest, target shared.DiffTarget) (shared.FileDiff, error) {
	switch target.Kind {
	case shared.DiffUnstaged:
		return b.unstagedDiff(q)
	case shared.DiffStaged:
		return b.stagedDiff(q)
	case shared.DiffCommit:
		rev, err := validateRev(target.SHA, "commit")
		if err != nil {
			return shared.FileDiff{}, err
		}
		return b.commitDiff(q, rev)
	case shared.DiffCompare:
		from, err := validateRev(target.From, "revision")
		if err != nil {
			return shared.FileDiff{}, err
		}
		to, err := validateRev(target.To, "revision")
		if err != nil {
			return shared.FileDiff{}, err
		}
		return b.readDiff(q, []string{"diff"}, from, to)
	case shared.DiffStash:
		if target.Index == nil || *target.Index < 0 {
			return shared.FileDiff{}, invalidArgument("Invalid stash index")
		}
		return b.stashDiff(q, *target.Index)
	default:
		return shared.FileDiff{}, invalidArgument("Unknown diff target: " + string(target.Kind))
	}
}

func (b *Backend) unstagedDiff(q diffRequest) (shared.FileDiff, error) {
	r, err := b.git(q.repo, []string{"ls-files", "--others", "--exclude-standard", "-z", "--", q.path}, gitrun.RunOptions{Env: literalPathspecs, AllowFailure: true})
	if err != nil {
		return shared.FileDiff{}, err
	}
	for name := range strings.SplitSeq(r.Stdout, "\x00") {
		if r.Code != 0 || name != q.path && name != q.path+"/" {
			continue
		}
		info, err := os.Lstat(filepath.Join(q.repo, q.path))
		if err != nil || !info.Mode().IsRegular() && info.Mode()&os.ModeSymlink == 0 {
			return gitrun.EmptyFileDiff(q.path, shared.FileStatusUntracked, ""), nil
		}
		d, err := b.readDiff(q, []string{"diff", "--no-index"})
		d.Path, d.Status = q.path, shared.FileStatusUntracked
		return d, err
	}
	// Porcelain diff can rewrite the index even with optional locks disabled.
	return b.readDiff(q, []string{"diff-files", "-p"})
}

func (b *Backend) stagedDiff(q diffRequest) (shared.FileDiff, error) {
	args := []string{"diff", "--cached"}
	d, err := b.readDiff(q, args)
	if err != nil || d.Status != shared.FileStatusAdded {
		return d, err
	}
	// Git can only detect the rename when both names are in the pathspec.
	r, err := b.git(q.repo, []string{"diff", "--cached", "-M", "--name-status", "-z", "--diff-filter=R"}, gitrun.RunOptions{AllowFailure: true})
	if err != nil {
		return shared.FileDiff{}, err
	}
	for _, entry := range gitrun.ParseNameStatusZ(r.Stdout) {
		if entry.Path == q.path && entry.OldPath != "" {
			q.oldPath = entry.OldPath
			renamed, err := b.readDiff(q, args)
			if err != nil || renamed.Status != "" {
				return renamed, err
			}
			break
		}
	}
	return d, nil
}

var badRevision = regexp.MustCompile(`(?i)bad revision|unknown revision|bad object|not a valid object|ambiguous argument`)

func (b *Backend) commitDiff(q diffRequest, rev string) (shared.FileDiff, error) {
	missing := notFound("Commit "+rev+" was not found in this repository", "")
	var major, minor int
	if n, _ := fmt.Sscanf(b.gitVersionString(), "%d.%d", &major, &minor); n == 2 && (major > 2 || major == 2 && minor >= 31) {
		d, err := b.readDiff(q, []string{"show", "--format=", "--no-show-signature", "--diff-merges=first-parent"}, rev+"^{commit}")
		if err != nil && badRevision.MatchString(stderrOf(err)) {
			return shared.FileDiff{}, missing
		}
		return d, err
	}
	ids, err := b.revParents(q.repo, rev+"^{commit}")
	if err != nil {
		return shared.FileDiff{}, err
	}
	switch len(ids) {
	case 0:
		return shared.FileDiff{}, missing
	case 1:
		return b.rootDiff(q, ids[0])
	default:
		return b.readDiff(q, []string{"diff"}, ids[1], ids[0])
	}
}

// revParents returns the resolved commit followed by each parent in Git order.
func (b *Backend) revParents(repo, rev string) ([]string, error) {
	r, err := b.git(repo, []string{"rev-list", "--parents", "-n", "1", rev, "--"}, gitrun.RunOptions{AllowFailure: true})
	if err != nil || r.Code != 0 {
		return nil, err
	}
	return strings.Fields(r.Stdout), nil
}

func (b *Backend) rootDiff(q diffRequest, sha string) (shared.FileDiff, error) {
	return b.readDiff(q, []string{"diff-tree", "-p", "-r", "--root", "--no-commit-id"}, sha)
}

func (b *Backend) stashDiff(q diffRequest, index int) (shared.FileDiff, error) {
	ref := fmt.Sprintf("stash@{%d}", index)
	ids, err := b.revParents(q.repo, ref)
	if err != nil {
		return shared.FileDiff{}, err
	}
	if len(ids) < 2 {
		return shared.FileDiff{}, notFound(ref+" does not exist", "")
	}
	d, err := b.readDiff(q, []string{"diff"}, ids[1], ids[0])
	if err != nil || len(ids) < 4 || d.Status != "" {
		return d, err
	}
	// A stash made with -u stores untracked files in a third, parentless commit.
	u, err := b.rootDiff(q, ids[3])
	if u.Status != "" {
		u.Status = shared.FileStatusUntracked
	}
	return u, err
}

// readDiff uses an empty status internally to distinguish no output from mode-only changes.
func (b *Backend) readDiff(q diffRequest, command []string, revs ...string) (shared.FileDiff, error) {
	args := slices.Concat(command, q.flags, revs)
	noIndex := slices.Contains(command, "--no-index")
	args = append(args, "--")
	if noIndex {
		args = append(args, "/dev/null")
	}
	if q.oldPath != "" && q.oldPath != q.path {
		args = append(args, q.oldPath)
	}
	if noIndex && q.path == "-" {
		// In --no-index mode a bare dash reads stdin.
		args = append(args, "./-")
	} else {
		args = append(args, q.path)
	}
	r, err := b.git(q.repo, args, gitrun.RunOptions{AllowFailure: true, MaxBuffer: maxDiffBuffer, Env: literalPathspecs})
	if err != nil {
		return shared.FileDiff{}, err
	}
	if !r.Truncated && r.Code != 0 && !(noIndex && r.Code == 1) {
		return shared.FileDiff{}, gitrun.GitError(gitrun.CommandDisplay(args), r)
	}
	lossy := !r.Truncated && !utf8.ValidString(r.Stdout)
	text := r.Stdout
	if lossy {
		text = strings.ToValidUTF8(text, "\uFFFD")
	}
	large := r.Truncated || len(text) > maxDiffBytes || strings.Count(text, "\n") > maxDiffLines
	files := gitrun.ParseUnifiedDiff(text, gitrun.ParseDiffOptions{CountOnly: large})
	d := gitrun.EmptyFileDiff(q.path, shared.FileStatusModified, q.oldPath)
	if len(files) > 0 {
		d = pickDiff(files, q.path, q.oldPath)
	} else if !large {
		d.Status = ""
	}
	d.TooLarge, d.EncodingLossy = large, lossy
	return d, nil
}

// pickDiff prefers a destination match, then the source of a rename.
func pickDiff(files []shared.FileDiff, path, old string) shared.FileDiff {
	for _, d := range files {
		if d.Path == path {
			return d
		}
	}
	for _, d := range files {
		if d.OldPath == path || old != "" && d.OldPath == old {
			return d
		}
	}
	if old != "" {
		for _, d := range files {
			if d.Path == old {
				return d
			}
		}
	}
	return files[0]
}
