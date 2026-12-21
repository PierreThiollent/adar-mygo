// Package system holds what Adar asks of the system it runs on, besides git: the folders and files it is asked to
// open, administrator rights, the settings and recent repositories, the watcher. It mirrors src/main/system and
// the small modules of src/main.
package system

import (
	"path/filepath"
	"slices"
	"strings"
	"sync"
)

// OpenRequests queues the folders and files Adar is asked to open (the adar command, the Dock, launch arguments,
// a second instance) until the window takes them; then it hands each new one over at once.
type OpenRequests struct {
	mu      sync.Mutex
	pending []string
	push    func(string)
}

// Request queues path (made absolute and clean; duplicates collapse while queued, blank ones are dropped).
func (q *OpenRequests) Request(path string) {
	if strings.TrimSpace(path) == "" {
		return
	}
	abs, e := filepath.Abs(path)
	if e != nil {
		return
	}
	q.mu.Lock()
	push := q.push
	if push == nil && !slices.Contains(q.pending, abs) {
		q.pending = append(q.pending, abs)
	}
	q.mu.Unlock()
	if push != nil {
		push(abs)
	}
}

// Take returns what waited and hands each later request to push.
func (q *OpenRequests) Take(push func(path string)) []string {
	q.mu.Lock()
	defer q.mu.Unlock()
	paths := q.pending
	q.pending = nil
	q.push = push
	return paths
}

// Pause queues requests again until the next Take (the window went away).
func (q *OpenRequests) Pause() {
	q.mu.Lock()
	q.push = nil
	q.mu.Unlock()
}
