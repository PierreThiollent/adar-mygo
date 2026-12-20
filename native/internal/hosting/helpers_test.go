package hosting

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
	"github.com/PierreThiollent/adar-mygo/native/internal/system"
)

// TestMain keeps git away from the developer's configuration: a global file of the tests' own, no system one.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "adar-hosting-git-")
	if err != nil {
		panic(err)
	}
	global := filepath.Join(dir, "gitconfig")
	os.WriteFile(global, []byte("[user]\n\tname = Adar Test\n\temail = test@example.com\n[init]\n\tdefaultBranch = main\n[commit]\n\tgpgsign = false\n[protocol \"file\"]\n\tallow = always\n"), 0o644)
	os.Setenv("GIT_CONFIG_GLOBAL", global)
	os.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	os.Setenv("GIT_TERMINAL_PROMPT", "0")
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

// tmpDir is a temporary folder by its real path.
func tmpDir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

// git runs git in dir and returns its output, failing the test when it fails.
func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return string(out)
}

func initRepo(t *testing.T) string {
	t.Helper()
	dir := tmpDir(t)
	git(t, dir, "init", "-q", "-b", "main")
	return dir
}

// commitFile writes a file, commits it and returns the commit.
func commitFile(t *testing.T, dir, rel, content, message string) string {
	t.Helper()
	writeFile(t, dir, rel, content)
	git(t, dir, "add", "--", rel)
	git(t, dir, "commit", "-q", "-m", message)
	return head(t, dir, "HEAD")
}

func head(t *testing.T, dir, rev string) string {
	t.Helper()
	return strings.TrimSpace(git(t, dir, "rev-parse", rev))
}

// githubRepo is a repository with one commit and origin at url.
func githubRepo(t *testing.T, url string) string {
	t.Helper()
	repo := initRepo(t)
	commitFile(t, repo, "a.txt", "a\n", "first")
	git(t, repo, "remote", "add", "origin", url)
	return repo
}

func sha40(c string) string { return strings.Repeat(c, 40) }

// reply is what a fake service answers.
type reply struct {
	status  int
	json    any
	text    string
	body    []byte
	headers map[string]string
}

type route func(body any) reply

// call is a request a fake service received.
type call struct {
	Method string  `json:"method"`
	URL    string  `json:"url"`
	Auth   *string `json:"auth"`
	Body   any     `json:"body"`
	// Raw is the body as sent (a form, for GitHub's sign-in).
	Raw string `json:"-"`
}

// fakeHTTP answers requests by "METHOD URL", as the services would, and keeps what it was asked.
type fakeHTTP struct {
	mu     sync.Mutex
	routes map[string]route
	calls  []call
	// fallback answers what no route does; ok false is a 404.
	fallback func(c call) (reply, bool)
}

func (f *fakeHTTP) RoundTrip(req *http.Request) (*http.Response, error) {
	var raw []byte
	if req.Body != nil {
		raw, _ = io.ReadAll(req.Body)
		req.Body.Close()
	}
	var body any
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &body); err != nil {
			body = nil
		}
	}
	c := call{Method: req.Method, URL: req.URL.String(), Body: body, Raw: string(raw)}
	if a := req.Header.Get("Authorization"); a != "" {
		c.Auth = &a
	}
	f.mu.Lock()
	f.calls = append(f.calls, c)
	r, ok := f.routes[req.Method+" "+c.URL]
	f.mu.Unlock()
	rep := reply{status: 404, json: map[string]any{"message": "Not Found", "errors": []any{map[string]any{"message": "No route for " + req.Method + " " + c.URL}}}}
	switch {
	case ok:
		rep = r(body)
	case f.fallback != nil:
		if r, ok := f.fallback(c); ok {
			rep = r
		}
	}
	if rep.status == 0 {
		rep.status = 200
	}
	data := rep.body
	switch {
	case data != nil:
	case rep.text != "":
		data = []byte(rep.text)
	default:
		data, _ = json.Marshal(rep.json)
	}
	res := &http.Response{StatusCode: rep.status, Status: fmt.Sprintf("%d %s", rep.status, http.StatusText(rep.status)), Header: http.Header{}, Body: io.NopCloser(bytes.NewReader(data)), ContentLength: int64(len(data)), Request: req}
	for k, v := range rep.headers {
		res.Header.Set(k, v)
	}
	return res, nil
}

func (f *fakeHTTP) all() []call {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]call(nil), f.calls...)
}

func (f *fakeHTTP) last() call {
	all := f.all()
	if len(all) == 0 {
		return call{}
	}
	return all[len(all)-1]
}

func (f *fakeHTTP) reset() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = nil
}

// find is the first call that matches, the zero call when none does.
func (f *fakeHTTP) find(match func(call) bool) call {
	for _, c := range f.all() {
		if match(c) {
			return c
		}
	}
	return call{}
}

// fakeKeychain is the system's credential store.
type fakeKeychain struct {
	mu      sync.Mutex
	secrets map[string][]byte
	// broken: the system has no store, Set fails.
	broken bool
}

func (k *fakeKeychain) Get(key string) ([]byte, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	v, ok := k.secrets[key]
	if !ok {
		return nil, ErrNoSecret
	}
	return v, nil
}

func (k *fakeKeychain) Set(key string, value []byte) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.broken {
		return errors.New("no credential store on this system")
	}
	if k.secrets == nil {
		k.secrets = map[string][]byte{}
	}
	k.secrets[key] = value
	return nil
}

func (k *fakeKeychain) Delete(key string) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	delete(k.secrets, key)
	return nil
}

// holds reports whether any secret kept holds text.
func (k *fakeKeychain) holds(text string) bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	for _, v := range k.secrets {
		if strings.Contains(string(v), text) {
			return true
		}
	}
	return false
}

// noFileHolds fails the test when a file under dir holds text: tokens live in the keychain only.
func noFileHolds(t *testing.T, dir, text string) {
	t.Helper()
	filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if b, _ := os.ReadFile(path); bytes.Contains(b, []byte(text)) {
			t.Errorf("%s holds the token", path)
		}
		return nil
	})
}

type fakeGh struct {
	token func(host string) (string, bool)
	login func(host string) (string, bool)
}

func (g fakeGh) Token(host string) (string, bool) {
	if g.token == nil {
		return "", false
	}
	return g.token(host)
}

func (g fakeGh) Login(host string) (string, bool) {
	if g.login == nil {
		return "", false
	}
	return g.login(host)
}

func (fakeGh) Forget(string) {}

type fakeGlab struct {
	token func(host string) (string, bool)
}

func (g fakeGlab) Token(host string) (string, bool) { return g.token(host) }
func (fakeGlab) Forget(string)                      {}

// harness is a service against fake services.
type harness struct {
	s        *Service
	http     *fakeHTTP
	keychain *fakeKeychain
	settings *system.SettingsStore
	userData string
}

// setup makes a service whose requests the routes answer; change adjusts what it is made with.
func setup(t *testing.T, routes map[string]route, change ...func(*Deps)) *harness {
	t.Helper()
	h := &harness{http: &fakeHTTP{routes: routes}, keychain: &fakeKeychain{}, userData: tmpDir(t)}
	h.settings = system.NewSettingsStore(h.userData)
	deps := Deps{
		UserDataDir: h.userData,
		Settings:    h.settings,
		HTTP:        &http.Client{Transport: h.http, Timeout: 10 * time.Second},
		Keychain:    h.keychain,
		GH:          fakeGh{},
		Glab:        fakeGlab{token: func(string) (string, bool) { return "", false }},
		AppVersion:  "test",
	}
	for _, c := range change {
		c(&deps)
	}
	h.s = NewService(deps)
	return h
}

func (h *harness) appSettings(t *testing.T) shared.AppSettings {
	t.Helper()
	s, err := h.settings.Settings()
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func ok(json any) route    { return func(any) reply { return reply{json: json} } }
func answer(r reply) route { return func(any) reply { return r } }
func sp(s string) *string  { return &s }
func obj(kv ...any) map[string]any {
	m := map[string]any{}
	for i := 0; i+1 < len(kv); i += 2 {
		m[kv[i].(string)] = kv[i+1]
	}
	return m
}

// withKeys is a copy of m with the keys of extra set.
func withKeys(m map[string]any, extra map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range m {
		out[k] = v
	}
	for k, v := range extra {
		out[k] = v
	}
	return out
}

// must fails the test on an error.
func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// fails checks that err happened and that its message matches pattern.
func fails(t *testing.T, err error, pattern string) {
	t.Helper()
	if err == nil || !regexp.MustCompile(pattern).MatchString(err.Error()) {
		t.Errorf("error %v, want /%s/", err, pattern)
	}
}

func code(err error) shared.AdarErrorCode {
	var e *shared.AdarError
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

func failsWith(t *testing.T, err error, want shared.AdarErrorCode) {
	t.Helper()
	if code(err) != want {
		t.Errorf("error %v, want code %s", err, want)
	}
}

// asJSON is v as the UI reads it.
func asJSON(t *testing.T, v any) any {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var out any
	json.Unmarshal(b, &out)
	return out
}

// matches reports whether got has what want has, as vitest's toMatchObject: objects may hold more keys, arrays are
// matched item by item.
func matches(got, want any) bool {
	switch w := want.(type) {
	case map[string]any:
		g, ok := got.(map[string]any)
		if !ok {
			return false
		}
		for k, v := range w {
			gv, ok := g[k]
			if !ok && v != nil {
				return false
			}
			if !matches(gv, v) {
				return false
			}
		}
		return true
	case []any:
		g, ok := got.([]any)
		if !ok || len(g) != len(w) {
			return false
		}
		for i := range w {
			if !matches(g[i], w[i]) {
				return false
			}
		}
		return true
	default:
		return reflect.DeepEqual(got, want)
	}
}

// like checks v against a JSON object, as toMatchObject.
func like(t *testing.T, v any, want string) {
	t.Helper()
	var w any
	if err := json.Unmarshal([]byte(want), &w); err != nil {
		t.Fatalf("bad want %s: %v", want, err)
	}
	if g := asJSON(t, v); !matches(g, w) {
		b, _ := json.Marshal(g)
		t.Errorf("got %s\nwant like %s", b, want)
	}
}

// same checks v is exactly the JSON value want, as toEqual.
func same(t *testing.T, v any, want string) {
	t.Helper()
	var w any
	if err := json.Unmarshal([]byte(want), &w); err != nil {
		t.Fatalf("bad want %s: %v", want, err)
	}
	if g := asJSON(t, v); !reflect.DeepEqual(g, w) {
		b, _ := json.Marshal(g)
		t.Errorf("got %s\nwant %s", b, want)
	}
}

// pick is what each pull request says, as rows to compare.
func pick[T any](list []T, f func(T) []any) [][]any {
	rows := [][]any{}
	for _, v := range list {
		rows = append(rows, f(v))
	}
	return rows
}

func deref(s *string) any {
	if s == nil {
		return nil
	}
	return *s
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// writeFile writes a file of the repository, with its folders.
func writeFile(t *testing.T, dir, rel, content string) {
	t.Helper()
	path := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// decode is JSON text as decoded JSON.
func decode(t *testing.T, s string) any {
	t.Helper()
	var v any
	if err := json.Unmarshal([]byte(s), &v); err != nil {
		t.Fatal(err)
	}
	return v
}

// paths are the calls as "METHOD url", with prefix taken out of the URLs.
func paths(calls []call, prefix string) []string {
	out := []string{}
	for _, c := range calls {
		out = append(out, c.Method+" "+strings.Replace(c.URL, prefix, "", 1))
	}
	return out
}

// bodyOf is a call's JSON body as an object.
func bodyOf(c call) map[string]any {
	b, _ := c.Body.(map[string]any)
	return b
}
