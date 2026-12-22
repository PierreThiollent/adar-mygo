package system

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/PierreThiollent/adar-mygo/internal/shared"
)

// MaxRecents is how many recent repositories are kept.
const MaxRecents = 30

const (
	maxTabGroups          = 100
	maxRecentGroupColors  = 8
	maxGroupName          = 80
	maxTrusted            = 1000
	maxTerminalViews      = 300
	maxServers, maxHosts  = 50, 20
	maxGroupID, maxFolder = 64, 4096
)

// enums are the values string settings may take; anything else is ignored.
var enums = map[string][]string{
	"theme":           {"dark", "light", "system"},
	"defaultPullMode": {"ff-only", "merge", "rebase"},
	"dateFormat":      {"relative", "absolute"},
	"diffViewMode":    {"unified", "split"},
	"imageDiffMode":   {"side", "swipe", "onion", "difference"},
	"githubAuth":      {"", "gh", "token", "browser"},
	"bitbucketAuth":   {"", "token"},
	"terminalCursor":  {"block", "bar", "underline"},
}

// numberRanges keep number settings within bounds, rounded.
var numberRanges = map[string][2]float64{
	"terminalFontSize":   {8, 32},
	"terminalScrollback": {500, 200_000},
	"terminalDockHeight": {120, 2000},
}

var (
	pullKeyRe  = regexp.MustCompile(`(?i)^[a-z0-9.:-]{1,200}/[^\s#]{1,400}#\d{1,9}$`)
	headSHARe  = regexp.MustCompile(`(?i)^[0-9a-f]{7,40}$`)
	hostRe     = regexp.MustCompile(`(?i)^[a-z0-9.-]+(:\d+)?$`)
	groupNlRe  = regexp.MustCompile(`[\r\n\t]+`)
	serverAuth = []string{"token", "gh", "glab", "git"}
)

// settingKeys are the settings' JSON names with their Go fields, in order.
var settingKeys = func() []reflect.StructField {
	var out []reflect.StructField
	t := reflect.TypeFor[shared.AppSettings]()
	for i := range t.NumField() {
		if f := t.Field(i); f.IsExported() {
			out = append(out, f)
		}
	}
	return out
}()

func jsonName(f reflect.StructField) string {
	name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
	if name == "" {
		return f.Name
	}
	return name
}

// asJSON is v as decoded JSON (maps, slices, float64…), nil when it has no JSON form.
func asJSON(v any) any {
	data, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	var out any
	if json.Unmarshal(data, &out) != nil {
		return nil
	}
	return out
}

// isAbs reports whether p is absolute, as Node's path.isAbsolute on this system.
func isAbs(p string) bool { return filepath.IsAbs(p) }

func groupColor(raw any) shared.GroupColor {
	s, ok := raw.(string)
	if !ok {
		return shared.GroupColor(shared.TabGroupColorMist)
	}
	if slices.Contains(shared.TabGroupColors, shared.TabGroupColor(s)) {
		return shared.GroupColor(s)
	}
	if strings.HasPrefix(s, "#") {
		if c, ok := shared.NormalizeHexColor(s); ok {
			return shared.GroupColor(c)
		}
		return shared.GroupColor(shared.TabGroupColorMist)
	}
	if c, ok := shared.LegacyGroupColors[s]; ok {
		return shared.GroupColor(c)
	}
	return shared.GroupColor(shared.TabGroupColorMist)
}

// sanitizeTabGroups keeps well-formed groups: known colours, absolute paths, each repository in one group, unique
// ids.
func sanitizeTabGroups(raw any) ([]any, bool) {
	list, ok := raw.([]any)
	if !ok {
		return nil, false
	}
	out := []any{}
	ids, taken := map[string]bool{}, map[string]bool{}
	for _, item := range list {
		g, ok := item.(map[string]any)
		if !ok {
			continue
		}
		id, _ := g["id"].(string)
		repos, isList := g["repos"].([]any)
		if id == "" || len(id) > maxGroupID || ids[id] || !isList {
			continue
		}
		var unique []string
		for _, r := range repos {
			if p, ok := r.(string); ok && isAbs(p) && !taken[p] && !slices.Contains(unique, p) {
				unique = append(unique, p)
			}
		}
		if len(unique) == 0 {
			continue
		}
		ids[id] = true
		for _, p := range unique {
			taken[p] = true
		}
		name := ""
		if n, ok := g["name"].(string); ok {
			name = clip(strings.TrimSpace(groupNlRe.ReplaceAllString(n, " ")), maxGroupName)
		}
		group := map[string]any{"id": id, "name": name, "color": string(groupColor(g["color"])), "repos": unique, "collapsed": g["collapsed"] == true}
		if f, ok := g["folder"].(string); ok && isAbs(f) && len(f) <= maxFolder {
			group["folder"] = f
		}
		out = append(out, group)
		if len(out) >= maxTabGroups {
			break
		}
	}
	return out, true
}

func clip(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n])
	}
	return s
}

// NormalizeServerURL returns a hosting server's address as Adar keeps it: https (loopback http with
// allowLoopbackHTTP), lower-case host, no credentials, query or final slash; ok is false for anything else.
func NormalizeServerURL(raw string, allowLoopbackHTTP bool) (string, bool) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return "", false
	}
	loopback := allowLoopbackHTTP && u.Scheme == "http" && u.Hostname() == "127.0.0.1"
	if u.Scheme != "https" && !loopback || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return "", false
	}
	host := strings.ToLower(u.Host)
	if u.Scheme == "https" {
		host = strings.TrimSuffix(host, ":443")
	}
	return u.Scheme + "://" + host + strings.TrimRight(u.EscapedPath(), "/"), true
}

// SanitizeServers keeps the well-formed servers of a settings value, each once, with its well-formed hosts.
func SanitizeServers(v any) []shared.HostingServer {
	list, ok := v.([]any)
	if !ok {
		return nil
	}
	out := []shared.HostingServer{}
	for _, item := range list {
		s, ok := item.(map[string]any)
		if !ok {
			continue
		}
		raw, _ := s["url"].(string)
		u, ok := NormalizeServerURL(raw, true)
		if !ok || slices.ContainsFunc(out, func(x shared.HostingServer) bool { return x.URL == u }) {
			continue
		}
		hosts := []string{}
		if hs, ok := s["hosts"].([]any); ok {
			for _, h := range hs {
				if h, ok := h.(string); ok && hostRe.MatchString(h) && !slices.Contains(hosts, strings.ToLower(h)) {
					hosts = append(hosts, strings.ToLower(h))
				}
			}
		}
		server := shared.HostingServer{URL: u, Hosts: hosts[:min(len(hosts), maxHosts)]}
		if a, ok := s["auth"].(string); ok && slices.Contains(serverAuth, a) && a != "token" {
			server.Auth = shared.ServerAuth(a)
		}
		out = append(out, server)
		if len(out) >= maxServers {
			break
		}
	}
	return out
}

// sanitizePullsSeen keeps the valid marks of the pull requests looked at, the most recent MaxPullsSeen.
func sanitizePullsSeen(raw any) (map[string]any, bool) {
	m, ok := raw.(map[string]any)
	if !ok {
		return nil, false
	}
	type mark struct {
		key, head, at string
		t             time.Time
	}
	var marks []mark
	for key, v := range m {
		o, ok := v.(map[string]any)
		if !pullKeyRe.MatchString(key) || !ok {
			continue
		}
		head, _ := o["head"].(string)
		at, _ := o["at"].(string)
		t, err := time.Parse(time.RFC3339Nano, at)
		if !headSHARe.MatchString(head) || err != nil {
			continue
		}
		marks = append(marks, mark{key, strings.ToLower(head), at, t})
	}
	sort.SliceStable(marks, func(i, j int) bool { return marks[i].t.After(marks[j].t) })
	out := map[string]any{}
	for _, mk := range marks[:min(len(marks), shared.MaxPullsSeen)] {
		out[mk.key] = map[string]any{"head": mk.head, "at": mk.at}
	}
	return out, true
}

// SanitizeSettings applies a patch (decoded JSON) to base: unknown keys and values of the wrong type are ignored,
// nested objects merged, settings of features that are gone dropped, legacy values mapped onto today's.
func SanitizeSettings(base shared.AppSettings, patch any) shared.AppSettings {
	p, ok := asJSON(patch).(map[string]any)
	if !ok {
		return clone(base)
	}
	// Legacy diff modes: hunk showed the changed hunks only, inline the whole file.
	if mode := p["diffViewMode"]; mode == "hunk" || mode == "inline" {
		p["diffViewMode"] = "unified"
		if _, set := p["diffFullFile"]; !set {
			p["diffFullFile"] = mode == "inline"
		}
	}
	target, _ := asJSON(base).(map[string]any)
	defaults, _ := asJSON(shared.DefaultSettings).(map[string]any)
	for _, f := range settingKeys {
		key := jsonName(f)
		value, set := p[key]
		if !set {
			continue
		}
		def := defaults[key]
		switch key {
		case "accentColor":
			if candidate, ok := value.(string); ok {
				if strings.TrimSpace(candidate) == "" {
					target[key] = ""
				} else if hex, ok := shared.NormalizeHexColor(candidate); ok {
					target[key] = string(hex)
				}
			}
			continue
		case "activeTab":
			if _, ok := value.(string); ok || value == nil {
				target[key] = value
			}
			continue
		case "tabGroups":
			if groups, ok := sanitizeTabGroups(value); ok {
				target[key] = groups
			}
			continue
		case "recentGroupColors":
			if list, ok := value.([]any); ok {
				colors := []any{}
				for _, c := range list {
					if s, ok := c.(string); ok {
						if hex, ok := shared.NormalizeHexColor(s); ok && !slices.Contains(colors, any(string(hex))) {
							colors = append(colors, string(hex))
						}
					}
				}
				target[key] = colors[:min(len(colors), maxRecentGroupColors)]
			}
			continue
		case "pullsSeen":
			if seen, ok := sanitizePullsSeen(value); ok {
				target[key] = seen
			}
			continue
		case "pullsFollowed", "pullsUnfollowed":
			if list, ok := value.([]any); ok {
				keys := []any{}
				for _, v := range list {
					if s, ok := v.(string); ok && pullKeyRe.MatchString(s) && !slices.Contains(keys, v) {
						keys = append(keys, s)
					}
				}
				target[key] = keys[max(0, len(keys)-shared.MaxPullsSeen):]
			}
			continue
		case "terminalLaunchers":
			if launchers, ok := shared.SanitizeTerminalLaunchers(value); ok {
				target[key] = asJSON(launchers)
			}
			continue
		case "terminalViews":
			if m, ok := value.(map[string]any); ok {
				views := map[string]any{}
				for repo, view := range m {
					v, _ := view.(string)
					if isAbs(repo) && v != string(shared.TerminalViewModeGraph) && slices.Contains(shared.TerminalViews, shared.TerminalViewMode(v)) {
						views[repo] = v
					}
				}
				// Keep the last ones as the map gave them (JSON objects keep no order in Go): bounded anyway.
				if len(views) > maxTerminalViews {
					keys := slices.Sorted(func(yield func(string) bool) {
						for k := range views {
							if !yield(k) {
								return
							}
						}
					})
					for _, k := range keys[:len(keys)-maxTerminalViews] {
						delete(views, k)
					}
				}
				target[key] = views
			}
			continue
		case "bitbucketServers", "gitlabServers", "azureServers", "githubServers":
			if servers := SanitizeServers(value); servers != nil {
				target[key] = asJSON(servers)
			}
			continue
		}
		if r, ok := numberRanges[key]; ok {
			if n, ok := value.(float64); ok && !math.IsInf(n, 0) && !math.IsNaN(n) {
				target[key] = math.Min(r[1], math.Max(r[0], math.Round(n)))
			}
			continue
		}
		switch d := def.(type) {
		case []any:
			if list, ok := value.([]any); ok && !slices.ContainsFunc(list, func(v any) bool { _, s := v.(string); return !s }) {
				target[key] = list
			}
			continue
		case map[string]any:
			if v, ok := value.(map[string]any); ok {
				merged := map[string]any{}
				if cur, ok := target[key].(map[string]any); ok {
					for k, x := range cur {
						merged[k] = x
					}
				}
				for sub, dv := range d {
					if x, ok := v[sub]; ok && sameKind(x, dv) {
						merged[sub] = x
					}
				}
				target[key] = merged
			}
			continue
		case float64:
			if _, ok := value.(float64); ok {
				target[key] = value
			}
			continue
		case nil:
			// A nil slice or map in the Go defaults: only values of the field's kind.
			switch f.Type.Kind() {
			case reflect.Slice:
				if list, ok := value.([]any); ok && !slices.ContainsFunc(list, func(v any) bool { _, s := v.(string); return !s }) {
					target[key] = list
				}
			}
			continue
		}
		if allowed, ok := enums[key]; ok {
			if s, ok := value.(string); ok && slices.Contains(allowed, s) {
				target[key] = s
			}
			continue
		}
		if sameKind(value, def) {
			target[key] = value
		}
	}
	data, err := json.Marshal(target)
	if err != nil {
		return clone(base)
	}
	var out shared.AppSettings
	if json.Unmarshal(data, &out) != nil {
		return clone(base)
	}
	return out
}

// sameKind reports whether two decoded JSON values have the same type, as typeof compares them.
func sameKind(a, b any) bool {
	return reflect.TypeOf(a) == reflect.TypeOf(b)
}

// clone is a deep copy of settings.
func clone(s shared.AppSettings) shared.AppSettings {
	data, err := json.Marshal(s)
	if err != nil {
		return s
	}
	var out shared.AppSettings
	if json.Unmarshal(data, &out) != nil {
		return s
	}
	return out
}

func sanitizeRecents(raw any) []shared.RecentRepo {
	list, _ := raw.([]any)
	out := []shared.RecentRepo{}
	seen := map[string]bool{}
	for _, item := range list {
		r, ok := item.(map[string]any)
		p, _ := r["path"].(string)
		if !ok || p == "" || seen[p] {
			continue
		}
		seen[p] = true
		name, _ := r["name"].(string)
		if name == "" {
			name = filepath.Base(p)
		}
		var last int64
		if n, ok := r["lastOpened"].(float64); ok && !math.IsInf(n, 0) && !math.IsNaN(n) {
			last = int64(n)
		}
		out = append(out, shared.RecentRepo{Path: p, Name: name, LastOpened: last})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].LastOpened > out[j].LastOpened })
	return out[:min(len(out), MaxRecents)]
}

func sanitizeTrusted(raw any) []string {
	m, _ := raw.(map[string]any)
	list, _ := m["repos"].([]any)
	out := []string{}
	for _, v := range list {
		if p, ok := v.(string); ok && isAbs(p) && !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	return out[:min(len(out), maxTrusted)]
}

// readJSON is a file's decoded JSON; ok is false when it is missing or not JSON.
func readJSON(file string) (v any, exists, ok bool) {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, !errors.Is(err, fs.ErrNotExist), false
	}
	if json.Unmarshal(data, &v) != nil {
		return nil, true, false
	}
	return v, true, true
}

// WriteJSONAtomic writes data as indented JSON: a sibling temporary file renamed over file, readable by the user
// only.
func WriteJSONAtomic(file string, data any) error {
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	text, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return err
	}
	var suffix [4]byte
	rand.Read(suffix[:])
	tmp := file + "." + hex.EncodeToString(suffix[:]) + ".tmp"
	if err := os.WriteFile(tmp, append(text, '\n'), 0o600); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, file); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

// SettingsStore keeps the settings (settings.json), the recent repositories (recents.json) and the trusted ones
// (trusted.json) in a folder, written atomically.
type SettingsStore struct {
	dir string

	mu       sync.Mutex
	loaded   bool
	settings shared.AppSettings
	recents  []shared.RecentRepo
	trusted  []string
	// now is the clock (milliseconds), replaced in tests.
	now func() int64
}

// NewSettingsStore keeps them in dir.
func NewSettingsStore(dir string) *SettingsStore {
	return &SettingsStore{dir: dir, now: func() int64 { return time.Now().UnixMilli() }}
}

func (s *SettingsStore) file(name string) string { return filepath.Join(s.dir, name) }

// load reads the files once; s.mu is held.
// unrecordedVersion is settings.lastRunVersion of settings saved by an Adar that did not record it (0.7.0 and
// older): older than any release.
const unrecordedVersion = "0"

func (s *SettingsStore) load() {
	if s.loaded {
		return
	}
	s.loaded = true
	raw, _, _ := readJSON(s.file("settings.json"))
	s.settings = SanitizeSettings(shared.DefaultSettings, raw)
	// Saved by an Adar that did not record lastRunVersion yet (Adar writes every setting, unlike hand-written
	// seeds): this run follows an update, so What's new shows once.
	if m, ok := raw.(map[string]any); ok {
		_, hasLast := m["lastRunVersion"]
		_, hasSkipped := m["skippedUpdateVersion"]
		if !hasLast && hasSkipped {
			s.settings.LastRunVersion = unrecordedVersion
		}
	}
	r, _, _ := readJSON(s.file("recents.json"))
	s.recents = sanitizeRecents(r)
	t, exists, _ := readJSON(s.file("trusted.json"))
	if !exists {
		// The trust gate is new: repositories already opened in Adar (open tabs, recents) stay trusted.
		var known []any
		for _, p := range s.settings.OpenTabs {
			known = append(known, p)
		}
		for _, r := range s.recents {
			known = append(known, r.Path)
		}
		s.trusted = sanitizeTrusted(map[string]any{"repos": known})
		// Best effort: the list is rewritten on the next TrustRepo.
		_ = WriteJSONAtomic(s.file("trusted.json"), map[string]any{"version": 1, "repos": s.trusted})
		return
	}
	// A corrupt file trusts nothing (fail closed); it is rewritten on the next TrustRepo.
	s.trusted = sanitizeTrusted(t)
}

// Settings reads the settings (the defaults for a missing or corrupt file).
func (s *SettingsStore) Settings() (shared.AppSettings, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.load()
	return clone(s.settings), nil
}

// UpdateSettings applies a patch and writes the result.
func (s *SettingsStore) UpdateSettings(patch map[string]any) (shared.AppSettings, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.load()
	s.settings = SanitizeSettings(s.settings, patch)
	if err := WriteJSONAtomic(s.file("settings.json"), s.settings); err != nil {
		return clone(s.settings), err
	}
	return clone(s.settings), nil
}

// RecentRepos lists the recent repositories, most recent first.
func (s *SettingsStore) RecentRepos() ([]shared.RecentRepo, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.load()
	return slices.Clone(s.recents), nil
}

// AddRecentRepo puts path first among the recents (once, at most MaxRecents).
func (s *SettingsStore) AddRecentRepo(path string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.load()
	now := s.now()
	if len(s.recents) > 0 {
		now = max(now, s.recents[0].LastOpened+1)
	}
	list := slices.DeleteFunc(slices.Clone(s.recents), func(r shared.RecentRepo) bool { return r.Path == path })
	list = append([]shared.RecentRepo{{Path: path, Name: filepath.Base(path), LastOpened: now}}, list...)
	s.recents = list[:min(len(list), MaxRecents)]
	return WriteJSONAtomic(s.file("recents.json"), s.recents)
}

// RemoveRecentRepo forgets path.
func (s *SettingsStore) RemoveRecentRepo(path string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.load()
	before := len(s.recents)
	s.recents = slices.DeleteFunc(s.recents, func(r shared.RecentRepo) bool { return r.Path == path })
	if len(s.recents) == before {
		return nil
	}
	return WriteJSONAtomic(s.file("recents.json"), s.recents)
}

// IsTrustedRepo reports whether one of paths is trusted.
func (s *SettingsStore) IsTrustedRepo(paths []string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.load()
	return slices.ContainsFunc(paths, func(p string) bool { return slices.Contains(s.trusted, p) }), nil
}

// TrustRepo trusts path (absolute paths only).
func (s *SettingsStore) TrustRepo(path string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.load()
	if !isAbs(path) || len(s.trusted) > 0 && s.trusted[0] == path {
		return nil
	}
	list := append([]string{path}, slices.DeleteFunc(slices.Clone(s.trusted), func(p string) bool { return p == path })...)
	s.trusted = list[:min(len(list), maxTrusted)]
	return WriteJSONAtomic(s.file("trusted.json"), map[string]any{"version": 1, "repos": s.trusted})
}

// Flush waits for what is being written: writes happen as they are asked, so nothing.
func (s *SettingsStore) Flush() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return nil
}
