package shared

// The single contract between the UI and the backend (src/shared/api.ts). In TS it was the IPC/HTTP surface of
// the Electron app; here API is the Go interface the backend implements and the UI calls.
//
// Conventions:
//   - repo is always the absolute worktree root OpenRepo returned.
//   - Methods return an *AdarError on failure.
//   - Operations that may stop on conflicts (merge, rebase, cherry-pick, revert, pull, stash apply, continue)
//     return an OperationResult instead of an error when the only problem is conflicts.
//   - OpID (optional) lets the UI correlate EventProgress events.
//   - Method names are the TS names in Go case without their "get" prefix (getLog → Log); APIMethods keeps the TS
//     names. Optional TS arguments are option structs whose zero value means "not given"; a TS null result is a
//     nil pointer, or "" for a string.

// PickDirectoryOptions tunes SystemAPI.PickDirectory.
type PickDirectoryOptions struct {
	Title       string `json:"title,omitempty"`
	DefaultPath string `json:"defaultPath,omitempty"`
}

// PickFileOptions tunes the file pickers.
type PickFileOptions struct {
	DefaultPath string `json:"defaultPath,omitempty"`
}

// SystemAPI is the app and the system around it.
type SystemAPI interface {
	AppInfo() (AppInfo, error)
	// PickDirectory shows the native folder picker; "" when cancelled.
	PickDirectory(opts PickDirectoryOptions) (string, error)
	// WSLHomeFolder returns, on Windows, the home folder of WSL's default distribution as Windows reaches it
	// (\\wsl.localhost\Ubuntu\home\me), where "Open Repository in WSL…" starts. "" elsewhere, or when WSL is not
	// installed or has no distribution.
	WSLHomeFolder() (string, error)
	OpenExternal(url string) error
	// ShowInFolder reveals a path in the Finder / Explorer.
	ShowInFolder(path string) error
	OpenInTerminal(path string) error
	// OpenInEditor opens a file or folder with settings.editorCommand (or the system's default app).
	OpenInEditor(path string) error
	Settings() (AppSettings, error)
	// UpdateSettings merges patch, a partial AppSettings as JSON, into the settings.
	UpdateSettings(patch map[string]any) (AppSettings, error)
	RecentRepos() ([]RecentRepo, error)
	RemoveRecentRepo(path string) error
	// FindRepositories returns the Git repositories directly inside a folder (sorted by name, at most 100), e.g. a
	// project's api/app/landing.
	FindRepositories(path string) ([]FoundRepo, error)
	// AnswerCredentialRequest replies to an EventCredentialRequest; a nil value cancels the git command.
	AnswerCredentialRequest(id string, value *string) error
}

// ReadTextFileOptions tunes FilesAPI.ReadTextFile.
type ReadTextFileOptions struct {
	// Root is the repository the file must be inside.
	Root string `json:"root,omitempty"`
	// Unless is the version the caller has: the file is not read again while it is still that one.
	Unless string `json:"unless,omitempty"`
}

// FilesAPI is the files edited in Adar (the desktop app only).
type FilesAPI interface {
	// ListFiles returns the files of a repository's working tree, for the file tree and the palette: tracked,
	// untracked and ignored.
	ListFiles(repo string) (FileListing, error)
	// ListFolder returns what is in a folder of the repository whose content ListFiles does not give (an ignored one).
	ListFolder(repo, dir string) ([]FolderEntry, error)
	// ReadTextFile reads a file to edit, by its full path. It returns nil when opts.Unless is still its version. With
	// opts.Root, the file must be inside that repository. It refuses a link, Git's own files, and whatever is not
	// UTF-8 text.
	ReadTextFile(path string, opts ReadTextFileOptions) (*TextFile, error)
	// SaveTextFile writes a file's text back. It fails with CONFLICT when the file is no longer the version the
	// editor started from.
	SaveTextFile(path string, save TextFileSave) (SavedFile, error)
	// PathKind says what a path handed to Adar is: a folder, a Markdown document, another file, or nothing.
	PathKind(path string) (PathKind, error)
	// PickFile shows the native picker for any file, to open it in Adar; "" when cancelled.
	PickFile(opts PickFileOptions) (string, error)
	// PickSaveFile shows the system's own dialog to choose where a text is saved: it starts at opts.DefaultPath and
	// asks itself before a file that is there is replaced. "" when cancelled.
	PickSaveFile(opts PickFileOptions) (string, error)
	// CreateFile makes an empty file in a repository's working tree, with the folders on the way; path is relative
	// to the repository. It fails when something is there already, for Git's own files and for a place a link leads
	// out of the repository to.
	CreateFile(repo, path string) error
	// CreateFolder makes a folder in a repository's working tree, with the folders on the way.
	CreateFolder(repo, path string) error
	// ListDrafts returns the drafts of a repository, oldest first: files with no place yet, kept in Adar's own folder
	// and never inside the repository.
	ListDrafts(repo string) ([]DraftInfo, error)
	// CreateDraft starts a draft for a repository: an empty file in Adar's folder.
	CreateDraft(repo string) (DraftInfo, error)
	// DeleteDraft deletes a draft of a repository, by its path (only a draft: nothing else is ever deleted this way).
	DeleteDraft(repo, path string) error
}

// ReadMarkdownOptions tunes MarkdownAPI.ReadMarkdownFile.
type ReadMarkdownOptions struct {
	// Unless is the version the caller has: the file is not read again while it is still that one.
	Unless string `json:"unless,omitempty"`
}

// MarkdownAPI is the Markdown documents Adar previews (the desktop app only).
type MarkdownAPI interface {
	// ReadMarkdownFile reads a Markdown file to preview, by its full path; nil when opts.Unless is still its version.
	// It refuses anything that is not a Markdown file.
	ReadMarkdownFile(path string, opts ReadMarkdownOptions) (*MarkdownFile, error)
	// MarkdownImage returns a picture the document at doc shows, by the address it gives, as a data: URL; "" when
	// there is none to show.
	MarkdownImage(doc, src string) (string, error)
	// MarkdownLink says where a link of the document at doc leads, when it is a file or folder on this machine; nil
	// otherwise.
	MarkdownLink(doc, href string) (*MarkdownLink, error)
	// PickMarkdownFile shows the native file picker for a Markdown file; "" when cancelled.
	PickMarkdownFile(opts PickFileOptions) (string, error)
	// MarkdownDefaultApp says (macOS, installed app) whether Markdown files open with Adar by default; nil where Adar
	// cannot tell or change it.
	MarkdownDefaultApp() (*bool, error)
	// SetMarkdownDefaultApp makes Adar the app Markdown files open with (macOS, installed app).
	SetMarkdownDefaultApp() error
}

// InitRepoOptions tunes RepoAPI.InitRepo.
type InitRepoOptions struct {
	InitialBranch string `json:"initialBranch,omitempty"`
}

// CloneOptions tunes RepoAPI.CloneRepo.
type CloneOptions struct {
	// DirName defaults to the repository's name from the URL.
	DirName string `json:"dirName,omitempty"`
	Depth   int    `json:"depth,omitempty"`
	OpID    string `json:"opId,omitempty"`
}

// RepoAPI opens and closes repositories.
type RepoAPI interface {
	// OpenRepo resolves the worktree root for any path inside a repository, starts watching it and adds it to the
	// recents. It fails with UNTRUSTED_REPO (Details = the offending config entries) when a repository Adar has not
	// seen before carries repo-local config that makes git run commands (core.fsmonitor, core.sshCommand,
	// credential helpers, filters, hooksPath…). Call TrustRepo after the user agrees, then OpenRepo again.
	OpenRepo(path string) (RepoInfo, error)
	// TrustRepo marks a repository (any path inside it) as trusted so OpenRepo stops refusing it.
	TrustRepo(path string) error
	// CloseRepo stops watching.
	CloseRepo(repo string) error
	InitRepo(path string, opts InitRepoOptions) (RepoInfo, error)
	// CloneRepo clones into parentDir/opts.DirName.
	CloneRepo(url, parentDir string, opts CloneOptions) (RepoInfo, error)
	RepoInfo(repo string) (RepoInfo, error)
}

// BranchCleanupOptions tunes HistoryAPI.BranchCleanup.
type BranchCleanupOptions struct {
	Base   string  `json:"base"`
	Remote *string `json:"remote"`
}

// FileHistoryOptions tunes HistoryAPI.FileHistory.
type FileHistoryOptions struct {
	MaxCount int `json:"maxCount,omitempty"`
}

// WorkReviewSince is the version of a worktree's work last reviewed.
type WorkReviewSince struct {
	Head string `json:"head"`
	Tip  string `json:"tip"`
}

// WorkReviewOptions tunes HistoryAPI.PrepareWorkReview.
type WorkReviewOptions struct {
	Since *WorkReviewSince `json:"since,omitempty"`
}

// HistoryAPI reads commits, refs, the reflog and worktrees.
type HistoryAPI interface {
	// Log returns the commits of all refs (excluding refs/stash) in --date-order, a page at a time.
	Log(repo string, opts LogOptions) (CommitPage, error)
	Refs(repo string) (RefsResult, error)
	// BranchCleanup returns the branches for "Clean up branches": every local branch and every branch of
	// opts.Remote, whether it is in opts.Base (locally or on the remote) and, for local branches whose upstream is
	// gone, how many commits only they have.
	BranchCleanup(repo string, opts BranchCleanupOptions) (BranchCleanupInfo, error)
	// BranchOwnCommits counts the commits only the local branch name has: in no other local branch and in no remote
	// branch, so deleting it loses them.
	BranchOwnCommits(repo, name string) (int, error)
	// Reflog returns the moves of HEAD (ref "") or of a local branch, newest first.
	Reflog(repo, ref string) ([]ReflogEntry, error)
	// LostCommits returns the commits no branch, tag or HEAD reaches any more, found in the reflogs and grouped by
	// what left them behind.
	LostCommits(repo string) (LostCommits, error)
	// FindDanglingCommits returns the commits that no reflog remembers either (git fsck): dropped stashes, branches
	// deleted without being checked out.
	FindDanglingCommits(repo string) ([]DanglingCommit, error)
	// Worktrees returns the repository's worktrees (the main one first), with their branch and changed files.
	Worktrees(repo string) ([]Worktree, error)
	// PrepareWorkReview returns a worktree's work as one comparison with its base branch: its branch's own commits
	// and its changes not committed (a snapshot tree; the worktree's index, HEAD and branches are left as they are),
	// and how it moved on since the version last reviewed.
	PrepareWorkReview(repo string, opts WorkReviewOptions) (WorkReviewRange, error)
	CommitDetails(repo, sha string) (CommitDetails, error)
	// CompareFiles returns the files changed between two revisions (from..to).
	CompareFiles(repo, from, to string) ([]FileChange, error)
	// FileHistory returns the history of one file, following renames.
	FileHistory(repo, path string, opts FileHistoryOptions) ([]Commit, error)
	// Blame blames path at rev ("" for the working tree).
	Blame(repo, path, rev string) ([]BlameLine, error)
	FileContent(repo, path string, rev ContentRev) (FileContent, error)
}

// AgentsAPI follows commits and pushes Adar did not make.
type AgentsAPI interface {
	// WatchAgents follows the folders and worktrees of these repositories (the open tabs) for commits and pushes
	// Adar did not make; they come as EventAgents. An empty list stops.
	WatchAgents(repos []string) error
	// NotifyAgent shows a system notification about such a commit or push; a click sends an EventOpenAgent.
	NotifyAgent(notice AgentNotice) error
}

// TerminalAPI is the terminals (the desktop app only, see terminal.go).
type TerminalAPI interface {
	// TerminalOpen starts a terminal in a folder, with the user's login shell or a launcher's program; it runs until
	// closed, its shell exits or Adar quits.
	TerminalOpen(opts TerminalOpen) (TerminalInfo, error)
	// TerminalAttach starts drawing a terminal: its output so far; what follows comes as EventTerminalData.
	TerminalAttach(id string) (TerminalAttach, error)
	// TerminalWrite sends what the user typed or pasted.
	TerminalWrite(id, data string) error
	TerminalResize(id string, cols, rows int) error
	// TerminalAck says this much output was drawn (a terminal far ahead of its window is held back).
	TerminalAck(id string, chars int) error
	// TerminalSeen says the user looked at it: "finished" and bells are news only until then.
	TerminalSeen(id string) error
	TerminalClose(id string) error
	// TerminalList returns every running terminal, with the program in front of each right now.
	TerminalList() ([]TerminalInfo, error)
	// NotifyTerminal shows a system notification about a terminal; a click sends an EventOpenTerminal.
	NotifyTerminal(notice TerminalNotice) error
	// TerminalImage returns a picture a terminal links to (full path), to show it: nil when it is none, missing or
	// too large.
	TerminalImage(path string) (*TerminalImage, error)
	// TerminalOpenFile opens a file a terminal links to with its own app: a picture, a web page or a PDF (never a
	// program or a script).
	TerminalOpenFile(path string) error
}

// CommitOptions tunes WorkingTreeAPI.Commit.
type CommitOptions struct {
	Message    string `json:"message"`
	Amend      bool   `json:"amend,omitempty"`
	AllowEmpty bool   `json:"allowEmpty,omitempty"`
	NoVerify   bool   `json:"noVerify,omitempty"`
	Signoff    bool   `json:"signoff,omitempty"`
}

// WorkingTreeAPI is the working tree and the index.
type WorkingTreeAPI interface {
	Status(repo string) (WorkingStatus, error)
	Diff(repo string, target DiffTarget, opts DiffOptions) (FileDiff, error)
	StageFiles(repo string, paths []string) error
	StageAll(repo string) error
	UnstageFiles(repo string, paths []string) error
	UnstageAll(repo string) error
	// DiscardFiles reverts the working tree's changes of these paths; untracked files are deleted.
	DiscardFiles(repo string, paths []string) error
	// DiscardAll reverts ALL unstaged changes and deletes untracked files (the index is kept).
	DiscardAll(repo string) error
	// ApplyPatch runs git apply [--cached] [--reverse] with the given unified-diff patch (on stdin).
	ApplyPatch(repo, patch string, opts PatchApplyOptions) error
	// Commit commits and returns the new commit's sha.
	Commit(repo string, opts CommitOptions) (string, error)
	// HeadMessage returns the full message of HEAD (to prefill an amend); "" on an unborn branch.
	HeadMessage(repo string) (string, error)
	// MergeMessage returns the prepared message of a merge, cherry-pick or revert in progress (.git/MERGE_MSG,
	// comments stripped); "" when none.
	MergeMessage(repo string) (string, error)
	// AddToGitignore appends a pattern to .gitignore (creating it if needed).
	AddToGitignore(repo, pattern string) error
}

// ForceOptions says whether an operation forces.
type ForceOptions struct {
	Force bool `json:"force,omitempty"`
}

// CreateBranchOptions tunes BranchesAPI.CreateBranch.
type CreateBranchOptions struct {
	Checkout bool `json:"checkout,omitempty"`
}

// AddWorktreeOptions tunes BranchesAPI.AddWorktree.
type AddWorktreeOptions struct {
	// Path is absolute and does not exist yet.
	Path   string `json:"path"`
	Branch string `json:"branch"`
	// From, when given, makes Branch there first (tracking From with Track).
	From  string `json:"from,omitempty"`
	Track bool   `json:"track,omitempty"`
}

// MergeOptions tunes BranchesAPI.Merge.
type MergeOptions struct {
	NoFF    bool   `json:"noFf,omitempty"`
	FFOnly  bool   `json:"ffOnly,omitempty"`
	Squash  bool   `json:"squash,omitempty"`
	Message string `json:"message,omitempty"`
}

// CherryPickOptions tunes BranchesAPI.CherryPick.
type CherryPickOptions struct {
	NoCommit bool `json:"noCommit,omitempty"`
}

// RevertOptions tunes BranchesAPI.Revert.
type RevertOptions struct {
	NoCommit bool `json:"noCommit,omitempty"`
	// Mainline is the parent a merge commit is reverted against (nil: not a merge).
	Mainline *int `json:"mainline,omitempty"`
}

// ContinueOptions tunes BranchesAPI.ContinueOperation.
type ContinueOptions struct {
	Message string `json:"message,omitempty"`
}

// BranchesAPI is branches, HEAD and the operations that move them.
type BranchesAPI interface {
	// Checkout checks out a branch, tag, or sha. When ref is a remote branch ("origin/x") and no local branch
	// exists, a local tracking branch is created.
	Checkout(repo, ref string, opts ForceOptions) error
	// CreateBranch makes a branch at startPoint ("" for HEAD).
	CreateBranch(repo, name, startPoint string, opts CreateBranchOptions) error
	DeleteBranch(repo, name string, opts ForceOptions) error
	// MoveBranch points a branch that is not checked out at to, if it still points at from (undo, recovering lost
	// commits).
	MoveBranch(repo, branch, to, from string) error
	// AddWorktree adds a worktree at opts.Path with opts.Branch checked out and returns the worktree's real path.
	AddWorktree(repo string, opts AddWorktreeOptions) (string, error)
	// RemoveWorktree removes a linked worktree (its folder); refused with DIRTY_WORKTREE when it has changes, unless
	// forced.
	RemoveWorktree(repo, worktree string, opts ForceOptions) error
	SetWorktreeLocked(repo, worktree string, locked bool) error
	// PruneWorktrees forgets the worktrees whose folder is gone.
	PruneWorktrees(repo string) error
	RenameBranch(repo, oldName, newName string) error
	// SetUpstream sets a branch's upstream, like "origin/main"; "" unsets it.
	SetUpstream(repo, branch, upstream string) error
	// FastForwardBranch fast-forwards a local branch that is NOT checked out to to (failing if not a fast-forward).
	FastForwardBranch(repo, branch, to string) error
	Merge(repo, ref string, opts MergeOptions) (OperationResult, error)
	Rebase(repo, onto string) (OperationResult, error)
	CherryPick(repo string, shas []string, opts CherryPickOptions) (OperationResult, error)
	Revert(repo, sha string, opts RevertOptions) (OperationResult, error)
	Reset(repo, target string, mode ResetMode) error
	// ContinueOperation continues the merge, rebase, cherry-pick or revert in progress.
	ContinueOperation(repo string, opts ContinueOptions) (OperationResult, error)
	AbortOperation(repo string) error
	SkipOperation(repo string) (OperationResult, error)
}

// InteractiveRebaseOptions tunes RebaseAPI.InteractiveRebase.
type InteractiveRebaseOptions struct {
	FlattenMerges bool `json:"flattenMerges,omitempty"`
}

// RebaseAPI is interactive rebase and rewording.
type RebaseAPI interface {
	// RewordInfo says whether this commit's message can be edited in place, and lists the branches and tags that
	// already contain it.
	RewordInfo(repo, sha string) (RewordInfo, error)
	// RewordCommit changes the message of a commit on the checked-out branch (HEAD or older). The commit and those
	// after it are recreated with the same trees, authors and merges, and HEAD moves once: the index, the working
	// tree and untracked or ignored files are never touched. It runs the commit-msg hook (git >= 2.36).
	RewordCommit(repo, sha, message string) (RewordResult, error)
	// RebaseCommits returns the commits in base..HEAD, OLDEST first (the order of a rebase todo list).
	RebaseCommits(repo, base string) ([]Commit, error)
	// RebaseMergeCount counts the merge commits in base..HEAD: an interactive rebase would flatten them (and drop
	// merge-only changes).
	RebaseMergeCount(repo, base string) (int, error)
	// InteractiveRebase runs git rebase -i base non-interactively with the given todo list. It refuses
	// (INVALID_ARGUMENT) a range with merge commits unless opts.FlattenMerges.
	InteractiveRebase(repo, base string, todo []RebaseTodoItem, opts InteractiveRebaseOptions) (OperationResult, error)
}

// ConflictsAPI resolves conflicts.
type ConflictsAPI interface {
	ConflictVersions(repo, path string) (ConflictVersions, error)
	// ResolveConflict writes the resolution and stages the file.
	ResolveConflict(repo, path string, resolution ConflictResolution) error
	// MarkResolved stages files as resolved as they are.
	MarkResolved(repo string, paths []string) error
}

// CreateTagOptions tunes TagsAPI.CreateTag.
type CreateTagOptions struct {
	// Message makes an annotated tag; a lightweight one without it.
	Message string `json:"message,omitempty"`
}

// TagsAPI is tags.
type TagsAPI interface {
	CreateTag(repo, name, sha string, opts CreateTagOptions) error
	DeleteTag(repo, name string) error
	PushTag(repo, remote, name string) error
	DeleteRemoteTag(repo, remote, name string) error
}

// StashSaveOptions tunes StashAPI.StashSave.
type StashSaveOptions struct {
	Message          string   `json:"message,omitempty"`
	IncludeUntracked bool     `json:"includeUntracked,omitempty"`
	KeepIndex        bool     `json:"keepIndex,omitempty"`
	Paths            []string `json:"paths,omitempty"`
}

// StashApplyOptions tunes StashAPI.StashApply.
type StashApplyOptions struct {
	Pop          bool `json:"pop,omitempty"`
	RestoreIndex bool `json:"restoreIndex,omitempty"`
}

// StashAPI is the stash.
type StashAPI interface {
	StashSave(repo string, opts StashSaveOptions) error
	// StashApply applies (or pops) stash@{index}.
	StashApply(repo string, index int, opts StashApplyOptions) (OperationResult, error)
	StashDrop(repo string, index int) error
	// StashDetails returns the files of a stash, including the untracked files stored in its third parent.
	StashDetails(repo string, index int) (CommitDetails, error)
}

// FetchOptions tunes RemotesAPI.Fetch.
type FetchOptions struct {
	Remote string `json:"remote,omitempty"`
	All    bool   `json:"all,omitempty"`
	Prune  bool   `json:"prune,omitempty"`
	OpID   string `json:"opId,omitempty"`
}

// PullOptions tunes RemotesAPI.Pull.
type PullOptions struct {
	Mode PullMode `json:"mode,omitempty"`
	OpID string   `json:"opId,omitempty"`
}

// PushOptions tunes RemotesAPI.Push.
type PushOptions struct {
	Remote       string        `json:"remote,omitempty"`
	Branch       string        `json:"branch,omitempty"`
	RemoteBranch string        `json:"remoteBranch,omitempty"`
	SetUpstream  bool          `json:"setUpstream,omitempty"`
	Force        ForcePushMode `json:"force,omitempty"`
	Tags         bool          `json:"tags,omitempty"`
	OpID         string        `json:"opId,omitempty"`
}

// RemotesAPI is remotes, fetch, pull and push.
type RemotesAPI interface {
	Fetch(repo string, opts FetchOptions) error
	// Pull pulls the current branch from its upstream.
	Pull(repo string, opts PullOptions) (OperationResult, error)
	// Push pushes opts.Branch (default: the current one) to opts.Remote (default: the upstream's remote or
	// "origin"); SetUpstream adds -u. It fails with GIT_FAILED and a "rejected" stderr when not a fast-forward.
	Push(repo string, opts PushOptions) error
	DeleteRemoteBranch(repo, remote, branch string) error
	AddRemote(repo, name, url string) error
	RemoveRemote(repo, name string) error
	RenameRemote(repo, oldName, newName string) error
	SetRemoteURL(repo, name, url string) error
}

// SubmoduleOptions tunes ConfigAPI.UpdateSubmodules.
type SubmoduleOptions struct {
	Init      bool `json:"init,omitempty"`
	Recursive bool `json:"recursive,omitempty"`
}

// ConfigAPI is git's configuration: identity, kept branches, submodules.
type ConfigAPI interface {
	// Identity returns the effective user.name and user.email of repo (the global ones when repo is "").
	Identity(repo string) (Identity, error)
	// SetIdentity sets user.name and user.email locally for repo, or globally when repo is "" or scope is
	// ScopeGlobal (the global config of the git that runs repo: a repository inside WSL has the distribution's own).
	SetIdentity(repo, name, email string, scope IdentityScope) error
	// KeepBranch keeps a branch name or pattern ("env/*") out of Clean up branches, here and on the remote, or stops
	// keeping it. It is saved in the repository's own git config (adar.keepBranch, shared by its worktrees).
	KeepBranch(repo, name string, keep bool) error
	UpdateSubmodules(repo string, opts SubmoduleOptions) error
}

// GithubConnectionOptions tunes PullsAPI.GithubConnection.
type GithubConnectionOptions struct {
	// DetectGh asks gh whether it is signed in (the sign-in dialog).
	DetectGh bool `json:"detectGh,omitempty"`
	// Server is a GitHub Enterprise server to ask about.
	Server string `json:"server,omitempty"`
}

// GithubServerTarget is a GitHub Enterprise server to connect: its address, and the host of the remote that asked.
type GithubServerTarget struct {
	URL        string `json:"url"`
	RemoteHost string `json:"remoteHost,omitempty"`
}

// BitbucketKind says whether a Bitbucket connection is Cloud or a Data Center server.
type BitbucketKind string

// The kinds of Bitbucket.
const (
	BitbucketKindCloud  BitbucketKind = "cloud"
	BitbucketKindServer BitbucketKind = "server"
)

// BitbucketConnect is how to turn Bitbucket pull requests on: Cloud with the Atlassian account email and an API
// token, or a Data Center server (its web address, the host of the remote that asked) with an HTTP access token. It
// is a discriminated union in TS: one struct here, Kind says which fields count.
type BitbucketConnect struct {
	Kind  BitbucketKind `json:"kind"`
	Token string        `json:"token"`
	// Email is for BitbucketKindCloud.
	Email string `json:"email,omitempty"`
	// URL and RemoteHost are for BitbucketKindServer.
	URL        string `json:"url,omitempty"`
	RemoteHost string `json:"remoteHost,omitempty"`
}

// BitbucketTarget is the Bitbucket connection to turn off: Cloud, or the Data Center server at URL.
type BitbucketTarget struct {
	Kind BitbucketKind `json:"kind"`
	URL  string        `json:"url,omitempty"`
}

// GitlabConnectionsOptions tunes PullsAPI.GitlabConnections.
type GitlabConnectionsOptions struct {
	// Detect is a server's address (from the sign-in dialog): say whether glab or git's credential helper has a
	// token for it.
	Detect string `json:"detect,omitempty"`
}

// GitlabConnect is how to turn GitLab merge requests on for an instance (its web address, the host of the remote
// that asked): with a personal access token (checked first, then kept encrypted), or with glab's sign-in or the
// token git's credential helper keeps for it (asked for each time, never stored).
type GitlabConnect struct {
	URL string `json:"url"`
	// Method is ServerAuthToken, ServerAuthGlab or ServerAuthGit; token when empty.
	Method     ServerAuth `json:"method,omitempty"`
	Token      string     `json:"token,omitempty"`
	RemoteHost string     `json:"remoteHost,omitempty"`
}

// AzureConnect is an Azure DevOps organization (https://dev.azure.com/<org>) and its personal access token.
type AzureConnect struct {
	URL   string `json:"url"`
	Token string `json:"token"`
}

// MergePullOptions tunes PullsAPI.MergePullRequest.
type MergePullOptions struct {
	Method MergeMethod `json:"method"`
	// HeadSHA (full or abbreviated) is what the pull request's head must still be.
	HeadSHA string `json:"headSha"`
}

// PreparePullReviewOptions tunes PullsAPI.PreparePullReview.
type PreparePullReviewOptions struct {
	Head    string  `json:"head"`
	BaseRef string  `json:"baseRef"`
	BaseSHA *string `json:"baseSha,omitempty"`
	// Since is the commit last reviewed.
	Since *string `json:"since,omitempty"`
}

// PullsAPI is pull requests (opt-in, see hosting.go): GitHub, GitLab, Bitbucket Cloud and Data Center, Azure
// DevOps.
type PullsAPI interface {
	// GithubConnection says how Adar signs in to GitHub and its GitHub Enterprise servers. It talks to GitHub only
	// when pull requests are on; it asks gh whether it is signed in only with opts.DetectGh (for opts.Server's host
	// when given) or when gh is the sign-in.
	GithubConnection(opts GithubConnectionOptions) (GithubConnection, error)
	// ConnectGithub turns pull requests on with gh's sign-in or a personal access token (checked first, then kept
	// encrypted): for github.com, or for the GitHub Enterprise server when server is not nil.
	ConnectGithub(method GithubAuthMethod, token string, server *GithubServerTarget) (GithubConnection, error)
	// DisconnectGithub turns pull requests off (for github.com when server is "", or a GitHub Enterprise server) and
	// forgets a stored token.
	DisconnectGithub(server string) (GithubConnection, error)
	// AuthorAvatars returns authors' pictures from the provider of a repository whose pull requests are on, as data:
	// URLs by lower-case email; authors it has none for are left out. Nothing is asked while pull requests are off.
	AuthorAvatars(repo string, authors []AuthorAsk) (map[string]string, error)
	// StartGithubSignIn signs in to github.com from the browser: a code to type on GitHub's page (OAuth device flow).
	StartGithubSignIn() (GithubDeviceCode, error)
	// CheckGithubSignIn says whether the code was entered and approved: the connection once it was (pull requests
	// are then on, the token kept encrypted), nil while it is still waiting. Asking more often than GitHub allows
	// just returns nil.
	CheckGithubSignIn(id string) (*GithubConnection, error)
	CancelGithubSignIn(id string) error
	// BitbucketConnections returns Bitbucket Cloud and the Data Center servers pull requests are on for, and who is
	// signed in to each.
	BitbucketConnections() (BitbucketConnections, error)
	// ConnectBitbucket turns Bitbucket pull requests on; the token is checked first, then kept encrypted.
	ConnectBitbucket(opts BitbucketConnect) (BitbucketConnections, error)
	DisconnectBitbucket(target BitbucketTarget) (BitbucketConnections, error)
	// GitlabConnections returns the GitLab instances merge requests are on for (gitlab.com included), and who is
	// signed in to each.
	GitlabConnections(opts GitlabConnectionsOptions) (GitlabConnections, error)
	ConnectGitlab(opts GitlabConnect) (GitlabConnections, error)
	DisconnectGitlab(url string) (GitlabConnections, error)
	// AzureConnections returns the Azure DevOps organizations pull requests are on for, and who is signed in to each.
	AzureConnections() (AzureConnections, error)
	// ConnectAzure turns Azure DevOps pull requests on for an organization: the token is checked, then kept encrypted.
	ConnectAzure(opts AzureConnect) (AzureConnections, error)
	DisconnectAzure(url string) (AzureConnections, error)
	// PullRequests returns the pull requests of the repository's remote; nil when it has no supported one or pull
	// requests are off for it.
	PullRequests(repo string) (*RepoPullRequests, error)
	// PullRequestCommits returns a pull request's commits as the provider has them (at most 100, newest first).
	PullRequestCommits(repo string, number int) ([]PullCommit, error)
	// PullRequestMergeChecks says what would stop a merge now, when the provider says it (Bitbucket Data Center,
	// GitLab); nil otherwise.
	PullRequestMergeChecks(repo string, number int) (*MergeChecks, error)
	// ProtectedBranches returns the names and patterns ("release/*") of the branches the repository's service
	// protects, for Clean up branches; known is false when it would not say to this sign-in (Bitbucket tells only
	// repository admins). Refused when pull requests are off.
	ProtectedBranches(repo string) (branches []string, known bool, err error)
	// CreatePullRequest opens a pull request on the repository's remote (the head branch must be pushed there
	// already).
	CreatePullRequest(repo string, opts CreatePullOptions) (PullRequest, error)
	// MergePullRequest merges a pull request on its provider; refused when its head is no longer opts.HeadSHA.
	MergePullRequest(repo string, number int, opts MergePullOptions) error
	// PullRequestBranch makes the local branch for a pull request, without checking it out: its own branch
	// tracking the remote, or pr/<number> (GitLab: mr/<number>) for one from a fork (created or fast-forwarded). It
	// returns the branch name.
	PullRequestBranch(repo string, number int) (string, error)
	// PullReview returns what the review view shows of a pull request: Viewed marks, line comment threads, reviews,
	// the conversation.
	PullReview(repo string, number int) (PullReviewData, error)
	// PullReviewAction comments, replies, resolves a thread, marks a file viewed or submits a review on the pull
	// request's service.
	PullReviewAction(repo string, number int, action ReviewAction) error
	// PreparePullReview makes sure the repository has the pull request's commits (fetching them if needed, without
	// creating branches) and says where its changes start (BaseSHA: the base branch's last commit on the service,
	// fetched when missing); with opts.Since (the commit last reviewed), how the pull request moved on from it.
	PreparePullReview(repo string, number int, opts PreparePullReviewOptions) (ReviewRange, error)
	// NotifyPullRequest shows a system notification about a pull request; a click opens it in Adar (EventOpenPull).
	NotifyPullRequest(repo string, notice PullNotice) error
}

// API is the whole contract between the UI and the backend.
type API interface {
	SystemAPI
	FilesAPI
	MarkdownAPI
	RepoAPI
	HistoryAPI
	AgentsAPI
	TerminalAPI
	WorkingTreeAPI
	BranchesAPI
	RebaseAPI
	ConflictsAPI
	TagsAPI
	StashAPI
	RemotesAPI
	ConfigAPI
	PullsAPI
	// RunGit runs any git command (the Git console); args exclude the leading "git".
	RunGit(repo string, args []string) (GitCommandResult, error)
}

// APIMethod is the TS name of an API method, as the IPC/HTTP layers named it.
type APIMethod string

// APIMethods lists every API method by its TS name: the IPC/HTTP layers rejected anything else.
var APIMethods = []APIMethod{
	"getAppInfo",
	"pickDirectory",
	"wslHomeFolder",
	"openExternal",
	"showInFolder",
	"openInTerminal",
	"openInEditor",
	"getSettings",
	"updateSettings",
	"getRecentRepos",
	"removeRecentRepo",
	"findRepositories",
	"answerCredentialRequest",
	"listFiles",
	"listFolder",
	"readTextFile",
	"saveTextFile",
	"pathKind",
	"pickFile",
	"pickSaveFile",
	"createFile",
	"createFolder",
	"listDrafts",
	"createDraft",
	"deleteDraft",
	"readMarkdownFile",
	"markdownImage",
	"markdownLink",
	"pickMarkdownFile",
	"markdownDefaultApp",
	"setMarkdownDefaultApp",
	"openRepo",
	"trustRepo",
	"closeRepo",
	"initRepo",
	"cloneRepo",
	"getRepoInfo",
	"getLog",
	"getRefs",
	"getBranchCleanup",
	"getBranchOwnCommits",
	"getReflog",
	"getLostCommits",
	"findDanglingCommits",
	"getWorktrees",
	"watchAgents",
	"notifyAgent",
	"terminalOpen",
	"terminalAttach",
	"terminalWrite",
	"terminalResize",
	"terminalAck",
	"terminalSeen",
	"terminalClose",
	"terminalList",
	"terminalImage",
	"terminalOpenFile",
	"notifyTerminal",
	"prepareWorkReview",
	"getCommitDetails",
	"getCompareFiles",
	"getFileHistory",
	"getBlame",
	"getFileContent",
	"getStatus",
	"getDiff",
	"stageFiles",
	"stageAll",
	"unstageFiles",
	"unstageAll",
	"discardFiles",
	"discardAll",
	"applyPatch",
	"commit",
	"getHeadMessage",
	"getMergeMessage",
	"addToGitignore",
	"checkout",
	"createBranch",
	"deleteBranch",
	"moveBranch",
	"addWorktree",
	"removeWorktree",
	"setWorktreeLocked",
	"pruneWorktrees",
	"renameBranch",
	"setUpstream",
	"fastForwardBranch",
	"merge",
	"rebase",
	"cherryPick",
	"revert",
	"reset",
	"continueOperation",
	"abortOperation",
	"skipOperation",
	"getRewordInfo",
	"rewordCommit",
	"getRebaseCommits",
	"getRebaseMergeCount",
	"interactiveRebase",
	"getConflictVersions",
	"resolveConflict",
	"markResolved",
	"createTag",
	"deleteTag",
	"pushTag",
	"deleteRemoteTag",
	"stashSave",
	"stashApply",
	"stashDrop",
	"getStashDetails",
	"fetch",
	"pull",
	"push",
	"deleteRemoteBranch",
	"addRemote",
	"removeRemote",
	"renameRemote",
	"setRemoteUrl",
	"getIdentity",
	"setIdentity",
	"keepBranch",
	"updateSubmodules",
	"getGithubConnection",
	"connectGithub",
	"disconnectGithub",
	"startGithubSignIn",
	"checkGithubSignIn",
	"cancelGithubSignIn",
	"getAuthorAvatars",
	"getBitbucketConnections",
	"connectBitbucket",
	"disconnectBitbucket",
	"getGitlabConnections",
	"connectGitlab",
	"disconnectGitlab",
	"getAzureConnections",
	"connectAzure",
	"disconnectAzure",
	"getPullRequests",
	"getPullRequestCommits",
	"getPullRequestMergeChecks",
	"getProtectedBranches",
	"createPullRequest",
	"mergePullRequest",
	"pullRequestBranch",
	"getPullReview",
	"pullReviewAction",
	"preparePullReview",
	"notifyPullRequest",
	"runGit",
}

// The channels of the Electron app's IPC.
const (
	IPCInvokeChannel = "adar:invoke"
	IPCEventChannel  = "adar:event"
)

// InvokeResponse is the envelope used over IPC/HTTP so structured errors survive serialisation: Value when OK,
// Error otherwise.
type InvokeResponse[T any] struct {
	OK    bool              `json:"ok"`
	Value T                 `json:"value,omitempty"`
	Error *AdarErrorPayload `json:"error,omitempty"`
}
