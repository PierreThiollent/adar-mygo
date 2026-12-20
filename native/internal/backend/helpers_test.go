package backend

import (
	"errors"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// Test helpers: isolated git configuration, temporary repositories and a backend with a fake platform. They mirror
// src/main/git/{read,write}/__tests__/helpers.ts.

func gitExe() string {
	if g := os.Getenv("ADAR_TEST_GIT"); g != "" {
		return g
	}
	return "git"
}

// isolateGitConfig points git at a global config of its own (with a test identity when identity is true) and
// turns the system config off, for the rest of the test.
func isolateGitConfig(t *testing.T, identity bool) string {
	t.Helper()
	if _, err := exec.LookPath(gitExe()); err != nil {
		t.Skip("git is not installed")
	}
	cfg := filepath.Join(tempDir(t), "gitconfig")
	content := ""
	if identity {
		content = "[user]\n\tname = Test User\n\temail = test@example.com\n"
	}
	if err := os.WriteFile(cfg, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", cfg)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	for _, k := range []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_AUTHOR_DATE", "GIT_COMMITTER_DATE", "GIT_AUTHOR_NAME", "GIT_AUTHOR_EMAIL"} {
		t.Setenv(k, "")
		os.Unsetenv(k)
	}
	return cfg
}

// tempDir is a new temporary directory, by its real path as git reports it.
func tempDir(t *testing.T) string {
	t.Helper()
	d, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return d
}

var (
	clockMu sync.Mutex
	clock   int64 = 1_700_000_000
)

// nextDate is a strictly increasing fake date, so that commit order is deterministic.
func nextDate() string {
	clockMu.Lock()
	defer clockMu.Unlock()
	clock += 60
	return strings.TrimSpace(strings.Join([]string{itoa(clock), "+0000"}, " "))
}

func itoa(n int64) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for ; n > 0; n /= 10 {
		b = append([]byte{byte('0' + n%10)}, b...)
	}
	return string(b)
}

// gitOpts tune runGit.
type gitOpts struct {
	input string
	env   map[string]string
}

// runGit runs git in dir with deterministic, increasing commit dates and fails the test when it fails.
func runGit(t *testing.T, dir string, args []string, o gitOpts) string {
	t.Helper()
	out, err := gitMayFail(dir, args, o)
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return out
}

// gitMayFail runs git and returns its output, stdout then stderr, with its error.
func gitMayFail(dir string, args []string, o gitOpts) (string, error) {
	cmd := exec.Command(gitExe(), args...)
	cmd.Dir = dir
	cmd.Stdin = strings.NewReader(o.input)
	env := append(os.Environ(), "LC_ALL=C", "GIT_EDITOR=true", "GIT_MERGE_AUTOEDIT=no")
	for k, v := range o.env {
		env = append(env, k+"="+v)
	}
	cmd.Env = env
	var stdout, stderr strings.Builder
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	if err != nil {
		return stdout.String() + stderr.String(), err
	}
	return stdout.String(), nil
}

// git runs git in dir and returns its stdout.
func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	return runGit(t, dir, args, gitOpts{})
}

// configureRepo gives a repository a local identity, so tests can tell it from a global one.
func configureRepo(t *testing.T, dir string) {
	t.Helper()
	f, err := os.OpenFile(filepath.Join(dir, ".git", "config"), os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.WriteString("[user]\n\tname = Test User\n\temail = test@example.com\n[core]\n\tautocrlf = false\n"); err != nil {
		t.Fatal(err)
	}
}

// initTestRepo makes a repository on main with a local identity.
func initTestRepo(t *testing.T) string {
	t.Helper()
	dir := tempDir(t)
	git(t, dir, "init", "-q", "--template=", "-b", "main")
	configureRepo(t, dir)
	return dir
}

// initRepo makes a repository on main that takes its identity from the global config.
func initRepo(t *testing.T) string {
	t.Helper()
	dir := tempDir(t)
	git(t, dir, "init", "-q", "--template=", "-b", "main")
	return dir
}

func write(t *testing.T, dir, rel, content string) {
	t.Helper()
	abs := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(abs, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, dir, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func exists(dir, rel string) bool {
	_, err := os.Lstat(filepath.Join(dir, filepath.FromSlash(rel)))
	return err == nil
}

// commitAll stages everything and commits (empty commits allowed); returns the new HEAD.
func commitAll(t *testing.T, dir, message string, author ...string) string {
	t.Helper()
	git(t, dir, "add", "-A")
	args := []string{"commit", "-q", "--allow-empty", "-m", message}
	if len(author) > 0 {
		args = append(args, "--author="+author[0])
	}
	git(t, dir, args...)
	return head(t, dir, "HEAD")
}

// commitFile writes, stages and commits one file; returns the new HEAD.
func commitFile(t *testing.T, dir, rel, content, message string, env ...map[string]string) string {
	t.Helper()
	write(t, dir, rel, content)
	git(t, dir, "add", "--", rel)
	// Fake, strictly increasing dates for commitFile's commits only, as helpers.ts: other commands (an amend,
	// a push by the backend) write their reflogs at the real time.
	date := nextDate()
	o := gitOpts{env: map[string]string{"GIT_AUTHOR_DATE": date, "GIT_COMMITTER_DATE": date}}
	if len(env) > 0 {
		maps.Copy(o.env, env[0])
	}
	runGit(t, dir, []string{"commit", "-q", "-m", message}, o)
	return head(t, dir, "HEAD")
}

func head(t *testing.T, dir, rev string) string {
	t.Helper()
	return strings.TrimSpace(git(t, dir, "rev-parse", rev))
}

func subjects(t *testing.T, dir, rng string) []string {
	t.Helper()
	var out []string
	for _, s := range strings.Split(git(t, dir, "log", "--format=%s", rng), "\n") {
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

func status(t *testing.T, dir string) string {
	t.Helper()
	return strings.TrimRight(git(t, dir, "status", "--porcelain"), " \n\t")
}

// cloneSetup makes a bare origin with one commit on main and a clone of it; clone makes more clones.
func cloneSetup(t *testing.T) (origin, repo string, clone func() string) {
	t.Helper()
	initial := initRepo(t)
	commitFile(t, initial, "README.md", "hello\n", "Initial commit")
	origin = filepath.Join(tempDir(t), "origin.git")
	git(t, filepath.Dir(origin), "clone", "-q", "--bare", initial, origin)
	clone = func() string {
		parent := tempDir(t)
		git(t, parent, "clone", "-q", origin, "work")
		return filepath.Join(parent, "work")
	}
	return origin, clone(), clone
}

// expectCode checks that err is a *shared.AdarError of code and returns it.
func expectCode(t *testing.T, err error, code shared.AdarErrorCode) *shared.AdarError {
	t.Helper()
	var e *shared.AdarError
	if !errors.As(err, &e) {
		t.Fatalf("expected an error of code %s, got %v", code, err)
	}
	if e.Code != code {
		t.Fatalf("expected code %s but got %s: %s", code, e.Code, e.Message)
	}
	return e
}

// must fails the test on an error.
func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// fakePlatform is a platform where nothing is picked or opened.
type fakePlatform struct{}

func (fakePlatform) PickDirectory(shared.PickDirectoryOptions) (string, error) { return "", nil }
func (fakePlatform) OpenExternal(string) error                                 { return nil }
func (fakePlatform) ShowInFolder(string) error                                 { return nil }
func (fakePlatform) PickFile(PickFileDialog) (string, error)                   { return "", nil }
func (fakePlatform) PickSaveFile(string) (string, error)                       { return "", nil }

// events collects what a backend emits.
type events struct {
	mu   sync.Mutex
	list []shared.AdarEvent
}

func (e *events) add(ev shared.AdarEvent) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.list = append(e.list, ev)
}

func (e *events) all() []shared.AdarEvent {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]shared.AdarEvent(nil), e.list...)
}

// newBackend makes a backend on a user data folder of its own, closed when the test ends.
func newBackend(t *testing.T) (*Backend, *events, string) {
	t.Helper()
	userData := tempDir(t)
	ev := &events{}
	b := New(Options{UserDataDir: userData, AppVersion: "0.0.0-test", Platform: fakePlatform{}, Emit: ev.add})
	t.Cleanup(func() { b.Close() })
	return b, ev, userData
}

// waitFor polls pred until it holds or the timeout passes.
func waitFor(pred func() bool, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if pred() {
			return true
		}
		time.Sleep(50 * time.Millisecond)
	}
	return pred()
}

// png1x1 is a 1x1 transparent PNG.
var png1x1 = string([]byte{
	0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a, 0x00, 0x00, 0x00, 0x0d, 0x49, 0x48, 0x44, 0x52, 0x00, 0x00, 0x00, 0x01,
	0x00, 0x00, 0x00, 0x01, 0x08, 0x06, 0x00, 0x00, 0x00, 0x1f, 0x15, 0xc4, 0x89, 0x00, 0x00, 0x00, 0x0d, 0x49, 0x44, 0x41,
	0x54, 0x78, 0x9c, 0x63, 0x00, 0x01, 0x00, 0x00, 0x05, 0x00, 0x01, 0x0d, 0x0a, 0x2d, 0xb4, 0x00, 0x00, 0x00, 0x00, 0x49,
	0x45, 0x4e, 0x44, 0xae, 0x42, 0x60, 0x82,
})
