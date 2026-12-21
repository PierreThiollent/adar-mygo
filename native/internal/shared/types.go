// Package shared holds what every part of Adar agrees on: the domain types, the settings, the API contract
// between the UI and the backend, the errors, and the pure helpers on them (it mirrors src/shared of the
// Electron app). Everything here is JSON-serialisable with the field names the Electron app writes.
package shared

import "encoding/json"

// UnixSeconds is a Unix timestamp in seconds, as git reports it.
type UnixSeconds = int64

// RepoOperationState is the operation a repository is in the middle of.
type RepoOperationState string

// The operations a repository can be in the middle of.
const (
	RepoOperationStateNone              RepoOperationState = "none"
	RepoOperationStateMerge             RepoOperationState = "merge"
	RepoOperationStateRebase            RepoOperationState = "rebase"
	RepoOperationStateRebaseInteractive RepoOperationState = "rebase-interactive"
	RepoOperationStateCherryPick        RepoOperationState = "cherry-pick"
	RepoOperationStateRevert            RepoOperationState = "revert"
	RepoOperationStateBisect            RepoOperationState = "bisect"
	RepoOperationStateAm                RepoOperationState = "am"
)

// HeadInfo is where HEAD is.
type HeadInfo struct {
	// SHA is the commit HEAD points at; nil on an unborn branch (fresh repository).
	SHA *string `json:"sha"`
	// Branch is the short branch name ("main"), nil when detached.
	Branch   *string `json:"branch"`
	Detached bool    `json:"detached"`
	// Unborn is true when the current branch has no commits yet.
	Unborn bool `json:"unborn"`
}

// RemoteInfo is a remote of a repository.
type RemoteInfo struct {
	Name     string `json:"name"`
	FetchURL string `json:"fetchUrl"`
	PushURL  string `json:"pushUrl"`
}

// RepoWSL says that a repository is inside WSL (Windows) and run by its distribution's git.
type RepoWSL struct {
	Distro string `json:"distro"`
	// GitVersion is `git version` there, '' when unknown.
	GitVersion string `json:"gitVersion"`
}

// RepoInfo describes an open repository.
type RepoInfo struct {
	// Path is the absolute path of the worktree root (git rev-parse --show-toplevel).
	Path string `json:"path"`
	// Name is the base name of Path.
	Name string `json:"name"`
	// GitDir is the absolute path of the .git directory.
	GitDir  string             `json:"gitDir"`
	IsBare  bool               `json:"isBare"`
	Head    HeadInfo           `json:"head"`
	State   RepoOperationState `json:"state"`
	Remotes []RemoteInfo       `json:"remotes"`
	// MainWorktree is, for a linked worktree, the main worktree's root; nil for the main one (or without worktrees).
	MainWorktree *string `json:"mainWorktree,omitempty"`
	// KeptBranches are the branch names and patterns ("env/*") Clean up branches never offers (git config adar.keepBranch).
	KeptBranches []string `json:"keptBranches,omitempty"`
	// WSL is set on Windows for a repository inside WSL.
	WSL *RepoWSL `json:"wsl,omitempty"`
}

// Worktree is a worktree of the repository (getWorktrees).
type Worktree struct {
	// Path is the absolute path of its folder.
	Path string `json:"path"`
	// Name is the folder name.
	Name string `json:"name"`
	// Branch is the checked-out branch, nil when HEAD is detached or the worktree is bare.
	Branch *string `json:"branch"`
	SHA    *string `json:"sha"`
	// IsMain marks the repository's own folder (the first worktree git lists).
	IsMain bool `json:"isMain"`
	// IsCurrent marks the worktree the request was made from.
	IsCurrent bool `json:"isCurrent"`
	Detached  bool `json:"detached"`
	// Locked: git keeps it even when its folder is unreachable (git worktree lock).
	Locked bool `json:"locked"`
	// Missing: its folder is gone, git would forget it on prune.
	Missing bool `json:"missing"`
	// Changes is the number of files with changes, nil when not read (missing, bare).
	Changes *int `json:"changes"`
	// ChangedFiles are the first few changed files, by path.
	ChangedFiles []string `json:"changedFiles"`
}

// CleanupBranch is a branch as "Clean up branches" sees it (getBranchCleanup).
type CleanupBranch struct {
	// Name is the local branch name, or the branch's name on the remote ("feat/x", not "origin/feat/x").
	Name string `json:"name"`
	SHA  string `json:"sha"`
	// Merged: all its commits are in the base branch (the local one or the remote's).
	Merged bool `json:"merged"`
	// Unique counts, for local branches whose upstream is gone, the commits that are in no other local or remote
	// branch (0 otherwise).
	Unique int `json:"unique"`
	// Subject is its last commit's.
	Subject string `json:"subject"`
	// Date is the committer date of its last commit (unix seconds).
	Date UnixSeconds `json:"date"`
}

// LocalCleanupBranch is a local branch for Clean up branches: a CleanupBranch with its upstream and worktree.
type LocalCleanupBranch struct {
	CleanupBranch
	Upstream     *string `json:"upstream"`
	UpstreamGone bool    `json:"upstreamGone"`
	IsHead       bool    `json:"isHead"`
	Worktree     *string `json:"worktree,omitempty"`
}

// BranchCleanupInfo is what Clean up branches compares.
type BranchCleanupInfo struct {
	// Base is the branch everything is compared with ("main").
	Base string `json:"base"`
	// BaseRefs are the refs the base was found as ("refs/heads/main", "refs/remotes/origin/main"); empty when it
	// exists nowhere.
	BaseRefs []string             `json:"baseRefs"`
	Local    []LocalCleanupBranch `json:"local"`
	// Remote lists the branches of RemoteName (its HEAD left out).
	Remote     []CleanupBranch `json:"remote"`
	RemoteName *string         `json:"remoteName"`
}

// ReflogKind is what a reflog entry did, from git's own words for it.
type ReflogKind string

// The kinds of reflog entries.
const (
	ReflogKindCommit     ReflogKind = "commit"
	ReflogKindAmend      ReflogKind = "amend"
	ReflogKindReset      ReflogKind = "reset"
	ReflogKindCheckout   ReflogKind = "checkout"
	ReflogKindMerge      ReflogKind = "merge"
	ReflogKindRebase     ReflogKind = "rebase"
	ReflogKindPull       ReflogKind = "pull"
	ReflogKindCherryPick ReflogKind = "cherry-pick"
	ReflogKindRevert     ReflogKind = "revert"
	ReflogKindBranch     ReflogKind = "branch"
	ReflogKindOther      ReflogKind = "other"
)

// ReflogEntry is one move of HEAD or of a branch, newest first (getReflog).
type ReflogEntry struct {
	// SHA is the commit the move led to.
	SHA string `json:"sha"`
	// Date is when the move happened (unix seconds).
	Date UnixSeconds `json:"date"`
	Kind ReflogKind  `json:"kind"`
	// Detail is git's words for the move after its kind: "moving to HEAD~3", "moving from feat to main".
	Detail string `json:"detail"`
	// Subject and Author are the commit's.
	Subject string `json:"subject"`
	Author  string `json:"author"`
	// Lost: no branch, tag or HEAD reaches the commit any more.
	Lost bool `json:"lost"`
}

// LostCommit is a commit no branch, tag or HEAD reaches any more.
type LostCommit struct {
	SHA     string   `json:"sha"`
	Parents []string `json:"parents"`
	Subject string   `json:"subject"`
	Author  string   `json:"author"`
	Email   string   `json:"email"`
	// Date is the committer date (unix seconds).
	Date UnixSeconds `json:"date"`
}

// LostGroupKind is what left lost commits behind.
type LostGroupKind string

// What can leave commits behind: a reset, a deleted branch, work on a detached HEAD, a rewrite (amend, rebase), or something else.
const (
	LostGroupKindReset     LostGroupKind = "reset"
	LostGroupKindDeleted   LostGroupKind = "deleted"
	LostGroupKindDetached  LostGroupKind = "detached"
	LostGroupKindRewritten LostGroupKind = "rewritten"
	LostGroupKindOther     LostGroupKind = "other"
)

// LostGroup is lost commits left behind together.
type LostGroup struct {
	Kind LostGroupKind `json:"kind"`
	// Branch is the branch that was reset or deleted.
	Branch *string `json:"branch"`
	// Date is when the commits were left behind (unix seconds).
	Date UnixSeconds `json:"date"`
	// Move is git's words for that move ("reset: moving to HEAD~3"), or '' when no reflog says.
	Move string `json:"move"`
	// To is where the move went.
	To *string `json:"to"`
	// Commits are newest first; the first is the one the branch or HEAD was on.
	Commits []LostCommit `json:"commits"`
	// DaysLeft is the days before git may forget them, nil when it never does.
	DaysLeft *int `json:"daysLeft"`
	// CanMoveBack (reset): the branch can go back to the first commit without losing any (it is an ancestor of it).
	CanMoveBack bool `json:"canMoveBack"`
	// CanRestore (deleted): no branch has that name now, so it can come back as it was.
	CanRestore bool `json:"canRestore"`
}

// LostCommits are the lost commits of a repository, grouped.
type LostCommits struct {
	Groups []LostGroup `json:"groups"`
	// ExpireDays is how long git keeps lost commits in the reflog (gc.reflogExpireUnreachable), nil: forever.
	ExpireDays *int `json:"expireDays"`
}

// DanglingCommit is a commit that no reflog remembers either (findDanglingCommits).
type DanglingCommit struct {
	SHA     string      `json:"sha"`
	Subject string      `json:"subject"`
	Author  string      `json:"author"`
	Date    UnixSeconds `json:"date"`
	// Stash: it looks like a dropped stash ("WIP on main: …").
	Stash bool `json:"stash"`
}

// RefType is the kind of a ref.
type RefType string

// The kinds of refs.
const (
	RefTypeBranch RefType = "branch"
	RefTypeRemote RefType = "remote"
	RefTypeTag    RefType = "tag"
)

// Ref is a branch, a remote branch or a tag.
type Ref struct {
	// Name is the short name: "main", "origin/main", "v1.0.0".
	Name string `json:"name"`
	// FullName is "refs/heads/main", "refs/remotes/origin/main", "refs/tags/v1.0.0".
	FullName string  `json:"fullName"`
	Type     RefType `json:"type"`
	// SHA is the commit the ref points at (annotated tags are peeled to their commit).
	SHA string `json:"sha"`
	// IsHead (local branches): it is the checked-out branch.
	IsHead bool `json:"isHead,omitempty"`
	// Upstream (local branches) is the short upstream name, e.g. "origin/main".
	Upstream string `json:"upstream,omitempty"`
	// UpstreamGone (local branches): an upstream is configured but the remote branch no longer exists.
	UpstreamGone bool `json:"upstreamGone,omitempty"`
	// Worktree (local branches checked out in another worktree) is that worktree's path.
	Worktree string `json:"worktree,omitempty"`
	// Ahead and Behind (local branches) count the commits ahead of / behind the upstream.
	Ahead  *int `json:"ahead,omitempty"`
	Behind *int `json:"behind,omitempty"`
	// Remote (remote branches) is the remote's name ("origin").
	Remote string `json:"remote,omitempty"`
	// IsSymbolic (remote branches) marks "origin/HEAD" style symbolic refs.
	IsSymbolic bool `json:"isSymbolic,omitempty"`
	// Target (symbolic remote refs) is the branch they point to, e.g. "origin/main" (the remote's default branch).
	Target string `json:"target,omitempty"`
	// Annotated and TagMessage are for tags.
	Annotated  bool   `json:"annotated,omitempty"`
	TagMessage string `json:"tagMessage,omitempty"`
}

// Stash is an entry of the stash.
type Stash struct {
	// Index is 0 for stash@{0}.
	Index int `json:"index"`
	// Ref is "stash@{0}".
	Ref string `json:"ref"`
	SHA string `json:"sha"`
	// BaseSHA is the commit the stash was created on top of (first parent).
	BaseSHA string `json:"baseSha"`
	Message string `json:"message"`
	// Branch is parsed from "WIP on <branch>:" / "On <branch>:" when available.
	Branch string      `json:"branch,omitempty"`
	Date   UnixSeconds `json:"date"`
}

// SubmoduleStatus is the state of a submodule.
type SubmoduleStatus string

// The states of a submodule.
const (
	SubmoduleStatusInitialized   SubmoduleStatus = "initialized"
	SubmoduleStatusUninitialized SubmoduleStatus = "uninitialized"
	SubmoduleStatusModified      SubmoduleStatus = "modified"
	SubmoduleStatusConflict      SubmoduleStatus = "conflict"
)

// Submodule is a submodule of the repository.
type Submodule struct {
	Path   string          `json:"path"`
	URL    string          `json:"url"`
	SHA    *string         `json:"sha"`
	Status SubmoduleStatus `json:"status"`
}

// WorktreeHead is another worktree whose HEAD is detached. `git log --all` walks every worktree's HEAD, so the
// commits it is on show in the graph even when no branch holds them: the graph names it at that commit.
type WorktreeHead struct {
	// Path is the absolute path of its folder.
	Path string `json:"path"`
	// Name is the folder name.
	Name string `json:"name"`
	SHA  string `json:"sha"`
	// Missing: its folder is gone (git still keeps its HEAD until the worktree is pruned).
	Missing bool `json:"missing"`
}

// RefsResult is every ref of a repository (getRefs).
type RefsResult struct {
	Head       HeadInfo    `json:"head"`
	Branches   []Ref       `json:"branches"`
	Remotes    []Ref       `json:"remotes"`
	Tags       []Ref       `json:"tags"`
	Stashes    []Stash     `json:"stashes"`
	Submodules []Submodule `json:"submodules"`
	// WorktreeHeads are the other worktrees whose HEAD is detached; absent when there are none.
	WorktreeHeads []WorktreeHead `json:"worktreeHeads,omitempty"`
}

// Commit is a commit as the graph shows it.
type Commit struct {
	SHA            string      `json:"sha"`
	ShortSHA       string      `json:"shortSha"`
	Parents        []string    `json:"parents"`
	AuthorName     string      `json:"authorName"`
	AuthorEmail    string      `json:"authorEmail"`
	AuthorDate     UnixSeconds `json:"authorDate"`
	CommitterName  string      `json:"committerName"`
	CommitterEmail string      `json:"committerEmail"`
	CommitterDate  UnixSeconds `json:"committerDate"`
	// Subject is the first line of the message.
	Subject string `json:"subject"`
	// Body is the remainder of the message (may be empty).
	Body string `json:"body"`
}

// LogOptions selects the commits getLog returns.
type LogOptions struct {
	// MaxCount defaults to 2000.
	MaxCount int `json:"maxCount,omitempty"`
	Skip     int `json:"skip,omitempty"`
	// Revisions restricts the log to these revisions instead of --all.
	Revisions []string `json:"revisions,omitempty"`
	// Path keeps only commits touching this path (following renames for a single file).
	Path string `json:"path,omitempty"`
	// Search filters the commits.
	Search *CommitSearch `json:"search,omitempty"`
}

// CommitSearchMode is what a commit search looks at.
type CommitSearchMode string

// The commit search modes.
const (
	// CommitSearchMessage uses --grep.
	CommitSearchMessage CommitSearchMode = "message"
	// CommitSearchAuthor uses --author.
	CommitSearchAuthor CommitSearchMode = "author"
	// CommitSearchSHA matches a prefix of the sha.
	CommitSearchSHA CommitSearchMode = "sha"
	// CommitSearchContent uses -G (pickaxe regex).
	CommitSearchContent CommitSearchMode = "content"
	// CommitSearchPath uses -- <path>.
	CommitSearchPath CommitSearchMode = "path"
)

// CommitSearch is a search filter for the log.
type CommitSearch struct {
	Text string           `json:"text"`
	Mode CommitSearchMode `json:"mode"`
}

// CommitPage is a page of the log.
type CommitPage struct {
	Commits []Commit `json:"commits"`
	// HasMore is true when more commits are available past this page.
	HasMore bool `json:"hasMore"`
}

// FileStatusCode is what happened to a file.
type FileStatusCode string

// The file statuses.
const (
	FileStatusAdded      FileStatusCode = "added"
	FileStatusModified   FileStatusCode = "modified"
	FileStatusDeleted    FileStatusCode = "deleted"
	FileStatusRenamed    FileStatusCode = "renamed"
	FileStatusCopied     FileStatusCode = "copied"
	FileStatusUntracked  FileStatusCode = "untracked"
	FileStatusTypechange FileStatusCode = "typechange"
	FileStatusConflicted FileStatusCode = "conflicted"
)

// FileChange is a changed file.
type FileChange struct {
	// Path is relative to the repository root (the new path for renames).
	Path string `json:"path"`
	// OldPath is the previous path for renames and copies.
	OldPath   string         `json:"oldPath,omitempty"`
	Status    FileStatusCode `json:"status"`
	Additions *int           `json:"additions,omitempty"`
	Deletions *int           `json:"deletions,omitempty"`
	Binary    bool           `json:"binary,omitempty"`
}

// ConflictKind is how a file is in conflict.
type ConflictKind string

// The kinds of conflicts.
const (
	ConflictBothModified  ConflictKind = "both-modified"
	ConflictBothAdded     ConflictKind = "both-added"
	ConflictBothDeleted   ConflictKind = "both-deleted"
	ConflictAddedByUs     ConflictKind = "added-by-us"
	ConflictAddedByThem   ConflictKind = "added-by-them"
	ConflictDeletedByUs   ConflictKind = "deleted-by-us"
	ConflictDeletedByThem ConflictKind = "deleted-by-them"
)

// ConflictFile is a file in conflict.
type ConflictFile struct {
	Path string       `json:"path"`
	Kind ConflictKind `json:"kind"`
}

// WorkingStatus is the state of the working tree and the index.
type WorkingStatus struct {
	Staged []FileChange `json:"staged"`
	// Unstaged holds unstaged modifications AND untracked files (status untracked).
	Unstaged   []FileChange   `json:"unstaged"`
	Conflicted []ConflictFile `json:"conflicted"`
	Branch     *string        `json:"branch"`
	Upstream   *string        `json:"upstream"`
	Ahead      int            `json:"ahead"`
	Behind     int            `json:"behind"`
}

// CommitDetails is a commit with its changed files.
type CommitDetails struct {
	Commit    Commit       `json:"commit"`
	Files     []FileChange `json:"files"`
	Additions int          `json:"additions"`
	Deletions int          `json:"deletions"`
}

// DiffLineType is the kind of a diff line.
type DiffLineType string

// The kinds of diff lines.
const (
	DiffLineContext DiffLineType = "context"
	DiffLineAdd     DiffLineType = "add"
	DiffLineDel     DiffLineType = "del"
)

// DiffLine is a line of a diff hunk.
type DiffLine struct {
	Type DiffLineType `json:"type"`
	// Content is the line WITHOUT the leading +/-/space marker and without its newline.
	Content string `json:"content"`
	OldLine *int   `json:"oldLine"`
	NewLine *int   `json:"newLine"`
	// NoNewline: git printed "\ No newline at end of file" right after this line.
	NoNewline bool `json:"noNewline,omitempty"`
	// CRLF: the original line ended with "\r\n"; Content excludes the "\r" (patch builders must add it back).
	CRLF bool `json:"crlf,omitempty"`
}

// DiffHunk is a hunk of a diff.
type DiffHunk struct {
	// Header is the full "@@ -a,b +c,d @@ section" line.
	Header   string     `json:"header"`
	OldStart int        `json:"oldStart"`
	OldLines int        `json:"oldLines"`
	NewStart int        `json:"newStart"`
	NewLines int        `json:"newLines"`
	Lines    []DiffLine `json:"lines"`
}

// FileDiff is the diff of one file.
type FileDiff struct {
	Path    string         `json:"path"`
	OldPath string         `json:"oldPath,omitempty"`
	Status  FileStatusCode `json:"status"`
	Binary  bool           `json:"binary"`
	// IsImage is set for common image extensions so the UI can show an image diff via getFileContent.
	IsImage bool       `json:"isImage"`
	Hunks   []DiffHunk `json:"hunks"`
	OldMode string     `json:"oldMode,omitempty"`
	NewMode string     `json:"newMode,omitempty"`
	// TooLarge: the diff was too large and its hunks were left out.
	TooLarge bool `json:"tooLarge,omitempty"`
	// EncodingLossy: the diff text was not valid UTF-8 (legacy encodings), so line-level staging is off to avoid
	// corrupting bytes.
	EncodingLossy bool `json:"encodingLossy,omitempty"`
	Additions     int  `json:"additions"`
	Deletions     int  `json:"deletions"`
}

// DiffTargetKind says what a diff compares.
type DiffTargetKind string

// The diff targets.
const (
	// DiffUnstaged is the working tree against the index.
	DiffUnstaged DiffTargetKind = "unstaged"
	// DiffStaged is the index against HEAD.
	DiffStaged DiffTargetKind = "staged"
	// DiffCommit is a commit against its first parent (or the empty tree for a root commit).
	DiffCommit DiffTargetKind = "commit"
	// DiffCompare is any comparison between two revisions.
	DiffCompare DiffTargetKind = "compare"
	// DiffStash is a stash against its base commit (untracked files included).
	DiffStash DiffTargetKind = "stash"
)

// DiffTarget is what getDiff compares (a discriminated union in TS: one struct, Kind says which fields count).
type DiffTarget struct {
	Kind DiffTargetKind `json:"kind"`
	Path string         `json:"path"`
	// SHA is for DiffCommit.
	SHA string `json:"sha,omitempty"`
	// OldPath is for DiffCommit and DiffCompare.
	OldPath string `json:"oldPath,omitempty"`
	// From and To are for DiffCompare.
	From string `json:"from,omitempty"`
	To   string `json:"to,omitempty"`
	// Index is for DiffStash.
	Index *int `json:"index,omitempty"`
}

// DiffOptions tunes a diff.
type DiffOptions struct {
	// Context is the lines of context (3 by default).
	Context          *int `json:"context,omitempty"`
	IgnoreWhitespace bool `json:"ignoreWhitespace,omitempty"`
}

// ContentRev selects a revision for getFileContent: a commit-ish, the index, or the working tree.
type ContentRev string

// The special revisions of getFileContent; any other value is a commit-ish.
const (
	ContentRevIndex    ContentRev = "INDEX"
	ContentRevWorktree ContentRev = "WORKTREE"
)

// FileContent is a file at some revision.
type FileContent struct {
	Path   string     `json:"path"`
	Rev    ContentRev `json:"rev"`
	Exists bool       `json:"exists"`
	Binary bool       `json:"binary"`
	// Text is the UTF-8 text when not Binary.
	Text *string `json:"text,omitempty"`
	// Base64 is the data of binary files up to 10 MB (images).
	Base64 *string `json:"base64,omitempty"`
	Size   int64   `json:"size"`
}

// BlameLine is a line of git blame.
type BlameLine struct {
	LineNo      int         `json:"lineNo"`
	Content     string      `json:"content"`
	SHA         string      `json:"sha"`
	AuthorName  string      `json:"authorName"`
	AuthorEmail string      `json:"authorEmail"`
	AuthorDate  UnixSeconds `json:"authorDate"`
	Summary     string      `json:"summary"`
	// OrigLineNo is the line number in the commit that introduced it.
	OrigLineNo int `json:"origLineNo"`
}

// ConflictVersions are the versions of a file in conflict. For binary conflicts (Binary) Base, Ours, Theirs and
// Merged are "" when that version exists and nil when absent.
type ConflictVersions struct {
	Path string       `json:"path"`
	Kind ConflictKind `json:"kind"`
	// Base is stage 1 (the common ancestor); nil when absent.
	Base *string `json:"base"`
	// Ours is stage 2 (the current branch, HEAD).
	Ours *string `json:"ours"`
	// Theirs is stage 3 (incoming).
	Theirs *string `json:"theirs"`
	// Merged is the working tree's content (with conflict markers).
	Merged *string `json:"merged"`
	// OursLabel and TheirsLabel are human labels, e.g. "main" and "feature/x".
	OursLabel   string `json:"oursLabel"`
	TheirsLabel string `json:"theirsLabel"`
	Binary      bool   `json:"binary"`
	// NonUTF8: text that is not valid UTF-8 (Binary is also true): only whole-side resolutions are safe.
	NonUTF8 bool `json:"nonUtf8,omitempty"`
	// Symlink: a side is a symbolic link (Binary is also true): only whole-side resolutions are safe.
	Symlink bool `json:"symlink,omitempty"`
}

// ConflictResolutionKind is how a conflict is resolved.
type ConflictResolutionKind string

// The ways to resolve a conflict.
const (
	ResolveOurs    ConflictResolutionKind = "ours"
	ResolveTheirs  ConflictResolutionKind = "theirs"
	ResolveContent ConflictResolutionKind = "content"
	ResolveDelete  ConflictResolutionKind = "delete"
)

// ConflictResolution is how to resolve a conflict (a discriminated union in TS: one struct, Kind says which fields
// count).
type ConflictResolution struct {
	Kind ConflictResolutionKind `json:"kind"`
	// Content is the resolved text (ResolveContent).
	Content string `json:"content,omitempty"`
	// Expected is the working-tree text the editor started from (ResolveContent); the backend refuses if the file
	// changed since.
	Expected *string `json:"expected,omitempty"`
	// ExpectedAbsent: the file was expected not to exist (the TS expected: null); Expected nil and this false
	// check nothing.
	ExpectedAbsent bool `json:"-"`
}

// OperationResult is the result of operations that may stop on conflicts instead of failing.
type OperationResult struct {
	OK bool `json:"ok"`
	// Conflicts are the paths left in conflict (empty when OK).
	Conflicts []string `json:"conflicts"`
	// Message is git's combined output, for toasts.
	Message string `json:"message"`
	// State is the repository's operation state after the command ran.
	State RepoOperationState `json:"state"`
}

// RebaseAction is what an interactive rebase does with a commit.
type RebaseAction string

// The interactive rebase actions.
const (
	RebasePick   RebaseAction = "pick"
	RebaseReword RebaseAction = "reword"
	RebaseEdit   RebaseAction = "edit"
	RebaseSquash RebaseAction = "squash"
	RebaseFixup  RebaseAction = "fixup"
	RebaseDrop   RebaseAction = "drop"
)

// RebaseTodoItem is a line of an interactive rebase's todo list.
type RebaseTodoItem struct {
	Action  RebaseAction `json:"action"`
	SHA     string       `json:"sha"`
	Subject string       `json:"subject"`
	// Message is, for reword, the new full message; for squash, the final message of the combined commit (when
	// several squash items of one run carry a message the last one wins; when none does, messages are combined).
	// Ignored for pick, edit, fixup and drop. The todo must list EVERY commit getRebaseCommits returned ('drop'
	// removes one).
	Message string `json:"message,omitempty"`
}

// RewordInfo says whether (and how) a commit's message can be edited in place (see API.RewordCommit).
type RewordInfo struct {
	Editable bool `json:"editable"`
	// Reason is why it cannot be edited (when Editable is false).
	Reason *string `json:"reason"`
	// IsHead: the commit is HEAD.
	IsHead bool `json:"isHead"`
	// Message is the full current message.
	Message string `json:"message"`
	// Rewritten counts the commits that get recreated: the edited one and every one after it up to HEAD.
	Rewritten int `json:"rewritten"`
	// Branch is the checked-out branch (nil when HEAD is detached).
	Branch *string `json:"branch"`
	// Upstream is the checked-out branch's upstream (origin/main) when it already contains the commit: a force push
	// is needed.
	Upstream *string `json:"upstream"`
	// LocalBranches are the other local branches containing the commit: they keep the original commits.
	LocalBranches []string `json:"localBranches"`
	// RemoteBranches are the other remote-tracking branches containing it (besides Upstream).
	RemoteBranches []string `json:"remoteBranches"`
	// Tags containing the commit keep pointing at the original commits.
	Tags []string `json:"tags"`
}

// RewordResult is the result of rewordCommit.
type RewordResult struct {
	OperationResult
	// NewSHA is the new sha of the edited commit (when OK).
	NewSHA *string `json:"newSha"`
	// PreviousHead is HEAD before the change (for undo).
	PreviousHead *string `json:"previousHead"`
}

// PullMode is how a pull brings commits in.
type PullMode string

// The pull modes.
const (
	PullFFOnly PullMode = "ff-only"
	PullMerge  PullMode = "merge"
	PullRebase PullMode = "rebase"
)

// ResetMode is git reset's mode.
type ResetMode string

// The reset modes.
const (
	ResetSoft  ResetMode = "soft"
	ResetMixed ResetMode = "mixed"
	ResetHard  ResetMode = "hard"
	// ResetKeep is like hard, but keeps local changes (and refuses when one is in the way).
	ResetKeep ResetMode = "keep"
)

// ForcePushMode is whether and how a push forces. The TS type is false | 'with-lease' | 'force': ForcePushOff
// stands for false.
type ForcePushMode string

// The force push modes.
const (
	// ForcePushOff is a push without force (false in TS).
	ForcePushOff       ForcePushMode = ""
	ForcePushWithLease ForcePushMode = "with-lease"
	ForcePushForce     ForcePushMode = "force"
)

// IdentityScope is where an identity's value comes from.
type IdentityScope string

// The scopes of a git identity.
const (
	ScopeLocal  IdentityScope = "local"
	ScopeGlobal IdentityScope = "global"
	ScopeSystem IdentityScope = "system"
	ScopeNone   IdentityScope = "none"
)

// Identity is git's user.name and user.email.
type Identity struct {
	Name  string `json:"name"`
	Email string `json:"email"`
	// Scope is where the effective value comes from.
	Scope IdentityScope `json:"scope"`
}

// RecentRepo is a repository opened lately.
type RecentRepo struct {
	Path string `json:"path"`
	Name string `json:"name"`
	// LastOpened is in milliseconds since the epoch.
	LastOpened int64 `json:"lastOpened"`
}

// TabGroupColor is a Basoa colour a tab group can take (theme tokens --group-<colour>).
type TabGroupColor string

// The Basoa colours of tab groups.
const (
	TabGroupColorFern    TabGroupColor = "fern"
	TabGroupColorMoss    TabGroupColor = "moss"
	TabGroupColorSea     TabGroupColor = "sea"
	TabGroupColorHeather TabGroupColor = "heather"
	TabGroupColorEmber   TabGroupColor = "ember"
	TabGroupColorSun     TabGroupColor = "sun"
	TabGroupColorBone    TabGroupColor = "bone"
	TabGroupColorMist    TabGroupColor = "mist"
)

// TabGroupColors are the colours a tab group can take: the Basoa lanes plus bone and mist.
var TabGroupColors = []TabGroupColor{TabGroupColorFern, TabGroupColorMoss, TabGroupColorSea, TabGroupColorHeather, TabGroupColorEmber, TabGroupColorSun, TabGroupColorBone, TabGroupColorMist}

// CustomGroupColor is a colour picked by hand, as lower-case #rrggbb (each theme draws it lighter or deeper: see
// groupcolor.go).
type CustomGroupColor string

// GroupColor is a tab group's colour: a Basoa one by name (a TabGroupColor), or a custom one (a CustomGroupColor).
type GroupColor string

// LegacyGroupColors maps the group colours saved by Adar 0.4 and earlier to the closest Basoa colour.
var LegacyGroupColors = map[string]TabGroupColor{
	"grey":   TabGroupColorMist,
	"blue":   TabGroupColorSea,
	"red":    TabGroupColorEmber,
	"yellow": TabGroupColorSun,
	"green":  TabGroupColorFern,
	"pink":   TabGroupColorHeather,
	"purple": TabGroupColorHeather,
	"cyan":   TabGroupColorMoss,
	"orange": TabGroupColorEmber,
}

// TabGroup is a named set of repositories shown together in the tab bar (e.g. a project's api, app and landing).
type TabGroup struct {
	ID    string     `json:"id"`
	Name  string     `json:"name"`
	Color GroupColor `json:"color"`
	// Repos are the repository paths (as opened), in tab order. A repository belongs to one group at most; the
	// group is kept when its tabs are closed, so the whole set can be reopened at once.
	Repos []string `json:"repos"`
	// Collapsed: only the group's chip (and its active tab) is shown.
	Collapsed bool `json:"collapsed"`
	// Folder is where the group's own terminals start; the folder its repositories share when empty.
	Folder string `json:"folder,omitempty"`
}

// FoundRepo is a Git repository found directly inside a folder (see API.FindRepositories).
type FoundRepo struct {
	Path string `json:"path"`
	Name string `json:"name"`
}

// ThemeSetting is the theme the user chose.
type ThemeSetting string

// The theme settings.
const (
	ThemeDark   ThemeSetting = "dark"
	ThemeLight  ThemeSetting = "light"
	ThemeSystem ThemeSetting = "system"
)

// DiffViewMode is how a diff is laid out: unified = one column with +/- lines; split = old and new side by side.
type DiffViewMode string

// The diff layouts.
const (
	DiffViewUnified DiffViewMode = "unified"
	DiffViewSplit   DiffViewMode = "split"
)

// ImageDiffMode is how a changed image is compared: next to each other, cut by a line, faded one into the other,
// or only what changed.
type ImageDiffMode string

// The image comparisons.
const (
	ImageDiffSide       ImageDiffMode = "side"
	ImageDiffSwipe      ImageDiffMode = "swipe"
	ImageDiffOnion      ImageDiffMode = "onion"
	ImageDiffDifference ImageDiffMode = "difference"
)

// DateFormat is how dates are written.
type DateFormat string

// The date formats.
const (
	DateRelative DateFormat = "relative"
	DateAbsolute DateFormat = "absolute"
)

// GithubAuthMode is how GitHub pull requests are on: off (""), with the GitHub CLI's sign-in ('gh'), a stored
// personal access token ('token') or a sign-in from the browser ('browser').
type GithubAuthMode string

// The GitHub sign-ins of the settings.
const (
	GithubAuthOff     GithubAuthMode = ""
	GithubAuthGH      GithubAuthMode = "gh"
	GithubAuthToken   GithubAuthMode = "token"
	GithubAuthBrowser GithubAuthMode = "browser"
)

// BitbucketAuthMode is how Bitbucket Cloud pull requests are on: off ("") or with an API token stored encrypted
// ('token').
type BitbucketAuthMode string

// The Bitbucket Cloud sign-ins of the settings.
const (
	BitbucketAuthOff   BitbucketAuthMode = ""
	BitbucketAuthToken BitbucketAuthMode = "token"
)

// GraphColumns says which columns the graph shows.
type GraphColumns struct {
	Author bool `json:"author"`
	Date   bool `json:"date"`
	SHA    bool `json:"sha"`
}

// AppSettings are the user's settings (settings.json).
type AppSettings struct {
	Theme ThemeSetting `json:"theme"`
	// AccentColor is a custom opaque accent in #rrggbb; empty uses Basoa.
	AccentColor string `json:"accentColor,omitempty"`
	// AutoFetchMinutes is the auto-fetch interval in minutes; 0 disables it.
	AutoFetchMinutes int      `json:"autoFetchMinutes"`
	DefaultPullMode  PullMode `json:"defaultPullMode"`
	// Gravatar loads Gravatar avatars (needs the network). Initials are used otherwise.
	Gravatar bool `json:"gravatar"`
	// ProviderAvatars shows authors' pictures from GitHub, GitLab or Bitbucket for repositories whose pull requests
	// are on (after Gravatar).
	ProviderAvatars bool         `json:"providerAvatars"`
	DateFormat      DateFormat   `json:"dateFormat"`
	DiffViewMode    DiffViewMode `json:"diffViewMode"`
	// WrapLongLines wraps text in the editor and diff views without changing the file.
	WrapLongLines bool `json:"wrapLongLines"`
	// DiffFullFile shows the whole file instead of only the changed hunks (both layouts).
	DiffFullFile bool `json:"diffFullFile"`
	// ImageDiffMode is the way changed images open: the one used last.
	ImageDiffMode ImageDiffMode `json:"imageDiffMode"`
	// ImageDiffIgnoreAntialiasing leaves anti-aliased edges out of image comparisons (they differ between machines).
	ImageDiffIgnoreAntialiasing bool `json:"imageDiffIgnoreAntialiasing"`
	DiffIgnoreWhitespace        bool `json:"diffIgnoreWhitespace"`
	DiffContextLines            int  `json:"diffContextLines"`
	// GraphPageSize is the commits loaded per page in the graph.
	GraphPageSize int `json:"graphPageSize"`
	// Zoom is the UI zoom factor (1 = 100%).
	Zoom float64 `json:"zoom"`
	// EditorCommand is the shell command of "Open in editor", e.g. "code" or "cursor". Empty: the system's default.
	EditorCommand string `json:"editorCommand"`
	// TerminalApp is "Terminal", "iTerm", "Warp"… (Open in External Terminal).
	TerminalApp string `json:"terminalApp"`
	// TerminalLaunchers are the programs a new terminal inside Adar can start with, besides the shell.
	TerminalLaunchers []TerminalLauncher `json:"terminalLaunchers"`
	// TerminalAgentState starts the agents Adar knows so that they say what they are doing (a tab's dot, its
	// notifications).
	TerminalAgentState bool `json:"terminalAgentState"`
	// TerminalFontFamily is the terminals' font; '' is Geist Mono, the bundled one.
	TerminalFontFamily  string         `json:"terminalFontFamily"`
	TerminalFontSize    float64        `json:"terminalFontSize"`
	TerminalCursor      TerminalCursor `json:"terminalCursor"`
	TerminalCursorBlink bool           `json:"terminalCursorBlink"`
	// TerminalScrollback is the lines of output kept per terminal.
	TerminalScrollback int `json:"terminalScrollback"`
	// TerminalOptionAsMeta (macOS): Option sends Meta (Alt) instead of typing its characters.
	TerminalOptionAsMeta bool `json:"terminalOptionAsMeta"`
	// TerminalPressAndHold (macOS): holding a letter offers its accents, as in the Mac's text fields (while the
	// Mac's own is on); off, it repeats.
	TerminalPressAndHold bool `json:"terminalPressAndHold"`
	TerminalCopyOnSelect bool `json:"terminalCopyOnSelect"`
	// TerminalDimUnfocused draws panes without focus dimmer.
	TerminalDimUnfocused bool `json:"terminalDimUnfocused"`
	// TerminalConfirmClose asks before closing a terminal with a program running in it.
	TerminalConfirmClose bool `json:"terminalConfirmClose"`
	// TerminalShellIntegration: zsh tells Adar the folder it is in (a new pane starts where its neighbour is).
	TerminalShellIntegration bool `json:"terminalShellIntegration"`
	// TerminalCompleteAnyCase (with the above): file and folder names complete whatever their case.
	TerminalCompleteAnyCase bool `json:"terminalCompleteAnyCase"`
	// TerminalDockHeight is the height of the terminal docked under the graph (the "Both" view).
	TerminalDockHeight float64 `json:"terminalDockHeight"`
	// TerminalViews is what each project's tab shows (path → view); the graph where absent.
	TerminalViews map[string]TerminalViewMode `json:"terminalViews"`
	// NotifyTerminalNeedsYou: a notification when an agent in a terminal asks something or waits for an answer.
	NotifyTerminalNeedsYou bool `json:"notifyTerminalNeedsYou"`
	// NotifyTerminalFinished: a notification when an agent in a terminal ends its turn.
	NotifyTerminalFinished bool `json:"notifyTerminalFinished"`
	// OpenTabs are the repositories open as tabs, restored on launch.
	OpenTabs  []string `json:"openTabs"`
	ActiveTab *string  `json:"activeTab"`
	// TabGroups are the tab groups, also when none of their tabs is open.
	TabGroups []TabGroup `json:"tabGroups"`
	// RecentGroupColors are the custom group colours picked lately, newest first (the colour picker's Recent row).
	RecentGroupColors []CustomGroupColor `json:"recentGroupColors"`
	// GroupSuggestionsDismissed are the folders whose "group these repositories?" suggestion the user turned off.
	GroupSuggestionsDismissed []string `json:"groupSuggestionsDismissed"`
	LeftPanelWidth            float64  `json:"leftPanelWidth"`
	RightPanelWidth           float64  `json:"rightPanelWidth"`
	// GraphShowRemotes shows remote branches in the graph.
	GraphShowRemotes bool `json:"graphShowRemotes"`
	GraphShowTags    bool `json:"graphShowTags"`
	GraphShowStashes bool `json:"graphShowStashes"`
	// GraphColumns are the graph's visible columns.
	GraphColumns GraphColumns `json:"graphColumns"`
	// ConfirmDangerous asks before a force push, a hard reset or a discard.
	ConfirmDangerous bool `json:"confirmDangerous"`
	// CheckForUpdates checks GitHub Releases for new Adar versions in the background.
	CheckForUpdates bool `json:"checkForUpdates"`
	// MenuBarIcon (macOS): the antlers in the menu bar, with a panel for the active project.
	MenuBarIcon bool `json:"menuBarIcon"`
	// NotifyNewCommits: a notification when a fetch brings new commits to the upstream of a local branch.
	NotifyNewCommits bool `json:"notifyNewCommits"`
	// NotifyReviewRequests: a notification when someone asks for the user's review (or asks again).
	NotifyReviewRequests bool `json:"notifyReviewRequests"`
	// NotifyFollowedPulls: a notification when a followed pull request gets commits after the user's review or
	// comment, or a reply.
	NotifyFollowedPulls bool `json:"notifyFollowedPulls"`
	// NotifyOwnPulls: a notification when the user's own pull request is reviewed or commented on, fails a check or
	// can be merged.
	NotifyOwnPulls bool `json:"notifyOwnPulls"`
	// FollowParticipated follows the pull requests the user reviews or comments on (else only those followed with
	// the bell).
	FollowParticipated bool `json:"followParticipated"`
	// PullsFollowed are the pull requests followed with the bell ("host/owner/name#12").
	PullsFollowed []string `json:"pullsFollowed"`
	// PullsUnfollowed are the pull requests the user stopped following ("host/owner/name#12").
	PullsUnfollowed []string `json:"pullsUnfollowed"`
	// PullsSeen is what the user last looked at in each pull request ("host/owner/name#12" → mark).
	PullsSeen map[string]PullSeen `json:"pullsSeen"`
	// NotifyAgentCommits: a notification when a commit or a push happens that Adar did not make (an agent's).
	NotifyAgentCommits bool `json:"notifyAgentCommits"`
	// SkippedUpdateVersion is the version the user chose to skip ('' = none).
	SkippedUpdateVersion string `json:"skippedUpdateVersion"`
	// LastRunVersion is the Adar version that last ran with these settings ('' = none recorded): a newer one shows
	// What's new once.
	LastRunVersion string `json:"lastRunVersion"`
	// GithubAuth says how GitHub pull requests are on, if they are.
	GithubAuth GithubAuthMode `json:"githubAuth"`
	// GithubServers are the GitHub Enterprise servers pull requests are on for.
	GithubServers []GithubServer `json:"githubServers"`
	// BitbucketAuth says whether Bitbucket Cloud pull requests are on.
	BitbucketAuth BitbucketAuthMode `json:"bitbucketAuth"`
	// BitbucketEmail is the Atlassian account email Bitbucket Cloud's API token goes with.
	BitbucketEmail string `json:"bitbucketEmail"`
	// BitbucketServers are the Bitbucket Data Center servers pull requests are on for.
	BitbucketServers []BitbucketServer `json:"bitbucketServers"`
	// GitlabServers are the GitLab instances merge requests are on for, gitlab.com included.
	GitlabServers []GitlabServer `json:"gitlabServers"`
	// AzureServers are the Azure DevOps organizations pull requests are on for.
	AzureServers []AzureOrganization `json:"azureServers"`
}

// PullSeen is a pull request as the user last looked at it in Adar (its review, or Mark as seen).
type PullSeen struct {
	Head string `json:"head"`
	// At is an ISO time.
	At string `json:"at"`
}

// MaxPullsSeen is the most pull requests remembered as seen (the oldest are forgotten).
const MaxPullsSeen = 400

// DefaultSettings are the settings of a new install. It holds slices and maps: copy it before changing it.
var DefaultSettings = AppSettings{
	Theme:                       ThemeDark,
	AutoFetchMinutes:            5,
	DefaultPullMode:             PullFFOnly,
	Gravatar:                    false,
	ProviderAvatars:             true,
	DateFormat:                  DateRelative,
	DiffViewMode:                DiffViewUnified,
	DiffFullFile:                false,
	ImageDiffMode:               ImageDiffSide,
	ImageDiffIgnoreAntialiasing: true,
	DiffIgnoreWhitespace:        false,
	DiffContextLines:            3,
	GraphPageSize:               2000,
	Zoom:                        1,
	EditorCommand:               "",
	TerminalApp:                 "Terminal",
	TerminalLaunchers:           append([]TerminalLauncher{}, DefaultTerminalLaunchers...),
	TerminalAgentState:          true,
	TerminalFontFamily:          "",
	TerminalFontSize:            13,
	TerminalCursor:              TerminalCursorBlock,
	TerminalCursorBlink:         true,
	TerminalScrollback:          10000,
	TerminalOptionAsMeta:        true,
	TerminalPressAndHold:        true,
	TerminalCopyOnSelect:        false,
	TerminalDimUnfocused:        true,
	TerminalConfirmClose:        true,
	TerminalShellIntegration:    true,
	TerminalCompleteAnyCase:     true,
	TerminalDockHeight:          340,
	TerminalViews:               map[string]TerminalViewMode{},
	NotifyTerminalNeedsYou:      true,
	NotifyTerminalFinished:      true,
	OpenTabs:                    []string{},
	ActiveTab:                   nil,
	TabGroups:                   []TabGroup{},
	RecentGroupColors:           []CustomGroupColor{},
	GroupSuggestionsDismissed:   []string{},
	LeftPanelWidth:              260,
	RightPanelWidth:             380,
	GraphShowRemotes:            true,
	GraphShowTags:               true,
	GraphShowStashes:            true,
	GraphColumns:                GraphColumns{Author: true, Date: true, SHA: true},
	ConfirmDangerous:            true,
	CheckForUpdates:             true,
	MenuBarIcon:                 true,
	NotifyNewCommits:            true,
	NotifyReviewRequests:        true,
	NotifyFollowedPulls:         true,
	NotifyOwnPulls:              true,
	FollowParticipated:          true,
	PullsFollowed:               []string{},
	PullsUnfollowed:             []string{},
	PullsSeen:                   map[string]PullSeen{},
	NotifyAgentCommits:          true,
	SkippedUpdateVersion:        "",
	LastRunVersion:              "",
	GithubAuth:                  GithubAuthOff,
	BitbucketAuth:               BitbucketAuthOff,
	BitbucketEmail:              "",
	BitbucketServers:            []BitbucketServer{},
	GitlabServers:               []GitlabServer{},
	AzureServers:                []AzureOrganization{},
	GithubServers:               []GithubServer{},
}

// NodeJSPlatform is the system Adar runs on, as Node.js names it; other values are possible.
type NodeJSPlatform string

// The platforms Adar is built for.
const (
	PlatformDarwin NodeJSPlatform = "darwin"
	PlatformWin32  NodeJSPlatform = "win32"
	PlatformLinux  NodeJSPlatform = "linux"
)

// AppInfo describes the running app.
type AppInfo struct {
	Version    string         `json:"version"`
	Platform   NodeJSPlatform `json:"platform"`
	GitVersion string         `json:"gitVersion"`
	HomeDir    string         `json:"homeDir"`
	// IsElectron is false when running in the browser dev bridge.
	IsElectron bool `json:"isElectron"`
	// PressAndHold (macOS): holding a letter offers its accents (the Mac's press and hold: on, unless turned off).
	PressAndHold bool `json:"pressAndHold"`
}

// GitCommandResult is the output of a git command run from the Git console.
type GitCommandResult struct {
	Stdout string `json:"stdout"`
	Stderr string `json:"stderr"`
	Code   int    `json:"code"`
}

// AdarErrorPayload is a serialised error crossing the IPC / HTTP boundary.
type AdarErrorPayload struct {
	Message string `json:"message"`
	// Code is machine-readable, see AdarErrorCode.
	Code AdarErrorCode `json:"code"`
	// Command is the git command that failed (without credentials).
	Command  string `json:"command,omitempty"`
	Stderr   string `json:"stderr,omitempty"`
	ExitCode *int   `json:"exitCode,omitempty"`
	// Details is extra structured information, e.g. the command-running config keys for UNTRUSTED_REPO.
	Details []string `json:"details,omitempty"`
}

// AdarErrorCode is the machine-readable kind of an error.
type AdarErrorCode string

// The error codes.
const (
	CodeGitFailed       AdarErrorCode = "GIT_FAILED"
	CodeNotARepo        AdarErrorCode = "NOT_A_REPO"
	CodeAuthFailed      AdarErrorCode = "AUTH_FAILED"
	CodeNetwork         AdarErrorCode = "NETWORK"
	CodeConflict        AdarErrorCode = "CONFLICT"
	CodeDirtyWorktree   AdarErrorCode = "DIRTY_WORKTREE"
	CodeNotFound        AdarErrorCode = "NOT_FOUND"
	CodeInvalidArgument AdarErrorCode = "INVALID_ARGUMENT"
	CodeCancelled       AdarErrorCode = "CANCELLED"
	CodeGitNotInstalled AdarErrorCode = "GIT_NOT_INSTALLED"
	CodeUntrustedRepo   AdarErrorCode = "UNTRUSTED_REPO"
	CodeUnknown         AdarErrorCode = "UNKNOWN"
)

// AdarEventType is the kind of an event pushed from the backend to the UI.
type AdarEventType string

// The kinds of events pushed from the backend to the UI.
const (
	EventRepoChanged       AdarEventType = "repo-changed"
	EventProgress          AdarEventType = "progress"
	EventCredentialRequest AdarEventType = "credential-request"
	// EventMenu is a native menu item clicked; the command ids are listed in MenuCommands.
	EventMenu AdarEventType = "menu"
	// EventUpdateStatus is a change of the in-app updater's state (see update.go).
	EventUpdateStatus AdarEventType = "update-status"
	// EventOpenRepoRequest opens a folder in a tab (from the adar command, the Dock or a second instance).
	EventOpenRepoRequest AdarEventType = "open-repo-request"
	// EventSettingsChanged: the main process changed settings (e.g. from the menu bar panel's menu).
	EventSettingsChanged AdarEventType = "settings-changed"
	// EventMenubarShown is sent to the menu bar panel each time it opens, so it reloads its project.
	EventMenubarShown AdarEventType = "menubar-shown"
	// EventOpenPull: a pull request notification was clicked; show the pull request or the inbox.
	EventOpenPull AdarEventType = "open-pull"
	// EventAgents carries commits and pushes Adar did not make, in the open repositories (see agents.go).
	EventAgents AdarEventType = "agents"
	// EventOpenAgent: a commit or push notification was clicked; open that folder's tab on its changes or the commit.
	EventOpenAgent AdarEventType = "open-agent"
	// EventTerminalData is output of a terminal the UI is drawing (see terminal.go).
	EventTerminalData AdarEventType = "terminal-data"
	// EventTerminalInfo: a terminal changed (the program in front, its title, what its agent is doing).
	EventTerminalInfo AdarEventType = "terminal-info"
	// EventTerminalExit: a terminal's shell ended.
	EventTerminalExit AdarEventType = "terminal-exit"
	// EventOpenTerminal: a terminal notification was clicked; show that terminal.
	EventOpenTerminal AdarEventType = "open-terminal"
)

// RepoChangeScope is what changed in a repository: worktree (files), index (staging) or refs (branches, tags,
// HEAD, stash).
type RepoChangeScope string

// The scopes of a repository change.
const (
	ChangedWorktree RepoChangeScope = "worktree"
	ChangedIndex    RepoChangeScope = "index"
	ChangedRefs     RepoChangeScope = "refs"
)

// CredentialKind is what a credential prompt asks for.
type CredentialKind string

// The kinds of credential prompts.
const (
	CredentialUsername   CredentialKind = "username"
	CredentialPassword   CredentialKind = "password"
	CredentialPassphrase CredentialKind = "passphrase"
	CredentialYesNo      CredentialKind = "yesno"
	CredentialOther      CredentialKind = "other"
)

// OpenPullView is what a click on a pull request notification shows.
type OpenPullView string

// The views a pull request notification opens.
const (
	OpenPullViewReview       OpenPullView = "review"
	OpenPullViewConversation OpenPullView = "conversation"
	OpenPullViewInbox        OpenPullView = "inbox"
)

// AdarEvent is an event pushed from the backend to the UI. It is a discriminated union in TS: one struct here,
// Type says which fields count.
type AdarEvent struct {
	Type AdarEventType `json:"type"`
	// RepoPath is for EventRepoChanged and EventProgress.
	RepoPath string `json:"repoPath,omitempty"`
	// Scopes (EventRepoChanged) say what changed.
	Scopes []RepoChangeScope `json:"scopes,omitempty"`
	// OpID (EventProgress) correlates the progress with the operation that asked for it.
	OpID string `json:"opId,omitempty"`
	// Message (EventProgress) is git's latest progress line, e.g. "Receiving objects: 45% (450/1000)".
	Message string   `json:"message,omitempty"`
	Percent *float64 `json:"percent,omitempty"`
	Done    bool     `json:"done,omitempty"`
	// ID names the credential request (EventCredentialRequest) or the terminal (EventTerminalData,
	// EventTerminalExit, EventOpenTerminal).
	ID string `json:"id,omitempty"`
	// Prompt (EventCredentialRequest) is what git or ssh printed, e.g. "Password for 'https://user@github.com':".
	Prompt string         `json:"prompt,omitempty"`
	Kind   CredentialKind `json:"kind,omitempty"`
	Secret bool           `json:"secret,omitempty"`
	// Command is for EventMenu.
	Command MenuCommand `json:"command,omitempty"`
	// Status is for EventUpdateStatus.
	Status *UpdateStatus `json:"status,omitempty"`
	// Path is the folder to open (EventOpenRepoRequest) or the folder or worktree (EventOpenAgent).
	Path string `json:"path,omitempty"`
	// Patch (EventSettingsChanged) is a partial AppSettings to merge into the UI's copy.
	Patch json.RawMessage `json:"patch,omitempty"`
	// Repo is for EventOpenPull and EventOpenAgent.
	Repo string `json:"repo,omitempty"`
	// Number (EventOpenPull) is the pull request's.
	Number int `json:"number,omitempty"`
	// View is an OpenPullView (EventOpenPull) or an AgentView (EventOpenAgent).
	View string `json:"view,omitempty"`
	// SHA (EventOpenAgent) is the commit to show.
	SHA string `json:"sha,omitempty"`
	// Events is for EventAgents.
	Events []AgentEvent `json:"events,omitempty"`
	// Data (EventTerminalData) is the terminal's output.
	Data string `json:"data,omitempty"`
	// Info is for EventTerminalInfo.
	Info *TerminalInfo `json:"info,omitempty"`
	// Code and Signal (EventTerminalExit) say how the shell ended.
	Code   *int `json:"code,omitempty"`
	Signal *int `json:"signal,omitempty"`
	// Owner (EventOpenTerminal) is whose terminals they are: a repository's path or "group:<id>".
	Owner string `json:"owner,omitempty"`
}

// MenuCommand is the id of a native menu command.
type MenuCommand string

// The native menu commands.
const (
	MenuCommandOpenRepo           MenuCommand = "open-repo"
	MenuCommandCloneRepo          MenuCommand = "clone-repo"
	MenuCommandInitRepo           MenuCommand = "init-repo"
	MenuCommandCloseTab           MenuCommand = "close-tab"
	MenuCommandNextTab            MenuCommand = "next-tab"
	MenuCommandPrevTab            MenuCommand = "prev-tab"
	MenuCommandSettings           MenuCommand = "settings"
	MenuCommandCommandPalette     MenuCommand = "command-palette"
	MenuCommandSearchCommits      MenuCommand = "search-commits"
	MenuCommandFetch              MenuCommand = "fetch"
	MenuCommandPull               MenuCommand = "pull"
	MenuCommandPush               MenuCommand = "push"
	MenuCommandCreateBranch       MenuCommand = "create-branch"
	MenuCommandStash              MenuCommand = "stash"
	MenuCommandPopStash           MenuCommand = "pop-stash"
	MenuCommandUndo               MenuCommand = "undo"
	MenuCommandRedo               MenuCommand = "redo"
	MenuCommandRecoverLostCommits MenuCommand = "recover-lost-commits"
	MenuCommandShowReflog         MenuCommand = "show-reflog"
	MenuCommandPullRequests       MenuCommand = "pull-requests"
	MenuCommandReviewPullRequest  MenuCommand = "review-pull-request"
	MenuCommandToggleTerminal     MenuCommand = "toggle-terminal"
	MenuCommandViewGraph          MenuCommand = "view-graph"
	MenuCommandViewBoth           MenuCommand = "view-both"
	MenuCommandViewTerminal       MenuCommand = "view-terminal"
	MenuCommandTerminalNew        MenuCommand = "terminal-new"
	MenuCommandTerminalClaude     MenuCommand = "terminal-claude"
	MenuCommandTerminalCodex      MenuCommand = "terminal-codex"
	MenuCommandTerminalSplitRight MenuCommand = "terminal-split-right"
	MenuCommandTerminalSplitDown  MenuCommand = "terminal-split-down"
	MenuCommandTerminalZoom       MenuCommand = "terminal-zoom"
	MenuCommandTerminalEqualize   MenuCommand = "terminal-equalize"
	MenuCommandTerminalNextPane   MenuCommand = "terminal-next-pane"
	MenuCommandTerminalPrevPane   MenuCommand = "terminal-prev-pane"
	MenuCommandTerminalNextTab    MenuCommand = "terminal-next-tab"
	MenuCommandTerminalPrevTab    MenuCommand = "terminal-prev-tab"
	MenuCommandTerminalFind       MenuCommand = "terminal-find"
	MenuCommandTerminalClear      MenuCommand = "terminal-clear"
	MenuCommandTerminalClose      MenuCommand = "terminal-close"
	MenuCommandRefresh            MenuCommand = "refresh"
	MenuCommandToggleLeftPanel    MenuCommand = "toggle-left-panel"
	MenuCommandToggleRightPanel   MenuCommand = "toggle-right-panel"
	MenuCommandZoomIn             MenuCommand = "zoom-in"
	MenuCommandZoomOut            MenuCommand = "zoom-out"
	MenuCommandZoomReset          MenuCommand = "zoom-reset"
	MenuCommandOpenInTerminal     MenuCommand = "open-in-terminal"
	MenuCommandOpenInFinder       MenuCommand = "open-in-finder"
	MenuCommandGitConsole         MenuCommand = "git-console"
	MenuCommandCheckForUpdates    MenuCommand = "check-for-updates"
	MenuCommandInstallCli         MenuCommand = "install-cli"
	MenuCommandUninstallCli       MenuCommand = "uninstall-cli"
	MenuCommandFocusBranchFilter  MenuCommand = "focus-branch-filter"
	MenuCommandOpenRepoPath       MenuCommand = "open-repo-path"
	MenuCommandOpenRepoWsl        MenuCommand = "open-repo-wsl"
	MenuCommandOpenMarkdown       MenuCommand = "open-markdown"
	MenuCommandStageAll           MenuCommand = "stage-all"
	MenuCommandCommit             MenuCommand = "commit"
	MenuCommandAbout              MenuCommand = "about"
	MenuCommandWhatsNew           MenuCommand = "whats-new"
	MenuCommandShowFiles          MenuCommand = "show-files"
	MenuCommandOpenFile           MenuCommand = "open-file"
	MenuCommandNewDraft           MenuCommand = "new-draft"
)

// MenuCommands lists every native menu command.
var MenuCommands = []MenuCommand{
	MenuCommandOpenRepo,
	MenuCommandCloneRepo,
	MenuCommandInitRepo,
	MenuCommandCloseTab,
	MenuCommandNextTab,
	MenuCommandPrevTab,
	MenuCommandSettings,
	MenuCommandCommandPalette,
	MenuCommandSearchCommits,
	MenuCommandFetch,
	MenuCommandPull,
	MenuCommandPush,
	MenuCommandCreateBranch,
	MenuCommandStash,
	MenuCommandPopStash,
	MenuCommandUndo,
	MenuCommandRedo,
	MenuCommandRecoverLostCommits,
	MenuCommandShowReflog,
	MenuCommandPullRequests,
	MenuCommandReviewPullRequest,
	MenuCommandToggleTerminal,
	MenuCommandViewGraph,
	MenuCommandViewBoth,
	MenuCommandViewTerminal,
	MenuCommandTerminalNew,
	MenuCommandTerminalClaude,
	MenuCommandTerminalCodex,
	MenuCommandTerminalSplitRight,
	MenuCommandTerminalSplitDown,
	MenuCommandTerminalZoom,
	MenuCommandTerminalEqualize,
	MenuCommandTerminalNextPane,
	MenuCommandTerminalPrevPane,
	MenuCommandTerminalNextTab,
	MenuCommandTerminalPrevTab,
	MenuCommandTerminalFind,
	MenuCommandTerminalClear,
	MenuCommandTerminalClose,
	MenuCommandRefresh,
	MenuCommandToggleLeftPanel,
	MenuCommandToggleRightPanel,
	MenuCommandZoomIn,
	MenuCommandZoomOut,
	MenuCommandZoomReset,
	MenuCommandOpenInTerminal,
	MenuCommandOpenInFinder,
	MenuCommandGitConsole,
	MenuCommandCheckForUpdates,
	MenuCommandInstallCli,
	MenuCommandUninstallCli,
	MenuCommandFocusBranchFilter,
	MenuCommandOpenRepoPath,
	MenuCommandOpenRepoWsl,
	MenuCommandOpenMarkdown,
	MenuCommandStageAll,
	MenuCommandCommit,
	MenuCommandAbout,
	MenuCommandWhatsNew,
	MenuCommandShowFiles,
	MenuCommandOpenFile,
	MenuCommandNewDraft,
}
