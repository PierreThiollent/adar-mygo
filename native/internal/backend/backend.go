// Package backend is Adar's backend: everything the window asks of git, the file system and the hosting services,
// as the methods of shared.API. It mirrors src/main/backend.ts of the Electron app.
package backend

import (
	"errors"
	"log"
	"path/filepath"

	"github.com/PierreThiollent/adar-mygo/native/internal/hosting"
	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
	"github.com/PierreThiollent/adar-mygo/native/internal/system"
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
	// AskpassExe is the binary git and ssh run for credentials: Adar itself, which plays the askpass helper when
	// started with system.AskpassEnv set. Empty leaves network commands without prompts.
	AskpassExe string
	// Keychain keeps the hosting services' tokens; nil where the system has none.
	Keychain hosting.Keychain
	// NotifyPull shows a notification about a pull request of repo.
	NotifyPull func(repo string, notice shared.PullNotice)
}

// Backend serves shared.API.
type Backend struct {
	// Service serves the pull requests and the hosting services' sign-ins.
	*hosting.Service
	opts Options
	core core
	// askpass asks the window for the credentials of network commands, which run with askpassEnv.
	askpass    *system.AskpassService
	askpassEnv map[string]string
	// gitOverride, set by tests only, answers a git run in place of git when handled is true.
	gitOverride func(repo string, args []string) (stdout, stderr string, code int, handled bool)
}

var _ shared.API = (*Backend)(nil)

// New makes a backend.
func New(opts Options) *Backend {
	b := &Backend{opts: opts}
	b.Service = hosting.NewService(hosting.Deps{UserDataDir: opts.UserDataDir, Settings: b.store(), Keychain: opts.Keychain, Notify: opts.NotifyPull, AppVersion: opts.AppVersion})
	if opts.AskpassExe != "" {
		b.startAskpass()
	}
	return b
}

// startAskpass starts the askpass server; without it, network commands that need credentials fail.
func (b *Backend) startAskpass() {
	s := system.NewAskpassService(filepath.Join(b.opts.UserDataDir, "askpass"), b.opts.AskpassExe, b.emit)
	env, err := s.Start()
	if err != nil {
		log.Printf("askpass: %v", err)
		s.Close()
		return
	}
	b.askpass, b.askpassEnv = s, env
}

// emit sends ev to the window, when there is one.
func (b *Backend) emit(ev shared.AdarEvent) {
	if b.opts.Emit != nil {
		b.opts.Emit(ev)
	}
}

// Close stops what the backend runs (watchers, terminals) and waits for it.
func (b *Backend) Close() error {
	if b.askpass != nil {
		return b.askpass.Close()
	}
	return nil
}

func (b *Backend) WSLHomeFolder() (string, error) {
	var r0 string
	return r0, errNotPorted
}

func (b *Backend) OpenExternal(url string) error {
	return errNotPorted
}

func (b *Backend) OpenInTerminal(path string) error {
	return errNotPorted
}

func (b *Backend) OpenInEditor(path string) error {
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

func (b *Backend) FileHistory(repo, path string, opts shared.FileHistoryOptions) ([]shared.Commit, error) {
	var r0 []shared.Commit
	return r0, errNotPorted
}

func (b *Backend) Blame(repo, path, rev string) ([]shared.BlameLine, error) {
	var r0 []shared.BlameLine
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

func (b *Backend) UpdateSubmodules(repo string, opts shared.SubmoduleOptions) error {
	return errNotPorted
}

func (b *Backend) RunGit(repo string, args []string) (shared.GitCommandResult, error) {
	var r0 shared.GitCommandResult
	return r0, errNotPorted
}
