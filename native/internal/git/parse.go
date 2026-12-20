// Package git runs git for Adar and reads what it prints. It mirrors src/main/git of the Electron app: the
// parsers of git's output (parse.go), then the read and write sides.
package git

import (
	"regexp"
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
	// not ported
	return nil
}

// ParseLogRecord reads one commit of LogFormat.
func ParseLogRecord(record string) (shared.Commit, bool) {
	// not ported
	return shared.Commit{}, false
}

// ParseNumstatZ reads git diff --numstat -z, renames and binaries included.
func ParseNumstatZ(out string) []NumstatEntry {
	// not ported
	return nil
}

// StatusFromLetter maps a name-status letter to a file status.
func StatusFromLetter(letter string) shared.FileStatusCode {
	// not ported
	return ""
}

// ParseNameStatusZ reads git diff --name-status -z.
func ParseNameStatusZ(out string) []NameStatusEntry {
	// not ported
	return nil
}

// ParseRawNumstatZ reads git diff --raw --numstat -z: statuses with their counts.
func ParseRawNumstatZ(out string) []shared.FileChange {
	// not ported
	return nil
}

// MergeFileChanges joins name-status entries with their numstat counts.
func MergeFileChanges(nameStatus []NameStatusEntry, numstat []NumstatEntry) []shared.FileChange {
	// not ported
	return nil
}

// Totals adds up the lines files add and delete.
func Totals(files []shared.FileChange) (additions, deletions int) {
	// not ported
	return 0, 0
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
	// not ported
	return nil
}

// ParseAheadBehind reads "<ahead> <behind>" or "[gone]".
func ParseAheadBehind(value string) (TrackInfo, bool) {
	// not ported
	return TrackInfo{}, false
}

// ApplyTracking sets ahead, behind and gone on the branches that have an upstream.
func ApplyTracking(branches []shared.Ref, tracking map[string]TrackInfo) {
	// not ported
}

// ParseTrack reads %(upstream:track): "[ahead 2, behind 1]", "[ahead 2]", "[behind 1]", "[gone]".
func ParseTrack(track string) TrackInfo {
	// not ported
	return TrackInfo{}
}

// ShortRefName shortens refs/heads/x, refs/remotes/x and refs/tags/x to x.
func ShortRefName(fullName string) string {
	// not ported
	return ""
}

// RemoteOf returns the remote of a remote branch, the longest known name first (remote names may hold slashes).
func RemoteOf(shortName string, remoteNames []string) string {
	// not ported
	return ""
}

// ParseForEachRef reads for-each-ref output in ForEachRefFormat.
func ParseForEachRef(out string, remoteNames []string) ParsedRefs {
	// not ported
	return ParsedRefs{}
}

// SortBranches sorts branches HEAD first, then naturally by name.
func SortBranches(branches []shared.Ref) []shared.Ref {
	// not ported
	return nil
}

// SortByName sorts refs naturally by name.
func SortByName(refs []shared.Ref) []shared.Ref {
	// not ported
	return nil
}

// ParseStashList reads git stash list in StashFormat.
func ParseStashList(out string) []shared.Stash {
	// not ported
	return nil
}

// ParseStashBranch reads the branch a stash was made on from its subject.
func ParseStashBranch(subject string) (string, bool) {
	// not ported
	return "", false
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
