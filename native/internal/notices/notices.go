// Package notices keeps the notifications Adar shows (new commits, pull requests, an agent's commits, terminals)
// so that their click arrives, writes what a click opens in the notification's identifier, and holds what a click
// shows until the window listens. It mirrors src/main/notices.ts.
package notices

// MaxKept is how many notifications are kept for their click.
const MaxKept = 50

// Target is what a click on a notification opens.
type Target struct {
	// Kind is "repo", "terminal", "pull" or "agent".
	Kind   string `json:"kind"`
	Repo   string `json:"repo,omitempty"`
	Owner  string `json:"owner,omitempty"`
	ID     string `json:"id,omitempty"`
	Number int    `json:"number,omitempty"`
	Path   string `json:"path,omitempty"`
	// View is a pull request's ("review", "details"…) or an agent's ("changes", "commit").
	View string `json:"view,omitempty"`
	SHA  string `json:"sha,omitempty"`
}

// Text is what a notification says.
type Text struct {
	Title    string
	Subtitle string
	Body     string
}

// Options are what a notification is made with; ID is "" where the system gives its own (Windows' are short).
type Options struct {
	Text
	ID string
}

// Handle is a notification of the system's.
type Handle interface {
	// Identifier is the identifier it was made with.
	Identifier() string
	// On calls listener on "click" or "failed".
	On(event string, listener func())
	Show()
}

// Deps are what Notices needs of the system.
type Deps struct {
	Create func(Options) Handle
	Open   func(Target)
	// IDs: the system keeps identifiers as long as Adar writes them (macOS).
	IDs bool
	// History lists the notifications an earlier run left in Notification Center.
	History func() ([]Handle, error)
}

// Notices shows and keeps notifications.
type Notices struct {
	deps Deps
}

// New makes a keeper of notifications.
func New(deps Deps) *Notices {
	return &Notices{deps: deps}
}

// Show shows a notification whose click opens target.
func (n *Notices) Show(text Text, target Target) {
	// not ported
}

// Size is how many notifications are kept.
func (n *Notices) Size() int {
	// not ported
	return 0
}

// Restore answers the clicks on notifications an earlier run left in Notification Center; it returns how many.
func (n *Notices) Restore() int {
	// not ported
	return 0
}

// NoticeID writes target in an identifier, made unique by nonce.
func NoticeID(target Target, nonce string) string {
	// not ported
	return ""
}

// TargetOfID reads back what an identifier Adar wrote opens; ok is false for anything else.
func TargetOfID(id string) (Target, bool) {
	// not ported
	return Target{}, false
}

// ParseTarget checks a target read back (JSON): only what Adar writes; a commit name that is none is left out.
func ParseTarget(v any) (Target, bool) {
	// not ported
	return Target{}, false
}

// Gate holds what a click shows in the window until the window listens, then sends it in order.
type Gate[T any] struct {
	send func(T)
}

// NewGate makes a gate sending to send.
func NewGate[T any](send func(T)) *Gate[T] {
	return &Gate[T]{send: send}
}

// Emit sends e, or holds it while the window does not listen.
func (g *Gate[T]) Emit(e T) {
	// not ported
}

// Ready: the window listens; what was held goes out.
func (g *Gate[T]) Ready() {
	// not ported
}

// Gone: the window closed; what comes is held for the next one.
func (g *Gate[T]) Gone() {
	// not ported
}
