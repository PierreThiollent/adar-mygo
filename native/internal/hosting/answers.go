package hosting

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// object reads the few fields used to make subsequent requests. The shared
// mappers take the original JSON, or decoded maps and arrays for reviews.
type object map[string]any

func decoded(data json.RawMessage) any {
	var v any
	if json.Unmarshal(data, &v) != nil {
		return nil
	}
	return v
}
func encoded(v any) json.RawMessage {
	b, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	return b
}
func asObject(v any) object            { m, _ := v.(map[string]any); return m }
func asList(v any) []any               { a, _ := v.([]any); return a }
func (o object) child(k string) object { return asObject(o[k]) }
func (o object) list(k string) []any   { return asList(o[k]) }
func (o object) str(k string) string   { s, _ := o[k].(string); return s }
func (o object) num(k string) int {
	n, _ := o[k].(float64)
	if n != float64(int(n)) {
		return 0
	}
	return int(n)
}
func (o object) flag(k string) bool                           { b, _ := o[k].(bool); return b }
func (a *apiClient) get(path string) (json.RawMessage, error) { return a.json("GET", path, nil) }
func (a *apiClient) read(path string) (object, error) {
	b, err := a.get(path)
	return asObject(decoded(b)), err
}
func (a *apiClient) send(method, path string, body any) error {
	_, err := a.json(method, path, body)
	return err
}
func (a *apiClient) optional(path string) (any, error) {
	b, err := a.get(path)
	return decoded(b), unlessRefused(err)
}
func (a *apiClient) optionalAnswers(base string, paths ...string) ([]any, error) {
	out := make([]any, len(paths))
	for i, path := range paths {
		v, err := a.optional(base + path)
		if err != nil {
			return nil, err
		}
		out[i] = v
	}
	return out, nil
}

// parallel processes independent slots with at most limit workers.
func parallel(n, limit int, fn func(int)) {
	var group sync.WaitGroup
	jobs := make(chan int)
	for range min(n, limit) {
		group.Go(func() {
			for i := range jobs {
				fn(i)
			}
		})
	}
	for i := range n {
		jobs <- i
	}
	close(jobs)
	group.Wait()
}

// cache bounds data kept across refreshes. Values are immutable once shared.
type cache[T any] struct {
	mu     sync.Mutex
	values map[string]T
	order  []string
}

func (c *cache[T]) get(k string) (T, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	v, ok := c.values[k]
	return v, ok
}
func (c *cache[T]) set(k string, v T) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.values == nil {
		c.values = make(map[string]T)
	}
	if _, ok := c.values[k]; ok {
		c.order = slices.DeleteFunc(c.order, func(s string) bool { return s == k })
	}
	if len(c.order) >= 500 {
		delete(c.values, c.order[0])
		c.order = c.order[1:]
	}
	c.order = append(c.order, k)
	c.values[k] = v
}
func (s *Service) serverStore(kind, server string) *TokenStore {
	return NewTokenStore(s.deps.Keychain, fmt.Sprintf("%s-%.8x", kind, sha256.Sum256([]byte(server))))
}
func (s *Service) updateServers(key string, servers []shared.HostingServer, server, remote string, method shared.ServerAuth) error {
	servers = slices.DeleteFunc(servers, func(v shared.HostingServer) bool { return v.URL == server })
	if method != "" {
		host := serverHost(server)
		entry := shared.HostingServer{URL: server, Hosts: []string{host}}
		if method != "token" {
			entry.Auth = method
		}
		if remote = strings.ToLower(remote); githubHost.MatchString(remote) && remote != host {
			entry.Hosts = append(entry.Hosts, remote)
		}
		servers = append(servers, entry)
	}
	_, err := s.deps.Settings.UpdateSettings(map[string]any{key: servers})
	return err
}
