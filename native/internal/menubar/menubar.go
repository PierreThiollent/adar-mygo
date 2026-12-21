// Package menubar is the macOS menu bar extra's logic: the icon (at rest, a dot for new commits, the fetch
// animation), the notifications of new commits a fetch brings, and which repositories its panel may read. The
// panel itself is native UI of the app. It mirrors src/main/menuBar.ts.
package menubar

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// Icons are the tray's template images: at rest, with new commits, and the fetch animation's frames.
const (
	IconRest = "trayTemplate"
	IconNew  = "trayNewTemplate"
)

// FetchFrames are the fetch animation's images, shown FrameEvery apart.
var FetchFrames = []string{"trayFetch1Template", "trayFetch2Template", "trayFetch3Template", "trayFetch4Template", "trayFetch4Template", "trayFetch4Template"}

// FrameEvery is how long a frame of the fetch animation shows.
const FrameEvery = 170 * time.Millisecond

// Tray is the icon in the menu bar.
type Tray interface {
	SetImage(name string)
	Destroy()
}

// Deps are what the menu bar needs.
type Deps struct {
	Refs func(repo string) (shared.RefsResult, error)
	// NewTray shows the icon.
	NewTray func(image string) Tray
	// Notify shows a notification whose click opens repo.
	Notify func(title, body, repo string)
	// GOOS is the system (the icon is macOS's only).
	GOOS string
}

// NewCommits is what a fetch brought to a local branch.
type NewCommits struct {
	Branch string
	Remote string
	Added  int
	Head   bool
}

// MenuBar runs the menu bar extra.
type MenuBar struct {
	deps                  Deps
	mu                    sync.Mutex
	settings              shared.AppSettings
	tray                  Tray
	running, panel, frame int
	timer                 *time.Timer
	unseen                bool
	opened                map[string]bool
	before                map[string]map[string]upstream
}
type upstream struct {
	sha    string
	head   bool
	behind int
	remote string
}

// New makes the menu bar extra.
func New(deps Deps) *MenuBar {
	return &MenuBar{deps: deps, opened: map[string]bool{}, before: map[string]map[string]upstream{}}
}

// Apply follows the settings: the icon on or off, notifications, the tab groups that name repositories.
func (m *MenuBar) Apply(s shared.AppSettings) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.settings = s
	if m.deps.GOOS == "darwin" && s.MenuBarIcon {
		if m.tray == nil {
			m.tray = m.deps.NewTray(IconRest)
			m.icon()
		}
	} else if m.tray != nil {
		m.tray.Destroy()
		m.tray = nil
		m.icon()
	}
}
func (m *MenuBar) icon() {
	if m.timer != nil {
		m.timer.Stop()
		m.timer = nil
	}
	if m.tray == nil {
		return
	}
	img := IconRest
	if m.unseen {
		img = IconNew
	}
	if m.running > 0 {
		img = FetchFrames[m.frame]
		m.timer = time.AfterFunc(FrameEvery, func() {
			m.mu.Lock()
			defer m.mu.Unlock()
			if m.running > 0 {
				m.frame = (m.frame + 1) % len(FetchFrames)
				m.icon()
			}
		})
	}
	m.tray.SetImage(img)
}
func (m *MenuBar) snapshot(repo string) (map[string]upstream, []string, error) {
	refs, e := m.deps.Refs(repo)
	if e != nil {
		return nil, nil, e
	}
	out := map[string]upstream{}
	var order []string
	remotes := map[string]shared.Ref{}
	for _, r := range refs.Remotes {
		remotes[r.Name] = r
	}
	for _, b := range refs.Branches {
		r, ok := remotes[b.Upstream]
		if !ok || b.UpstreamGone || b.Upstream == "" {
			continue
		}
		u := upstream{sha: r.SHA, head: b.IsHead, remote: r.Remote}
		if u.remote == "" {
			u.remote, _, _ = strings.Cut(b.Upstream, "/")
		}
		if b.Behind != nil {
			u.behind = *b.Behind
		}
		out[b.Name] = u
		order = append(order, b.Name)
	}
	return out, order, nil
}

// BeforeFetch records where repo's branches and their upstreams are.
func (m *MenuBar) BeforeFetch(repo string) error {
	now, _, e := m.snapshot(repo)
	m.mu.Lock()
	m.before[repo] = now
	m.mu.Unlock()
	return e
}

// AfterFetch tells of the commits the fetch brought to local branches, and marks the icon when the checked-out
// one has some.
func (m *MenuBar) AfterFetch(repo string) error {
	now, order, e := m.snapshot(repo)
	if e != nil {
		return e
	}
	m.mu.Lock()
	before := m.before[repo]
	m.before[repo] = now
	var moved []NewCommits
	for _, name := range order {
		u := now[name]
		b, ok := before[name]
		if !ok || b.sha == u.sha || b.head != u.head || u.behind <= b.behind {
			continue
		}
		moved = append(moved, NewCommits{name, u.remote, u.behind - b.behind, u.head})
		if u.head {
			m.unseen = true
			m.icon()
		}
	}
	s := m.settings
	m.mu.Unlock()
	if len(moved) > 0 && s.NotifyNewCommits && m.deps.Notify != nil {
		title := filepath.Base(repo)
		for _, g := range s.TabGroups {
			if slices.Contains(g.Repos, repo) && g.Name != "" {
				title += " · " + g.Name
				break
			}
		}
		m.deps.Notify(title, NewCommitsText(moved), repo)
	}
	return nil
}

// NetworkStarted and NetworkEnded animate the icon while network operations run; panel says it is the panel's own.
func (m *MenuBar) NetworkStarted(panel bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if panel {
		m.panel++
	}
	m.running++
	if m.running == 1 {
		m.frame = 0
		m.icon()
	}
}

// NetworkEnded ends what NetworkStarted began.
func (m *MenuBar) NetworkEnded(panel bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if panel {
		m.panel = max(m.panel-1, 0)
	}
	m.running = max(m.running-1, 0)
	if m.running == 0 {
		m.icon()
	}
}

// PanelOperationRunning reports whether an operation the panel started runs.
func (m *MenuBar) PanelOperationRunning() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.panel > 0
}

// Admit lets the panel read repo (one Adar opened); a path that is not one is an error.
func (m *MenuBar) Admit(repo string) error {
	if !filepath.IsAbs(repo) || strings.ContainsRune(repo, 0) {
		return fmt.Errorf("invalid repository path")
	}
	m.mu.Lock()
	m.opened[repo] = true
	m.mu.Unlock()
	return nil
}

// IsAdmitted reports whether the panel may read repo.
func (m *MenuBar) IsAdmitted(repo string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.opened[repo]
}

// NewCommitsText is what the notification of new commits says.
func NewCommitsText(list []NewCommits) string {
	var head *NewCommits
	var names []string
	for _, v := range list {
		if v.Head {
			head = &v
		} else {
			names = append(names, fmt.Sprintf("%s (%d)", v.Branch, v.Added))
		}
	}
	if len(list) == 1 {
		head = &list[0]
		names = nil
	}
	s := strings.Join(names, ", ")
	if len(names) > 3 {
		s = fmt.Sprintf("%s and %d more", strings.Join(names[:3], ", "), len(names)-3)
	} else if len(names) >= 2 {
		s = strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
	}
	if head == nil {
		return "New commits on " + s + "."
	}
	word := "commits"
	if head.Added == 1 {
		word = "commit"
	}
	msg := fmt.Sprintf("%d new %s on %s from %s.", head.Added, word, head.Branch, head.Remote)
	if len(names) > 0 {
		msg += " Also on " + s + "."
	}
	return msg
}
