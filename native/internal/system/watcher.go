package system

import (
	"time"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// The watcher: file events of a repository's folder and git dir turned into repo-changed events by scope
// (worktree, index, refs), debounced; a poll of git's files and of a status signature where file events are silent
// (network drives, WSL), the repository then marked degraded.

// ClassifyGitDirPath maps a path in the git dir to the scope it changes; ok is false for what changes nothing
// shown (objects, logs, locks, FETCH_HEAD…).
func ClassifyGitDirPath(rel string) (shared.RepoChangeScope, bool) {
	// not ported
	return "", false
}

// ClassifyWorktreePath maps a path of the worktree to its scope; ok is false inside .git and node_modules.
func ClassifyWorktreePath(rel string) (shared.RepoChangeScope, bool) {
	// not ported
	return "", false
}

// LooseRefsSignature sums up the folders of loose refs (their names and times), at most limit folders
// (0: no limit); ":missing" when refs is not there.
func LooseRefsSignature(refs string, limit int) string {
	// not ported
	return ""
}

// WatcherOptions tune a WatcherManager.
type WatcherOptions struct {
	// FSWatch listens to file events (off in tests: polling only).
	FSWatch bool
	// Poll is how often git's files are polled while file events are silent (0: never).
	Poll time.Duration
	// Grace is how long file events have to prove themselves before polling reports.
	Grace time.Duration
	// Debounce gathers events into one batch; MaxWait caps how long a batch waits.
	Debounce time.Duration
	MaxWait  time.Duration
	// SignatureEvery is how often the worktree's status signature is compared while file events are silent.
	SignatureEvery time.Duration
	// WorktreeSignature sums up the worktree's status (nil: git's).
	WorktreeSignature func(repo string) (string, bool)
	// IgnoredPaths says which of paths git ignores (nil: git's).
	IgnoredPaths func(repo string, paths []string) map[string]bool
}

// WatchTarget is a repository to watch.
type WatchTarget struct {
	RepoPath string
	GitDir   string
	IsBare   bool
}

// WatcherManager watches repositories and emits repo-changed events.
type WatcherManager struct {
	emit func(shared.AdarEvent)
	opts WatcherOptions
}

// NewWatcherManager makes a watcher.
func NewWatcherManager(emit func(shared.AdarEvent), opts WatcherOptions) *WatcherManager {
	return &WatcherManager{emit: emit, opts: opts}
}

// Start watches a repository (again: nothing more).
func (w *WatcherManager) Start(t WatchTarget) {
	// not ported
}

// Stop stops watching repo; StopAll every repository.
func (w *WatcherManager) Stop(repo string) {
	// not ported
}

// StopAll stops watching every repository.
func (w *WatcherManager) StopAll() {
	// not ported
}

// IsWatching reports whether repo is watched.
func (w *WatcherManager) IsWatching(repo string) bool {
	// not ported
	return false
}

// HealthOf says whether file events work for repo: "unknown", "healthy" or "degraded".
func (w *WatcherManager) HealthOf(repo string) string {
	// not ported
	return ""
}

// NotifyFsEvent hears a file event of repo (scope "" proves file events work without changing anything).
func (w *WatcherManager) NotifyFsEvent(repo string, scope shared.RepoChangeScope, path string) {
	// not ported
}
