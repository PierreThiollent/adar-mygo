package main

import (
	"errors"
	"fmt"
	"sync/atomic"
	"testing"
	"testing/synctest"
)

// TestLoadCached covers loadCached.
func TestLoadCached(t *testing.T) {
	t.Run("loads once and serves later calls from the cache", func(t *testing.T) {
		var c detailsCache[int]
		calls := 0
		loader := func() (int, error) { calls++; return 42, nil }
		for range 2 {
			v, err := c.loadCached("t1", loader)
			if err != nil {
				t.Error(err)
			}
			eq(t, "value", v, 42)
		}
		eq(t, "calls", calls, 1)
		eq(t, "has", c.has("t1"), true)
		v, ok := c.get("t1")
		eq(t, "found", ok, true)
		eq(t, "cached", v, 42)
	})
	t.Run("shares in-flight promises between concurrent callers", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			var c detailsCache[string]
			var calls atomic.Int32
			release := make(chan struct{})
			results := make(chan string, 2)
			loader := func() (string, error) { calls.Add(1); <-release; return "ok", nil }
			for range 2 {
				go func() {
					v, err := c.loadCached("t2", loader)
					if err != nil {
						t.Error(err)
					}
					results <- v
				}()
			}
			synctest.Wait()
			close(release)
			eq(t, "results", []string{<-results, <-results}, []string{"ok", "ok"})
			eq(t, "calls", calls.Load(), int32(1))
		})
	})
	t.Run("does not cache failures", func(t *testing.T) {
		var c detailsCache[string]
		_, err := c.loadCached("t3", func() (string, error) { return "", errors.New("boom") })
		if err == nil || err.Error() != "boom" {
			t.Errorf("want boom, got %v", err)
		}
		eq(t, "has", c.has("t3"), false)
		v, err := c.loadCached("t3", func() (string, error) { return "second try", nil })
		if err != nil {
			t.Error(err)
		}
		eq(t, "retry", v, "second try")
	})
	t.Run("invalidates by prefix", func(t *testing.T) {
		var c detailsCache[int]
		for k, n := range map[string]int{"repo-a\x00x": 1, "repo-b\x00x": 2} {
			if _, err := c.loadCached(k, func() (int, error) { return n, nil }); err != nil {
				t.Fatal(err)
			}
		}
		c.invalidate("repo-a")
		eq(t, "a", c.has("repo-a\x00x"), false)
		eq(t, "b", c.has("repo-b\x00x"), true)
	})
	t.Run("evicts the least recently used entries beyond its capacity", func(t *testing.T) {
		var c detailsCache[int]
		for i := range 320 {
			if _, err := c.loadCached(fmt.Sprintf("lru-%d", i), func() (int, error) { return i, nil }); err != nil {
				t.Fatal(err)
			}
		}
		eq(t, "oldest", c.has("lru-0"), false)
		eq(t, "latest", c.has("lru-319"), true)
	})
}
