package backend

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
	// not ported
	return AgentLog{}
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
	// not ported
	return HeadLook{}, false, nil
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
	opts ActivityOptions
}

// NewActivityTracker makes a tracker.
func NewActivityTracker(opts ActivityOptions) *ActivityTracker {
	return &ActivityTracker{opts: opts}
}

// Watch follows these repositories (their folders and worktrees), and no others.
func (a *ActivityTracker) Watch(repos []string) error {
	// not ported
	return nil
}

// LookNow looks at every folder followed, telling of what changed since the last look.
func (a *ActivityTracker) LookNow() error {
	// not ported
	return nil
}

// List returns the folders followed.
func (a *ActivityTracker) List() []TrackedFolder {
	// not ported
	return nil
}

// OwnStart and OwnEnd bracket an operation Adar runs in a folder: what it commits or pushes then is Adar's own.
func (a *ActivityTracker) OwnStart(path string) {
	// not ported
}

// OwnEnd ends an operation started with OwnStart.
func (a *ActivityTracker) OwnEnd(path string) {
	// not ported
}

// RepoChanged hears the tabs' watcher: a change of refs is a reason to look again.
func (a *ActivityTracker) RepoChanged(e shared.AdarEvent) {
	// not ported
}

// Close stops the tracker.
func (a *ActivityTracker) Close() {
	// not ported
}
