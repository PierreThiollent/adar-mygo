package backend

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	gitrun "github.com/PierreThiollent/adar-mygo/native/internal/git"
	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// DefaultLogRevisions are the revisions the graph walks: every ref but the stash, notes and prefetched refs.
var DefaultLogRevisions = []string{"--exclude=refs/stash", "--exclude=refs/notes/*", "--exclude=refs/prefetch/*", "--all"}

// BuildLogArgs builds git log's arguments for a page of the graph (one more than maxCount, to know whether there
// is more): --exclude before --all, revisions always ended by --; literal says whether the path is literal.
// Option-like revisions are refused.
func BuildLogArgs(opts shared.LogOptions, follow bool, maxCount, skip int) (args []string, literal bool, err error) {
	args = []string{"log", "--date-order", "--no-show-signature", "--no-color", "--format=" + gitrun.LogFormat}
	// --follow skips before following renames: such pages are cut here.
	if follow {
		args = append(args, "--follow", "--max-count="+strconv.Itoa(skip+maxCount+1))
	} else {
		args = append(args, "--max-count="+strconv.Itoa(maxCount+1))
		if skip > 0 {
			args = append(args, "--skip="+strconv.Itoa(skip))
		}
	}
	var pathspecs []string
	if opts.Path != "" {
		rel, err := validateRelPath(opts.Path, "path")
		if err != nil {
			return nil, false, err
		}
		pathspecs = append(pathspecs, rel)
		literal = true
	}
	if s := opts.Search; s != nil {
		if text := strings.TrimSpace(s.Text); text != "" {
			switch s.Mode {
			case shared.CommitSearchMessage:
				args = append(args, "--grep="+text, "-i", "-F")
			case shared.CommitSearchAuthor:
				args = append(args, "--author="+text, "-i", "-F")
			case shared.CommitSearchContent:
				args = append(args, "-G"+text)
			case shared.CommitSearchPath:
				pathspecs = append(pathspecs, text)
				literal = false // globs are allowed when searching by path
			}
		}
	}
	if len(opts.Revisions) > 0 {
		for _, r := range opts.Revisions {
			rev, err := validateRev(r, "revision")
			if err != nil {
				return nil, false, err
			}
			args = append(args, rev)
		}
	} else {
		args = append(args, DefaultLogRevisions...)
	}
	args = append(args, "--")
	return append(args, pathspecs...), literal, nil
}

// maxPage is the most commits a page holds.
const maxPage = 1_000_000

// validateRev refuses a revision git could read as an option, or holding a line break.
func validateRev(rev, label string) (string, error) {
	r := strings.TrimSpace(rev)
	switch {
	case r == "":
		return "", invalidArgument("Missing " + label)
	case strings.HasPrefix(r, "-"):
		return "", invalidArgument(fmt.Sprintf("Invalid %s: %q", label, r))
	case strings.ContainsAny(r, "\x00\n\r"):
		return "", invalidArgument("Invalid " + label)
	}
	return r, nil
}

// validateRelPath checks a path relative to the repository: not absolute, never out of it.
func validateRelPath(p, label string) (string, error) {
	if p == "" {
		return "", invalidArgument("Missing " + label)
	}
	if strings.ContainsAny(p, "\x00\n\r") {
		return "", invalidArgument("Invalid " + label)
	}
	slashed := strings.ReplaceAll(p, "\\", "/")
	if strings.HasPrefix(slashed, "/") || driveLetterRe.MatchString(slashed) {
		return "", invalidArgument(label + " must be relative to the repository")
	}
	keepSlash := strings.HasSuffix(slashed, "/")
	n := path.Clean(slashed)
	if n == ".." || strings.HasPrefix(n, "../") {
		return "", invalidArgument(label + " is outside the repository")
	}
	if n == "." {
		return "", invalidArgument("Invalid " + label)
	}
	if keepSlash {
		n += "/"
	}
	return n, nil
}

var driveLetterRe = regexp.MustCompile(`^[a-zA-Z]:/`)

// literalPathspecs makes pathspecs literal (no glob magic) for paths that come from file lists.
var literalPathspecs = map[string]string{"GIT_LITERAL_PATHSPECS": "1"}

// Log reads a page of the graph: commits in date order, the newest first, and whether more follow.
func (b *Backend) Log(repo string, opts shared.LogOptions) (shared.CommitPage, error) {
	if _, err := b.assertRepo(repo); err != nil {
		return shared.CommitPage{}, err
	}
	maxCount := opts.MaxCount
	if maxCount <= 0 {
		maxCount = 2000
	}
	maxCount = min(maxCount, maxPage)
	skip := max(opts.Skip, 0)
	empty := shared.CommitPage{Commits: []shared.Commit{}}
	if s := opts.Search; s != nil && s.Mode == shared.CommitSearchSHA {
		text := strings.TrimSpace(s.Text)
		if text != "" {
			if skip > 0 || strings.HasPrefix(text, "-") || strings.ContainsAny(text, " \t\n") {
				return empty, nil
			}
			r, err := b.git(repo, []string{"rev-parse", "--verify", "--quiet", text + "^{commit}"}, gitrun.RunOptions{AllowFailure: true})
			if err != nil || r.Code != 0 {
				return empty, err
			}
			c, ok := b.showCommit(repo, strings.TrimSpace(r.Stdout))
			if !ok {
				return empty, nil
			}
			return shared.CommitPage{Commits: []shared.Commit{c}}, nil
		}
	}
	follow := false
	if opts.Path != "" && !(opts.Search != nil && opts.Search.Mode == shared.CommitSearchPath && strings.TrimSpace(opts.Search.Text) != "") {
		if rel, err := validateRelPath(opts.Path, "path"); err == nil {
			fi, err := os.Stat(filepath.Join(repo, filepath.FromSlash(rel)))
			follow = err == nil && fi.Mode().IsRegular()
		}
	}
	args, literal, err := BuildLogArgs(opts, follow, maxCount, skip)
	if err != nil {
		return empty, err
	}
	var env map[string]string
	if literal {
		env = literalPathspecs
	}
	r, err := b.git(repo, args, gitrun.RunOptions{AllowFailure: true, Env: env})
	if err != nil {
		return empty, err
	}
	if r.Code != 0 {
		if h := b.readHead(repo); h.Unborn {
			return empty, nil
		}
		return empty, gitrun.GitError(gitrun.CommandDisplay(args), r)
	}
	commits := gitrun.ParseLog(r.Stdout)
	if follow && skip > 0 {
		commits = commits[min(skip, len(commits)):]
	}
	return shared.CommitPage{Commits: commits[:min(maxCount, len(commits))], HasMore: len(commits) > maxCount}, nil
}

// showCommit reads one commit; ok is false when rev names none.
func (b *Backend) showCommit(repo, rev string) (shared.Commit, bool) {
	r, err := b.git(repo, []string{"show", "-s", "--no-show-signature", "--no-color", "--format=" + gitrun.LogFormat, rev + "^{commit}", "--"}, gitrun.RunOptions{AllowFailure: true})
	if err != nil || r.Code != 0 {
		return shared.Commit{}, false
	}
	commits := gitrun.ParseLog(r.Stdout)
	if len(commits) == 0 {
		return shared.Commit{}, false
	}
	return commits[0], true
}

// CommitDetails reads a commit and the files it changed (a merge's against its first parent), with their counts.
func (b *Backend) CommitDetails(repo, sha string) (shared.CommitDetails, error) {
	if _, err := b.assertRepo(repo); err != nil {
		return shared.CommitDetails{}, err
	}
	rev, err := validateRev(sha, "commit")
	if err != nil {
		return shared.CommitDetails{}, err
	}
	r, err := b.git(repo, []string{"show", "--no-show-signature", "--no-color", "--no-ext-diff", "--no-textconv", "--format=" + gitrun.LogFormat, "-M", "--raw", "--numstat", "-z", "--diff-merges=first-parent", rev + "^{commit}", "--"}, gitrun.RunOptions{AllowFailure: true})
	if err != nil {
		return shared.CommitDetails{}, err
	}
	sep := strings.Index(r.Stdout, "\x1e")
	var commits []shared.Commit
	if r.Code == 0 && sep >= 0 {
		commits = gitrun.ParseLog(r.Stdout[:sep+1])
	}
	if len(commits) == 0 {
		return shared.CommitDetails{}, notFound("Commit "+rev+" was not found in this repository", "")
	}
	files := gitrun.ParseRawNumstatZ(r.Stdout[sep+1:])
	adds, dels := gitrun.Totals(files)
	return shared.CommitDetails{Commit: commits[0], Files: files, Additions: adds, Deletions: dels}, nil
}
