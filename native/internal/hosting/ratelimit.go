package hosting

import (
	"net/http"
	"strconv"
	"sync"
	"time"
)

// requestCooldown shares a server's HTTP 429 wait across connections and repositories.
type requestCooldown struct {
	mu    sync.Mutex
	until time.Time
}

func (c *requestCooldown) active(now time.Time) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return now.Before(c.until)
}

func (c *requestCooldown) record(headers http.Header, now time.Time) {
	until := retryUntil(headers, now)
	c.mu.Lock()
	defer c.mu.Unlock()
	if until.After(c.until) {
		c.until = until
	}
}

func retryUntil(headers http.Header, now time.Time) time.Time {
	const fallback = time.Minute
	const maxWait = 24 * time.Hour
	limit := now.Add(maxWait)
	if raw := headers.Get("Retry-After"); raw != "" {
		if seconds, err := strconv.ParseInt(raw, 10, 64); err == nil && seconds >= 0 {
			return now.Add(time.Duration(min(seconds, int64(maxWait/time.Second))) * time.Second)
		}
		if at, err := http.ParseTime(raw); err == nil && at.After(now) {
			if at.After(limit) {
				return limit
			}
			return at
		}
	}
	if unix, err := strconv.ParseInt(headers.Get("RateLimit-Reset"), 10, 64); err == nil {
		if at := time.Unix(unix, 0); at.After(now) {
			if at.After(limit) {
				return limit
			}
			return at
		}
	}
	return now.Add(fallback)
}
