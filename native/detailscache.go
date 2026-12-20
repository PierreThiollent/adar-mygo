package main

import "sync"

const detailsCacheCapacity = 300

// detailsLoad shares a pending result between concurrent callers.
type detailsLoad[T any] struct {
	done  chan struct{}
	value T
	err   error
}

// detailsCache holds immutable right-panel data. MyGo will publish completed
// loads to the selected panel's signals via c.Post.
type detailsCache[T any] struct {
	mu      sync.Mutex
	values  map[string]T
	order   []string
	pending map[string]*detailsLoad[T]
}

// loadCached shares in-flight loads and retains successful results.
func (c *detailsCache[T]) loadCached(key string, loader func() (T, error)) (T, error) {
	// not ported
	return *new(T), nil
}

// has reports whether a result is available.
func (c *detailsCache[T]) has(key string) bool {
	// not ported
	return false
}

// get looks up a completed load.
func (c *detailsCache[T]) get(key string) (T, bool) {
	// not ported
	return *new(T), false
}

// invalidate discards results whose keys start with prefix.
func (c *detailsCache[T]) invalidate(prefix string) {
	// not ported

}
