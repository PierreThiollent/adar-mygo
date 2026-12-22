package main

import (
	"slices"
	"strings"
)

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
	c.mu.Lock()
	if v, ok := c.values[key]; ok {
		c.mu.Unlock()
		return v, nil
	}
	if l := c.pending[key]; l != nil {
		c.mu.Unlock()
		<-l.done
		return l.value, l.err
	}
	if c.pending == nil {
		c.pending = make(map[string]*detailsLoad[T])
	}
	l := &detailsLoad[T]{done: make(chan struct{})}
	c.pending[key] = l
	c.mu.Unlock()
	l.value, l.err = loader()
	c.mu.Lock()
	defer c.mu.Unlock()
	defer close(l.done)
	if c.pending[key] == l {
		delete(c.pending, key)
		if l.err == nil {
			if c.values == nil {
				c.values = make(map[string]T)
			}
			c.values[key] = l.value
			c.order = append(c.order, key)
			if len(c.order) > detailsCacheCapacity {
				delete(c.values, c.order[0])
				c.order = c.order[1:]
			}
		}
	}
	return l.value, l.err
}

// has reports whether a result is available.
func (c *detailsCache[T]) has(key string) bool {
	_, ok := c.get(key)
	return ok
}

// get looks up a completed load.
func (c *detailsCache[T]) get(key string) (T, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	v, ok := c.values[key]
	return v, ok
}

// invalidate discards results whose keys start with prefix.
func (c *detailsCache[T]) invalidate(prefix string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for k := range c.pending {
		if strings.HasPrefix(k, prefix) {
			delete(c.pending, k)
		}
	}
	c.order = slices.DeleteFunc(c.order, func(k string) bool {
		if !strings.HasPrefix(k, prefix) {
			return false
		}
		delete(c.values, k)
		return true
	})
}
