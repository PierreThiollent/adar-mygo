package git

import "sync"

var repoLocks sync.Map

// Exclusive serializes changes to repo, including fetches initiated by hosting providers.
func Exclusive(repo string, fn func() error) error {
	m, _ := repoLocks.LoadOrStore(repo, &sync.Mutex{})
	mu := m.(*sync.Mutex)
	mu.Lock()
	defer mu.Unlock()
	return fn()
}
