// Package menubar is the macOS menu bar extra's logic: the icon (at rest, a dot for new commits, the fetch
// animation), the notifications of new commits a fetch brings, and which repositories its panel may read. The
// panel itself is native UI of the app. It mirrors src/main/menuBar.ts.
package menubar

import (
	"time"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// Icons are the tray's template images: at rest, with new commits, and the fetch animation's frames.
const (
	IconRest = "trayTemplate"
	IconNew  = "trayNewTemplate"
)

// FetchFrames are the fetch animation's images, shown FrameEvery apart.
var FetchFrames = []string{"trayFetch1Template", "trayFetch2Template", "trayFetch3Template", "trayFetch4Template"}

// FrameEvery is how long a frame of the fetch animation shows.
const FrameEvery = 160 * time.Millisecond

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
	deps Deps
}

// New makes the menu bar extra.
func New(deps Deps) *MenuBar {
	return &MenuBar{deps: deps}
}

// Apply follows the settings: the icon on or off, notifications, the tab groups that name repositories.
func (m *MenuBar) Apply(s shared.AppSettings) {
	// not ported
}

// BeforeFetch records where repo's branches and their upstreams are.
func (m *MenuBar) BeforeFetch(repo string) error {
	// not ported
	return nil
}

// AfterFetch tells of the commits the fetch brought to local branches, and marks the icon when the checked-out
// one has some.
func (m *MenuBar) AfterFetch(repo string) error {
	// not ported
	return nil
}

// NetworkStarted and NetworkEnded animate the icon while network operations run; panel says it is the panel's own.
func (m *MenuBar) NetworkStarted(panel bool) {
	// not ported
}

// NetworkEnded ends what NetworkStarted began.
func (m *MenuBar) NetworkEnded(panel bool) {
	// not ported
}

// PanelOperationRunning reports whether an operation the panel started runs.
func (m *MenuBar) PanelOperationRunning() bool {
	// not ported
	return false
}

// Admit lets the panel read repo (one Adar opened); a path that is not one is an error.
func (m *MenuBar) Admit(repo string) error {
	// not ported
	return nil
}

// IsAdmitted reports whether the panel may read repo.
func (m *MenuBar) IsAdmitted(repo string) bool {
	// not ported
	return false
}

// NewCommitsText is what the notification of new commits says.
func NewCommitsText(list []NewCommits) string {
	// not ported
	return ""
}
