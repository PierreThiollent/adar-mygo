package backend

// Editing the message of a commit in place (src/main/git/write/reword.ts). Nothing is checked out, stashed or
// replayed: the edited commit and every commit after it up to HEAD are recreated with the same trees, authors and
// parents (merges included), then HEAD moves in one compare-and-swap update-ref. The index, the working tree and
// the untracked or ignored files are never touched, no checkout hook runs, and it cannot stop halfway: until HEAD
// moves, the only trace is a few unreachable objects.

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	gitrun "github.com/PierreThiollent/adar-mygo/internal/git"
	"github.com/PierreThiollent/adar-mygo/internal/shared"
	"golang.org/x/text/encoding/htmlindex"
)

// chainLink is a commit to recreate, with its parents as git shows them (shallow grafts applied).
type chainLink struct {
	sha     string
	parents []string
}

// rewordPlan is what an edit recreates: the edited commit first, then the ones after it up to HEAD, parents
// always before children.
type rewordPlan struct {
	head  string
	chain []chainLink
}

const shallowReason = "This history comes from a shallow clone and the commits before it were not downloaded. Fetch the full history first (git fetch --unshallow)."

// fullMessage is a commit's whole message as UTF-8 (git converts commits stored in another encoding), without its
// final newlines.
func (b *Backend) fullMessage(repo, sha string) (string, error) {
	r, err := b.git(repo, []string{"log", "-1", "--no-show-signature", "--encoding=UTF-8", "--format=%B", sha, "--"}, gitrun.RunOptions{})
	return strings.TrimRight(r.Stdout, "\n"), err
}

func parseChain(out string) []chainLink {
	var chain []chainLink
	for _, l := range strings.Split(out, "\n") {
		if f := strings.Fields(l); len(f) > 0 {
			chain = append(chain, chainLink{sha: f[0], parents: f[1:]})
		}
	}
	return chain
}

// shallowBoundaries are the commits whose parents a shallow clone did not download.
func (b *Backend) shallowBoundaries(repo string) map[string]bool {
	out := map[string]bool{}
	r, err := b.git(repo, []string{"rev-parse", "--is-shallow-repository"}, gitrun.RunOptions{AllowFailure: true})
	if err != nil || strings.TrimSpace(r.Stdout) != "true" {
		return out
	}
	p, err := b.git(repo, []string{"rev-parse", "--git-path", "shallow"}, gitrun.RunOptions{})
	if err != nil {
		return out
	}
	data, _ := os.ReadFile(gitrun.NativePath(repo, strings.TrimSpace(p.Stdout))) // none: no boundary
	for _, l := range strings.Fields(string(data)) {
		out[l] = true
	}
	return out
}

// checkReword says why the commit cannot be edited ("" when it can), and what an edit would recreate.
func (b *Backend) checkReword(repo, sha string) (reason string, isHead bool, plan *rewordPlan, err error) {
	if b.isUnborn(repo) {
		return "This repository has no commits yet", false, nil, nil
	}
	if state := b.repoState(repo); state != shared.RepoOperationStateNone {
		return fmt.Sprintf("Finish or abort the %s in progress first", state), false, nil, nil
	}
	head, err := b.resolveCommit(repo, "HEAD")
	if err != nil {
		return "", false, nil, err
	}
	isHead = sha == head
	if !isHead {
		r, err := b.git(repo, []string{"merge-base", "--is-ancestor", sha, "HEAD"}, gitrun.RunOptions{AllowFailure: true})
		if err != nil {
			return "", false, nil, err
		}
		if r.Code != 0 {
			return "Only commits on the checked-out branch can be edited. Check out a branch that contains it first.", false, nil, nil
		}
	}
	own, err := b.git(repo, []string{"rev-list", "--parents", "-n", "1", sha, "--"}, gitrun.RunOptions{})
	if err != nil {
		return "", false, nil, err
	}
	chain := parseChain(own.Stdout)
	if !isHead {
		later, err := b.git(repo, []string{"rev-list", "--topo-order", "--reverse", "--parents", "--ancestry-path", sha + "..HEAD", "--"}, gitrun.RunOptions{})
		if err != nil {
			return "", false, nil, err
		}
		chain = append(chain, parseChain(later.Stdout)...)
	}
	boundaries := b.shallowBoundaries(repo)
	for _, c := range chain {
		if boundaries[c.sha] {
			return shallowReason, false, nil, nil
		}
	}
	return "", isHead, &rewordPlan{head: head, chain: chain}, nil
}

// refsContaining fills in the branches and tags that contain the commit, by what an edit means for them.
func (b *Backend) refsContaining(repo, sha string, info *shared.RewordInfo) {
	info.LocalBranches, info.RemoteBranches, info.Tags = []string{}, []string{}, []string{}
	h, _ := b.git(repo, []string{"symbolic-ref", "-q", "HEAD"}, gitrun.RunOptions{AllowFailure: true}) // detached: none
	head := strings.TrimSpace(h.Stdout)
	upstream := ""
	if head != "" {
		if up, err := b.git(repo, []string{"rev-parse", "--symbolic-full-name", "@{upstream}"}, gitrun.RunOptions{AllowFailure: true}); err == nil && up.Code == 0 {
			upstream = strings.TrimSpace(up.Stdout)
		}
	}
	if name, ok := strings.CutPrefix(head, "refs/heads/"); ok {
		info.Branch = &name
	}
	r, err := b.git(repo, []string{"for-each-ref", "--contains", sha, "--format=%(refname)%00%(symref)", "refs/heads", "refs/remotes", "refs/tags"}, gitrun.RunOptions{AllowFailure: true})
	if err != nil || r.Code != 0 {
		return
	}
	for _, line := range strings.Split(r.Stdout, "\n") {
		ref, symref, _ := strings.Cut(line, "\x00")
		if ref == "" || symref != "" || ref == head {
			continue // origin/HEAD and the like, and the branch itself
		}
		switch {
		case ref == upstream && strings.HasPrefix(ref, "refs/remotes/"):
			name := strings.TrimPrefix(ref, "refs/remotes/")
			info.Upstream = &name
		case strings.HasPrefix(ref, "refs/heads/"):
			info.LocalBranches = append(info.LocalBranches, strings.TrimPrefix(ref, "refs/heads/"))
		case strings.HasPrefix(ref, "refs/remotes/"):
			info.RemoteBranches = append(info.RemoteBranches, strings.TrimPrefix(ref, "refs/remotes/"))
		case strings.HasPrefix(ref, "refs/tags/"):
			info.Tags = append(info.Tags, strings.TrimPrefix(ref, "refs/tags/"))
		}
	}
}

// cleanMessage cleans a message as git commit --cleanup=whitespace does.
func (b *Backend) cleanMessage(repo, message string) (string, error) {
	r, err := b.git(repo, []string{"stripspace"}, gitrun.RunOptions{Input: []byte(message)})
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(r.Stdout) == "" {
		return "", invalidArgument("The commit message cannot be empty")
	}
	return r.Stdout, nil
}

// applyCommitMsgHook runs the repository's commit-msg hook on the message, which may refuse or change it.
func (b *Backend) applyCommitMsgHook(repo, message string) (string, error) {
	if !b.gitAtLeast(repo, 2, 36) {
		return message, nil // git hook run is newer than that
	}
	tmp, err := b.ensureTmpDir()
	if err != nil {
		return "", err
	}
	dir, err := os.MkdirTemp(tmp, "reword-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)
	f := filepath.Join(dir, "COMMIT_EDITMSG")
	if err := os.WriteFile(f, []byte(message), 0o600); err != nil {
		return "", err
	}
	arg, err := gitrun.PathArg(repo, f)
	if err != nil {
		return "", err
	}
	r, err := b.git(repo, []string{"hook", "run", "--ignore-missing", "commit-msg", "--", arg}, gitrun.RunOptions{AllowFailure: true, Timeout: 5 * time.Minute})
	if err != nil {
		return "", err
	}
	if r.Code != 0 {
		out := strings.TrimSpace(combinedOutput(r))
		if len(out) > 2000 {
			out = out[:2000]
		}
		if out != "" {
			out = ":\n" + out
		}
		return "", invalidArgument("The commit-msg hook rejected the message" + out)
	}
	edited, err := os.ReadFile(f)
	if err != nil {
		return "", err
	}
	return b.cleanMessage(repo, string(edited))
}

// rawHeader is a header of a commit object: its whole entry, continuation lines included, without the final
// newline.
type rawHeader struct {
	key   string
	bytes []byte
}

// rawCommit is a commit object as git stores it.
type rawCommit struct {
	headers  []rawHeader
	tree     string
	parents  []string
	author   []byte
	encoding string
	message  []byte
}

var catFileHeaderRe = regexp.MustCompile(`^([0-9a-f]+) commit (\d+)$`)

// readCommits reads the commit objects of shas in one git cat-file --batch.
func (b *Backend) readCommits(repo string, shas []string) (map[string]rawCommit, error) {
	var in strings.Builder
	for _, s := range shas {
		in.WriteString(s + "\n")
	}
	r, err := b.git(repo, []string{"cat-file", "--batch"}, gitrun.RunOptions{Input: []byte(in.String())})
	if err != nil {
		return nil, err
	}
	buf := []byte(r.Stdout)
	out := map[string]rawCommit{}
	for i := 0; i < len(buf); {
		nl := bytes.IndexByte(buf[i:], '\n')
		if nl < 0 {
			nl = len(buf) - i
		}
		header := string(buf[i : i+nl])
		m := catFileHeaderRe.FindStringSubmatch(header)
		if m == nil {
			first, _, _ := strings.Cut(header, " ")
			return nil, invalidArgument("Could not read commit " + first)
		}
		size, _ := strconv.Atoi(m[2])
		start := i + nl + 1
		if start+size > len(buf) {
			return nil, invalidArgument("Could not read commit " + m[1])
		}
		out[m[1]] = parseRawCommit(buf[start : start+size])
		i = start + size + 1
	}
	return out, nil
}

func parseRawCommit(buf []byte) rawCommit {
	var c rawCommit
	end := bytes.Index(buf, []byte("\n\n"))
	if end < 0 {
		end = len(buf)
	} else {
		c.message = buf[end+2:]
	}
	for i := 0; i < end; {
		nl := bytes.IndexByte(buf[i:end], '\n')
		if nl < 0 {
			nl = end - i
		}
		line := buf[i : i+nl]
		i += nl + 1
		if len(line) > 0 && line[0] == ' ' && len(c.headers) > 0 {
			// The continuation of a header on several lines (gpgsig, mergetag).
			last := &c.headers[len(c.headers)-1]
			last.bytes = append(append(last.bytes, '\n'), line...)
			continue
		}
		key, value, _ := bytes.Cut(line, []byte(" "))
		c.headers = append(c.headers, rawHeader{key: string(key), bytes: bytes.Clone(line)})
		switch string(key) {
		case "tree":
			c.tree = string(value)
		case "parent":
			c.parents = append(c.parents, string(value))
		case "author":
			c.author = value
		case "encoding":
			c.encoding = strings.TrimSpace(string(value))
		}
	}
	return c
}

// isUTF8Encoding reports whether a commit's encoding header means UTF-8 (none does).
func isUTF8Encoding(encoding string) bool {
	e := strings.ToLower(encoding)
	return e == "" || e == "utf-8" || e == "utf8"
}

// decodeText decodes bytes of a commit in its encoding, refusing what cannot be read: replacing it would silently
// change names or messages.
func decodeText(data []byte, encoding, sha string) (string, error) {
	if isUTF8Encoding(encoding) {
		if !utf8.Valid(data) {
			return "", invalidArgument(fmt.Sprintf("Commit %s contains text that is not valid UTF-8, so it cannot be recreated safely.", sha[:7]))
		}
		return string(data), nil
	}
	enc, err := htmlindex.Get(encoding)
	if err != nil {
		return "", invalidArgument(fmt.Sprintf("Commit %s uses the %s text encoding, which Adar cannot convert. Edit it with git in a terminal.", sha[:7], encoding))
	}
	out, err := enc.NewDecoder().Bytes(data)
	if err != nil || bytes.ContainsRune(out, utf8.RuneError) && !bytes.ContainsRune(data, utf8.RuneError) {
		return "", invalidArgument(fmt.Sprintf("Commit %s contains text that is not valid %s, so it cannot be recreated safely.", sha[:7], encoding))
	}
	return string(out), nil
}

// rebuild is the commit with new parents and committer, its signature dropped (the content changed) and
// everything else byte for byte: author, encoding, mergetag and other headers, message. For the edited commit,
// message replaces the message; it is UTF-8, so a commit stored in another encoding has its author converted too.
func rebuild(c rawCommit, sha string, parents []string, committer string, message *string) ([]byte, error) {
	convert := message != nil && !isUTF8Encoding(c.encoding)
	var out bytes.Buffer
	for _, h := range c.headers {
		switch {
		case h.key == "parent" || h.key == "gpgsig" || h.key == "gpgsig-sha256":
			continue
		case h.key == "committer":
			out.WriteString("committer " + committer)
		case h.key == "encoding" && convert:
			continue
		case h.key == "author" && convert:
			author, err := decodeText(c.author, c.encoding, sha)
			if err != nil {
				return nil, err
			}
			out.WriteString("author " + author)
		default:
			out.Write(h.bytes)
		}
		out.WriteByte('\n')
		if h.key == "tree" {
			for _, p := range parents {
				out.WriteString("parent " + p + "\n")
			}
		}
	}
	out.WriteByte('\n')
	if message != nil {
		out.WriteString(*message)
	} else {
		out.Write(c.message)
	}
	return out.Bytes(), nil
}

var authorDateRe = regexp.MustCompile(`^\d+ [+-]\d{4}$`)

// splitAuthor splits an author value ("Name <email> 1700000000 +0200").
func splitAuthor(v []byte, encoding, sha string) (name, email, date string, err error) {
	lt := bytes.IndexByte(v, '<')
	gt := -1
	if lt >= 0 {
		if k := bytes.IndexByte(v[lt:], '>'); k >= 0 {
			gt = lt + k
		}
	}
	if gt >= 0 {
		date = strings.TrimSpace(string(v[gt+1:]))
	}
	if lt < 0 || gt < 0 || !authorDateRe.MatchString(date) {
		return "", "", "", invalidArgument(fmt.Sprintf("Commit %s has an author line git cannot reuse", sha[:7]))
	}
	end := lt
	if lt > 0 && v[lt-1] == ' ' {
		end = lt - 1 // only the separating space
	}
	if name, err = decodeText(v[:end], encoding, sha); err != nil {
		return "", "", "", err
	}
	email, err = decodeText(v[lt+1:gt], encoding, sha)
	return name, email, date, err
}

// signedCommit recreates a commit with git commit-tree -S (the only way to have git sign), which takes the author
// from the environment. git tidies an author given so: one it would not reproduce is refused rather than changed.
// Extra headers (mergetag…) cannot be passed and are dropped, as a signed rebase drops them.
func (b *Backend) signedCommit(repo string, c rawCommit, sha string, parents []string, message *string) (string, error) {
	name, email, date, err := splitAuthor(c.author, c.encoding, sha)
	if err != nil {
		return "", err
	}
	cannotSign := invalidArgument(fmt.Sprintf("Commit %s has an unusual author (\"%s <%s>\") that git would change when signing it. Edit this message with git in a terminal, or turn off commit.gpgSign for it.", sha[:7], name, email))
	if strings.TrimSpace(name) == "" {
		return "", cannotSign
	}
	var text []byte
	switch {
	case message != nil:
		text = []byte(*message)
	case isUTF8Encoding(c.encoding):
		text = c.message
	default:
		s, err := decodeText(c.message, c.encoding, sha)
		if err != nil {
			return "", err
		}
		text = []byte(s)
	}
	args := []string{"-c", "i18n.commitEncoding=UTF-8", "commit-tree", c.tree}
	for _, p := range parents {
		args = append(args, "-p", p)
	}
	args = append(args, "-S", "-F", "-")
	r, err := b.git(repo, args, gitrun.RunOptions{Input: text, Timeout: 10 * time.Minute, Env: map[string]string{
		"GIT_AUTHOR_NAME": name, "GIT_AUTHOR_EMAIL": email, "GIT_AUTHOR_DATE": "@" + date,
	}})
	if err != nil {
		return "", err
	}
	created := strings.TrimSpace(r.Stdout)
	check, err := b.readCommits(repo, []string{created})
	if err != nil {
		return "", err
	}
	written, ok := check[created]
	if !ok || string(written.author) != name+" <"+email+"> "+date {
		return "", cannotSign
	}
	return created, nil
}

// recreate recreates the chain with message on its first commit, and returns the new sha of each commit.
// Unsigned commits are written directly (hash-object --literally: some old histories have author lines that
// today's fsck refuses, and they are copied as they are).
func (b *Backend) recreate(repo string, chain []chainLink, message string) (map[string]string, error) {
	shas := make([]string, len(chain))
	for i, c := range chain {
		shas[i] = c.sha
	}
	raw, err := b.readCommits(repo, shas)
	if err != nil {
		return nil, err
	}
	sg, _ := b.git(repo, []string{"config", "--bool", "--get", "commit.gpgSign"}, gitrun.RunOptions{AllowFailure: true}) // unset: unsigned
	sign := strings.TrimSpace(sg.Stdout) == "true"
	committer := ""
	if !sign {
		// Fails with git's own "please tell me who you are" when no identity is set.
		id, err := b.git(repo, []string{"var", "GIT_COMMITTER_IDENT"}, gitrun.RunOptions{})
		if err != nil {
			return nil, err
		}
		committer = strings.TrimSpace(id.Stdout)
	}
	rewritten := map[string]string{}
	for i, link := range chain {
		c, ok := raw[link.sha]
		if !ok {
			return nil, invalidArgument("Could not read commit " + link.sha[:7])
		}
		// Grafted parents (shallow clone, info/grafts) differ from the real ones: recreating would rewrite history.
		if len(c.parents) != len(link.parents) {
			return nil, invalidArgument(shallowReason)
		}
		parents := make([]string, len(link.parents))
		for j, p := range link.parents {
			parents[j] = p
			if n, ok := rewritten[p]; ok {
				parents[j] = n
			}
		}
		var text *string
		if i == 0 {
			text = &message
		}
		var sha string
		if sign {
			if sha, err = b.signedCommit(repo, c, link.sha, parents, text); err != nil {
				return nil, err
			}
		} else {
			body, err := rebuild(c, link.sha, parents, committer, text)
			if err != nil {
				return nil, err
			}
			r, err := b.git(repo, []string{"hash-object", "-t", "commit", "-w", "--stdin", "--literally"}, gitrun.RunOptions{Input: body})
			if err != nil {
				return nil, err
			}
			sha = strings.TrimSpace(r.Stdout)
		}
		if !treeRe.MatchString(sha) {
			return nil, invalidArgument("git did not return the new commit")
		}
		rewritten[link.sha] = sha
	}
	return rewritten, nil
}

// RewordInfo says whether a commit's message can be edited in place, and lists the branches and tags that
// already contain it.
func (b *Backend) RewordInfo(repo, sha string) (shared.RewordInfo, error) {
	rev, err := Arg(sha, "commit")
	if err != nil {
		return shared.RewordInfo{}, err
	}
	full, err := b.resolveCommit(repo, rev)
	if err != nil {
		return shared.RewordInfo{}, err
	}
	reason, isHead, plan, err := b.checkReword(repo, full)
	if err != nil {
		return shared.RewordInfo{}, err
	}
	message, err := b.fullMessage(repo, full)
	if err != nil {
		return shared.RewordInfo{}, err
	}
	info := shared.RewordInfo{Editable: reason == "", IsHead: isHead, Message: message}
	if reason != "" {
		info.Reason = &reason
	}
	if plan != nil {
		info.Rewritten = len(plan.chain)
	}
	b.refsContaining(repo, full, &info)
	return info, nil
}

// RewordCommit gives a commit a new message, recreating it and the commits after it, then moving HEAD.
func (b *Backend) RewordCommit(repo, sha, message string) (shared.RewordResult, error) {
	if strings.TrimSpace(message) == "" {
		return shared.RewordResult{}, invalidArgument("The commit message cannot be empty")
	}
	rev, err := Arg(sha, "commit")
	if err != nil {
		return shared.RewordResult{}, err
	}
	var out shared.RewordResult
	err = exclusive(repo, func() error {
		full, err := b.resolveCommit(repo, rev)
		if err != nil {
			return err
		}
		reason, _, plan, err := b.checkReword(repo, full)
		if err != nil {
			return err
		}
		if reason != "" || plan == nil {
			if reason == "" {
				reason = "This commit cannot be edited"
			}
			return invalidArgument(reason)
		}
		previous := plan.head
		current, err := b.fullMessage(repo, full)
		if err != nil {
			return err
		}
		unchanged := func(m string) bool { return strings.TrimRight(m, "\n") == current }
		next, err := b.cleanMessage(repo, message)
		if err != nil {
			return err
		}
		if !unchanged(next) {
			if next, err = b.applyCommitMsgHook(repo, next); err != nil {
				return err
			}
		}
		if unchanged(next) {
			out = shared.RewordResult{OperationResult: shared.OperationResult{OK: true, Conflicts: []string{}, Message: "The message did not change", State: shared.RepoOperationStateNone}, NewSHA: &full, PreviousHead: &previous}
			return nil
		}
		rewritten, err := b.recreate(repo, plan.chain, next)
		if err != nil {
			return err
		}
		newHead, newSHA := rewritten[previous], rewritten[full]
		if newHead == "" || newSHA == "" {
			return invalidArgument("This commit cannot be edited from here")
		}
		// Compare-and-swap: refused when something outside Adar moved HEAD meanwhile (nothing changed then).
		args := []string{"update-ref", "-m", "adar: edit message of " + full[:7], "HEAD", newHead, previous}
		moved, err := b.git(repo, args, gitrun.RunOptions{AllowFailure: true})
		if err != nil {
			return err
		}
		if moved.Code != 0 {
			now, _ := b.git(repo, []string{"rev-parse", "-q", "--verify", "HEAD"}, gitrun.RunOptions{AllowFailure: true})
			if strings.TrimSpace(now.Stdout) != previous {
				return invalidArgument("HEAD changed while the message was being edited. Nothing was changed; try again.")
			}
			return gitrun.GitError("git update-ref HEAD", moved)
		}
		out = shared.RewordResult{OperationResult: shared.OperationResult{OK: true, Conflicts: []string{}, Message: "Commit message updated", State: shared.RepoOperationStateNone}, NewSHA: &newSHA, PreviousHead: &previous}
		return nil
	})
	return out, err
}
