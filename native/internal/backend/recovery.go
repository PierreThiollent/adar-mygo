package backend

import (
	gitrun "github.com/PierreThiollent/adar-mygo/native/internal/git"
	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// FileHistory follows renames of a single literal path.
func (b *Backend) FileHistory(repo, path string, opts shared.FileHistoryOptions) ([]shared.Commit, error) {
	if _, err := b.assertRepo(repo); err != nil {
		return nil, err
	}
	p, err := validateRelPath(path, "path")
	if err != nil {
		return nil, err
	}
	n := opts.MaxCount
	if n == 0 {
		n = 500
	}
	r, err := b.git(repo, []string{"log", "--follow", "-M", "--no-show-signature", "--no-color", "--format=" + gitrun.LogFormat, "-n", strconv.Itoa(min(maxPage, max(n, 1))), "--", p}, gitrun.RunOptions{Env: literalPathspecs})
	if err != nil && b.readHead(repo).SHA == nil {
		return nil, nil
	}
	return gitrun.ParseLog(r.Stdout), err
}

// Blame reads git's porcelain attribution for a file.
func (b *Backend) Blame(repo, path, rev string) ([]shared.BlameLine, error) {
	if _, err := b.assertRepo(repo); err != nil {
		return nil, err
	}
	p, err := validateRelPath(path, "path")
	if err != nil {
		return nil, err
	}
	a := []string{"blame", "--porcelain"}
	if rev != "" {
		v, e := validateRev(rev, "revision")
		if e != nil {
			return nil, e
		}
		a = append(a, v)
	}
	r, err := b.git(repo, append(a, "--", p), gitrun.RunOptions{Env: literalPathspecs})
	if err != nil && regexp.MustCompile("(?i)no such path|no such ref|bad revision|unknown revision|does not have any commits").MatchString(stderrOf(err)) {
		return nil, notFound("Cannot blame "+p+": the file is not in the repository history", stderrOf(err))
	}
	return gitrun.ParseBlamePorcelain(r.Stdout), err
}

func (b *Backend) movesAndLost(repo string, refs []string) ([]gitrun.RawMove, []shared.LostCommit, error) {
	args := append([]string{"log", "-g", "--date=unix", "--no-show-signature", "--format=" + gitrun.ReflogFormat, "-n", "5000"}, refs...)
	r, e := b.git(repo, append(args, "--"), gitrun.RunOptions{AllowFailure: true})
	if e != nil || r.Code != 0 {
		return nil, nil, e
	}
	moves := gitrun.ParseReflog(r.Stdout)
	seen := map[string]bool{}
	args = []string{"log", "--format=" + gitrun.LostFormat, "--no-show-signature", "-n", "1000", "--ignore-missing"}
	for _, m := range moves {
		if !seen[m.SHA] {
			args = append(args, m.SHA)
			seen[m.SHA] = true
			if len(seen) == 4000 {
				break
			}
		}
	}
	if len(seen) == 0 {
		return moves, nil, nil
	}
	r, e = b.git(repo, append(args, "--not", "--all", "--"), gitrun.RunOptions{AllowFailure: true})
	return moves, gitrun.ParseLostCommits(r.Stdout), e
}

// Reflog lists movements of HEAD or a local branch.
func (b *Backend) Reflog(repo, ref string) ([]shared.ReflogEntry, error) {
	if _, e := b.assertRepo(repo); e != nil {
		return nil, e
	}
	if ref == "" {
		ref = "HEAD"
	} else {
		if strings.Contains(ref, "..") || regexp.MustCompile("^-|[[:space:]]").MatchString(ref) {
			return nil, invalidArgument("Invalid branch")
		}
		ref = "refs/heads/" + ref
	}
	moves, lost, e := b.movesAndLost(repo, []string{ref})
	if e != nil {
		return nil, e
	}
	set := map[string]bool{}
	for _, c := range lost {
		set[c.SHA] = true
	}
	var out []shared.ReflogEntry
	for _, m := range moves {
		k, d := gitrun.DescribeMove(m.Move)
		out = append(out, shared.ReflogEntry{SHA: m.SHA, Date: m.Date, Kind: k, Detail: d, Subject: m.Subject, Author: m.Author, Lost: set[m.SHA]})
	}
	return out, nil
}

// LostCommits groups unreachable commits by the move that left them behind.
func (b *Backend) LostCommits(repo string) (shared.LostCommits, error) {
	var out shared.LostCommits
	if _, e := b.assertRepo(repo); e != nil {
		return out, e
	}
	r, e := b.git(repo, []string{"for-each-ref", "--format=%(refname)", "refs/heads"}, gitrun.RunOptions{})
	if e != nil {
		return out, e
	}
	refs := []string{"HEAD"}
	names := map[string]bool{}
	for _, v := range strings.Fields(r.Stdout) {
		if n, ok := strings.CutPrefix(v, "refs/heads/"); ok {
			names[n] = true
			refs = append(refs, v)
		}
	}
	moves, lost, e := b.movesAndLost(repo, refs)
	if e != nil {
		return out, e
	}
	r, e = b.git(repo, []string{"config", "--get", "gc.reflogExpireUnreachable"}, gitrun.RunOptions{AllowFailure: true})
	if e != nil {
		return out, e
	}
	var config *string
	if r.Code == 0 {
		config = &r.Stdout
	}
	out.ExpireDays = gitrun.ExpireDays(config)
	out.Groups = gitrun.GroupLostCommits(gitrun.GroupInput{Moves: moves, Lost: lost, Branches: names, ExpireDays: out.ExpireDays, Now: time.Now().Unix()})
	for i := range out.Groups {
		g := &out.Groups[i]
		if g.Kind == "reset" && g.Branch != nil && names[*g.Branch] && len(g.Commits) > 0 {
			r, e = b.git(repo, []string{"merge-base", "--is-ancestor", "refs/heads/" + *g.Branch, g.Commits[0].SHA}, gitrun.RunOptions{AllowFailure: true})
			if e != nil {
				return out, e
			}
			g.CanMoveBack = r.Code == 0
		}
	}
	return out, nil
}

// FindDanglingCommits checks for tips no branch or tag retains.
func (b *Backend) FindDanglingCommits(repo string) ([]shared.DanglingCommit, error) {
	if _, e := b.assertRepo(repo); e != nil {
		return nil, e
	}
	r, e := b.git(repo, []string{"fsck", "--no-reflogs", "--no-progress", "--dangling"}, gitrun.RunOptions{AllowFailure: true, Timeout: 10 * time.Minute})
	if e != nil {
		return nil, e
	}
	matches := regexp.MustCompile("(?m)^dangling commit ([0-9a-f]{40,64})$").FindAllStringSubmatch(r.Stdout, 500)
	if len(matches) == 0 {
		return nil, nil
	}
	args := []string{"log", "--no-walk", "--format=" + gitrun.LostFormat, "--no-show-signature"}
	for _, m := range matches {
		args = append(args, m[1])
	}
	r, e = b.git(repo, append(args, "--"), gitrun.RunOptions{})
	if e != nil {
		return nil, e
	}
	var out []shared.DanglingCommit
	stash := regexp.MustCompile("^(WIP on|On) [^:]+: ")
	for _, c := range gitrun.ParseLostCommits(r.Stdout) {
		out = append(out, shared.DanglingCommit{SHA: c.SHA, Subject: c.Subject, Author: c.Author, Date: c.Date, Stash: len(c.Parents) >= 2 && stash.MatchString(c.Subject)})
	}
	return out, nil
}
