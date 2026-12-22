package system

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/PierreThiollent/adar-mygo/internal/shared"
)

// system/system.test.ts: the login shell's PATH, askpass, settings, the watcher and private folders. The askpass
// helper is this binary (TestMain plays it, as Adar's main does with ADAR_ASKPASS=1); its round trip through real git
// lives with the backend, which owns the network commands.

func TestMain(m *testing.M) {
	if os.Getenv(AskpassEnv) == "1" {
		os.Exit(AskpassClientMain(os.Args[1:]))
	}
	os.Exit(m.Run())
}

func until(pred func() bool, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if pred() {
			return true
		}
		time.Sleep(25 * time.Millisecond)
	}
	return pred()
}

type evlog struct {
	mu sync.Mutex
	ev []shared.AdarEvent
}

func (l *evlog) add(e shared.AdarEvent) { l.mu.Lock(); l.ev = append(l.ev, e); l.mu.Unlock() }
func (l *evlog) len() int               { l.mu.Lock(); defer l.mu.Unlock(); return len(l.ev) }
func (l *evlog) reset()                 { l.mu.Lock(); l.ev = nil; l.mu.Unlock() }
func (l *evlog) scopes() map[shared.RepoChangeScope]bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := map[shared.RepoChangeScope]bool{}
	for _, e := range l.ev {
		if e.Type == shared.EventRepoChanged {
			for _, s := range e.Scopes {
				out[s] = true
			}
		}
	}
	return out
}

func TestShellPathMerge(t *testing.T) {
	t.Run("keeps existing order first, dedupes and ensures extra dirs", func(t *testing.T) {
		for _, c := range []struct {
			cur, login string
			extra      []string
			want       string
		}{
			{"/usr/bin:/bin", "/opt/homebrew/bin:/usr/bin:/Users/me/.cargo/bin", []string{"/opt/homebrew/bin", "/usr/local/bin"}, "/usr/bin:/bin:/opt/homebrew/bin:/Users/me/.cargo/bin:/usr/local/bin"},
			{"", "", []string{"/usr/local/bin"}, "/usr/local/bin"},
			{"/a::/b:/a", "", nil, "/a:/b"},
		} {
			if got := MergePathLists(c.cur, c.login, c.extra, ":"); got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
		}
	})

	t.Run("extracts the PATH printed between markers, ignoring rc-file noise", func(t *testing.T) {
		if got, ok := ExtractMarkedPath("Welcome!\n__ADAR_PATH_7f3a__/usr/bin:/bin__ADAR_PATH_7f3a__"); !ok || got != "/usr/bin:/bin" {
			t.Errorf("got %q, %v", got, ok)
		}
		for _, in := range []string{"no markers", "__ADAR_PATH_7f3a__/partial"} {
			if got, ok := ExtractMarkedPath(in); ok {
				t.Errorf("%q: %q", in, got)
			}
		}
	})
}

func TestAskpass(t *testing.T) {
	t.Run("classifies prompts", func(t *testing.T) {
		for in, want := range map[string]Prompt{
			"Username for 'https://github.com': ":                                   {Kind: "username"},
			"Password for 'https://me@github.com': ":                                {Kind: "password", Secret: true},
			"me@host's password: ":                                                  {Kind: "password", Secret: true},
			"Enter passphrase for key '/Users/me/.ssh/id_ed25519': ":                {Kind: "passphrase", Secret: true},
			"Are you sure you want to continue connecting (yes/no/[fingerprint])? ": {Kind: "yesno"},
			"Enter PIN for authenticator:":                                          {Kind: "other", Secret: true},
		} {
			if got := ClassifyPrompt(in); got != want {
				t.Errorf("%q: %+v", in, got)
			}
		}
	})

	t.Run("quotes paths safely for sh", func(t *testing.T) {
		if got := ShDoubleQuote("/Applications/My \"App\".app/x$y\x60z\\w"); got != "\"/Applications/My \\\"App\\\".app/x\\$y\\\x60z\\\\w\"" {
			t.Errorf("got %s", got)
		}
		if got := AskpassShellScript("/path with space/Adar"); got != "#!/bin/sh\nexec env ADAR_ASKPASS=1 \"/path with space/Adar\" \"$@\"\n" {
			t.Errorf("script %q", got)
		}
	})

	t.Run("asks Adar on Windows from inside WSL, through interop", func(t *testing.T) {
		got := strings.Split(AskpassWSLScript("/mnt/c/Program Files/Adar/Adar.exe", `C:\Program Files\Adar\Adar.exe`), "\n")
		want := []string{
			"#!/bin/sh",
			"# Adar askpass helper for git inside WSL (generated).",
			"ADAR_ASKPASS=1",
			"WSLENV=ADAR_ASKPASS:ADAR_ASKPASS_PORT:ADAR_ASKPASS_TOKEN:ADAR_ASKPASS_OP",
			"export ADAR_ASKPASS WSLENV",
			`exec "/mnt/c/Program Files/Adar/Adar.exe" "$@"`,
			"",
		}
		if !slices.Equal(got, want) {
			t.Errorf("got %q", got)
		}
	})

	t.Run("round-trips a prompt through the helper script, the server and Answer", func(t *testing.T) {
		exe, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		dir := t.TempDir()
		events := &evlog{}
		var service *AskpassService
		service = NewAskpassService(filepath.Join(dir, "askpass"), exe, func(e shared.AdarEvent) {
			events.add(e)
			if e.Type == shared.EventCredentialRequest {
				go func() {
					time.Sleep(20 * time.Millisecond)
					if e.Kind == "username" {
						service.Answer(e.ID, nil)
					} else {
						answer := `s3cr3t "token"`
						service.Answer(e.ID, &answer)
					}
				}()
			}
		})
		env, err := service.Start()
		if err != nil {
			t.Fatal(err)
		}
		defer service.Close()
		windows := runtime.GOOS == "windows"
		if env["SSH_ASKPASS_REQUIRE"] != "force" || env["GIT_ASKPASS"] != env["SSH_ASKPASS"] || !regexp.MustCompile(`^\d+$`).MatchString(env["ADAR_ASKPASS_PORT"]) {
			t.Errorf("env %v", env)
		}
		// Windows also gets the helper git inside WSL runs (through interop).
		entries, _ := os.ReadDir(filepath.Join(dir, "askpass"))
		var names []string
		for _, e := range entries {
			names = append(names, e.Name())
		}
		want := []string{"askpass.sh"}
		if windows {
			want = []string{"askpass-wsl.sh", "askpass.sh"}
		}
		if !slices.Equal(names, want) {
			t.Errorf("files %q", names)
		}
		if !windows {
			if fi, err := os.Stat(env["GIT_ASKPASS"]); err != nil || fi.Mode()&0o111 == 0 {
				t.Error("the helper is not executable")
			}
		}
		run := func(prompt string) (int, string) {
			// Windows has no executable bit: Git for Windows runs the helper through its sh, and so does this test.
			name, args := env["GIT_ASKPASS"], []string{prompt}
			if windows {
				name, args = "sh", []string{env["GIT_ASKPASS"], prompt}
			}
			cmd := exec.Command(name, args...)
			cmd.Env = os.Environ()
			for k, v := range env {
				cmd.Env = append(cmd.Env, k+"="+v)
			}
			out, err := cmd.Output()
			var ee *exec.ExitError
			if errors.As(err, &ee) {
				return ee.ExitCode(), string(out)
			}
			return 0, string(out)
		}
		if code, out := run("Password for 'https://me@example.com':"); code != 0 || out != "s3cr3t \"token\"\n" {
			t.Errorf("password: %d %q", code, out)
		}
		events.mu.Lock()
		var req *shared.AdarEvent
		for i := range events.ev {
			if events.ev[i].Type == shared.EventCredentialRequest {
				req = &events.ev[i]
				break
			}
		}
		events.mu.Unlock()
		if req == nil || req.Prompt != "Password for 'https://me@example.com':" || req.Kind != "password" || !req.Secret {
			t.Errorf("request %+v", req)
		}
		if code, out := run("Username for 'https://example.com':"); code != 1 || out != "" {
			t.Errorf("cancelled: %d %q", code, out)
		}
	})

	t.Run("rejects requests without the token", func(t *testing.T) {
		service := NewAskpassService(filepath.Join(t.TempDir(), "askpass"), "adar", func(shared.AdarEvent) {})
		env, err := service.Start()
		if err != nil {
			t.Fatal(err)
		}
		defer service.Close()
		req, _ := http.NewRequest("POST", "http://127.0.0.1:"+env["ADAR_ASKPASS_PORT"]+"/askpass", strings.NewReader(`{"prompt":"x"}`))
		req.Header.Set(AskpassTokenHeader, "wrong")
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != 403 {
			t.Errorf("status %d", res.StatusCode)
		}
	})

	t.Run("remembers which network command had a prompt cancelled (once)", func(t *testing.T) {
		events := &evlog{}
		service := NewAskpassService(filepath.Join(t.TempDir(), "askpass"), "adar", events.add)
		defer service.Close()
		type answer struct {
			v  string
			ok bool
		}
		r1, r2 := make(chan answer, 1), make(chan answer, 1)
		go func() { v, ok := service.Request("Username for x:", "op-1"); r1 <- answer{v, ok} }()
		go func() { v, ok := service.Request("Password for x:", "op-2"); r2 <- answer{v, ok} }()
		until(func() bool { return events.len() == 2 }, 2*time.Second)
		events.mu.Lock()
		byPrompt := map[string]string{}
		for _, e := range events.ev {
			byPrompt[e.Prompt] = e.ID
		}
		events.mu.Unlock()
		secret := "secret"
		service.Answer(byPrompt["Username for x:"], nil)
		service.Answer(byPrompt["Password for x:"], &secret)
		if a := <-r1; a.ok {
			t.Errorf("op-1 %+v", a)
		}
		if a := <-r2; !a.ok || a.v != "secret" {
			t.Errorf("op-2 %+v", a)
		}
		if service.TakeCancelled("op-2") || !service.TakeCancelled("op-1") || service.TakeCancelled("op-1") {
			t.Error("TakeCancelled")
		}
	})

	t.Run("cancels pending requests on Close", func(t *testing.T) {
		service := NewAskpassService(filepath.Join(t.TempDir(), "askpass"), "adar", func(shared.AdarEvent) {})
		if _, err := service.Start(); err != nil {
			t.Fatal(err)
		}
		done := make(chan bool, 1)
		go func() { _, ok := service.Request("Password for x:", ""); done <- ok }()
		time.Sleep(20 * time.Millisecond)
		service.Close()
		select {
		case ok := <-done:
			if ok {
				t.Error("answered")
			}
		case <-time.After(2 * time.Second):
			t.Error("still waiting")
		}
	})
}

func TestSettings(t *testing.T) {
	def := shared.DefaultSettings
	t.Run("sanitises patches: unknown keys and wrong types are ignored, nested objects merged", func(t *testing.T) {
		var patch map[string]any
		json.Unmarshal([]byte(`{"theme":"light","zoom":"2","unknownKey":1,"graphColumns":{"author":false,"bogus":true},"openTabs":["/a",3],"activeTab":"/a"}`), &patch)
		s := SanitizeSettings(def, patch)
		if s.Theme != "light" || s.Zoom != def.Zoom || s.GraphColumns != (shared.GraphColumns{Author: false, Date: true, SHA: true}) || len(s.OpenTabs) != 0 || s.ActiveTab == nil || *s.ActiveTab != "/a" || s.AutoFetchMinutes != def.AutoFetchMinutes {
			t.Errorf("got %+v", s)
		}
		if got := SanitizeSettings(def, "garbage"); !reflect.DeepEqual(got, def) {
			t.Error("garbage")
		}
		if got := SanitizeSettings(def, map[string]any{"theme": "purple", "diffViewMode": "split"}); got.Theme != "dark" || got.DiffViewMode != "split" {
			t.Errorf("theme %s, mode %s", got.Theme, got.DiffViewMode)
		}
		// Settings of features that are gone (Agents at work) are dropped when read.
		if got := SanitizeSettings(def, map[string]any{"agentsOn": true, "agentsScope": "all", "worktreesSeen": map[string]any{}}); !reflect.DeepEqual(got, def) {
			t.Error("gone settings")
		}
		// Terminals: launchers and numbers are kept well formed, views only for real folders.
		if got := SanitizeSettings(def, map[string]any{"terminalCursor": "bar", "terminalFontSize": 99.0, "terminalScrollback": 3.0, "terminalDockHeight": 400.4}); got.TerminalCursor != "bar" || got.TerminalFontSize != 32 || got.TerminalScrollback != 500 || got.TerminalDockHeight != 400 {
			t.Errorf("terminal %+v", got)
		}
		if got := SanitizeSettings(def, map[string]any{"terminalCursor": "beam"}); got.TerminalCursor != "block" {
			t.Errorf("cursor %s", got.TerminalCursor)
		}
		got := SanitizeSettings(def, map[string]any{
			"terminalLaunchers": []any{map[string]any{"id": "aider", "name": "Aider", "command": "aider"}, map[string]any{"id": "x y", "name": "bad", "command": "x"}},
			"terminalViews":     map[string]any{rootedPath("/p/landing"): "terminal", rootedPath("/p/api"): "graph", "relative/path": "both", rootedPath("/p/web"): "sideways"},
		})
		if !reflect.DeepEqual(got.TerminalLaunchers, []shared.TerminalLauncher{{ID: "aider", Name: "Aider", Command: "aider"}}) || !reflect.DeepEqual(got.TerminalViews, map[string]shared.TerminalViewMode{rootedPath("/p/landing"): "terminal"}) {
			t.Errorf("launchers %+v, views %+v", got.TerminalLaunchers, got.TerminalViews)
		}
		if def.ImageDiffMode != "side" || !def.ImageDiffIgnoreAntialiasing {
			t.Error("image diff defaults")
		}
		if got := SanitizeSettings(def, map[string]any{"imageDiffMode": "difference", "imageDiffIgnoreAntialiasing": false}); got.ImageDiffMode != "difference" || got.ImageDiffIgnoreAntialiasing {
			t.Errorf("image diff %+v", got)
		}
		if got := SanitizeSettings(def, map[string]any{"imageDiffMode": "blink", "imageDiffIgnoreAntialiasing": "no"}); got.ImageDiffMode != "side" || !got.ImageDiffIgnoreAntialiasing {
			t.Errorf("bad image diff %+v", got)
		}
	})

	t.Run("keeps only well-formed tab groups", func(t *testing.T) {
		var patch map[string]any
		json.Unmarshal([]byte(rooted(`{"tabGroups":[
			{"id":"p","name":"  OverlayOn\n","color":"blue","repos":["/w/p/api","/w/p/app","/w/p/api","relative"],"collapsed":true},
			{"id":"p","name":"duplicate id","color":"red","repos":["/x"]},
			{"id":"q","name":"Other","color":"rainbow","repos":["/w/p/app","/w/q"],"collapsed":"yes"},
			{"id":"empty","name":"No repos","color":"green","repos":["/w/p/api"]},
			"garbage",
			{"id":"r","name":4,"color":"pink","repos":"nope"}],
			"groupSuggestionsDismissed":["/w",5]}`)), &patch)
		s := SanitizeSettings(def, patch)
		// Colours saved before the Basoa palette map to their closest colour; unknown ones become mist.
		want := []shared.TabGroup{
			{ID: "p", Name: "OverlayOn", Color: "sea", Repos: []string{rootedPath("/w/p/api"), rootedPath("/w/p/app")}, Collapsed: true},
			{ID: "q", Name: "Other", Color: "mist", Repos: []string{rootedPath("/w/q")}},
		}
		if !reflect.DeepEqual(s.TabGroups, want) {
			t.Errorf("groups %+v", s.TabGroups)
		}
		json.Unmarshal([]byte(rooted(`{"tabGroups":[
			{"id":"a","name":"A","color":"ember","repos":["/w/a"]},
			{"id":"b","name":"B","color":"purple","repos":["/w/b"]},
			{"id":"c","name":"C","color":"constructor","repos":["/w/c"]},
			{"id":"d","name":"D","color":"#E8559A","repos":["/w/d"]},
			{"id":"e","name":"E","color":"#E59","repos":["/w/e"]},
			{"id":"f","name":"F","color":"#nothex","repos":["/w/f"]}],
			"recentGroupColors":["#00B8C4","nope","#00b8c4","#123",7]}`)), &patch)
		kept := SanitizeSettings(def, patch)
		var colours []shared.GroupColor
		for _, g := range kept.TabGroups {
			colours = append(colours, g.Color)
		}
		// Custom colours are kept as lower-case #rrggbb; anything else falls back to mist.
		if !slices.Equal(colours, []shared.GroupColor{"ember", "heather", "mist", "#e8559a", "#ee5599", "mist"}) || !slices.Equal(kept.RecentGroupColors, []shared.CustomGroupColor{"#00b8c4", "#112233"}) {
			t.Errorf("colours %q, recent %q", colours, kept.RecentGroupColors)
		}
		if got := SanitizeSettings(def, map[string]any{"recentGroupColors": "x"}).RecentGroupColors; len(got) != 0 {
			t.Errorf("recent %q", got)
		}
		if len(s.GroupSuggestionsDismissed) != 0 { // not all strings: ignored
			t.Errorf("dismissed %q", s.GroupSuggestionsDismissed)
		}
		if got := SanitizeSettings(def, map[string]any{"tabGroups": "x"}).TabGroups; len(got) != 0 {
			t.Errorf("groups %+v", got)
		}
	})

	t.Run("maps the legacy hunk / inline diff modes onto layout + diffFullFile", func(t *testing.T) {
		full := def
		full.DiffFullFile = true
		if got := SanitizeSettings(full, map[string]any{"diffViewMode": "hunk"}); got.DiffViewMode != "unified" || got.DiffFullFile {
			t.Errorf("hunk %+v", got)
		}
		if got := SanitizeSettings(def, map[string]any{"diffViewMode": "inline"}); got.DiffViewMode != "unified" || !got.DiffFullFile {
			t.Errorf("inline %+v", got)
		}
		if got := SanitizeSettings(def, map[string]any{"diffViewMode": "inline", "diffFullFile": false}); got.DiffFullFile {
			t.Errorf("inline, not full %+v", got)
		}
	})

	t.Run("persists settings atomically and reloads them", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "nested", "userData")
		store := NewSettingsStore(dir)
		if s, err := store.Settings(); err != nil || !reflect.DeepEqual(s, def) {
			t.Errorf("defaults: %v", err)
		}
		merged, err := store.UpdateSettings(map[string]any{"theme": "light", "diffContextLines": 7, "openTabs": []any{"/r1"}})
		if err != nil || merged.Theme != "light" || merged.DiffContextLines != 7 || !slices.Equal(merged.OpenTabs, []string{"/r1"}) || merged.Zoom != 1 {
			t.Fatalf("merged %+v, %v", merged, err)
		}
		entries, _ := os.ReadDir(dir)
		var names []string
		for _, e := range entries {
			names = append(names, e.Name())
			if strings.HasSuffix(e.Name(), ".tmp") {
				t.Errorf("left over %s", e.Name())
			}
		}
		if !slices.Contains(names, "settings.json") {
			t.Errorf("files %q", names)
		}
		if again, err := NewSettingsStore(dir).Settings(); err != nil || !reflect.DeepEqual(again, merged) {
			t.Errorf("reloaded: %v", err)
		}
	})

	t.Run("treats settings saved by an Adar without lastRunVersion as an update (What's new shows once)", func(t *testing.T) {
		lastRun := func(data string) string {
			dir := t.TempDir()
			os.WriteFile(filepath.Join(dir, "settings.json"), []byte(data), 0o644)
			s, _ := NewSettingsStore(dir).Settings()
			return s.LastRunVersion
		}
		// Adar writes every setting; 0.7.0 and older did not know lastRunVersion.
		if v := lastRun(`{"theme":"light","checkForUpdates":true,"skippedUpdateVersion":""}`); v != unrecordedVersion {
			t.Errorf("old Adar %q", v)
		}
		if v := lastRun(`{"skippedUpdateVersion":"","lastRunVersion":"0.7.0"}`); v != "0.7.0" {
			t.Errorf("recorded %q", v)
		}
		// A hand-written seed (scripts/e2e.sh) and a new install have nothing to compare with.
		if v := lastRun(`{"openTabs":["/r"],"activeTab":"/r","autoFetchMinutes":0}`); v != "" {
			t.Errorf("seed %q", v)
		}
		if s, _ := NewSettingsStore(t.TempDir()).Settings(); s.LastRunVersion != "" {
			t.Errorf("new install %q", s.LastRunVersion)
		}
	})

	t.Run("ignores a corrupt settings file", func(t *testing.T) {
		dir := t.TempDir()
		os.WriteFile(filepath.Join(dir, "settings.json"), []byte("{ not json"), 0o644)
		if s, err := NewSettingsStore(dir).Settings(); err != nil || !reflect.DeepEqual(s, def) {
			t.Errorf("corrupt: %v", err)
		}
	})

	t.Run("keeps recents most-recent-first, deduped and capped", func(t *testing.T) {
		dir := t.TempDir()
		store := NewSettingsStore(dir)
		for i := 0; i < MaxRecents+5; i++ {
			store.AddRecentRepo("/repos/r" + strconvItoa(i))
		}
		store.AddRecentRepo("/repos/r10")
		recents, _ := store.RecentRepos()
		if len(recents) != MaxRecents || recents[0].Path != "/repos/r10" || recents[0].Name != "r10" || recents[1].Path != "/repos/r"+strconvItoa(MaxRecents+4) {
			t.Fatalf("recents %+v", recents)
		}
		seen := map[string]bool{}
		for _, r := range recents {
			seen[r.Path] = true
		}
		if len(seen) != MaxRecents {
			t.Error("duplicates")
		}
		store.RemoveRecentRepo("/repos/r10")
		reloaded, _ := NewSettingsStore(dir).RecentRepos()
		if len(reloaded) != MaxRecents-1 || slices.ContainsFunc(reloaded, func(r shared.RecentRepo) bool { return r.Path == "/repos/r10" }) {
			t.Errorf("reloaded %+v", reloaded)
		}
	})

	t.Run("stores trusted repositories; a corrupt file trusts nothing and is never re-seeded from recents", func(t *testing.T) {
		dir := t.TempDir()
		os.WriteFile(filepath.Join(dir, "recents.json"), []byte(`[{"path":"/repos/old","name":"old","lastOpened":1}]`), 0o644)
		os.WriteFile(filepath.Join(dir, "trusted.json"), []byte("{ not json"), 0o644)
		store := NewSettingsStore(dir)
		if ok, _ := store.IsTrustedRepo([]string{rootedPath("/repos/old")}); ok {
			t.Error("old trusted")
		}
		store.TrustRepo(rootedPath("/repos/new"))
		store.TrustRepo("relative/ignored")
		if ok, _ := store.IsTrustedRepo([]string{rootedPath("/x"), rootedPath("/repos/new")}); !ok {
			t.Error("new not trusted")
		}
		store.Flush()
		reloaded := NewSettingsStore(dir)
		if ok, _ := reloaded.IsTrustedRepo([]string{rootedPath("/repos/new")}); !ok {
			t.Error("not persisted")
		}
		if ok, _ := reloaded.IsTrustedRepo([]string{rootedPath("/repos/old"), "relative/ignored"}); ok {
			t.Error("trusts what it should not")
		}
	})
}

func strconvItoa(n int) string {
	if n == 0 {
		return "0"
	}
	s := ""
	for ; n > 0; n /= 10 {
		s = string(rune('0'+n%10)) + s
	}
	return s
}

func TestWatcherClassification(t *testing.T) {
	t.Run("maps git-dir paths to scopes", func(t *testing.T) {
		for p, want := range map[string]shared.RepoChangeScope{
			"HEAD": "refs", "ORIG_HEAD": "refs", "refs/heads/feature/x": "refs", "refs/heads/main.lock": "", "packed-refs": "refs", "MERGE_HEAD": "refs",
			"CHERRY_PICK_HEAD": "refs", "REVERT_HEAD": "refs", "rebase-merge/done": "refs", "rebase-apply/next": "refs", "logs/refs/stash": "refs",
			"index": "index", "index.lock": "", "objects/ab/cdef": "", "logs/HEAD": "", "logs/refs/heads/main": "", "COMMIT_EDITMSG": "", "FETCH_HEAD": "",
			`refs\heads\win`: "refs", "reftable/tables.list": "refs", "adar-interactive-rebase": "",
		} {
			if got, ok := ClassifyGitDirPath(p); got != want || ok != (want != "") {
				t.Errorf("%s: %q, %v", p, got, ok)
			}
		}
	})

	t.Run("maps worktree paths, excluding .git and node_modules", func(t *testing.T) {
		for p, want := range map[string]shared.RepoChangeScope{
			"src/app.ts": "worktree", ".git/index": "", ".git": "", "node_modules/x/index.js": "", "packages/a/node_modules/y.js": "", ".gitignore": "worktree",
		} {
			if got, ok := ClassifyWorktreePath(p); got != want || ok != (want != "") {
				t.Errorf("%s: %q, %v", p, got, ok)
			}
		}
	})

	t.Run("stat-polls git files when fs.watch is silent and marks the repo degraded", func(t *testing.T) {
		dir := t.TempDir()
		gitDir := filepath.Join(dir, ".git")
		os.MkdirAll(filepath.Join(gitDir, "refs", "heads"), 0o755)
		os.WriteFile(filepath.Join(gitDir, "HEAD"), []byte("ref: refs/heads/main\n"), 0o644)
		events := &evlog{}
		w := NewWatcherManager(events.add, WatcherOptions{Poll: 50 * time.Millisecond, Grace: 120 * time.Millisecond, Debounce: 20 * time.Millisecond, MaxWait: 200 * time.Millisecond})
		w.Start(WatchTarget{RepoPath: dir, GitDir: gitDir})
		w.Start(WatchTarget{RepoPath: dir, GitDir: gitDir}) // idempotent
		defer w.StopAll()
		if h := w.HealthOf(dir); h != "unknown" {
			t.Errorf("health %s", h)
		}
		time.Sleep(150 * time.Millisecond)
		os.WriteFile(filepath.Join(gitDir, "refs", "heads", "main"), []byte("abc\n"), 0o644)
		os.WriteFile(filepath.Join(gitDir, "index"), []byte("idx"), 0o644)
		if !until(func() bool { s := events.scopes(); return s["refs"] && s["index"] }, 4*time.Second) {
			t.Fatalf("scopes %v", events.scopes())
		}
		if h := w.HealthOf(dir); h != "degraded" {
			t.Errorf("health %s", h)
		}
		// Degraded: further changes are emitted by the poller without the grace delay.
		n := events.len()
		t0 := time.Now()
		os.WriteFile(filepath.Join(gitDir, "HEAD"), []byte("ref: refs/heads/other\n"), 0o644)
		if !until(func() bool { return events.len() > n }, 4*time.Second) || time.Since(t0) > time.Second {
			t.Error("not reported quickly")
		}
		w.StopAll()
		if w.IsWatching(dir) {
			t.Error("still watching")
		}
	})

	t.Run("polls nested loose refs (git branch -f feature/x) when fs.watch is silent", func(t *testing.T) {
		repo := t.TempDir()
		run := func(args ...string) {
			cmd := exec.Command("git", args...)
			cmd.Dir = repo
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("git %v: %v %s", args, err, out)
			}
		}
		commit := []string{"-c", "user.name=T", "-c", "user.email=t@e", "-c", "commit.gpgsign=false", "commit", "-q", "--allow-empty"}
		run("init", "-q", "-b", "main")
		run(append(commit, "-m", "one")...)
		run(append(commit, "-m", "two")...)
		run("branch", "feature/deep/x", "HEAD~1")
		run("update-ref", "refs/remotes/origin/team/topic", "HEAD~1")
		events := &evlog{}
		w := NewWatcherManager(events.add, WatcherOptions{Poll: 50 * time.Millisecond, Grace: 100 * time.Millisecond, Debounce: 20 * time.Millisecond, MaxWait: 200 * time.Millisecond})
		w.Start(WatchTarget{RepoPath: repo, GitDir: filepath.Join(repo, ".git")})
		defer w.StopAll()
		time.Sleep(150 * time.Millisecond)
		if events.len() != 0 {
			t.Errorf("events before anything %d", events.len())
		}
		run("branch", "-f", "feature/deep/x", "HEAD")
		if !until(func() bool { return events.scopes()["refs"] }, 4*time.Second) || w.HealthOf(repo) != "degraded" {
			t.Fatal("no refs change")
		}
		// Degraded: a nested remote-tracking ref moving is reported as well.
		time.Sleep(150 * time.Millisecond)
		events.reset()
		run("update-ref", "refs/remotes/origin/team/topic", "HEAD")
		if !until(func() bool { return events.scopes()["refs"] }, 4*time.Second) {
			t.Error("no remote ref change")
		}
	})

	t.Run("computes the loose-ref signature over nested directories, with a cap", func(t *testing.T) {
		refs := filepath.Join(t.TempDir(), "refs")
		os.MkdirAll(filepath.Join(refs, "heads", "feature", "deep"), 0o755)
		os.MkdirAll(filepath.Join(refs, "tags"), 0o755)
		s0 := LooseRefsSignature(refs, 0)
		var dirs []string
		for _, l := range strings.Split(s0, "\n") {
			dirs = append(dirs, strings.Split(l, ":")[0])
		}
		if !slices.Equal(dirs, []string{"", "heads", "tags", filepath.Join("heads", "feature"), filepath.Join("heads", "feature", "deep")}) {
			t.Errorf("dirs %q", dirs)
		}
		if LooseRefsSignature(refs, 0) != s0 {
			t.Error("not stable")
		}
		// A ref rewritten deep down (lock file + rename) changes it.
		time.Sleep(5 * time.Millisecond)
		lock := filepath.Join(refs, "heads", "feature", "deep", "x.lock")
		os.WriteFile(lock, []byte("abc\n"), 0o644)
		os.Rename(lock, filepath.Join(refs, "heads", "feature", "deep", "x"))
		if LooseRefsSignature(refs, 0) == s0 {
			t.Error("unchanged")
		}
		if n := len(strings.Split(LooseRefsSignature(refs, 2), "\n")); n != 2 {
			t.Errorf("capped %d", n)
		}
		if got := LooseRefsSignature(filepath.Join(refs, "missing"), 0); got != ":missing" {
			t.Errorf("missing %q", got)
		}
	})

	t.Run("detects worktree edits through the status signature until fs.watch proves itself", func(t *testing.T) {
		dir := t.TempDir()
		var mu sync.Mutex
		sig, calls := "a", 0
		events := &evlog{}
		w := NewWatcherManager(events.add, WatcherOptions{Debounce: 10 * time.Millisecond, SignatureEvery: 60 * time.Millisecond,
			WorktreeSignature: func(string) (string, bool) { mu.Lock(); defer mu.Unlock(); calls++; return sig, true }})
		w.Start(WatchTarget{RepoPath: dir, GitDir: filepath.Join(dir, ".git")})
		defer w.StopAll()
		if !until(func() bool { mu.Lock(); defer mu.Unlock(); return calls >= 1 }, time.Second) {
			t.Fatal("no first signature")
		}
		mu.Lock()
		sig = "b"
		mu.Unlock()
		if !until(func() bool { return events.scopes()["worktree"] }, time.Second) {
			t.Fatal("no worktree change")
		}
		if s := events.scopes(); len(s) != 1 {
			t.Errorf("scopes %v", s)
		}
		w.NotifyFsEvent(dir, "", "")
		if h := w.HealthOf(dir); h != "healthy" {
			t.Errorf("health %s", h)
		}
		mu.Lock()
		before := calls
		mu.Unlock()
		time.Sleep(300 * time.Millisecond)
		mu.Lock()
		after := calls
		mu.Unlock()
		if after != before {
			t.Errorf("still polled: %d → %d", before, after)
		}
	})

	t.Run("debounces fs events into one batch and drops batches of ignored paths only", func(t *testing.T) {
		dir := t.TempDir()
		events := &evlog{}
		var mu sync.Mutex
		var asked [][]string
		w := NewWatcherManager(events.add, WatcherOptions{Debounce: 60 * time.Millisecond, MaxWait: 400 * time.Millisecond,
			IgnoredPaths: func(_ string, paths []string) map[string]bool {
				mu.Lock()
				asked = append(asked, slices.Clone(paths))
				mu.Unlock()
				out := map[string]bool{}
				for _, p := range paths {
					if strings.HasPrefix(p, "out/") {
						out[p] = true
					}
				}
				return out
			}})
		w.Start(WatchTarget{RepoPath: dir, GitDir: filepath.Join(dir, ".git")})
		defer w.StopAll()
		w.NotifyFsEvent(dir, "worktree", "out/main.js")
		w.NotifyFsEvent(dir, "worktree", "out/chunk.js")
		time.Sleep(150 * time.Millisecond)
		mu.Lock()
		if events.len() != 0 || len(asked) != 1 || !slices.Equal(asked[0], []string{"out/main.js", "out/chunk.js"}) {
			t.Errorf("events %d, asked %q", events.len(), asked)
		}
		mu.Unlock()

		w.NotifyFsEvent(dir, "worktree", "out/main.js")
		w.NotifyFsEvent(dir, "worktree", "src/app.ts")
		w.NotifyFsEvent(dir, "refs", "")
		w.NotifyFsEvent(dir, "index", "")
		time.Sleep(150 * time.Millisecond)
		if s := events.scopes(); events.len() != 1 || !s["worktree"] || !s["refs"] || !s["index"] {
			t.Errorf("batch %d %v", events.len(), s)
		}
		// With no quiet period the first batch must be emitted at MaxWait.
		events.reset()
		start := time.Now()
		for time.Since(start) < 600*time.Millisecond {
			w.NotifyFsEvent(dir, "worktree", "src/app.ts")
			time.Sleep(20 * time.Millisecond)
		}
		if n := events.len(); n < 1 {
			t.Errorf("no batch at MaxWait")
		}
		n := events.len()
		w.Stop(dir)
		w.NotifyFsEvent(dir, "index", "")
		time.Sleep(500 * time.Millisecond)
		if events.len() > n+1 {
			t.Errorf("events after Stop: %d", events.len()-n)
		}
	})
}

func TestPrivateTempDir(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX owners and permission bits: on Windows the per-user TEMP folder stands in")
	}
	t.Run("creates an owner-only directory and tightens loose permissions", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "adar-x")
		if err := EnsurePrivateDir(dir); err != nil {
			t.Fatal(err)
		}
		if fi, _ := os.Stat(dir); fi == nil || fi.Mode().Perm() != 0o700 {
			t.Errorf("mode %v", fi)
		}
		os.Chmod(dir, 0o777)
		EnsurePrivateDir(dir)
		if fi, _ := os.Stat(dir); fi == nil || fi.Mode().Perm() != 0o700 {
			t.Errorf("mode %v", fi)
		}
	})

	t.Run("refuses a symlink planted in its place", func(t *testing.T) {
		base := t.TempDir()
		os.Mkdir(filepath.Join(base, "elsewhere"), 0o755)
		os.Symlink(filepath.Join(base, "elsewhere"), filepath.Join(base, "adar-y"))
		if err := EnsurePrivateDir(filepath.Join(base, "adar-y")); err == nil || !strings.Contains(err.Error(), "Unsafe temporary directory") {
			t.Errorf("got %v", err)
		}
	})
}

// rootedPath is a made-up absolute path on this system: Windows' start with a drive.
func rootedPath(path string) string {
	if runtime.GOOS == "windows" {
		return "C:" + path
	}
	return path
}

// rooted is JSON whose absolute paths are this system's.
func rooted(text string) string { return strings.ReplaceAll(text, `"/`, `"`+rootedPath("/")) }
