package system

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/PierreThiollent/adar-mygo/internal/git"
	"github.com/PierreThiollent/adar-mygo/internal/shared"
)

// The watcher: file events of a repository's folder and git dir turned into repo-changed events by scope
// (worktree, index, refs), debounced; a poll of git's files and of a status signature where file events are silent
// (network drives, WSL), the repository then marked degraded.

// ClassifyGitDirPath maps a path in the git dir to the scope it changes; ok is false for what changes nothing
// shown (objects, logs, locks, FETCH_HEAD…).
func ClassifyGitDirPath(rel string) (shared.RepoChangeScope, bool) {
	p := strings.ReplaceAll(rel, "\\", "/")
	if strings.HasSuffix(p, ".lock") {
		return "", false
	}
	switch p {
	case "index":
		return "index", true
	case "info/exclude":
		return "worktree", true
	case "HEAD", "ORIG_HEAD", "packed-refs", "MERGE_HEAD", "CHERRY_PICK_HEAD", "REVERT_HEAD", "BISECT_LOG", "config", "shallow", "logs/refs/stash":
		return "refs", true
	}
	first, _, _ := strings.Cut(p, "/")
	switch first {
	case "refs", "reftable", "rebase-merge", "rebase-apply", "sequencer":
		return "refs", true
	}
	return "", false
}

// ClassifyWorktreePath maps a path of the worktree to its scope; ok is false inside .git and node_modules.
func ClassifyWorktreePath(rel string) (shared.RepoChangeScope, bool) {
	for _, p := range strings.Split(strings.ReplaceAll(rel, "\\", "/"), "/") {
		if p == ".git" || p == "node_modules" {
			return "", false
		}
	}
	return "worktree", true
}

// LooseRefsSignature sums up the folders of loose refs (their names and times), at most limit folders
// (0: no limit); ":missing" when refs is not there.
func LooseRefsSignature(refs string, limit int) string {
	dirs := []string{""}
	var lines []string
	for i := 0; i < len(dirs) && (limit <= 0 || i < limit); i++ {
		rel := dirs[i]
		p := filepath.Join(refs, rel)
		lines = append(lines, rel+":"+stamp(p))
		entries, e := os.ReadDir(p)
		if e != nil {
			continue
		}
		for _, d := range entries {
			if d.IsDir() {
				dirs = append(dirs, filepath.Join(rel, d.Name()))
			}
		}
	}
	return strings.Join(lines, "\n")
}
func stamp(p string) string {
	fi, e := os.Lstat(p)
	if e != nil {
		return "missing"
	}
	return strconv.FormatInt(fi.ModTime().UnixNano(), 10)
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
	mu    sync.Mutex
	repos map[string]*repoWatch
	emit  func(shared.AdarEvent)
	opts  WatcherOptions
}

// NewWatcherManager makes a watcher.
func NewWatcherManager(emit func(shared.AdarEvent), opts WatcherOptions) *WatcherManager {
	return &WatcherManager{emit: emit, opts: opts}
}

// Start watches a repository (again: nothing more).
func (w *WatcherManager) Start(t WatchTarget) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.repos == nil {
		w.repos = map[string]*repoWatch{}
	}
	if w.repos[t.RepoPath] != nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	v := &repoWatch{ctx: ctx, cancel: cancel, events: make(chan watchChange, 512), target: t, manager: w}
	w.repos[t.RepoPath] = v
	// Windows hears nothing of what changes inside WSL: polling only.
	if w.opts.FSWatch && !git.IsWSLPath(t.RepoPath, runtime.GOOS) {
		v.listen(t.GitDir, true)
		if !t.IsBare {
			v.listen(t.RepoPath, false)
		}
	}
	v.wg.Go(v.run)
}

// Stop stops watching repo; StopAll every repository.
func (w *WatcherManager) Stop(repo string) {
	w.mu.Lock()
	v := w.repos[repo]
	delete(w.repos, repo)
	w.mu.Unlock()
	if v != nil {
		v.cancel()
		v.wg.Wait()
	}
}

// StopAll stops watching every repository.
func (w *WatcherManager) StopAll() {
	w.mu.Lock()
	old := w.repos
	w.repos = nil
	w.mu.Unlock()
	for _, v := range old {
		v.cancel()
		v.wg.Wait()
	}
}

// IsWatching reports whether repo is watched.
func (w *WatcherManager) IsWatching(repo string) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.repos[repo] != nil
}

// HealthOf says whether file events work for repo: "unknown", "healthy" or "degraded".
func (w *WatcherManager) HealthOf(repo string) string {
	w.mu.Lock()
	defer w.mu.Unlock()
	if v := w.repos[repo]; v != nil {
		switch v.health.Load() {
		case 1:
			return "healthy"
		case 2:
			return "degraded"
		}
	}
	return "unknown"
}

// NotifyFsEvent hears a file event of repo (scope "" proves file events work without changing anything).
func (w *WatcherManager) NotifyFsEvent(repo string, scope shared.RepoChangeScope, path string) {
	w.mu.Lock()
	v := w.repos[repo]
	w.mu.Unlock()
	if v != nil {
		v.notify(scope, path)
	}
}
