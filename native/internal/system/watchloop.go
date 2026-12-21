package system

import (
	"context"
	gitrun "github.com/PierreThiollent/adar-mygo/native/internal/git"
	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
	"github.com/egoist/mygo"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type watchChange struct {
	scope shared.RepoChangeScope
	path  string
}
type repoWatch struct {
	ctx     context.Context
	cancel  context.CancelFunc
	wg      sync.WaitGroup
	health  atomic.Int32
	events  chan watchChange
	target  WatchTarget
	manager *WatcherManager
}

func (v *repoWatch) notify(scope shared.RepoChangeScope, path string) {
	v.health.Store(1)
	if scope != "" {
		select {
		case v.events <- watchChange{scope, path}:
		case <-v.ctx.Done():
		}
	}
}
func (v *repoWatch) listen(root string, git bool) {
	watch, e := mygo.WatchFiles(v.ctx, root, mygo.FileWatchOptions{Recursive: true, Ignore: func(p string, dir bool) bool {
		if git {
			return p == "objects" || p == "logs/refs/heads" || p == "logs/refs/remotes"
		}
		_, ok := ClassifyWorktreePath(p)
		return !ok
	}})
	if e != nil {
		return
	}
	v.wg.Go(func() {
		defer watch.Close()
		for {
			batch, e := watch.Next(v.ctx)
			if e != nil {
				v.health.Store(2)
				return
			}
			for _, ev := range batch {
				for _, p := range []string{ev.Path, ev.OldPath} {
					if p == "" {
						continue
					}
					if git {
						if s, ok := ClassifyGitDirPath(p); ok {
							v.notify(s, "")
						}
					} else if s, ok := ClassifyWorktreePath(p); ok {
						v.notify(s, p)
					}
				}
			}
		}
	})
}
func (v *repoWatch) git(args []string, input string) (string, bool) {
	r, e := gitrun.RunGit(v.ctx, args, gitrun.RunOptions{Dir: v.target.RepoPath, Input: []byte(input), Env: map[string]string{"GIT_OPTIONAL_LOCKS": "0"}, OKCodes: []int{0, 1}})
	return r.Stdout, e == nil
}
func (v *repoWatch) ignored(paths []string) bool {
	var set map[string]bool
	if fn := v.manager.opts.IgnoredPaths; fn != nil {
		set = fn(v.target.RepoPath, paths)
	} else {
		s, ok := v.git([]string{"check-ignore", "-z", "--stdin"}, strings.Join(paths, "\x00")+"\x00")
		if !ok {
			return false
		}
		set = map[string]bool{}
		for p := range strings.SplitSeq(s, "\x00") {
			set[p] = true
		}
	}
	for _, p := range paths {
		if !set[p] {
			return false
		}
	}
	return true
}
func (v *repoWatch) run() {
	o := v.manager.opts
	repo := v.target.RepoPath
	var poll, sig, flush <-chan time.Time
	if o.Poll > 0 {
		t := time.NewTicker(o.Poll)
		defer t.Stop()
		poll = t.C
	}
	if o.SignatureEvery > 0 && !v.target.IsBare {
		t := time.NewTicker(o.SignatureEvery)
		defer t.Stop()
		sig = t.C
	}
	snapshot := func() (string, string) {
		dir := v.target.GitDir
		refs := LooseRefsSignature(filepath.Join(dir, "refs"), 512)
		for _, n := range []string{"HEAD", "packed-refs", "config", "MERGE_HEAD", "reftable/tables.list"} {
			refs += ":" + stamp(filepath.Join(dir, n))
		}
		return refs, stamp(filepath.Join(dir, "index"))
	}
	refs, index := snapshot()
	var status string
	var known bool
	var scopes []shared.RepoChangeScope
	var paths []string
	var first time.Time
	timer := time.NewTimer(time.Hour)
	defer timer.Stop()
	queue := func(s shared.RepoChangeScope, p string) {
		if len(scopes) == 0 {
			first = time.Now()
		}
		if !slices.Contains(scopes, s) {
			scopes = append(scopes, s)
		}
		if s == "worktree" {
			paths = append(paths, p)
		}
		delay := o.Debounce
		if o.MaxWait > 0 {
			delay = min(delay, o.MaxWait-time.Since(first))
		}
		timer.Reset(delay)
		flush = timer.C
	}
	var grace <-chan time.Time
	var pending []shared.RepoChangeScope
	for {
		select {
		case <-v.ctx.Done():
			return
		case c := <-v.events:
			queue(c.scope, c.path)
		case <-poll:
			r, i := snapshot()
			if r != refs {
				pending = append(pending, "refs")
			}
			if i != index {
				pending = append(pending, "index")
			}
			refs, index = r, i
			if len(pending) > 0 && grace == nil {
				delay := o.Grace
				if v.health.Load() == 2 {
					delay = 0
				}
				grace = time.After(delay)
			}
		case <-grace:
			grace = nil
			if v.health.Load() != 1 {
				v.health.Store(2)
				for _, s := range pending {
					queue(s, "")
				}
			}
			pending = nil
		case <-sig:
			if v.health.Load() == 1 {
				continue
			}
			var s string
			var ok bool
			if o.WorktreeSignature != nil {
				s, ok = o.WorktreeSignature(repo)
			} else {
				s, ok = v.git([]string{"status", "--porcelain", "-z"}, "")
			}
			if ok {
				if known && s != status {
					queue("worktree", "")
				}
				known = true
				status = s
			}
		case <-flush:
			flush = nil
			if len(paths) > 0 && !slices.Contains(paths, "") && v.ignored(paths) {
				scopes = slices.DeleteFunc(scopes, func(s shared.RepoChangeScope) bool { return s == "worktree" })
			}
			if len(scopes) > 0 && v.manager.emit != nil && v.ctx.Err() == nil {
				v.manager.emit(shared.AdarEvent{Type: shared.EventRepoChanged, RepoPath: repo, Scopes: scopes})
			}
			scopes = nil
			paths = nil
		}
	}
}
