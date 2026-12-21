// Package notices keeps the notifications Adar shows (new commits, pull requests, an agent's commits, terminals)
// so that their click arrives, writes what a click opens in the notification's identifier, and holds what a click
// shows until the window listens. It mirrors src/main/notices.ts.
package notices

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"regexp"
	"strings"
	"sync"
	"time"
)

// MaxKept is how many notifications are kept for their click.
const MaxKept = 100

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
	deps    Deps
	mu      sync.Mutex
	kept    map[string]Handle
	order   []string
	clicked map[string]time.Time
}

// New makes a keeper of notifications.
func New(deps Deps) *Notices {
	return &Notices{deps: deps, kept: map[string]Handle{}, clicked: map[string]time.Time{}}
}

// Show shows a notification whose click opens target.
func (n *Notices) Show(text Text, target Target) {
	key := NoticeID(target, rand.Text())
	o := Options{Text: text}
	if n.deps.IDs && len(key) <= 6000 {
		o.ID = key
	}
	h := n.deps.Create(o)
	n.keep(key, h, target)
	h.Show()
}
func (n *Notices) keep(key string, h Handle, t Target) bool {
	n.mu.Lock()
	if _, ok := n.kept[key]; ok {
		n.mu.Unlock()
		return false
	}
	n.kept[key] = h
	n.order = append(n.order, key)
	if len(n.order) > MaxKept {
		delete(n.kept, n.order[0])
		n.order = n.order[1:]
	}
	n.mu.Unlock()
	remove := func() {
		delete(n.kept, key)
		for i, k := range n.order {
			if k == key {
				n.order = append(n.order[:i], n.order[i+1:]...)
				break
			}
		}
	}
	h.On("failed", func() { n.mu.Lock(); defer n.mu.Unlock(); remove() })
	h.On("click", func() {
		n.mu.Lock()
		remove()
		now := time.Now()
		last := n.clicked[key]
		n.clicked[key] = now
		for k, at := range n.clicked {
			if now.Sub(at) > 5*time.Second {
				delete(n.clicked, k)
			}
		}
		n.mu.Unlock()
		if now.Sub(last) >= 2*time.Second {
			n.deps.Open(t)
		}
	})
	return true
}

// Size is how many notifications are kept.
func (n *Notices) Size() int {
	n.mu.Lock()
	defer n.mu.Unlock()
	return len(n.kept)
}

// Restore answers the clicks on notifications an earlier run left in Notification Center; it returns how many.
func (n *Notices) Restore() int {
	if n.deps.History == nil {
		return 0
	}
	list, e := n.deps.History()
	if e != nil {
		return 0
	}
	count := 0
	for _, h := range list {
		id := h.Identifier()
		if t, ok := TargetOfID(id); ok && n.keep(id, h, t) {
			count++
		}
	}
	return count
}

// NoticeID writes target in an identifier, made unique by nonce.
func NoticeID(target Target, nonce string) string {
	data, _ := json.Marshal(target)
	return "adar." + nonce + "." + base64.RawURLEncoding.EncodeToString(data)
}

// TargetOfID reads back what an identifier Adar wrote opens; ok is false for anything else.
func TargetOfID(id string) (Target, bool) {
	s, ok := strings.CutPrefix(id, "adar.")
	if !ok || len(id) > 6000 {
		return Target{}, false
	}
	_, encoded, ok := strings.Cut(s, ".")
	if !ok || strings.ContainsAny(encoded, "\r\n") {
		return Target{}, false
	}
	data, e := base64.RawURLEncoding.DecodeString(encoded)
	var v any
	if e != nil || json.Unmarshal(data, &v) != nil {
		return Target{}, false
	}
	return ParseTarget(v)
}

// ParseTarget checks a target read back (JSON): only what Adar writes; a commit name that is none is left out.
func ParseTarget(v any) (Target, bool) {
	data, e := json.Marshal(v)
	var t Target
	if e != nil || json.Unmarshal(data, &t) != nil {
		return Target{}, false
	}
	valid := func(s string, n int) bool { return s != "" && len(s) <= n && !strings.ContainsRune(s, 0) }
	abs := func(s string) bool {
		return valid(s, 4096) && (strings.HasPrefix(s, "/") || strings.HasPrefix(s, "\\\\") || regexp.MustCompile(`^[a-zA-Z]:[\\/]`).MatchString(s))
	}
	switch t.Kind {
	case "repo":
		if abs(t.Repo) {
			return Target{Kind: t.Kind, Repo: t.Repo}, true
		}
	case "pull":
		if abs(t.Repo) && t.Number > 0 && int64(t.Number) <= 9007199254740991 && (t.View == "review" || t.View == "conversation" || t.View == "inbox") {
			return Target{Kind: t.Kind, Repo: t.Repo, Number: t.Number, View: t.View}, true
		}
	case "agent":
		if abs(t.Repo) && abs(t.Path) && (t.View == "changes" || t.View == "commit") {
			if !regexp.MustCompile("(?i)^[0-9a-f]{7,64}$").MatchString(t.SHA) {
				t.SHA = ""
			}
			return Target{Kind: t.Kind, Repo: t.Repo, Path: t.Path, View: t.View, SHA: t.SHA}, true
		}
	case "terminal":
		if (abs(t.Owner) || valid(t.Owner, 200) && strings.HasPrefix(t.Owner, "group:")) && valid(t.ID, 64) {
			return Target{Kind: t.Kind, Owner: t.Owner, ID: t.ID}, true
		}
	}
	return Target{}, false
}

// Gate holds what a click shows in the window until the window listens, then sends it in order.
type Gate[T any] struct {
	send            func(T)
	mu              sync.Mutex
	ready, draining bool
	pending         []T
}

// NewGate makes a gate sending to send.
func NewGate[T any](send func(T)) *Gate[T] {
	return &Gate[T]{send: send}
}

// Emit sends e, or holds it while the window does not listen.
func (g *Gate[T]) Emit(e T) {
	g.mu.Lock()
	g.pending = append(g.pending, e)
	g.flush()
}

// flush releases the lock around callbacks, including reentrant emissions.
func (g *Gate[T]) flush() {
	defer g.mu.Unlock()
	if g.draining {
		return
	}
	g.draining = true
	for g.ready && len(g.pending) > 0 {
		e := g.pending[0]
		g.pending = g.pending[1:]
		g.mu.Unlock()
		g.send(e)
		g.mu.Lock()
	}
	g.draining = false
}

// Ready: the window listens; what was held goes out.
func (g *Gate[T]) Ready() {
	g.mu.Lock()
	g.ready = true
	g.flush()
}

// Gone: the window closed; what comes is held for the next one.
func (g *Gate[T]) Gone() {
	g.mu.Lock()
	g.ready = false
	g.mu.Unlock()
}
