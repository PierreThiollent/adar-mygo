package terminal

import (
	"bytes"
	"cmp"
	"crypto/rand"
	"slices"
	"sync"
)

import (
	gitrun "github.com/PierreThiollent/adar-mygo/native/internal/git"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

import (
	"io"
	"time"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// The terminals Adar runs: each one a pseudo-terminal with the user's login shell, started in a repository's or a
// tab group's folder, optionally with a launcher's program ("claude"). The manager keeps their recent output for the
// UI to paint when it starts drawing one, reads the output for signals (shared.ScanOutput: title, bell, what an agent
// says about itself) and tells the UI what each one is doing with EventTerminalInfo events. Terminals outlive Adar's
// window: they end when closed, when their shell exits or when Adar quits.
//
// The manager owns each pseudo-terminal and reads it; a view (MyGo's terminal plugin, given a session as its Conn)
// draws what it passes on.

// PTY is a program running in a pseudo-terminal, as the manager drives it. Reading blocks until the program writes
// and ends with an error once it has exited; the manager stops reading while the UI is behind, which holds the
// program back.
type PTY interface {
	io.ReadWriter
	// Resize sets the size of the terminal, in cells.
	Resize(cols, rows int) error
	// Foreground is the name of the program in front ("zsh", "claude"), "" when the system does not say.
	Foreground() string
	// Kill ends the program.
	Kill() error
	// Wait waits for the program to end and says how: its exit code and the signal that ended it.
	Wait() (code, signal int)
}

// StartOptions is how a pseudo-terminal starts besides its program.
type StartOptions struct {
	Dir        string
	Env        []string
	Cols, Rows int
}

// Deps is what the manager needs from the app.
type Deps struct {
	// Emit sends an event to the UI.
	Emit func(shared.AdarEvent)
	// Settings are the user's settings at the time a terminal opens (its launchers and the terminal options).
	Settings func() shared.AppSettings
	// UserDataDir is where the agents' settings file, the signals file and the shell's start-up files are kept.
	UserDataDir string
	AppVersion  string
	// Start starts a program in a pseudo-terminal; nil uses the system's.
	Start func(file string, args []string, o StartOptions) (PTY, error)
	// FlushDelay is the longest output waits to be sent on (6 ms when zero); tests make it shorter.
	FlushDelay time.Duration
	// TypingBell is how long after a key a bell is still the shell's answer to it (1.5 s when zero).
	TypingBell time.Duration
}

// Manager runs the terminals. Its methods may be called from any goroutine.
type Manager struct {
	mu              sync.Mutex
	sessions        map[string]*session
	wg              sync.WaitGroup
	done            chan struct{}
	closed, polling bool
	signals         string
	offset          int64
	deps            Deps
}

// NewManager returns a manager with no terminal yet.
func NewManager(deps Deps) *Manager {
	if deps.Start == nil {
		deps.Start = startPTY
	}
	if deps.TypingBell == 0 {
		deps.TypingBell = 1500 * time.Millisecond
	}
	if deps.FlushDelay == 0 {
		deps.FlushDelay = 6 * time.Millisecond
	}
	return &Manager{deps: deps, sessions: map[string]*session{}, done: make(chan struct{})}
}

// Open starts a terminal: CodeInvalidArgument for an owner or folder it cannot have, an unknown launcher or too
// many terminals, CodeNotFound when the folder is not there.
func (m *Manager) Open(o shared.TerminalOpen) (shared.TerminalInfo, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed || len(m.sessions) >= shared.MaxTerminals || o.Owner == "" || len(o.Owner) > 4096 || !filepath.IsAbs(o.Cwd) {
		return shared.TerminalInfo{}, terminalError(shared.CodeInvalidArgument, "Invalid terminal owner or folder")
	}
	if fi, e := os.Stat(o.Cwd); e != nil || !fi.IsDir() {
		return shared.TerminalInfo{}, terminalError(shared.CodeNotFound, "Terminal folder not found")
	}
	cfg := shared.DefaultSettings
	if m.deps.Settings != nil {
		cfg = m.deps.Settings()
	}
	if o.Launcher == "" {
		o.Launcher = shared.ShellLauncher
	}
	var launcher shared.TerminalLauncher
	if o.Launcher != shared.ShellLauncher {
		for _, l := range cfg.TerminalLaunchers {
			if l.ID == o.Launcher {
				launcher = l
				break
			}
		}
		if launcher.Command == "" {
			return shared.TerminalInfo{}, terminalError(shared.CodeInvalidArgument, "Unknown launcher")
		}
	}
	id := "t-" + rand.Text()
	extra := map[string]string{"ADAR_TERMINAL": id}
	if (cfg.TerminalAgentState || cfg.TerminalShellIntegration) && !filepath.IsAbs(m.deps.UserDataDir) {
		return shared.TerminalInfo{}, terminalError(shared.CodeInvalidArgument, "Terminal settings need a private application folder")
	}
	if cfg.TerminalAgentState && runtime.GOOS != "windows" {
		if e := m.hooks(extra); e != nil {
			return shared.TerminalInfo{}, e
		}
	}
	base := map[string]string{}
	for _, line := range os.Environ() {
		k, v, ok := strings.Cut(line, "=")
		if ok {
			base[k] = v
		}
	}
	integrated := false
	if cfg.TerminalShellIntegration && Integrates(base["SHELL"], runtime.GOOS) {
		env, ok := ShellIntegration(m.deps.UserDataDir, cfg.TerminalCompleteAnyCase, base["ZDOTDIR"])
		maps.Copy(extra, env)
		integrated = ok
	}
	cmd := WithAgentState(launcher.Command, !integrated && extra["ADAR_CLAUDE_SETTINGS"] != "")
	plan := PlanSpawn(o.Cwd, cmd, base, runtime.GOOS, integrated)
	opts := StartOptions{Dir: plan.Dir, Cols: min(500, max(2, o.Cols)), Rows: min(300, max(1, o.Rows))}
	if o.Cols == 0 {
		opts.Cols = 80
	}
	if o.Rows == 0 {
		opts.Rows = 24
	}
	for k, v := range TerminalEnv(base, extra, m.deps.AppVersion, "") {
		opts.Env = append(opts.Env, k+"="+v)
	}
	proc, e := m.deps.Start(plan.File, plan.Args, opts)
	if e != nil {
		return shared.TerminalInfo{}, e
	}
	info := shared.TerminalInfo{ID: id, Owner: o.Owner, Cwd: o.Cwd, Launcher: o.Launcher, Name: launcher.Name, Process: plan.Shell, Busy: cmd != "", StartedAt: time.Now().UnixMilli()}
	if words := strings.Fields(launcher.Command); len(words) > 0 {
		info.Process = filepath.Base(words[0])
	}
	s := &session{info: info, proc: proc, shell: plan.Shell, launcher: launcher.Name, starting: info.Busy, scan: shared.NewScan(), resume: sync.NewCond(&m.mu)}
	m.sessions[id] = s
	if !m.polling {
		m.polling = true
		m.wg.Go(m.poll)
	}
	m.wg.Go(func() { m.read(s) })
	if plan.Type != "" {
		if _, e = io.WriteString(proc, plan.Type+"\r"); e != nil {
			proc.Kill()
			return shared.TerminalInfo{}, e
		}
	}
	return info, nil
}

// Attach starts drawing a terminal: its output so far, and from now on EventTerminalData events.
func (m *Manager) Attach(id string) (shared.TerminalAttach, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := m.sessions[id]
	if s == nil {
		return shared.TerminalAttach{}, missingSession()
	}
	s.attached = true
	s.pending = ""
	s.unacked = 0
	s.resume.Broadcast()
	return shared.TerminalAttach{Info: s.info, Replay: s.replay}, nil
}

// DetachAll says nothing draws the terminals now (the window went away or reloads), so nothing may hold them back.
func (m *Manager) DetachAll() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, s := range m.sessions {
		s.attached = false
		s.pending = ""
		s.unacked = 0
		s.resume.Broadcast()
	}
}

// Write sends what was typed to a terminal's program.
func (m *Manager) Write(id, data string) error {
	m.mu.Lock()
	s := m.sessions[id]
	if s == nil {
		m.mu.Unlock()
		return missingSession()
	}
	if len(data) > 2000000 {
		m.mu.Unlock()
		return terminalError(shared.CodeInvalidArgument, "Input too long")
	}
	if shared.TypedOf(data) != "" {
		s.lastInput = time.Now()
	}
	changed := s.setRun(shared.AfterInput(s.run, data))
	info := s.info
	m.mu.Unlock()
	if changed {
		m.changed(info)
	}
	_, e := io.WriteString(s.proc, data)
	return e
}

// Resize sets the size of a terminal, in cells.
func (m *Manager) Resize(id string, cols, rows int) error {
	m.mu.Lock()
	s := m.sessions[id]
	m.mu.Unlock()
	if s == nil {
		return missingSession()
	}
	return s.proc.Resize(min(500, max(2, cols)), min(300, max(1, rows)))
}

// Ack says the UI drew this much of a terminal's output.
func (m *Manager) Ack(id string, chars int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if s := m.sessions[id]; s != nil && chars > 0 {
		s.unacked = max(0, s.unacked-chars)
		if s.unacked < 300000 {
			s.resume.Broadcast()
		}
	}
}

// Seen says the user looked at a terminal.
func (m *Manager) Seen(id string) {
	m.mu.Lock()
	s := m.sessions[id]
	if s == nil || !s.setRun(shared.AfterSeen(s.run)) {
		m.mu.Unlock()
		return
	}
	info := s.info
	m.mu.Unlock()
	m.changed(info)
}

// Close ends a terminal; its EventTerminalExit follows.
func (m *Manager) Close(id string) {
	m.mu.Lock()
	s := m.sessions[id]
	if s == nil || s.closing {
		m.mu.Unlock()
		return
	}
	s.closing = true
	s.resume.Broadcast()
	m.mu.Unlock()
	_ = s.proc.Kill() // a shell already gone also sends exit
}

// List returns the terminals running.
func (m *Manager) List() []shared.TerminalInfo {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []shared.TerminalInfo
	for _, s := range m.sessions {
		s.refresh()
		out = append(out, s.info)
	}
	slices.SortFunc(out, func(a, b shared.TerminalInfo) int { return cmp.Compare(a.StartedAt, b.StartedAt) })
	return out
}

// BusyCount is the number of terminals with a program running (quitting asks first).
func (m *Manager) BusyCount() int {
	n := 0
	for _, i := range m.List() {
		if i.Busy {
			n++
		}
	}
	return n
}

// Shutdown ends every terminal and stops watching the signals file.
func (m *Manager) Shutdown() {
	m.mu.Lock()
	if !m.closed {
		m.closed = true
		close(m.done)
	}
	ids := slices.Collect(maps.Keys(m.sessions))
	m.mu.Unlock()
	for _, id := range ids {
		m.Close(id)
	}
	m.wg.Wait()
}

// ReadSignalsNow reads what agents' hooks appended to the signals file (tests).
func (m *Manager) ReadSignalsNow() {
	m.mu.Lock()
	if m.signals == "" {
		m.mu.Unlock()
		return
	}
	f, e := os.Open(m.signals)
	if e != nil {
		m.mu.Unlock()
		return
	}
	fi, err := f.Stat()
	if err != nil || !fi.Mode().IsRegular() {
		f.Close()
		m.mu.Unlock()
		return
	}
	if fi.Size() < m.offset {
		m.offset = 0
	}
	data := make([]byte, min(int64(256000), fi.Size()-m.offset))
	n, _ := f.ReadAt(data, m.offset) // partial lines wait for the next poll
	f.Close()
	data = data[:n]
	end := bytes.LastIndexByte(data, '\n') + 1
	if end == 0 && n == len(data) {
		m.offset += int64(n)
	}
	m.offset += int64(end)
	var updates []shared.TerminalInfo
	for line := range strings.SplitSeq(string(data[:end]), "\n") {
		id, sig, ok := ParseSignalLine(line)
		s := m.sessions[id]
		if ok && s != nil {
			if s.info.Name == "" && sig.What != "idle" {
				s.info.Name = "Claude Code"
			}
			s.signal(sig, m.deps.TypingBell)
			updates = append(updates, s.info)
		}
	}
	m.mu.Unlock()
	for _, i := range updates {
		m.changed(i)
	}
}

// DefaultLang turns a locale into what a terminal app sets when the system gave the process none:
// "es-ES" → "es_ES.UTF-8".
func DefaultLang(locale string) string {
	m := regexp.MustCompile(`^([a-z]{2,3})[-_]([A-Za-z]{2})\b`).FindStringSubmatch(locale)
	if m == nil {
		return "en_US.UTF-8"
	}
	return m[1] + "_" + strings.ToUpper(m[2]) + ".UTF-8"
}

// TerminalEnv is the environment a terminal's shell starts with: base without Adar's own variables (nor those of an
// agent session Adar was started from), the terminal's, then extra.
func TerminalEnv(base, extra map[string]string, version, locale string) map[string]string {
	out := map[string]string{}
	drop := regexp.MustCompile("^(ELECTRON_|ADAR_|CHROME_|VITE_|npm_|ORIGINAL_XDG_|GOOGLE_API_KEY$|INIT_CWD$|NODE_ENV$|NODE_CHANNEL_FD$)")
	nested := regexp.MustCompile("^(CLAUDECODE$|CLAUDE_|ANTHROPIC_BASE_URL$|MCP_)")
	_, inside := base["CLAUDECODE"]
	for k, v := range base {
		if !drop.MatchString(k) && !(inside && nested.MatchString(k)) {
			out[k] = v
		}
	}
	out["TERM"] = "xterm-256color"
	out["COLORTERM"] = "truecolor"
	out["TERM_PROGRAM"] = "Adar"
	out["TERM_PROGRAM_VERSION"] = version
	if runtime.GOOS != "windows" && out["LANG"] == "" && out["LC_ALL"] == "" {
		out["LANG"] = DefaultLang(locale)
	}
	maps.Copy(out, extra)
	return out
}

// ClaudeSettings are Claude Code settings: here, only hooks.
type ClaudeSettings struct {
	Hooks map[string][]HookGroup `json:"hooks"`
}

// HookGroup is the hooks run for the tools or notifications Matcher names (all when "").
type HookGroup struct {
	Matcher string `json:"matcher,omitempty"`
	Hooks   []Hook `json:"hooks"`
}

// Hook is one command Claude Code runs.
type Hook struct {
	Type    string `json:"type"`
	Command string `json:"command"`
}

// ClaudeHooks are the Claude Code settings that make it say what it is doing: hooks for when a prompt is sent, when
// it asks for a permission or a question, when a tool is done and when its turn ends (and what it has then set for
// later). Loaded with `claude --settings <file>`, on top of the user's own settings; they write to the signals file
// ($ADAR_SIGNALS) and do nothing outside Adar's terminals.
func ClaudeHooks() ClaudeSettings {
	hook := func(cmd, matcher string) []HookGroup {
		return []HookGroup{{Matcher: matcher, Hooks: []Hook{{Type: "command", Command: cmd}}}}
	}
	line := func(what string) string {
		return `[ -n "$ADAR_SIGNALS" ] && printf '%s ` + what + `\n' "$ADAR_TERMINAL" >> "$ADAR_SIGNALS"; true`
	}
	with := func(what, key, prefix string) string {
		return strings.NewReplacer("${what}", what, "${key}", key, "${prefix}", prefix).Replace(`[ -n "$ADAR_SIGNALS" ] || exit 0; m=$(sed -n 's/.*"${key}"[[:space:]]*:[[:space:]]*"\([^"\\]*\).*/\1/p' | head -c 200 | tr -d '\000-\037'); printf '%s ${what} ${prefix}%s\n' "$ADAR_TERMINAL" "$m" >> "$ADAR_SIGNALS"; true`)
	}
	return ClaudeSettings{Hooks: map[string][]HookGroup{
		"SessionStart":       hook(line("idle"), ""),
		"SessionEnd":         hook(line("idle"), ""),
		"UserPromptSubmit":   hook(line("working"), ""),
		"PermissionRequest":  hook(with("asks", "tool_name", "Permission to use "), ""),
		"PreToolUse":         hook(line("asks"), "AskUserQuestion|ExitPlanMode"),
		"Notification":       hook(with("notify", "message", ""), "permission_prompt|elicitation_dialog"),
		"PostToolUse":        hook(line("working"), ""),
		"PostToolUseFailure": hook(line("working"), ""),
		"StopFailure":        hook(line("finished"), ""),
		"Stop":               hook(`[ -n "$ADAR_SIGNALS" ] || exit 0; c=$({ tr -d '\n'; echo; } | LC_ALL=C sed -E 's/"prompt"[[:space:]]*:[[:space:]]*"([^"\\]|\\.)*"/"prompt":""/g' | LC_ALL=C sed -n 's/.*"session_crons"[[:space:]]*:[[:space:]]*\[/[/p' | head -c 8000 | tr -d '\000-\037'); [ -n "$c" ] && printf '%s reminders %s\n' "$ADAR_TERMINAL" "$c" >> "$ADAR_SIGNALS"; printf '%s finished\n' "$ADAR_TERMINAL" >> "$ADAR_SIGNALS"; true`, "")}}
}

// ParseSignalLine reads one line of the signals file: "<terminal> <what> [text]"; ok is false for anything else.
func ParseSignalLine(line string) (id string, sig shared.TerminalSignal, ok bool) {
	m := regexp.MustCompile(`^(\S{1,64}) (working|asks|notify|finished|idle|reminders)(?: (.*))?$`).FindStringSubmatch(line)
	if m == nil {
		return
	}
	if m[2] == "reminders" {
		list, ok := shared.ParseReminders(m[3])
		if !ok {
			return "", sig, false
		}
		return m[1], shared.TerminalSignal{Kind: "reminders", Reminders: list}, true
	}
	return m[1], shared.TerminalSignal{Kind: "agent", What: shared.TerminalSignalWhat(m[2]), Message: shared.CleanText(m[3], 200)}, true
}

// WithAgentState returns a launcher's command with what makes its agent report its state (unchanged for programs
// Adar does not know, when off, and on Windows).
func WithAgentState(command string, on bool) string {
	if on && runtime.GOOS != "windows" {
		switch shared.AgentOfCommand(command) {
		case "claude":
			if !regexp.MustCompile(`(^|\s)--settings(=|\s|$)`).MatchString(command) {
				return command + ` --settings "$ADAR_CLAUDE_SETTINGS"`
			}
		case "codex":
			if !strings.Contains(command, "tui.notifications") {
				return command + " -c tui.notifications=true"
			}
		}
	}
	return command
}

// SpawnPlan is how a terminal starts.
type SpawnPlan struct {
	File string
	Args []string
	Dir  string
	// Type is typed into the shell once it runs (where the program cannot be given on the command line).
	Type string
	// Shell is the shell's own name ("zsh"): anything else in front is a program running.
	Shell string
}

// PlanSpawn says how a terminal starts on goos: the login shell there, alone (command "") or running command first.
// env is the environment it reads the shell from; with integrated, the shell that takes over from a launcher's
// program reads Adar's start-up files too.
func PlanSpawn(dir, command string, env map[string]string, goos string, integrated bool) SpawnPlan {
	if goos == "windows" {
		if w, ok := gitrun.WSLTarget(dir, goos); ok {
			home, _ := os.UserHomeDir()
			return SpawnPlan{File: filepath.Join(env["SystemRoot"], "System32", "wsl.exe"), Args: []string{"-d", w.Distro, "--cd", w.Linux}, Dir: home, Shell: "bash", Type: command}
		}
		file := env["COMSPEC"]
		if !regexp.MustCompile("(?i)powershell|pwsh").MatchString(file) {
			file = "powershell.exe"
		}
		return SpawnPlan{File: file, Args: []string{"-NoLogo"}, Dir: dir, Shell: strings.TrimSuffix(filepath.Base(file), ".exe"), Type: command}
	}
	file := env["SHELL"]
	if file == "" {
		file = "/bin/bash"
		if goos == "darwin" {
			file = "/bin/zsh"
		}
	}
	args := []string{"-l", "-i"}
	if command != "" {
		line := command + `; printf '\033]7717;adar;idle\007'; `
		if integrated {
			line += `ZDOTDIR="$ADAR_ZDOTDIR" `
		}
		args = append(args, "-c", line+"exec '"+strings.ReplaceAll(file, "'", `'\''`)+"' -l -i")
	}
	return SpawnPlan{File: file, Args: args, Dir: dir, Shell: filepath.Base(file)}
}
