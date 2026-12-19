package terminal

// Terminals: how one is started on each system, the environment it gets, the hooks an agent is given, and a real
// shell followed from start to end (output, resize, what it says about itself, closing).

import (
	"encoding/json"
	"fmt"
	"io"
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

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// eventually waits until ok holds, as vitest's waitFor does, and fails the test after timeout.
func eventually(t *testing.T, timeout time.Duration, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// sameJSON compares two values as the UI would read them.
func sameJSON(t *testing.T, got, want any) {
	t.Helper()
	g, _ := json.Marshal(got)
	w, _ := json.Marshal(want)
	if string(g) != string(w) {
		t.Errorf("got %s, want %s", g, w)
	}
}

func stateOf(i shared.TerminalInfo) string {
	if i.State == nil {
		return ""
	}
	return string(*i.State)
}

func reminderIDs(i shared.TerminalInfo) []string {
	ids := []string{}
	for _, r := range i.Reminders {
		ids = append(ids, r.ID)
	}
	return ids
}

// arg is the i-th argument, "" when there are fewer.
func arg(args []string, i int) string {
	if i < len(args) {
		return args[i]
	}
	return ""
}

// firstHook is the first command of a hook event, failing the test when there is none.
func firstHook(t *testing.T, hooks map[string][]HookGroup, event string) (HookGroup, Hook) {
	t.Helper()
	groups := hooks[event]
	if len(groups) == 0 || len(groups[0].Hooks) == 0 {
		t.Fatalf("no %s hook", event)
	}
	return groups[0], groups[0].Hooks[0]
}

func TestStartingATerminal(t *testing.T) {
	t.Run("runs the login shell, alone or after a launcher’s program", func(t *testing.T) {
		got := PlanSpawn("/p/landing", "", map[string]string{"SHELL": "/bin/zsh"}, "darwin", false)
		if want := (SpawnPlan{File: "/bin/zsh", Args: []string{"-l", "-i"}, Dir: "/p/landing", Shell: "zsh"}); !reflect.DeepEqual(got, want) {
			t.Errorf("got %+v, want %+v", got, want)
		}
		plan := PlanSpawn("/p/landing", "claude --resume", map[string]string{"SHELL": "/opt/it's/fish"}, "linux", false)
		if got := plan.Args[:min(3, len(plan.Args))]; !slices.Equal(got, []string{"-l", "-i", "-c"}) {
			t.Errorf("args %q", got)
		}
		// The program, then word that it ended, then the shell again.
		if got, want := arg(plan.Args, 3), `claude --resume; printf '\033]7717;adar;idle\007'; exec '/opt/it'\''s/fish' -l -i`; got != want {
			t.Errorf("line %q, want %q", got, want)
		}
		if got := PlanSpawn("/p", "", map[string]string{}, "linux", false).File; got != "/bin/bash" {
			t.Errorf("shell %q", got)
		}
		// With Adar's start-up files in use, the shell that takes over reads them too.
		integrated := PlanSpawn("/p", "claude", map[string]string{"SHELL": "/bin/zsh"}, "darwin", true)
		if got, want := arg(integrated.Args, 3), `claude; printf '\033]7717;adar;idle\007'; ZDOTDIR="$ADAR_ZDOTDIR" exec '/bin/zsh' -l -i`; got != want {
			t.Errorf("line %q, want %q", got, want)
		}
	})

	t.Run("opens PowerShell on Windows, and the distribution’s shell for a folder inside WSL", func(t *testing.T) {
		plan := PlanSpawn(`C:\code\landing`, "claude", map[string]string{}, "windows", false)
		if plan.File != "powershell.exe" || plan.Dir != `C:\code\landing` || plan.Type != "claude" {
			t.Errorf("plan %+v", plan)
		}
		wsl := PlanSpawn(`\\wsl.localhost\Ubuntu\home\ana\landing`, "", map[string]string{"SystemRoot": `C:\Windows`}, "windows", false)
		if want := []string{"-d", "Ubuntu", "--cd", "/home/ana/landing"}; !slices.Equal(wsl.Args, want) {
			t.Errorf("args %q, want %q", wsl.Args, want)
		}
		if !strings.Contains(strings.ToLower(wsl.File), "wsl.exe") {
			t.Errorf("file %q", wsl.File)
		}
	})

	t.Run("gives the shell a terminal’s environment, without Adar’s own variables", func(t *testing.T) {
		env := TerminalEnv(
			map[string]string{"PATH": "/usr/bin", "HOME": "/Users/ana", "ELECTRON_RUN_AS_NODE": "1", "ADAR_USER_DATA": "/tmp/x", "npm_config_cache": "/c", "NODE_ENV": "production"},
			map[string]string{"ADAR_TERMINAL": "t1"},
			"0.25.0",
			"es-ES",
		)
		want := map[string]string{"PATH": "/usr/bin", "HOME": "/Users/ana", "TERM": "xterm-256color", "COLORTERM": "truecolor", "TERM_PROGRAM": "Adar", "TERM_PROGRAM_VERSION": "0.25.0", "ADAR_TERMINAL": "t1"}
		for k, v := range want {
			if env[k] != v {
				t.Errorf("%s = %q, want %q", k, env[k], v)
			}
		}
		dropped := regexp.MustCompile(`^(ELECTRON_|npm_|NODE_ENV|ADAR_USER)`)
		for k := range env {
			if dropped.MatchString(k) {
				t.Errorf("%s was passed on", k)
			}
		}
		if runtime.GOOS != "windows" && env["LANG"] != "es_ES.UTF-8" {
			t.Errorf("LANG = %q", env["LANG"])
		}
		if got := TerminalEnv(map[string]string{"LANG": "eu_ES.UTF-8"}, nil, "1", "en-US")["LANG"]; got != "eu_ES.UTF-8" {
			t.Errorf("LANG = %q", got)
		}
		if got := DefaultLang("en"); got != "en_US.UTF-8" {
			t.Errorf("DefaultLang = %q", got)
		}
	})

	t.Run("starts the agents it knows so that they report their state", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("no agent state on Windows")
		}
		for _, c := range []struct {
			command string
			on      bool
			want    string
		}{
			{"claude", true, `claude --settings "$ADAR_CLAUDE_SETTINGS"`},
			{"claude --settings mine.json", true, "claude --settings mine.json"},
			{"codex --full-auto", true, "codex --full-auto -c tui.notifications=true"},
			{"aider", true, "aider"},
			{"claude", false, "claude"},
		} {
			if got := WithAgentState(c.command, c.on); got != c.want {
				t.Errorf("WithAgentState(%q, %v) = %q, want %q", c.command, c.on, got, c.want)
			}
		}
	})

	t.Run("writes hooks that tell Adar through its signals file and stay silent elsewhere", func(t *testing.T) {
		hooks := ClaudeHooks().Hooks
		names := make([]string, 0, len(hooks))
		for k := range hooks {
			names = append(names, k)
		}
		slices.Sort(names)
		want := []string{"Notification", "PermissionRequest", "PostToolUse", "PostToolUseFailure", "PreToolUse", "SessionEnd", "SessionStart", "Stop", "StopFailure", "UserPromptSubmit"}
		if !slices.Equal(names, want) {
			t.Fatalf("hooks %q, want %q", names, want)
		}
		// A hook has no terminal to print to: it appends a line, with the terminal it is about.
		_, failure := firstHook(t, hooks, "StopFailure")
		if want := (Hook{Type: "command", Command: `[ -n "$ADAR_SIGNALS" ] && printf '%s finished\n' "$ADAR_TERMINAL" >> "$ADAR_SIGNALS"; true`}); failure != want {
			t.Errorf("StopFailure %+v, want %+v", failure, want)
		}
		// The end of a turn also says what the session has set for later.
		_, stop := firstHook(t, hooks, "Stop")
		for _, part := range []string{`printf '%s finished\n' "$ADAR_TERMINAL" >> "$ADAR_SIGNALS"`, `"session_crons"`} {
			if !strings.Contains(stop.Command, part) {
				t.Errorf("Stop lacks %q", part)
			}
		}
		if g, _ := firstHook(t, hooks, "PreToolUse"); g.Matcher != "AskUserQuestion|ExitPlanMode" {
			t.Errorf("PreToolUse matcher %q", g.Matcher)
		}
		if g, _ := firstHook(t, hooks, "Notification"); g.Matcher != "permission_prompt|elicitation_dialog" {
			t.Errorf("Notification matcher %q", g.Matcher)
		}
		if _, h := firstHook(t, hooks, "PermissionRequest"); !strings.Contains(h.Command, "Permission to use ") {
			t.Errorf("PermissionRequest %q", h.Command)
		}
		for event, groups := range hooks {
			for _, g := range groups {
				for _, h := range g.Hooks {
					if !strings.Contains(h.Command, `"$ADAR_SIGNALS"`) {
						t.Errorf("%s hook writes elsewhere: %q", event, h.Command)
					}
				}
			}
		}
	})

	t.Run("reads a line of the signals file, and nothing that is not one", func(t *testing.T) {
		agent := func(what shared.TerminalSignalWhat, message string) shared.TerminalSignal {
			return shared.TerminalSignal{Kind: shared.TerminalSignalKindAgent, What: what, Message: message}
		}
		reminders := func(list ...shared.ReminderSeen) shared.TerminalSignal {
			return shared.TerminalSignal{Kind: shared.TerminalSignalKindReminders, Reminders: append([]shared.ReminderSeen{}, list...)}
		}
		for _, c := range []struct {
			line string
			want shared.TerminalSignal
		}{
			{"t3-abc working", agent(shared.TerminalSignalWhatWorking, "")},
			{"t3-abc asks Permission to use Bash", agent(shared.TerminalSignalWhatAsks, "Permission to use Bash")},
			{"t3-abc notify  two\twords\x1b[31m ", agent(shared.TerminalSignalWhatNotify, "two words [31m")},
			// What the agent has set for later: a list.
			{`t3-abc reminders [{"id":"a1","schedule":"0 9 * * *","recurring":true,"prompt":""}]}`, reminders(shared.ReminderSeen{ID: "a1", Schedule: "0 9 * * *", Recurring: true})},
			{"t3-abc reminders []}", reminders()},
		} {
			id, sig, ok := ParseSignalLine(c.line)
			if !ok || id != "t3-abc" {
				t.Errorf("ParseSignalLine(%q) = %q, %v", c.line, id, ok)
				continue
			}
			if sig.Kind != c.want.Kind || len(sig.Reminders) != len(c.want.Reminders) {
				t.Errorf("ParseSignalLine(%q) = %+v, want %+v", c.line, sig, c.want)
			}
			sameJSON(t, sig, c.want)
		}
		// Nothing that is not a line about a terminal, and no line at all for reminders that are not a list.
		for _, line := range []string{"t3-abc dance", "working", "", "t3-abc reminders", "t3-abc reminders nonsense"} {
			if id, sig, ok := ParseSignalLine(line); ok {
				t.Errorf("ParseSignalLine(%q) = %q, %+v", line, id, sig)
			}
		}
	})

	t.Run("says at the end of a turn what the session has set for later, and nothing of what was said", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("hooks run in a POSIX shell")
		}
		signals := filepath.Join(t.TempDir(), "signals")
		_, stop := firstHook(t, ClaudeHooks().Hooks, "Stop")
		path := os.Getenv("PATH")
		if path == "" {
			path = "/usr/bin:/bin"
		}
		// Run the hook as Claude Code does: its input on stdin, Adar's variables in the environment.
		run := func(input []byte, env ...string) (string, bool) {
			t.Helper()
			os.Remove(signals)
			cmd := exec.Command("/bin/sh", "-c", stop.Command)
			cmd.Stdin = strings.NewReader(string(input))
			cmd.Env = append([]string{"PATH=" + path}, env...)
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("hook failed: %v: %s", err, out)
			}
			said, err := os.ReadFile(signals)
			return string(said), err == nil
		}
		ours := []string{"ADAR_SIGNALS=" + signals, "ADAR_TERMINAL=t1-x"}
		type cron struct {
			ID        string `json:"id"`
			Schedule  string `json:"schedule"`
			Recurring bool   `json:"recurring"`
			Prompt    string `json:"prompt"`
		}
		// What Claude Code hands its Stop hook: the last message first, the session's reminders last.
		type stopInput struct {
			SessionID            string  `json:"session_id"`
			TranscriptPath       string  `json:"transcript_path"`
			Cwd                  string  `json:"cwd"`
			PermissionMode       string  `json:"permission_mode"`
			HookEventName        string  `json:"hook_event_name"`
			StopHookActive       bool    `json:"stop_hook_active"`
			LastAssistantMessage string  `json:"last_assistant_message"`
			BackgroundTasks      []any   `json:"background_tasks"`
			SessionCrons         *[]cron `json:"session_crons,omitempty"`
		}
		crons := []cron{
			{ID: "a1b2c3d4", Schedule: "33 18 30 11 *", Recurring: false, Prompt: "Reply \"PONG\" \\ and [nothing] else }]\nline two — ñ 日本"},
			{ID: "e5f6a7b8", Schedule: "7 9 * * *", Recurring: true, Prompt: `Look at the "session_crons":[ of the build`},
		}
		input := stopInput{
			SessionID:            "s1",
			TranscriptPath:       "/t.jsonl",
			Cwd:                  "/p/landing",
			PermissionMode:       "default",
			HookEventName:        "Stop",
			LastAssistantMessage: "A secret of mine. I set \"session_crons\":[{\"id\":\"fake\",\"schedule\":\"1 1 1 1 *\"}] with \"prompt\":\"nothing\"\nand more ]}",
			BackgroundTasks:      []any{},
			SessionCrons:         &crons,
		}
		with := func(list *[]cron) stopInput {
			in := input
			in.SessionCrons = list
			return in
		}
		compact := func(v any) []byte {
			b, _ := json.Marshal(v)
			return b
		}
		said, _ := run(compact(input), ours...)
		if want := `t1-x reminders [{"id":"a1b2c3d4","schedule":"33 18 30 11 *","recurring":false,"prompt":""},{"id":"e5f6a7b8","schedule":"7 9 * * *","recurring":true,"prompt":""}]}` + "\nt1-x finished\n"; said != want {
			t.Errorf("said %q, want %q", said, want)
		}
		expected := []shared.ReminderSeen{{ID: "a1b2c3d4", Schedule: "33 18 30 11 *"}, {ID: "e5f6a7b8", Schedule: "7 9 * * *", Recurring: true}}
		readBack := func(said string) []shared.ReminderSeen {
			_, sig, _ := ParseSignalLine(strings.Split(said, "\n")[0])
			return sig.Reminders
		}
		if got := readBack(said); !reflect.DeepEqual(got, expected) {
			t.Errorf("read back %+v", got)
		}
		// The same input written over several lines.
		pretty, _ := json.MarshalIndent(input, "", "  ")
		said, _ = run(pretty, ours...)
		if n := len(strings.Split(said, "\n")); n != 3 {
			t.Errorf("%d lines: %q", n, said)
		}
		if regexp.MustCompile(`PONG|secret|build`).MatchString(said) {
			t.Errorf("passed on what was said: %q", said)
		}
		if got := readBack(said); !reflect.DeepEqual(got, expected) {
			t.Errorf("read back %+v", got)
		}
		// Nothing set: an empty list, which takes the earlier ones away.
		if said, _ := run(compact(with(&[]cron{})), ours...); said != "t1-x reminders []}\nt1-x finished\n" {
			t.Errorf("said %q", said)
		}
		// A Claude Code that hands over no list: only the end of the turn.
		if said, _ := run(compact(with(nil)), ours...); said != "t1-x finished\n" {
			t.Errorf("said %q", said)
		}
		// As many as a session holds, each with all it may ask: every one arrives.
		many := make([]cron, 50)
		for i := range many {
			many[i] = cron{ID: fmt.Sprintf("id%06d", i), Schedule: fmt.Sprintf("%d 9 * * 1-5", i), Recurring: true, Prompt: `"` + strings.Repeat("x", 990) + `"`}
		}
		said, _ = run(compact(with(&many)), ours...)
		got := readBack(said)
		if len(got) != len(many) {
			t.Fatalf("%d reminders arrived", len(got))
		}
		for i, r := range got {
			if r != (shared.ReminderSeen{ID: many[i].ID, Schedule: many[i].Schedule, Recurring: true}) {
				t.Errorf("reminder %d: %+v", i, r)
			}
		}
		// Outside Adar's terminals it writes nothing.
		if said, ok := run(compact(input)); ok {
			t.Errorf("wrote %q", said)
		}
	})

	t.Run("keeps an agent session Adar was started from out of the agents run in its terminals", func(t *testing.T) {
		inside := map[string]string{"PATH": "/usr/bin", "CLAUDECODE": "1", "CLAUDE_CODE_SIMPLE": "1", "CLAUDE_CODE_SESSION_ID": "s", "ANTHROPIC_BASE_URL": "http://127.0.0.1:1", "ANTHROPIC_API_KEY": "mine"}
		var kept []string
		for k := range TerminalEnv(inside, nil, "1", "en-US") {
			if strings.Contains(k, "CLAUDE") || strings.Contains(k, "ANTHROPIC") {
				kept = append(kept, k)
			}
		}
		if !slices.Equal(kept, []string{"ANTHROPIC_API_KEY"}) {
			t.Errorf("kept %q", kept)
		}
		// Variables of the user's own, with no session around them, are theirs to pass on.
		own := TerminalEnv(map[string]string{"PATH": "/usr/bin", "CLAUDE_CODE_USE_BEDROCK": "1", "ANTHROPIC_BASE_URL": "https://proxy.example"}, nil, "1", "en-US")
		if own["CLAUDE_CODE_USE_BEDROCK"] != "1" || own["ANTHROPIC_BASE_URL"] != "https://proxy.example" {
			t.Errorf("env %v", own)
		}
	})
}

// recorder keeps the events a manager sends.
type recorder struct {
	mu     sync.Mutex
	events []shared.AdarEvent
}

func (r *recorder) emit(e shared.AdarEvent) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = append(r.events, e)
}

// output is what was sent on of a terminal's output.
func (r *recorder) output(id string) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	var b strings.Builder
	for _, e := range r.events {
		if e.Type == shared.EventTerminalData && e.ID == id {
			b.WriteString(e.Data)
		}
	}
	return b.String()
}

// infos are what was said of a terminal, in order.
func (r *recorder) infos(id string) []shared.TerminalInfo {
	r.mu.Lock()
	defer r.mu.Unlock()
	var infos []shared.TerminalInfo
	for _, e := range r.events {
		if e.Type == shared.EventTerminalInfo && e.Info != nil && e.Info.ID == id {
			infos = append(infos, *e.Info)
		}
	}
	return infos
}

// last is the last thing said of a terminal (the zero info when nothing was).
func (r *recorder) last(id string) shared.TerminalInfo {
	infos := r.infos(id)
	if len(infos) == 0 {
		return shared.TerminalInfo{}
	}
	return infos[len(infos)-1]
}

func (r *recorder) exited(id string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.ContainsFunc(r.events, func(e shared.AdarEvent) bool { return e.Type == shared.EventTerminalExit && e.ID == id })
}

// tempDir is a temporary folder by its real path, taken away at the end even when a shell still writes in it.
func tempDir(t *testing.T, pattern string) string {
	t.Helper()
	dir, err := os.MkdirTemp("", pattern)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		// A temporary folder left behind is not a failed test.
		_ = os.RemoveAll(dir)
	})
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	return real
}

func terminalSettings(launchers []shared.TerminalLauncher, integration bool) func() shared.AppSettings {
	return func() shared.AppSettings {
		return shared.AppSettings{TerminalLaunchers: launchers, TerminalAgentState: true, TerminalShellIntegration: integration, TerminalCompleteAnyCase: integration}
	}
}

// startManager makes a manager whose terminals run shell, in a folder of their own.
func startManager(t *testing.T, launchers []shared.TerminalLauncher, shell string) (*Manager, string, *recorder) {
	t.Helper()
	// A plain shell: the developer's own start-up files would make the output theirs.
	t.Setenv("SHELL", shell)
	dir := tempDir(t, "adar-term-")
	rec := &recorder{}
	m := NewManager(Deps{
		Emit:        rec.emit,
		Settings:    terminalSettings(launchers, true),
		UserDataDir: dir,
		AppVersion:  "0.0.0-test",
		FlushDelay:  time.Millisecond,
		TypingBell:  150 * time.Millisecond,
	})
	t.Cleanup(func() {
		// A shell on its way out still writes its history and its completion cache: wait until each one is gone
		// before taking its folders away.
		var ids []string
		for _, info := range m.List() {
			ids = append(ids, info.ID)
			m.Close(info.ID)
		}
		deadline := time.Now().Add(10 * time.Second)
		for time.Now().Before(deadline) && slices.ContainsFunc(ids, func(id string) bool { return !rec.exited(id) }) {
			time.Sleep(20 * time.Millisecond)
		}
		m.Shutdown()
	})
	return m, dir, rec
}

func mustOpen(t *testing.T, m *Manager, o shared.TerminalOpen) shared.TerminalInfo {
	t.Helper()
	info, err := m.Open(o)
	if err != nil {
		t.Fatal(err)
	}
	if info.ID == "" {
		t.Fatalf("opened %+v", info)
	}
	return info
}

func mustWrite(t *testing.T, m *Manager, id, data string) {
	t.Helper()
	if err := m.Write(id, data); err != nil {
		t.Fatal(err)
	}
}

func replay(m *Manager, id string) string {
	a, err := m.Attach(id)
	if err != nil {
		return ""
	}
	return a.Replay
}

func TestTerminalManager(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX shells")
	}
	const wait = 8 * time.Second

	t.Run("runs a shell in the folder, sends its output on and follows what it says about itself", func(t *testing.T) {
		m, dir, rec := startManager(t, shared.DefaultTerminalLaunchers, "/bin/sh")
		info := mustOpen(t, m, shared.TerminalOpen{Owner: dir, Cwd: dir, Cols: 90, Rows: 30})
		if info.Owner != dir || info.Cwd != dir || info.Launcher != "shell" || info.Name != "" || info.State != nil || info.Busy {
			t.Fatalf("opened %+v", info)
		}
		id := info.ID

		// Nothing is sent until a UI draws it; what was printed meanwhile comes with attach.
		mustWrite(t, m, id, "echo before-$((40+2))\r")
		eventually(t, wait, "before-42", func() bool { return strings.Contains(replay(m, id), "before-42") })
		mustWrite(t, m, id, "pwd; echo size-$(stty size | tr \" \" x)\r")
		eventually(t, wait, "size-30x90", func() bool { return strings.Contains(rec.output(id), "size-30x90") })
		if !strings.Contains(rec.output(id), dir) {
			t.Errorf("pwd is not %s", dir)
		}

		if err := m.Resize(id, 120, 40); err != nil {
			t.Fatal(err)
		}
		mustWrite(t, m, id, "echo now-$(stty size | tr \" \" x)\r")
		eventually(t, wait, "now-40x120", func() bool { return strings.Contains(rec.output(id), "now-40x120") })

		// The environment says it is one of Adar's terminals, and which.
		mustWrite(t, m, id, "echo \"$TERM_PROGRAM/$ADAR_TERMINAL\"\r")
		eventually(t, wait, "Adar/"+id, func() bool { return strings.Contains(rec.output(id), "Adar/"+id) })

		// What an agent's hooks print: working, then a question, an answer, and the end of the turn.
		mustWrite(t, m, id, "printf '\\033]7717;adar;working\\007'\r")
		eventually(t, wait, "working", func() bool { return stateOf(rec.last(id)) == "working" })
		mustWrite(t, m, id, "printf '\\033]7717;adar;notify;May I run the tests?\\007'\r")
		eventually(t, wait, "the question", func() bool {
			l := rec.last(id)
			return stateOf(l) == "needs-you" && l.Message == "May I run the tests?"
		})
		// That line's own Enter came before the question; the next one answers it.
		mustWrite(t, m, id, "\r")
		if got := stateOf(rec.last(id)); got != "working" {
			t.Errorf("answered: %q", got)
		}
		mustWrite(t, m, id, "printf '\\033]7717;adar;finished\\007'\r")
		eventually(t, wait, "finished", func() bool { return stateOf(rec.last(id)) == "finished" })
		m.Seen(id)
		if got := stateOf(rec.last(id)); got != "" {
			t.Errorf("seen: %q", got)
		}

		if got := m.List(); len(got) != 1 || got[0].ID != id {
			t.Errorf("list %+v", got)
		}
		m.Close(id)
		eventually(t, wait, "the exit", func() bool { return rec.exited(id) })
		if got := m.List(); len(got) != 0 {
			t.Errorf("list %+v", got)
		}
		if _, err := m.Attach(id); code(err) != shared.CodeNotFound || !strings.Contains(err.Error(), "no longer running") {
			t.Errorf("attach after close: %v", err)
		}
	})

	t.Run("runs a launcher’s program first and leaves the shell when it ends", func(t *testing.T) {
		m, dir, _ := startManager(t, []shared.TerminalLauncher{{ID: "hello", Name: "Hello", Command: "echo launched-$((6*7))"}}, "/bin/sh")
		info := mustOpen(t, m, shared.TerminalOpen{Owner: "group:g1", Cwd: dir, Cols: 80, Rows: 24, Launcher: "hello"})
		if info.Launcher != "hello" || info.Name != "Hello" || info.Owner != "group:g1" {
			t.Fatalf("opened %+v", info)
		}
		eventually(t, wait, "launched-42", func() bool { return strings.Contains(replay(m, info.ID), "launched-42") })
		// The shell took over: it still answers.
		mustWrite(t, m, info.ID, "echo still-$((1+1))\r")
		eventually(t, wait, "still-2", func() bool { return strings.Contains(replay(m, info.ID), "still-2") })
	})

	t.Run("follows what an agent’s hooks append to the signals file", func(t *testing.T) {
		m, dir, rec := startManager(t, shared.DefaultTerminalLaunchers, "/bin/sh")
		info := mustOpen(t, m, shared.TerminalOpen{Owner: dir, Cwd: dir, Cols: 80, Rows: 24})
		id := info.ID
		m.Attach(id)
		said := func(state, message string) {
			t.Helper()
			eventually(t, wait, fmt.Sprintf("%q %q", state, message), func() bool {
				m.ReadSignalsNow()
				l := rec.last(id)
				return stateOf(l) == state && l.Message == message
			})
		}
		// What a hook runs: the shell's environment says where to write and which terminal it is.
		mustWrite(t, m, id, `printf '%s working\n' "$ADAR_TERMINAL" >> "$ADAR_SIGNALS"`+"\r")
		said("working", "")
		// Typed by hand into a plain shell: the terminal is called after the agent while it speaks.
		if got := rec.last(id).Name; got != "Claude Code" {
			t.Errorf("name %q", got)
		}
		mustWrite(t, m, id, `printf '%s asks Permission to use Bash\n' "$ADAR_TERMINAL" >> "$ADAR_SIGNALS"`+"\r")
		said("needs-you", "Permission to use Bash")
		// Lines about a terminal that is not there, or that say nothing known, are passed over.
		mustWrite(t, m, id, `printf 't-nobody finished\nnonsense\n%s finished\n' "$ADAR_TERMINAL" >> "$ADAR_SIGNALS"`+"\r")
		said("finished", "")
		st, err := os.Stat(filepath.Join(dir, "terminal", "signals"))
		if err != nil {
			t.Fatal(err)
		}
		if st.Mode().Perm()&0o077 != 0 {
			t.Errorf("signals file mode %v", st.Mode())
		}
	})

	t.Run("takes a bell for a call for attention, unless it answers what was just typed", func(t *testing.T) {
		m, dir, rec := startManager(t, shared.DefaultTerminalLaunchers, "/bin/sh")
		id := mustOpen(t, m, shared.TerminalOpen{Owner: dir, Cwd: dir, Cols: 80, Rows: 24}).ID
		m.Attach(id)
		// The shell beeping at a key (nothing to complete) asks for nothing.
		mustWrite(t, m, id, "printf '\\a'; echo rang\r")
		eventually(t, wait, "rang", func() bool { return strings.Contains(replay(m, id), "rang") })
		if slices.ContainsFunc(rec.infos(id), func(i shared.TerminalInfo) bool { return stateOf(i) == "needs-you" }) {
			t.Error("the shell's own bell asked for the user")
		}
		// A program that rings later on its own does.
		mustWrite(t, m, id, "(sleep 0.5; printf '\\a') &\r")
		eventually(t, wait, "needs-you", func() bool { return stateOf(rec.last(id)) == "needs-you" })
		m.Seen(id)
		if got := stateOf(rec.last(id)); got != "" {
			t.Errorf("seen: %q", got)
		}
	})

	t.Run("adds to zsh without taking anything from the user’s own files", func(t *testing.T) {
		if _, err := os.Stat("/bin/zsh"); err != nil {
			t.Skip("no zsh")
		}
		const wait = 15 * time.Second
		// The "user": start-up files of their own in a folder of their choice, as $ZDOTDIR.
		home := tempDir(t, "adar-zsh-home-")
		os.WriteFile(filepath.Join(home, ".zshenv"), []byte("export FROM_ENV=theirs\n"), 0o644)
		os.WriteFile(filepath.Join(home, ".zshrc"), []byte("MARK=mine\nPS1='%% '\nunsetopt beep\n"), 0o644)
		t.Setenv("ZDOTDIR", home)
		m, dir, rec := startManager(t, shared.DefaultTerminalLaunchers, "/bin/zsh")
		if err := os.Mkdir(filepath.Join(dir, "Adar Web"), 0o755); err != nil {
			t.Fatal(err)
		}
		id := mustOpen(t, m, shared.TerminalOpen{Owner: dir, Cwd: dir, Cols: 100, Rows: 30}).ID
		m.Attach(id)

		// Their files ran, and $ZDOTDIR and the history are theirs again once the shell is up.
		mustWrite(t, m, id, "echo \"m=$MARK e=$FROM_ENV z=$ZDOTDIR h=${HISTFILE:-none}\"\r")
		want := "m=mine e=theirs z=" + home + " h="
		eventually(t, wait, want, func() bool { return strings.Contains(rec.output(id), want) })
		if strings.Contains(rec.output(id), filepath.Join(dir, "terminal", "zsh", ".zsh_history")) {
			t.Error("the history is Adar's")
		}

		// Agents typed by hand are started so that they report, unless the user has a function of that name.
		mustWrite(t, m, id, "whence -w claude codex\r")
		functions := regexp.MustCompile(`claude: function[\s\S]*codex: function`)
		eventually(t, wait, "the functions", func() bool { return functions.MatchString(rec.output(id)) })

		// "cd adar" + Tab finds "Adar Web", and the shell says where it went.
		// (zsh rewrites only what differs on the line, so the proof is where the shell ends up.)
		mustWrite(t, m, id, "cd adar\t")
		eventually(t, wait, "the completion", func() bool {
			parts := strings.Split(rec.output(id), "cd adar")
			return strings.Contains(parts[len(parts)-1], "Web")
		})
		mustWrite(t, m, id, "\r")
		eventually(t, wait, "the new folder", func() bool { return rec.last(id).Cwd == filepath.Join(dir, "Adar Web") })
	})

	t.Run("hears from zsh what it runs, and calls an agent typed by hand by its name", func(t *testing.T) {
		if _, err := os.Stat("/bin/zsh"); err != nil {
			t.Skip("no zsh")
		}
		const wait = 15 * time.Second
		home := tempDir(t, "adar-zsh-home-")
		// A program called claude that gives its terminal a title, as the agent does, and stays a moment.
		bin := filepath.Join(home, "bin")
		os.Mkdir(bin, 0o755)
		os.WriteFile(filepath.Join(bin, "claude"), []byte("#!/bin/sh\nprintf '\\033]0;✳ Fix the login form\\007'\nsleep 2\n"), 0o755)
		os.WriteFile(filepath.Join(home, ".zshrc"), []byte("PS1='%% '\nunsetopt beep\npath=("+bin+" $path)\n"), 0o644)
		t.Setenv("ZDOTDIR", home)
		m, dir, rec := startManager(t, []shared.TerminalLauncher{{ID: "hello", Name: "Hello", Command: "echo launched-$((6*7))"}}, "/bin/zsh")
		id := mustOpen(t, m, shared.TerminalOpen{Owner: dir, Cwd: dir, Cols: 100, Rows: 30}).ID
		m.Attach(id)
		is := func(id, command string, busy bool, process, name string) func() bool {
			return func() bool {
				l := rec.last(id)
				return l.Command == command && l.Busy == busy && (process == "" || l.Process == process) && l.Name == name
			}
		}

		// A command, without the variable set in front of it; then the prompt again.
		mustWrite(t, m, id, "TOKEN=secret sleep 2\r")
		eventually(t, wait, "sleep running", is(id, "sleep 2", true, "sleep", ""))
		eventually(t, wait, "the prompt", is(id, "", false, "zsh", ""))
		if slices.ContainsFunc(rec.infos(id), func(i shared.TerminalInfo) bool { return strings.Contains(i.Command, "secret") }) {
			t.Error("the variable was told")
		}

		// A line that starts with a space is not told, as it is kept out of the history.
		mustWrite(t, m, id, " sleep 0.3; echo spaced-$((1+1))\r")
		eventually(t, wait, "spaced-2", func() bool { return strings.Contains(rec.output(id), "spaced-2") })
		if slices.ContainsFunc(rec.infos(id), func(i shared.TerminalInfo) bool { return strings.Contains(i.Command, "spaced") }) {
			t.Error("the spaced line was told")
		}

		// An agent typed by hand goes by its name, with the title it gives the terminal; both end with it.
		mustWrite(t, m, id, "claude\r")
		eventually(t, wait, "the agent", func() bool {
			return slices.ContainsFunc(rec.infos(id), func(i shared.TerminalInfo) bool {
				return i.Name == "Claude Code" && i.Command == "claude" && i.Title == "✳ Fix the login form" && i.Busy
			})
		})
		eventually(t, wait, "the agent gone", func() bool {
			l := rec.last(id)
			return l.Name == "" && l.Command == "" && l.Title == "" && !l.Busy
		})

		// A launcher's name is its program's: what is typed into the shell that took over is called by what it is.
		launched := mustOpen(t, m, shared.TerminalOpen{Owner: dir, Cwd: dir, Cols: 100, Rows: 30, Launcher: "hello"})
		m.Attach(launched.ID)
		if launched.Name != "Hello" {
			t.Errorf("name %q", launched.Name)
		}
		eventually(t, wait, "launched-42", func() bool { return strings.Contains(rec.output(launched.ID), "launched-42") })
		mustWrite(t, m, launched.ID, "sleep 2\r")
		eventually(t, wait, "sleep running", is(launched.ID, "sleep 2", true, "", ""))
		eventually(t, wait, "the prompt", is(launched.ID, "", false, "", ""))
	})

	t.Run("refuses what it cannot start", func(t *testing.T) {
		m, dir, _ := startManager(t, shared.DefaultTerminalLaunchers, "/bin/sh")
		for _, c := range []struct {
			open shared.TerminalOpen
			want shared.AdarErrorCode
		}{
			{shared.TerminalOpen{Owner: dir, Cwd: "relative/path", Cols: 80, Rows: 24}, shared.CodeInvalidArgument},
			{shared.TerminalOpen{Owner: dir, Cwd: filepath.Join(dir, "missing"), Cols: 80, Rows: 24}, shared.CodeNotFound},
			{shared.TerminalOpen{Owner: dir, Cwd: dir, Cols: 80, Rows: 24, Launcher: "nope"}, shared.CodeInvalidArgument},
			{shared.TerminalOpen{Owner: "", Cwd: dir, Cols: 80, Rows: 24}, shared.CodeInvalidArgument},
		} {
			if _, err := m.Open(c.open); code(err) != c.want {
				t.Errorf("Open(%+v) = %v, want %s", c.open, err, c.want)
			}
		}
		if err := m.Write("t-none", "x"); err == nil || !strings.Contains(err.Error(), "no longer running") {
			t.Errorf("Write to none: %v", err)
		}
	})
}

// fakePTY is a terminal whose program in front and output the test decides. What it prints is handed over to the
// manager's reader, and printing returns once the reader came back for more: all it did with it is done.
type fakePTY struct {
	t       *testing.T
	mu      sync.Mutex
	process string
	written []string
	out     chan string
	ack     chan struct{}
	done    chan struct{}
	once    sync.Once
	// The reader's own: what is left of the chunk, and whether one was handed over since it last came back.
	rest   []byte
	handed bool
}

func newFakePTY(t *testing.T) *fakePTY {
	return &fakePTY{t: t, process: "sh", out: make(chan string), ack: make(chan struct{}), done: make(chan struct{})}
}

func (p *fakePTY) Read(b []byte) (int, error) {
	if len(p.rest) == 0 && p.handed {
		p.handed = false
		select {
		case p.ack <- struct{}{}:
		case <-p.done:
			return 0, io.EOF
		}
	}
	if len(p.rest) == 0 {
		select {
		case s := <-p.out:
			p.rest, p.handed = []byte(s), true
		case <-p.done:
			return 0, io.EOF
		}
	}
	n := copy(b, p.rest)
	p.rest = p.rest[n:]
	return n, nil
}

func (p *fakePTY) Write(b []byte) (int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.written = append(p.written, string(b))
	return len(b), nil
}

func (p *fakePTY) Resize(cols, rows int) error { return nil }

func (p *fakePTY) Foreground() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.process
}

func (p *fakePTY) Kill() error {
	p.once.Do(func() { close(p.done) })
	return nil
}

func (p *fakePTY) Wait() (code, signal int) {
	<-p.done
	return 0, 0
}

// in puts another program in front.
func (p *fakePTY) in(process string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.process = process
}

func (p *fakePTY) lastWritten() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.written) == 0 {
		return ""
	}
	return p.written[len(p.written)-1]
}

// prints has the program print data, and returns once the manager read it all.
func (p *fakePTY) prints(data string) {
	p.t.Helper()
	select {
	case p.out <- data:
	case <-time.After(2 * time.Second):
		p.t.Fatal("nothing reads the terminal")
	}
	select {
	case <-p.ack:
	case <-time.After(2 * time.Second):
		p.t.Fatal("the terminal's output was not read to its end")
	}
}

// standIn is a manager whose one terminal runs on a fakePTY.
type standIn struct {
	m    *Manager
	proc *fakePTY
	info shared.TerminalInfo
	dir  string
}

func openStandIn(t *testing.T, launcher string) *standIn {
	t.Helper()
	t.Setenv("SHELL", "/bin/sh")
	dir := tempDir(t, "adar-pty-")
	proc := newFakePTY(t)
	m := NewManager(Deps{
		Emit:        func(shared.AdarEvent) {},
		Settings:    terminalSettings([]shared.TerminalLauncher{{ID: "codex", Name: "Codex", Command: "codex"}}, false),
		UserDataDir: dir,
		AppVersion:  "0.0.0-test",
		Start:       func(string, []string, StartOptions) (PTY, error) { return proc, nil },
		FlushDelay:  time.Millisecond,
		TypingBell:  time.Minute,
	})
	t.Cleanup(m.Shutdown)
	info := mustOpen(t, m, shared.TerminalOpen{Owner: dir, Cwd: dir, Cols: 80, Rows: 24, Launcher: launcher})
	return &standIn{m: m, proc: proc, info: info, dir: dir}
}

// now is what the manager says of the terminal at this moment.
func (s *standIn) now(t *testing.T) shared.TerminalInfo {
	t.Helper()
	for _, info := range s.m.List() {
		if info.ID == s.info.ID {
			return info
		}
	}
	t.Fatalf("terminal %s is gone", s.info.ID)
	return shared.TerminalInfo{}
}

func TestTerminalManagerWithAStandIn(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX shells")
	}

	t.Run("keeps a launcher’s name while its login shell starts it, and follows what Codex says", func(t *testing.T) {
		s := openStandIn(t, "codex")
		if i := s.info; i.Name != "Codex" || i.Process != "codex" || !i.Busy {
			t.Fatalf("opened %+v", i)
		}
		// The login shell is in front before the program: the tab is still the program's.
		s.proc.in("sh")
		if i := s.now(t); i.Name != "Codex" || i.Process != "codex" || !i.Busy {
			t.Errorf("starting: %+v", i)
		}
		s.proc.in("node")
		if i := s.now(t); i.Name != "Codex" || i.Process != "node" || !i.Busy {
			t.Errorf("running: %+v", i)
		}
		// What it says about itself counts, and its bell does not.
		s.proc.prints("\x1b]7501;state=working:app=codex\x07")
		if got := stateOf(s.now(t)); got != "working" {
			t.Errorf("state %q", got)
		}
		s.proc.prints("\x07\x1b]7501;state=done:app=codex\x07")
		if got := stateOf(s.now(t)); got != "finished" {
			t.Errorf("state %q", got)
		}
		// It ended (Adar's own line after it): from now on the shell in front is the shell.
		s.proc.prints("\x1b]7717;adar;idle\x07")
		s.proc.in("sh")
		if i := s.now(t); i.Process != "sh" || i.Busy || i.State != nil {
			t.Errorf("ended: %+v", i)
		}
	})

	t.Run("calls an agent typed by hand by the name it gives, and takes no focus report for an answer", func(t *testing.T) {
		s := openStandIn(t, "")
		if s.info.Name != "" || s.info.Busy {
			t.Fatalf("opened %+v", s.info)
		}
		s.proc.prints("\x1b]7501;state=working:app=codex\x07")
		if i := s.now(t); i.Name != "Codex" || stateOf(i) != "working" {
			t.Errorf("working: %+v", i)
		}
		s.proc.prints("\x1b]7501;state=blocked:app=codex:kind=permission\x07")
		if i := s.now(t); stateOf(i) != "needs-you" || i.Message != "Waits for your approval" {
			t.Errorf("blocked: %+v", i)
		}
		// The pane loses the keyboard: the program hears it, and it still waits.
		mustWrite(t, s.m, s.info.ID, "\x1b[O")
		if got := s.proc.lastWritten(); got != "\x1b[O" {
			t.Errorf("written %q", got)
		}
		if got := stateOf(s.now(t)); got != "needs-you" {
			t.Errorf("after a focus report: %q", got)
		}
		mustWrite(t, s.m, s.info.ID, "y")
		if got := stateOf(s.now(t)); got != "working" {
			t.Errorf("answered: %q", got)
		}
	})

	t.Run("keeps what an agent set for later until it says otherwise, or is gone", func(t *testing.T) {
		s := openStandIn(t, "")
		id := s.info.ID
		signals := filepath.Join(s.dir, "terminal", "signals")
		appendSignals := func(text string) {
			t.Helper()
			f, err := os.OpenFile(signals, os.O_APPEND|os.O_WRONLY, 0)
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			if _, err := f.WriteString(text); err != nil {
				t.Fatal(err)
			}
		}
		// The end of a turn, as Claude Code's hook writes it.
		turnEnds := func(list ...shared.ReminderSeen) {
			t.Helper()
			type cron struct {
				shared.ReminderSeen
				Prompt string `json:"prompt"`
			}
			crons := []cron{}
			for _, r := range list {
				crons = append(crons, cron{ReminderSeen: r})
			}
			b, _ := json.Marshal(crons)
			appendSignals(id + " reminders " + string(b) + "}\n" + id + " finished\n")
			s.m.ReadSignalsNow()
		}
		once := shared.ReminderSeen{ID: "a1", Schedule: "0 9 1 12 *"}
		loop := shared.ReminderSeen{ID: "b2", Schedule: "*/5 * * * *", Recurring: true}
		s.proc.in("claude")
		if i := s.now(t); !i.Busy || len(i.Reminders) != 0 {
			t.Errorf("claude: %+v", i)
		}
		before := time.Now().UnixMilli()
		turnEnds(once)
		i := s.now(t)
		if i.Name != "Claude Code" || stateOf(i) != "finished" || len(i.Reminders) != 1 || i.Reminders[0].ReminderSeen != once {
			t.Fatalf("after a turn: %+v", i)
		}
		since := i.Reminders[0].Since
		if since < before {
			t.Errorf("since %d, before %d", since, before)
		}
		// Every turn ends with the whole list: one already known keeps the moment Adar first heard of it.
		time.Sleep(5 * time.Millisecond)
		turnEnds(once, loop)
		i = s.now(t)
		if ids := reminderIDs(i); !slices.Equal(ids, []string{"a1", "b2"}) || i.Reminders[0].Since != since || i.Reminders[1].Since == since {
			t.Errorf("reminders %+v", i.Reminders)
		}
		// It ran, or the agent took it away.
		turnEnds(loop)
		if ids := reminderIDs(s.now(t)); !slices.Equal(ids, []string{"b2"}) {
			t.Errorf("reminders %q", ids)
		}
		// A line that is no list changes nothing.
		appendSignals(id + " reminders nonsense\n")
		s.m.ReadSignalsNow()
		if ids := reminderIDs(s.now(t)); !slices.Equal(ids, []string{"b2"}) {
			t.Errorf("reminders %q", ids)
		}
		// The agent ended: what it had set went with it.
		s.proc.in("sh")
		if i := s.now(t); i.Busy || i.State != nil || len(i.Reminders) != 0 {
			t.Errorf("ended: %+v", i)
		}
	})

	t.Run("takes a bell after a focus report for one of its own, and after a key for the shell’s", func(t *testing.T) {
		s := openStandIn(t, "")
		mustWrite(t, s.m, s.info.ID, "\x1b[I")
		s.proc.prints("\x07")
		if got := stateOf(s.now(t)); got != "needs-you" {
			t.Errorf("after a focus report: %q", got)
		}
		s.m.Seen(s.info.ID)
		mustWrite(t, s.m, s.info.ID, "x")
		s.proc.prints("\x07")
		if got := stateOf(s.now(t)); got != "" {
			t.Errorf("after a key: %q", got)
		}
	})
}
