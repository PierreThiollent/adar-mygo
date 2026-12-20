// Package git runs git for Adar and reads what it prints. It mirrors src/main/git of the Electron app: the
// parsers of git's output (parse.go), then the read and write sides.
package git

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// LogFormat is git log's format: NUL-separated fields, each commit terminated by RS (bodies may span lines).
const LogFormat = "%H%x00%h%x00%P%x00%an%x00%ae%x00%at%x00%cn%x00%ce%x00%ct%x00%s%x00%b%x1e"

// refFields are the fields for-each-ref prints for each ref.
var refFields = []string{
	"%(refname)",
	"%(refname:short)",
	"%(objectname)",
	"%(*objectname)",
	"%(objecttype)",
	"%(upstream)",
	"%(upstream:track)",
	"%(HEAD)",
	"%(symref)",
	"%(contents:subject)",
	"%(contents:body)",
}

// ForEachRefFormat is for-each-ref's format: NUL-separated fields, each ref terminated by RS (bodies may span
// lines).
var ForEachRefFormat = strings.Join(refFields, "%00") + "%1e"

// ForEachRefFormatNoTrack is the same layout without %(upstream:track), whose per-branch ahead/behind walks
// dominate reading the refs of repositories with many tracking branches; ApplyTracking fills them in.
var ForEachRefFormatNoTrack = func() string {
	f := make([]string, len(refFields))
	for i, x := range refFields {
		if x != "%(upstream:track)" {
			f[i] = x
		}
	}
	return strings.Join(f, "%00") + "%1e"
}()

// StashFormat is the format of git stash list.
const StashFormat = "%H%x00%gd%x00%P%x00%ct%x00%gs"

// NumstatEntry is a line of git diff --numstat -z.
type NumstatEntry struct {
	Path      string
	OldPath   string
	Additions int
	Deletions int
	Binary    bool
}

// NameStatusEntry is an entry of git diff --name-status -z.
type NameStatusEntry struct {
	Path    string
	OldPath string
	Status  shared.FileStatusCode
}

// TrackInfo is how far a branch is from its upstream.
type TrackInfo struct {
	Ahead  int
	Behind int
	Gone   bool
}

// ParsedRefs are the refs for-each-ref listed.
type ParsedRefs struct {
	Branches []shared.Ref
	Remotes  []shared.Ref
	Tags     []shared.Ref
	// UpstreamOf maps a local branch's full name to the full name of its configured upstream.
	UpstreamOf map[string]string
}

// SubmoduleStatusEntry is a line of git submodule status; SHA is "" for a conflict.
type SubmoduleStatusEntry struct {
	Path   string
	SHA    string
	Status shared.SubmoduleStatus
}

// GitmodulesEntry is a submodule's path and URL in .gitmodules, in the file's order.
type GitmodulesEntry struct {
	Path string
	URL  string
}

// ParseDiffOptions tune ParseUnifiedDiff.
type ParseDiffOptions struct {
	// CountOnly counts additions and deletions but keeps no hunks (for oversized diffs).
	CountOnly bool
}

// IsImagePath reports whether a path names a picture Adar shows (by its extension).
func IsImagePath(p string) bool {
	// not ported
	return false
}

// LooksBinary reports whether the first limit bytes hold a NUL, as git decides a file is binary.
func LooksBinary(b []byte, limit int) bool {
	// not ported
	return false
}

// UnquoteGitPath undoes git's C-quoting of a path (escapes and octal UTF-8 bytes).
func UnquoteGitPath(s string) string {
	// not ported
	return ""
}

// ReadPathToken reads a quoted or unquoted path from s at from; end is where it stops.
func ReadPathToken(s string, from int) (value string, end int, ok bool) {
	// not ported
	return "", 0, false
}

// ParseLog reads git log output in LogFormat.
func ParseLog(out string) []shared.Commit {
	commits := []shared.Commit{}
	for _, chunk := range strings.Split(out, "\x1e") {
		// tformat adds a newline after each record's terminator.
		chunk = strings.TrimPrefix(chunk, "\n")
		if chunk == "" {
			continue
		}
		if c, ok := ParseLogRecord(chunk); ok {
			commits = append(commits, c)
		}
	}
	return commits
}

var shaRe = regexp.MustCompile(`(?i)^[0-9a-f]{7,64}$`)

// ParseLogRecord reads one commit of LogFormat.
func ParseLogRecord(record string) (shared.Commit, bool) {
	f := strings.Split(record, "\x00")
	if len(f) < 11 {
		return shared.Commit{}, false
	}
	sha := strings.TrimSpace(f[0])
	if !shaRe.MatchString(sha) {
		return shared.Commit{}, false
	}
	authorDate, _ := strconv.ParseInt(f[5], 10, 64)
	committerDate, _ := strconv.ParseInt(f[8], 10, 64)
	return shared.Commit{
		SHA:            sha,
		ShortSHA:       f[1],
		Parents:        strings.Fields(f[2]),
		AuthorName:     f[3],
		AuthorEmail:    f[4],
		AuthorDate:     authorDate,
		CommitterName:  f[6],
		CommitterEmail: f[7],
		CommitterDate:  committerDate,
		Subject:        f[9],
		Body:           strings.TrimRight(strings.Join(f[10:], "\x00"), "\n"),
	}, true
}

// ParseNumstatZ reads git diff --numstat -z, renames and binaries included.
func ParseNumstatZ(out string) []NumstatEntry {
	// not ported
	return nil
}

// StatusFromLetter maps a name-status letter to a file status.
func StatusFromLetter(letter string) shared.FileStatusCode {
	if letter == "" {
		return shared.FileStatusModified
	}
	switch letter[0] {
	case 'A':
		return shared.FileStatusAdded
	case 'D':
		return shared.FileStatusDeleted
	case 'R':
		return shared.FileStatusRenamed
	case 'C':
		return shared.FileStatusCopied
	case 'T':
		return shared.FileStatusTypechange
	case 'U':
		return shared.FileStatusConflicted
	case '?':
		return shared.FileStatusUntracked
	}
	return shared.FileStatusModified
}

// ParseNameStatusZ reads git diff --name-status -z.
func ParseNameStatusZ(out string) []NameStatusEntry {
	// not ported
	return nil
}

// ParseRawNumstatZ reads git diff --raw --numstat -z: statuses with their counts.
func ParseRawNumstatZ(out string) []shared.FileChange {
	tokens := strings.Split(out, "\x00")
	var nameStatus []NameStatusEntry
	var numstat []NumstatEntry
	at := func(i int) string {
		if i < len(tokens) {
			return tokens[i]
		}
		return ""
	}
	for i := 0; i < len(tokens); i++ {
		t := strings.TrimLeft(tokens[i], "\n")
		if t == "" {
			continue
		}
		if strings.HasPrefix(t, ":") {
			code := t[strings.LastIndex(t, " ")+1:]
			if !rawCodeRe.MatchString(code) {
				continue
			}
			status := StatusFromLetter(code)
			if code[0] == 'R' || code[0] == 'C' {
				oldPath, p := at(i+1), at(i+2)
				i += 2
				if p != "" {
					nameStatus = append(nameStatus, NameStatusEntry{Path: p, OldPath: oldPath, Status: status})
				}
			} else {
				p := at(i + 1)
				i++
				if p != "" {
					nameStatus = append(nameStatus, NameStatusEntry{Path: p, Status: status})
				}
			}
			continue
		}
		m := numstatRe.FindStringSubmatch(t)
		if m == nil {
			continue
		}
		binary := m[1] == "-" && m[2] == "-"
		var adds, dels int
		if !binary {
			adds, _ = strconv.Atoi(m[1])
			dels, _ = strconv.Atoi(m[2])
		}
		if m[3] != "" {
			numstat = append(numstat, NumstatEntry{Path: m[3], Additions: adds, Deletions: dels, Binary: binary})
			continue
		}
		oldPath, p := at(i+1), at(i+2)
		i += 2
		if p != "" {
			numstat = append(numstat, NumstatEntry{Path: p, OldPath: oldPath, Additions: adds, Deletions: dels, Binary: binary})
		}
	}
	return MergeFileChanges(nameStatus, numstat)
}

var (
	rawCodeRe = regexp.MustCompile(`^[ACDMRTUXB]\d*$`)
	numstatRe = regexp.MustCompile(`(?s)^(-|\d+)\t(-|\d+)\t(.*)$`)
)

// MergeFileChanges joins name-status entries with their numstat counts.
func MergeFileChanges(nameStatus []NameStatusEntry, numstat []NumstatEntry) []shared.FileChange {
	stats := map[string]NumstatEntry{}
	for _, n := range numstat {
		stats[n.Path] = n
	}
	files := []shared.FileChange{}
	seen := map[string]bool{}
	for _, e := range nameStatus {
		seen[e.Path] = true
		fc := shared.FileChange{Path: e.Path, OldPath: e.OldPath, Status: e.Status}
		if st, ok := stats[e.Path]; ok {
			a, d := st.Additions, st.Deletions
			fc.Additions, fc.Deletions, fc.Binary = &a, &d, st.Binary
		}
		files = append(files, fc)
	}
	// Entries numstat alone lists (should not happen): never drop a file.
	for _, n := range numstat {
		if seen[n.Path] {
			continue
		}
		status := shared.FileStatusModified
		if n.OldPath != "" {
			status = shared.FileStatusRenamed
		}
		a, d := n.Additions, n.Deletions
		files = append(files, shared.FileChange{Path: n.Path, OldPath: n.OldPath, Status: status, Additions: &a, Deletions: &d, Binary: n.Binary})
	}
	return files
}

// Totals adds up the lines files add and delete.
func Totals(files []shared.FileChange) (additions, deletions int) {
	for _, f := range files {
		if f.Additions != nil {
			additions += *f.Additions
		}
		if f.Deletions != nil {
			deletions += *f.Deletions
		}
	}
	return additions, deletions
}

// ConflictKindFromXY maps the XY of an unmerged path to its kind of conflict.
func ConflictKindFromXY(xy string) shared.ConflictKind {
	// not ported
	return ""
}

// ParseStatusV2 reads git status --porcelain=v2 --branch -z: staged, unstaged and conflicted paths.
func ParseStatusV2(out string) shared.WorkingStatus {
	// not ported
	return shared.WorkingStatus{}
}

// ParseRefValues reads "<refname>\0<value>" lines (one per ref).
func ParseRefValues(out string) map[string]string {
	m := map[string]string{}
	for _, line := range strings.Split(out, "\n") {
		if name, value, ok := strings.Cut(line, "\x00"); ok && name != "" {
			m[name] = strings.TrimSpace(value)
		}
	}
	return m
}

// ParseAheadBehind reads "<ahead> <behind>" or "[gone]".
func ParseAheadBehind(value string) (TrackInfo, bool) {
	m := aheadBehindRe.FindStringSubmatch(strings.TrimSpace(value))
	if m == nil {
		return TrackInfo{}, false
	}
	a, _ := strconv.Atoi(m[1])
	b, _ := strconv.Atoi(m[2])
	return TrackInfo{Ahead: a, Behind: b}, true
}

var (
	aheadBehindRe = regexp.MustCompile(`^(\d+) (\d+)$`)
	goneRe        = regexp.MustCompile(`\bgone\b`)
	aheadRe       = regexp.MustCompile(`ahead (\d+)`)
	behindRe      = regexp.MustCompile(`behind (\d+)`)
)

// ApplyTracking sets ahead, behind and gone on the branches that have an upstream.
func ApplyTracking(branches []shared.Ref, tracking map[string]TrackInfo) {
	for i := range branches {
		b := &branches[i]
		t, ok := tracking[b.FullName]
		if !ok || b.Upstream == "" {
			continue
		}
		ahead, behind := t.Ahead, t.Behind
		b.Ahead, b.Behind = &ahead, &behind
		b.UpstreamGone = t.Gone
	}
}

// ParseTrack reads %(upstream:track): "[ahead 2, behind 1]", "[ahead 2]", "[behind 1]", "[gone]".
func ParseTrack(track string) TrackInfo {
	t := strings.TrimSpace(track)
	var info TrackInfo
	if t == "" {
		return info
	}
	if goneRe.MatchString(t) {
		info.Gone = true
		return info
	}
	if m := aheadRe.FindStringSubmatch(t); m != nil {
		info.Ahead, _ = strconv.Atoi(m[1])
	}
	if m := behindRe.FindStringSubmatch(t); m != nil {
		info.Behind, _ = strconv.Atoi(m[1])
	}
	return info
}

// ShortRefName shortens refs/heads/x, refs/remotes/x and refs/tags/x to x.
func ShortRefName(fullName string) string {
	for _, prefix := range []string{"refs/heads/", "refs/remotes/", "refs/tags/"} {
		if strings.HasPrefix(fullName, prefix) {
			return fullName[len(prefix):]
		}
	}
	return strings.TrimPrefix(fullName, "refs/")
}

// RemoteOf returns the remote of a remote branch, the longest known name first (remote names may hold slashes).
func RemoteOf(shortName string, remoteNames []string) string {
	best := ""
	for _, r := range remoteNames {
		if len(r) > len(best) && strings.HasPrefix(shortName, r+"/") {
			best = r
		}
	}
	if best != "" {
		return best
	}
	name, _, _ := strings.Cut(shortName, "/")
	return name
}

// ParseForEachRef reads for-each-ref output in ForEachRefFormat.
func ParseForEachRef(out string, remoteNames []string) ParsedRefs {
	result := ParsedRefs{Branches: []shared.Ref{}, Remotes: []shared.Ref{}, Tags: []shared.Ref{}, UpstreamOf: map[string]string{}}
	for _, record := range strings.Split(out, "\x1e") {
		record = strings.TrimPrefix(record, "\n")
		if record == "" {
			continue
		}
		f := strings.Split(record, "\x00")
		if len(f) < len(refFields) {
			continue
		}
		fullName, objectName, peeled, objectType, upstreamFull, track, head, symref, subject := f[0], f[2], f[3], f[4], f[5], f[6], f[7], f[8], f[9]
		body := strings.Join(f[10:], "\x00")
		if fullName == "" || objectName == "" {
			continue
		}
		name := ShortRefName(fullName)
		switch {
		case strings.HasPrefix(fullName, "refs/heads/"):
			ref := shared.Ref{Name: name, FullName: fullName, Type: shared.RefTypeBranch, SHA: objectName, IsHead: head == "*"}
			if upstreamFull != "" {
				result.UpstreamOf[fullName] = upstreamFull
				ref.Upstream = ShortRefName(upstreamFull)
				t := ParseTrack(track)
				ahead, behind := t.Ahead, t.Behind
				ref.Ahead, ref.Behind = &ahead, &behind
				ref.UpstreamGone = t.Gone
			}
			result.Branches = append(result.Branches, ref)
		case strings.HasPrefix(fullName, "refs/remotes/"):
			ref := shared.Ref{Name: name, FullName: fullName, Type: shared.RefTypeRemote, SHA: objectName, Remote: RemoteOf(name, remoteNames)}
			if symref != "" {
				ref.IsSymbolic = true
				ref.Target = ShortRefName(symref)
			}
			result.Remotes = append(result.Remotes, ref)
		case strings.HasPrefix(fullName, "refs/tags/"):
			annotated := objectType == "tag"
			sha := objectName
			if annotated && peeled != "" {
				sha = peeled
			}
			ref := shared.Ref{Name: name, FullName: fullName, Type: shared.RefTypeTag, SHA: sha, Annotated: annotated}
			if annotated {
				var parts []string
				for _, p := range []string{subject, strings.TrimRight(body, "\n")} {
					if p != "" {
						parts = append(parts, p)
					}
				}
				ref.TagMessage = strings.TrimRight(strings.Join(parts, "\n\n"), "\n")
			}
			result.Tags = append(result.Tags, ref)
		}
	}
	return result
}

// SortBranches sorts branches HEAD first, then naturally by name.
func SortBranches(branches []shared.Ref) []shared.Ref {
	out := slices.Clone(branches)
	slices.SortStableFunc(out, func(a, b shared.Ref) int {
		if a.IsHead != b.IsHead {
			if a.IsHead {
				return -1
			}
			return 1
		}
		return CompareNatural(a.Name, b.Name)
	})
	return out
}

// SortByName sorts refs naturally by name.
func SortByName(refs []shared.Ref) []shared.Ref {
	out := slices.Clone(refs)
	slices.SortStableFunc(out, func(a, b shared.Ref) int { return CompareNatural(a.Name, b.Name) })
	return out
}

// CompareNatural orders names as Intl.Collator with numeric collation and base sensitivity: case aside, numbers
// by value; names equal so far by their bytes.
func CompareNatural(a, b string) int {
	la, lb := strings.ToLower(a), strings.ToLower(b)
	i, j := 0, 0
	for i < len(la) && j < len(lb) {
		ca, cb := la[i], lb[j]
		if isDigit(ca) && isDigit(cb) {
			si, sj := i, j
			for i < len(la) && isDigit(la[i]) {
				i++
			}
			for j < len(lb) && isDigit(lb[j]) {
				j++
			}
			na, nb := strings.TrimLeft(la[si:i], "0"), strings.TrimLeft(lb[sj:j], "0")
			if len(na) != len(nb) {
				return len(na) - len(nb)
			}
			if c := strings.Compare(na, nb); c != 0 {
				return c
			}
			continue
		}
		if ca != cb {
			return int(ca) - int(cb)
		}
		i++
		j++
	}
	if c := (len(la) - i) - (len(lb) - j); c != 0 {
		return c
	}
	return strings.Compare(a, b)
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

// ParseStashList reads git stash list in StashFormat.
func ParseStashList(out string) []shared.Stash {
	stashes := []shared.Stash{}
	var lines []string
	for _, l := range strings.Split(out, "\n") {
		if l != "" {
			lines = append(lines, l)
		}
	}
	for lineIndex, line := range lines {
		f := strings.Split(line, "\x00")
		if len(f) < 5 {
			continue
		}
		sha, selector, parents, date := f[0], f[1], f[2], f[3]
		subject := strings.Join(f[4:], "\x00")
		index := lineIndex
		if m := stashIndexRe.FindStringSubmatch(selector); m != nil {
			if n, err := strconv.Atoi(m[1]); err == nil {
				index = n
			}
		}
		base := ""
		if ps := strings.Fields(parents); len(ps) > 0 {
			base = ps[0]
		}
		when, _ := strconv.ParseInt(date, 10, 64)
		st := shared.Stash{Index: index, Ref: "stash@{" + strconv.Itoa(index) + "}", SHA: sha, BaseSHA: base, Message: subject, Date: when}
		if b, ok := ParseStashBranch(subject); ok {
			st.Branch = b
		}
		stashes = append(stashes, st)
	}
	return stashes
}

var (
	stashIndexRe   = regexp.MustCompile(`\{(\d+)\}`)
	stashBranchRe  = regexp.MustCompile(`^(?:WIP on|On) (.+?): `)
	stashBranch2Re = regexp.MustCompile(`^(?:WIP on|On) (.+?):?$`)
)

// ParseStashBranch reads the branch a stash was made on from its subject.
func ParseStashBranch(subject string) (string, bool) {
	m := stashBranchRe.FindStringSubmatch(subject)
	if m == nil {
		m = stashBranch2Re.FindStringSubmatch(subject)
	}
	if m == nil {
		return "", false
	}
	b := strings.TrimSpace(m[1])
	if b == "" || b == "(no branch)" {
		return "", false
	}
	return b, true
}

// ParseRemotesVerbose reads git remote -v.
func ParseRemotesVerbose(out string) []shared.RemoteInfo {
	var order []string
	byName := map[string]*shared.RemoteInfo{}
	for _, line := range strings.Split(out, "\n") {
		m := remoteVerboseRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		name, url, kind := m[1], m[2], m[3]
		r, ok := byName[name]
		if !ok {
			r = &shared.RemoteInfo{Name: name}
			byName[name] = r
			order = append(order, name)
		}
		if kind == "fetch" && r.FetchURL == "" {
			r.FetchURL = url
		}
		if kind == "push" && r.PushURL == "" {
			r.PushURL = url
		}
	}
	remotes := []shared.RemoteInfo{}
	for _, name := range order {
		r := byName[name]
		if r.PushURL == "" {
			r.PushURL = r.FetchURL
		}
		if r.FetchURL == "" {
			r.FetchURL = r.PushURL
		}
		remotes = append(remotes, *r)
	}
	return remotes
}

var remoteVerboseRe = regexp.MustCompile(`^(\S+)\t(.*?)\s+\((fetch|push)\)\s*$`)

// ParseSubmoduleStatus reads git submodule status.
func ParseSubmoduleStatus(out string) []SubmoduleStatusEntry {
	// not ported
	return nil
}

// ParseGitmodulesConfig reads git config -z --get-regexp of .gitmodules: each submodule's path and URL.
func ParseGitmodulesConfig(out string) []GitmodulesEntry {
	// not ported
	return nil
}

// BuildSubmodules joins submodule status with .gitmodules; includeUnlisted adds those status does not list.
func BuildSubmodules(status []SubmoduleStatusEntry, urls []GitmodulesEntry, includeUnlisted bool) []shared.Submodule {
	// not ported
	return nil
}

// ParseBlamePorcelain reads git blame --porcelain.
func ParseBlamePorcelain(out string) []shared.BlameLine {
	// not ported
	return nil
}

// ParseUnifiedDiff reads git diff output: files, hunks, renames, modes, binaries and combined diffs of unmerged paths.
func ParseUnifiedDiff(text string, opts ParseDiffOptions) []shared.FileDiff {
	// not ported
	return nil
}

// ParseGitHeaderPaths reads the two paths of a "diff --git" header.
func ParseGitHeaderPaths(rest string) (old, new string) {
	// not ported
	return "", ""
}

// CoalesceTypeChanges merges a deletion and an addition of the same path into a type change.
func CoalesceTypeChanges(files []shared.FileDiff) []shared.FileDiff {
	// not ported
	return nil
}

// EmptyFileDiff is the diff of a file with no hunks.
func EmptyFileDiff(path string, status shared.FileStatusCode, oldPath string) shared.FileDiff {
	// not ported
	return shared.FileDiff{}
}

// ReflogFormat is git log -g --date=unix's format: ref and time (%gD), commit, git's words for the move, subject,
// author.
const ReflogFormat = "%gD%x00%H%x00%gs%x00%s%x00%an"

// LostFormat is git log's format of a lost commit.
const LostFormat = "%H%x00%P%x00%s%x00%an%x00%ae%x00%ct"

// RawMove is an entry of a reflog.
type RawMove struct {
	// Ref is the reflog it is in: "HEAD" or "refs/heads/main".
	Ref  string
	SHA  string
	Date int64
	// Move is git's words ("reset: moving to HEAD~3").
	Move    string
	Subject string
	Author  string
}

// GroupInput is what GroupLostCommits groups.
type GroupInput struct {
	Moves    []RawMove
	Lost     []shared.LostCommit
	Branches map[string]bool
	// ExpireDays is how long git keeps lost commits (nil: never expire).
	ExpireDays *int
	Now        int64
}

// ParseReflog reads lines of ReflogFormat, in git's order (each reflog newest first).
func ParseReflog(out string) []RawMove {
	// not ported
	return nil
}

// ParseLostCommits reads lines of LostFormat.
func ParseLostCommits(out string) []shared.LostCommit {
	// not ported
	return nil
}

// DescribeMove tells what a reflog move did, in words.
func DescribeMove(move string) (shared.ReflogKind, string) {
	// not ported
	return "", ""
}

// GroupLostCommits groups lost commits by what left them behind (a reset, a deleted branch, a detached HEAD, a
// rewrite); CanMoveBack is left for the caller.
func GroupLostCommits(in GroupInput) []shared.LostGroup {
	// not ported
	return nil
}

// ExpireDays reads gc.reflogExpireUnreachable: how many days git keeps lost commits (nil: never); 30 when unset or
// unreadable.
func ExpireDays(value *string) *int {
	// not ported
	return nil
}
