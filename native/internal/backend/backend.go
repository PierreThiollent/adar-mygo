// Package backend is Adar's backend: everything the window asks of git, the file system and the hosting services,
// as the methods of shared.API. It mirrors src/main/backend.ts of the Electron app.
package backend

import (
	"errors"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// errNotPorted is what a method returns until it is ported.
var errNotPorted = errors.New("not ported")

// Platform is what the backend asks of the system it runs on.
type Platform interface {
	// PickDirectory asks the user for a folder; "" when they cancel.
	PickDirectory(opts shared.PickDirectoryOptions) (string, error)
	OpenExternal(url string) error
	ShowInFolder(path string) error
	// PickFile asks the user for a file; "" when they cancel.
	PickFile(opts PickFileDialog) (string, error)
	// PickSaveFile asks where to save a file (the system's dialog asks before replacing one); "" when cancelled.
	PickSaveFile(defaultPath string) (string, error)
}

// FileFilter names a kind of file a dialog offers, by its extensions.
type FileFilter struct {
	Name       string
	Extensions []string
}

// PickFileDialog is what a file dialog shows.
type PickFileDialog struct {
	DefaultPath string
	Filters     []FileFilter
}

// Options are what a Backend is made with.
type Options struct {
	// UserDataDir is where settings, recent repositories and drafts are kept.
	UserDataDir string
	// AppVersion is the running version of Adar.
	AppVersion string
	Platform   Platform
	// Emit sends an event to the window.
	Emit func(shared.AdarEvent)
	// FixShellPath reads PATH from the user's login shell (off in tests).
	FixShellPath bool
}

// Backend serves shared.API.
type Backend struct {
	opts Options
	// gitOverride, set by tests only, answers a git run in place of git when handled is true.
	gitOverride func(repo string, args []string) (stdout, stderr string, code int, handled bool)
}

var _ shared.API = (*Backend)(nil)

// New makes a backend.
func New(opts Options) *Backend {
	return &Backend{opts: opts}
}

// Close stops what the backend runs (watchers, terminals) and waits for it.
func (b *Backend) Close() error {
	return nil
}

func (b *Backend) AppInfo() (shared.AppInfo, error) {
	var r0 shared.AppInfo
	return r0, errNotPorted
}

func (b *Backend) PickDirectory(opts shared.PickDirectoryOptions) (string, error) {
	var r0 string
	return r0, errNotPorted
}

func (b *Backend) WSLHomeFolder() (string, error) {
	var r0 string
	return r0, errNotPorted
}

func (b *Backend) OpenExternal(url string) error {
	return errNotPorted
}

func (b *Backend) ShowInFolder(path string) error {
	return errNotPorted
}

func (b *Backend) OpenInTerminal(path string) error {
	return errNotPorted
}

func (b *Backend) OpenInEditor(path string) error {
	return errNotPorted
}

func (b *Backend) Settings() (shared.AppSettings, error) {
	var r0 shared.AppSettings
	return r0, errNotPorted
}

func (b *Backend) UpdateSettings(patch map[string]any) (shared.AppSettings, error) {
	var r0 shared.AppSettings
	return r0, errNotPorted
}

func (b *Backend) RecentRepos() ([]shared.RecentRepo, error) {
	var r0 []shared.RecentRepo
	return r0, errNotPorted
}

func (b *Backend) RemoveRecentRepo(path string) error {
	return errNotPorted
}

func (b *Backend) FindRepositories(path string) ([]shared.FoundRepo, error) {
	var r0 []shared.FoundRepo
	return r0, errNotPorted
}

func (b *Backend) AnswerCredentialRequest(id string, value *string) error {
	return errNotPorted
}

func (b *Backend) ListFiles(repo string) (shared.FileListing, error) {
	var r0 shared.FileListing
	return r0, errNotPorted
}

func (b *Backend) ListFolder(repo, dir string) ([]shared.FolderEntry, error) {
	var r0 []shared.FolderEntry
	return r0, errNotPorted
}

func (b *Backend) ReadTextFile(path string, opts shared.ReadTextFileOptions) (*shared.TextFile, error) {
	var r0 *shared.TextFile
	return r0, errNotPorted
}

func (b *Backend) SaveTextFile(path string, save shared.TextFileSave) (shared.SavedFile, error) {
	var r0 shared.SavedFile
	return r0, errNotPorted
}

func (b *Backend) PathKind(path string) (shared.PathKind, error) {
	var r0 shared.PathKind
	return r0, errNotPorted
}

func (b *Backend) PickFile(opts shared.PickFileOptions) (string, error) {
	var r0 string
	return r0, errNotPorted
}

func (b *Backend) PickSaveFile(opts shared.PickFileOptions) (string, error) {
	var r0 string
	return r0, errNotPorted
}

func (b *Backend) CreateFile(repo, path string) error {
	return errNotPorted
}

func (b *Backend) CreateFolder(repo, path string) error {
	return errNotPorted
}

func (b *Backend) ListDrafts(repo string) ([]shared.DraftInfo, error) {
	var r0 []shared.DraftInfo
	return r0, errNotPorted
}

func (b *Backend) CreateDraft(repo string) (shared.DraftInfo, error) {
	var r0 shared.DraftInfo
	return r0, errNotPorted
}

func (b *Backend) DeleteDraft(repo, path string) error {
	return errNotPorted
}

func (b *Backend) ReadMarkdownFile(path string, opts shared.ReadMarkdownOptions) (*shared.MarkdownFile, error) {
	var r0 *shared.MarkdownFile
	return r0, errNotPorted
}

func (b *Backend) MarkdownImage(doc, src string) (string, error) {
	var r0 string
	return r0, errNotPorted
}

func (b *Backend) MarkdownLink(doc, href string) (*shared.MarkdownLink, error) {
	var r0 *shared.MarkdownLink
	return r0, errNotPorted
}

func (b *Backend) PickMarkdownFile(opts shared.PickFileOptions) (string, error) {
	var r0 string
	return r0, errNotPorted
}

func (b *Backend) MarkdownDefaultApp() (*bool, error) {
	var r0 *bool
	return r0, errNotPorted
}

func (b *Backend) SetMarkdownDefaultApp() error {
	return errNotPorted
}

func (b *Backend) OpenRepo(path string) (shared.RepoInfo, error) {
	var r0 shared.RepoInfo
	return r0, errNotPorted
}

func (b *Backend) TrustRepo(path string) error {
	return errNotPorted
}

func (b *Backend) CloseRepo(repo string) error {
	return errNotPorted
}

func (b *Backend) InitRepo(path string, opts shared.InitRepoOptions) (shared.RepoInfo, error) {
	var r0 shared.RepoInfo
	return r0, errNotPorted
}

func (b *Backend) CloneRepo(url, parentDir string, opts shared.CloneOptions) (shared.RepoInfo, error) {
	var r0 shared.RepoInfo
	return r0, errNotPorted
}

func (b *Backend) RepoInfo(repo string) (shared.RepoInfo, error) {
	var r0 shared.RepoInfo
	return r0, errNotPorted
}

func (b *Backend) Log(repo string, opts shared.LogOptions) (shared.CommitPage, error) {
	var r0 shared.CommitPage
	return r0, errNotPorted
}

func (b *Backend) Refs(repo string) (shared.RefsResult, error) {
	var r0 shared.RefsResult
	return r0, errNotPorted
}

func (b *Backend) BranchCleanup(repo string, opts shared.BranchCleanupOptions) (shared.BranchCleanupInfo, error) {
	var r0 shared.BranchCleanupInfo
	return r0, errNotPorted
}

func (b *Backend) BranchOwnCommits(repo, name string) (int, error) {
	var r0 int
	return r0, errNotPorted
}

func (b *Backend) Reflog(repo, ref string) ([]shared.ReflogEntry, error) {
	var r0 []shared.ReflogEntry
	return r0, errNotPorted
}

func (b *Backend) LostCommits(repo string) (shared.LostCommits, error) {
	var r0 shared.LostCommits
	return r0, errNotPorted
}

func (b *Backend) FindDanglingCommits(repo string) ([]shared.DanglingCommit, error) {
	var r0 []shared.DanglingCommit
	return r0, errNotPorted
}

func (b *Backend) Worktrees(repo string) ([]shared.Worktree, error) {
	var r0 []shared.Worktree
	return r0, errNotPorted
}

func (b *Backend) PrepareWorkReview(repo string, opts shared.WorkReviewOptions) (shared.WorkReviewRange, error) {
	var r0 shared.WorkReviewRange
	return r0, errNotPorted
}

func (b *Backend) CommitDetails(repo, sha string) (shared.CommitDetails, error) {
	var r0 shared.CommitDetails
	return r0, errNotPorted
}

func (b *Backend) CompareFiles(repo, from, to string) ([]shared.FileChange, error) {
	var r0 []shared.FileChange
	return r0, errNotPorted
}

func (b *Backend) FileHistory(repo, path string, opts shared.FileHistoryOptions) ([]shared.Commit, error) {
	var r0 []shared.Commit
	return r0, errNotPorted
}

func (b *Backend) Blame(repo, path, rev string) ([]shared.BlameLine, error) {
	var r0 []shared.BlameLine
	return r0, errNotPorted
}

func (b *Backend) FileContent(repo, path string, rev shared.ContentRev) (shared.FileContent, error) {
	var r0 shared.FileContent
	return r0, errNotPorted
}

func (b *Backend) WatchAgents(repos []string) error {
	return errNotPorted
}

func (b *Backend) NotifyAgent(notice shared.AgentNotice) error {
	return errNotPorted
}

func (b *Backend) TerminalOpen(opts shared.TerminalOpen) (shared.TerminalInfo, error) {
	var r0 shared.TerminalInfo
	return r0, errNotPorted
}

func (b *Backend) TerminalAttach(id string) (shared.TerminalAttach, error) {
	var r0 shared.TerminalAttach
	return r0, errNotPorted
}

func (b *Backend) TerminalWrite(id, data string) error {
	return errNotPorted
}

func (b *Backend) TerminalResize(id string, cols, rows int) error {
	return errNotPorted
}

func (b *Backend) TerminalAck(id string, chars int) error {
	return errNotPorted
}

func (b *Backend) TerminalSeen(id string) error {
	return errNotPorted
}

func (b *Backend) TerminalClose(id string) error {
	return errNotPorted
}

func (b *Backend) TerminalList() ([]shared.TerminalInfo, error) {
	var r0 []shared.TerminalInfo
	return r0, errNotPorted
}

func (b *Backend) NotifyTerminal(notice shared.TerminalNotice) error {
	return errNotPorted
}

func (b *Backend) TerminalImage(path string) (*shared.TerminalImage, error) {
	var r0 *shared.TerminalImage
	return r0, errNotPorted
}

func (b *Backend) TerminalOpenFile(path string) error {
	return errNotPorted
}

func (b *Backend) Status(repo string) (shared.WorkingStatus, error) {
	var r0 shared.WorkingStatus
	return r0, errNotPorted
}

func (b *Backend) Diff(repo string, target shared.DiffTarget, opts shared.DiffOptions) (shared.FileDiff, error) {
	var r0 shared.FileDiff
	return r0, errNotPorted
}

func (b *Backend) StageFiles(repo string, paths []string) error {
	return errNotPorted
}

func (b *Backend) StageAll(repo string) error {
	return errNotPorted
}

func (b *Backend) UnstageFiles(repo string, paths []string) error {
	return errNotPorted
}

func (b *Backend) UnstageAll(repo string) error {
	return errNotPorted
}

func (b *Backend) DiscardFiles(repo string, paths []string) error {
	return errNotPorted
}

func (b *Backend) DiscardAll(repo string) error {
	return errNotPorted
}

func (b *Backend) ApplyPatch(repo, patch string, opts shared.PatchApplyOptions) error {
	return errNotPorted
}

func (b *Backend) Commit(repo string, opts shared.CommitOptions) (string, error) {
	var r0 string
	return r0, errNotPorted
}

func (b *Backend) HeadMessage(repo string) (string, error) {
	var r0 string
	return r0, errNotPorted
}

func (b *Backend) MergeMessage(repo string) (string, error) {
	var r0 string
	return r0, errNotPorted
}

func (b *Backend) AddToGitignore(repo, pattern string) error {
	return errNotPorted
}

func (b *Backend) Checkout(repo, ref string, opts shared.ForceOptions) error {
	return errNotPorted
}

func (b *Backend) CreateBranch(repo, name, startPoint string, opts shared.CreateBranchOptions) error {
	return errNotPorted
}

func (b *Backend) DeleteBranch(repo, name string, opts shared.ForceOptions) error {
	return errNotPorted
}

func (b *Backend) MoveBranch(repo, branch, to, from string) error {
	return errNotPorted
}

func (b *Backend) AddWorktree(repo string, opts shared.AddWorktreeOptions) (string, error) {
	var r0 string
	return r0, errNotPorted
}

func (b *Backend) RemoveWorktree(repo, worktree string, opts shared.ForceOptions) error {
	return errNotPorted
}

func (b *Backend) SetWorktreeLocked(repo, worktree string, locked bool) error {
	return errNotPorted
}

func (b *Backend) PruneWorktrees(repo string) error {
	return errNotPorted
}

func (b *Backend) RenameBranch(repo, oldName, newName string) error {
	return errNotPorted
}

func (b *Backend) SetUpstream(repo, branch, upstream string) error {
	return errNotPorted
}

func (b *Backend) FastForwardBranch(repo, branch, to string) error {
	return errNotPorted
}

func (b *Backend) Merge(repo, ref string, opts shared.MergeOptions) (shared.OperationResult, error) {
	var r0 shared.OperationResult
	return r0, errNotPorted
}

func (b *Backend) Rebase(repo, onto string) (shared.OperationResult, error) {
	var r0 shared.OperationResult
	return r0, errNotPorted
}

func (b *Backend) CherryPick(repo string, shas []string, opts shared.CherryPickOptions) (shared.OperationResult, error) {
	var r0 shared.OperationResult
	return r0, errNotPorted
}

func (b *Backend) Revert(repo, sha string, opts shared.RevertOptions) (shared.OperationResult, error) {
	var r0 shared.OperationResult
	return r0, errNotPorted
}

func (b *Backend) Reset(repo, target string, mode shared.ResetMode) error {
	return errNotPorted
}

func (b *Backend) ContinueOperation(repo string, opts shared.ContinueOptions) (shared.OperationResult, error) {
	var r0 shared.OperationResult
	return r0, errNotPorted
}

func (b *Backend) AbortOperation(repo string) error {
	return errNotPorted
}

func (b *Backend) SkipOperation(repo string) (shared.OperationResult, error) {
	var r0 shared.OperationResult
	return r0, errNotPorted
}

func (b *Backend) RewordInfo(repo, sha string) (shared.RewordInfo, error) {
	var r0 shared.RewordInfo
	return r0, errNotPorted
}

func (b *Backend) RewordCommit(repo, sha, message string) (shared.RewordResult, error) {
	var r0 shared.RewordResult
	return r0, errNotPorted
}

func (b *Backend) RebaseCommits(repo, base string) ([]shared.Commit, error) {
	var r0 []shared.Commit
	return r0, errNotPorted
}

func (b *Backend) RebaseMergeCount(repo, base string) (int, error) {
	var r0 int
	return r0, errNotPorted
}

func (b *Backend) InteractiveRebase(repo, base string, todo []shared.RebaseTodoItem, opts shared.InteractiveRebaseOptions) (shared.OperationResult, error) {
	var r0 shared.OperationResult
	return r0, errNotPorted
}

func (b *Backend) ConflictVersions(repo, path string) (shared.ConflictVersions, error) {
	var r0 shared.ConflictVersions
	return r0, errNotPorted
}

func (b *Backend) ResolveConflict(repo, path string, resolution shared.ConflictResolution) error {
	return errNotPorted
}

func (b *Backend) MarkResolved(repo string, paths []string) error {
	return errNotPorted
}

func (b *Backend) CreateTag(repo, name, sha string, opts shared.CreateTagOptions) error {
	return errNotPorted
}

func (b *Backend) DeleteTag(repo, name string) error {
	return errNotPorted
}

func (b *Backend) PushTag(repo, remote, name string) error {
	return errNotPorted
}

func (b *Backend) DeleteRemoteTag(repo, remote, name string) error {
	return errNotPorted
}

func (b *Backend) StashSave(repo string, opts shared.StashSaveOptions) error {
	return errNotPorted
}

func (b *Backend) StashApply(repo string, index int, opts shared.StashApplyOptions) (shared.OperationResult, error) {
	var r0 shared.OperationResult
	return r0, errNotPorted
}

func (b *Backend) StashDrop(repo string, index int) error {
	return errNotPorted
}

func (b *Backend) StashDetails(repo string, index int) (shared.CommitDetails, error) {
	var r0 shared.CommitDetails
	return r0, errNotPorted
}

func (b *Backend) Fetch(repo string, opts shared.FetchOptions) error {
	return errNotPorted
}

func (b *Backend) Pull(repo string, opts shared.PullOptions) (shared.OperationResult, error) {
	var r0 shared.OperationResult
	return r0, errNotPorted
}

func (b *Backend) Push(repo string, opts shared.PushOptions) error {
	return errNotPorted
}

func (b *Backend) DeleteRemoteBranch(repo, remote, branch string) error {
	return errNotPorted
}

func (b *Backend) AddRemote(repo, name, url string) error {
	return errNotPorted
}

func (b *Backend) RemoveRemote(repo, name string) error {
	return errNotPorted
}

func (b *Backend) RenameRemote(repo, oldName, newName string) error {
	return errNotPorted
}

func (b *Backend) SetRemoteURL(repo, name, url string) error {
	return errNotPorted
}

func (b *Backend) Identity(repo string) (shared.Identity, error) {
	var r0 shared.Identity
	return r0, errNotPorted
}

func (b *Backend) SetIdentity(repo, name, email string, scope shared.IdentityScope) error {
	return errNotPorted
}

func (b *Backend) KeepBranch(repo, name string, keep bool) error {
	return errNotPorted
}

func (b *Backend) UpdateSubmodules(repo string, opts shared.SubmoduleOptions) error {
	return errNotPorted
}

func (b *Backend) GithubConnection(opts shared.GithubConnectionOptions) (shared.GithubConnection, error) {
	var r0 shared.GithubConnection
	return r0, errNotPorted
}

func (b *Backend) ConnectGithub(method shared.GithubAuthMethod, token string, server *shared.GithubServerTarget) (shared.GithubConnection, error) {
	var r0 shared.GithubConnection
	return r0, errNotPorted
}

func (b *Backend) DisconnectGithub(server string) (shared.GithubConnection, error) {
	var r0 shared.GithubConnection
	return r0, errNotPorted
}

func (b *Backend) AuthorAvatars(repo string, authors []shared.AuthorAsk) (map[string]string, error) {
	var r0 map[string]string
	return r0, errNotPorted
}

func (b *Backend) StartGithubSignIn() (shared.GithubDeviceCode, error) {
	var r0 shared.GithubDeviceCode
	return r0, errNotPorted
}

func (b *Backend) CheckGithubSignIn(id string) (*shared.GithubConnection, error) {
	var r0 *shared.GithubConnection
	return r0, errNotPorted
}

func (b *Backend) CancelGithubSignIn(id string) error {
	return errNotPorted
}

func (b *Backend) BitbucketConnections() (shared.BitbucketConnections, error) {
	var r0 shared.BitbucketConnections
	return r0, errNotPorted
}

func (b *Backend) ConnectBitbucket(opts shared.BitbucketConnect) (shared.BitbucketConnections, error) {
	var r0 shared.BitbucketConnections
	return r0, errNotPorted
}

func (b *Backend) DisconnectBitbucket(target shared.BitbucketTarget) (shared.BitbucketConnections, error) {
	var r0 shared.BitbucketConnections
	return r0, errNotPorted
}

func (b *Backend) GitlabConnections(opts shared.GitlabConnectionsOptions) (shared.GitlabConnections, error) {
	var r0 shared.GitlabConnections
	return r0, errNotPorted
}

func (b *Backend) ConnectGitlab(opts shared.GitlabConnect) (shared.GitlabConnections, error) {
	var r0 shared.GitlabConnections
	return r0, errNotPorted
}

func (b *Backend) DisconnectGitlab(url string) (shared.GitlabConnections, error) {
	var r0 shared.GitlabConnections
	return r0, errNotPorted
}

func (b *Backend) AzureConnections() (shared.AzureConnections, error) {
	var r0 shared.AzureConnections
	return r0, errNotPorted
}

func (b *Backend) ConnectAzure(opts shared.AzureConnect) (shared.AzureConnections, error) {
	var r0 shared.AzureConnections
	return r0, errNotPorted
}

func (b *Backend) DisconnectAzure(url string) (shared.AzureConnections, error) {
	var r0 shared.AzureConnections
	return r0, errNotPorted
}

func (b *Backend) PullRequests(repo string) (*shared.RepoPullRequests, error) {
	var r0 *shared.RepoPullRequests
	return r0, errNotPorted
}

func (b *Backend) PullRequestCommits(repo string, number int) ([]shared.PullCommit, error) {
	var r0 []shared.PullCommit
	return r0, errNotPorted
}

func (b *Backend) PullRequestMergeChecks(repo string, number int) (*shared.MergeChecks, error) {
	var r0 *shared.MergeChecks
	return r0, errNotPorted
}

func (b *Backend) ProtectedBranches(repo string) (branches []string, known bool, err error) {
	return nil, false, errNotPorted
}

func (b *Backend) CreatePullRequest(repo string, opts shared.CreatePullOptions) (shared.PullRequest, error) {
	var r0 shared.PullRequest
	return r0, errNotPorted
}

func (b *Backend) MergePullRequest(repo string, number int, opts shared.MergePullOptions) error {
	return errNotPorted
}

func (b *Backend) PullRequestBranch(repo string, number int) (string, error) {
	var r0 string
	return r0, errNotPorted
}

func (b *Backend) PullReview(repo string, number int) (shared.PullReviewData, error) {
	var r0 shared.PullReviewData
	return r0, errNotPorted
}

func (b *Backend) PullReviewAction(repo string, number int, action shared.ReviewAction) error {
	return errNotPorted
}

func (b *Backend) PreparePullReview(repo string, number int, opts shared.PreparePullReviewOptions) (shared.ReviewRange, error) {
	var r0 shared.ReviewRange
	return r0, errNotPorted
}

func (b *Backend) NotifyPullRequest(repo string, notice shared.PullNotice) error {
	return errNotPorted
}

func (b *Backend) RunGit(repo string, args []string) (shared.GitCommandResult, error) {
	var r0 shared.GitCommandResult
	return r0, errNotPorted
}
