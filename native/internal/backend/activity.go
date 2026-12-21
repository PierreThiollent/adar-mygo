package backend

import (
	"context"
	gitrun "github.com/PierreThiollent/adar-mygo/native/internal/git"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
)

import (
	"time"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// The commit tracker: for the folders and worktrees of the open tabs it keeps where HEAD and the upstream were,
// looks again when the tabs' watcher reports that refs changed, and tells of the commits and pushes it finds
// (Own when they happen during or just after an operation Adar ran there).

// AgentLog is what git log said of new commits: the commits, newest first, and the agents their Co-Authored-By
// trailers name.
type AgentLog struct {
	Commits   []shared.AgentCommit
	CoAuthors []string
}

// ParseAgentLog reads git log --format=%H%x1f%ct%x1f%s%x1f%(trailers:key=Co-Authored-By,valueonly,separator=%x1d)%x1e.
func ParseAgentLog(out string) AgentLog {
	var log AgentLog
	var authors []string
	for row := range strings.SplitSeq(out, "\x1e") {
		fields := strings.Split(strings.TrimLeft(row, "\n"), "\x1f")
		if !agentHash.MatchString(fields[0]) {
			continue
		}
		fields = append(fields, "", "", "")
		at, _ := strconv.ParseInt(fields[1], 10, 64)
		log.Commits = append(log.Commits, shared.AgentCommit{SHA: fields[0], Subject: fields[2], At: at * 1000})
		for name := range strings.SplitSeq(fields[3], "\x1d") {
			if s := strings.TrimSpace(name); s != "" {
				authors = append(authors, s)
			}
		}
	}
	slices.Reverse(authors)
	log.CoAuthors = shared.AgentsNamed(authors)
	return log
}

var agentHash = regexp.MustCompile("^[0-9a-f]{7,64}$")

func activityGit(dir string, args ...string) (string, bool) {
	r, e := gitrun.RunGit(context.Background(), args, gitrun.RunOptions{Dir: dir, AllowFailure: true, Env: map[string]string{"GIT_OPTIONAL_LOCKS": "0"}})
	if e != nil || r.Code != 0 {
		return "", false
	}
	return strings.TrimSpace(r.Stdout), true
}
func activityRead(dir string, args ...string) string { v, _ := activityGit(dir, args...); return v }
func activityOK(dir string, args ...string) bool     { _, ok := activityGit(dir, args...); return ok }
func activityBase(dir string) string {
	if n := activityRead(dir, "symbolic-ref", "--quiet", "--short", "refs/remotes/origin/HEAD"); n != "" && !strings.HasPrefix(n, "-") {
		return n
	}
	for _, n := range []string{"origin/main", "origin/master", "main", "master"} {
		if activityOK(dir, "rev-parse", "--verify", "--quiet", n+"^{commit}") {
			return n
		}
	}
	return ""
}

// HeadLook is where a folder's HEAD and upstream are ("" for none).
type HeadLook struct {
	Head        string
	Branch      string
	Upstream    string
	UpstreamSHA string
}

// LookAtHead reads where a folder's HEAD and upstream are (read-only, GIT_OPTIONAL_LOCKS=0); ok is false when the
// folder is no longer a repository.
func LookAtHead(dir string) (HeadLook, bool, error) {
	h := HeadLook{Head: activityRead(dir, "rev-parse", "--verify", "--quiet", "HEAD"), Branch: activityRead(dir, "symbolic-ref", "--quiet", "--short", "HEAD")}
	if h.Head == "" && h.Branch == "" {
		return h, false, nil
	}
	h.Upstream = activityRead(dir, "rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{upstream}")
	h.UpstreamSHA = activityRead(dir, "rev-parse", "--verify", "--quiet", "@{upstream}")
	return h, true, nil
}

// TrackedFolder is a folder the tracker follows.
type TrackedFolder struct {
	Path   string
	Repo   string
	IsMain bool
	Branch string
}

// ActivityOptions are what an ActivityTracker is made with.
type ActivityOptions struct {
	Emit func(shared.AdarEvent)
	// Notify says whether commit and push notifications are on (settings.notifyAgentCommits).
	Notify func() bool
	// OwnGrace is how long after an operation of Adar's a commit is still its own.
	OwnGrace time.Duration
}

// ActivityTracker follows the commits and pushes made in the open repositories' folders and worktrees.
type ActivityTracker struct {
	mu      sync.Mutex
	folders []TrackedFolder
	heads   map[string]HeadLook
	running map[string]int
	until   map[string]time.Time
	closed  bool
	opts    ActivityOptions
}

// NewActivityTracker makes a tracker.
func NewActivityTracker(opts ActivityOptions) *ActivityTracker {
	return &ActivityTracker{opts: opts}
}

// Watch follows these repositories (their folders and worktrees), and no others.
func (a *ActivityTracker) Watch(repos []string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(repos) > 200 {
		return invalidArgument("Invalid repository list")
	}
	if a.closed || a.opts.Notify != nil && !a.opts.Notify() {
		repos = nil
	}
	heads := map[string]HeadLook{}
	a.folders = nil
	for _, repo := range repos {
		if !filepath.IsAbs(repo) {
			continue
		}
		list := new(Backend).listWorktrees(repo)
		for i, w := range list {
			if w.Bare || w.Prunable || !isDir(w.Path) {
				continue
			}
			if _, ok := heads[w.Path]; ok {
				continue
			}
			h, ok := a.heads[w.Path]
			if !ok {
				h, ok, _ = LookAtHead(w.Path)
				if !ok {
					continue
				}
			}
			heads[w.Path] = h
			a.folders = append(a.folders, TrackedFolder{Path: w.Path, Repo: list[0].Path, IsMain: i == 0, Branch: h.Branch})
		}
	}
	a.heads = heads
	return nil
}

// LookNow looks at every folder followed, telling of what changed since the last look.
func (a *ActivityTracker) LookNow() error {
	a.mu.Lock()
	var events []shared.AgentEvent
	for i, f := range a.folders {
		h, ok, _ := LookAtHead(f.Path)
		if !ok {
			continue
		}
		old := a.heads[f.Path]
		a.heads[f.Path] = h
		a.folders[i].Branch = h.Branch
		if old == h || h.Head == "" {
			continue
		}
		own := func(p string) bool { return a.running[p] > 0 || time.Now().Before(a.until[p]) }
		base := shared.AgentEvent{Path: f.Path, Repo: f.Repo, IsMain: f.IsMain, Own: own(f.Path)}
		if h.Branch != "" {
			base.Branch = &h.Branch
		}
		ancestor := func(x, y string) bool { return x != "" && activityOK(f.Path, "merge-base", "--is-ancestor", x, y) }
		log := func(from, to, limit string) (AgentLog, *string) {
			var data AgentLog
			if from != "" {
				data = ParseAgentLog(activityRead(f.Path, "log", "-n"+limit, "--format=%H%x1f%ct%x1f%s%x1f%(trailers:key=Co-authored-by,valueonly,separator=%x1d)%x1e", from+".."+to, "--"))
			}
			if name := shared.AgentOf(data.CoAuthors, h.Branch, f.Path); name != "" {
				return data, &name
			}
			return data, nil
		}
		if h.Head != old.Head && h.Branch == old.Branch && ancestor(old.Head, h.Head) {
			v := base
			v.Kind = shared.AgentEventCommit
			data, agent := log(old.Head, h.Head, "5")
			v.Commits = data.Commits
			v.Agent = agent
			v.Files = strings.Count(activityRead(f.Path, "diff", "--name-only", "-z", old.Head, h.Head, "--"), "\x00")
			events = append(events, v)
		}
		if h.Upstream == "" || h.UpstreamSHA == "" || h.UpstreamSHA == old.UpstreamSHA || !ancestor(h.UpstreamSHA, h.Head) {
			continue
		}
		fresh := h.Upstream != old.Upstream || old.UpstreamSHA == ""
		from := old.UpstreamSHA
		if fresh {
			from = activityBase(f.Path)
		} else if !ancestor(from, h.UpstreamSHA) {
			continue
		}
		v := base
		v.Kind = shared.AgentEventPush
		v.Own = v.Own || own(f.Repo)
		v.Upstream = h.Upstream
		if from != "" {
			v.Count, _ = strconv.Atoi(activityRead(f.Path, "rev-list", "--count", from+".."+h.UpstreamSHA))
		}
		if v.Count == 0 && !fresh {
			continue
		}
		_, v.Agent = log(from, h.UpstreamSHA, "20")
		v.Subject = activityRead(f.Path, "log", "-1", "--format=%s", h.UpstreamSHA, "--")
		events = append(events, v)
	}
	a.mu.Unlock()
	if len(events) > 0 && a.opts.Emit != nil {
		a.opts.Emit(shared.AdarEvent{Type: shared.EventAgents, Events: events})
	}
	return nil
}

// List returns the folders followed.
func (a *ActivityTracker) List() []TrackedFolder {
	a.mu.Lock()
	defer a.mu.Unlock()
	return slices.Clone(a.folders)
}

// OwnStart and OwnEnd bracket an operation Adar runs in a folder: what it commits or pushes then is Adar's own.
func (a *ActivityTracker) OwnStart(path string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.running == nil {
		a.running = map[string]int{}
	}
	a.running[path]++
}

// OwnEnd ends an operation started with OwnStart.
func (a *ActivityTracker) OwnEnd(path string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.until == nil {
		a.until = map[string]time.Time{}
	}
	if a.running[path] > 0 {
		a.running[path]--
	}
	a.until[path] = time.Now().Add(a.opts.OwnGrace)
}

// RepoChanged hears the tabs' watcher: a change of refs is a reason to look again.
func (a *ActivityTracker) RepoChanged(e shared.AdarEvent) {
	if e.Type == shared.EventRepoChanged && slices.Contains(e.Scopes, "refs") {
		_ = a.LookNow() /* best effort; next change retries */
	}
}

// Close stops the tracker.
func (a *ActivityTracker) Close() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.closed = true
	a.folders = nil
	a.heads = nil
}
