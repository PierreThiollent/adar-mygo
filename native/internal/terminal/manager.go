package terminal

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
	deps Deps
}

// NewManager returns a manager with no terminal yet.
func NewManager(deps Deps) *Manager {
	return &Manager{deps: deps}
}

// Open starts a terminal: CodeInvalidArgument for an owner or folder it cannot have, an unknown launcher or too
// many terminals, CodeNotFound when the folder is not there.
func (m *Manager) Open(o shared.TerminalOpen) (shared.TerminalInfo, error) {
	// not ported
	return shared.TerminalInfo{}, nil
}

// Attach starts drawing a terminal: its output so far, and from now on EventTerminalData events.
func (m *Manager) Attach(id string) (shared.TerminalAttach, error) {
	// not ported
	return shared.TerminalAttach{}, nil
}

// DetachAll says nothing draws the terminals now (the window went away or reloads), so nothing may hold them back.
func (m *Manager) DetachAll() {
	// not ported
}

// Write sends what was typed to a terminal's program.
func (m *Manager) Write(id, data string) error {
	// not ported
	return nil
}

// Resize sets the size of a terminal, in cells.
func (m *Manager) Resize(id string, cols, rows int) error {
	// not ported
	return nil
}

// Ack says the UI drew this much of a terminal's output.
func (m *Manager) Ack(id string, chars int) {
	// not ported
}

// Seen says the user looked at a terminal.
func (m *Manager) Seen(id string) {
	// not ported
}

// Close ends a terminal; its EventTerminalExit follows.
func (m *Manager) Close(id string) {
	// not ported
}

// List returns the terminals running.
func (m *Manager) List() []shared.TerminalInfo {
	// not ported
	return nil
}

// BusyCount is the number of terminals with a program running (quitting asks first).
func (m *Manager) BusyCount() int {
	// not ported
	return 0
}

// Shutdown ends every terminal and stops watching the signals file.
func (m *Manager) Shutdown() {
	// not ported
}

// ReadSignalsNow reads what agents' hooks appended to the signals file (tests).
func (m *Manager) ReadSignalsNow() {
	// not ported
}

// DefaultLang turns a locale into what a terminal app sets when the system gave the process none:
// "es-ES" → "es_ES.UTF-8".
func DefaultLang(locale string) string {
	// not ported
	return ""
}

// TerminalEnv is the environment a terminal's shell starts with: base without Adar's own variables (nor those of an
// agent session Adar was started from), the terminal's, then extra.
func TerminalEnv(base, extra map[string]string, version, locale string) map[string]string {
	// not ported
	return nil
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
	// not ported
	return ClaudeSettings{}
}

// ParseSignalLine reads one line of the signals file: "<terminal> <what> [text]"; ok is false for anything else.
func ParseSignalLine(line string) (id string, sig shared.TerminalSignal, ok bool) {
	// not ported
	return "", shared.TerminalSignal{}, false
}

// WithAgentState returns a launcher's command with what makes its agent report its state (unchanged for programs
// Adar does not know, when off, and on Windows).
func WithAgentState(command string, on bool) string {
	// not ported
	return ""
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
	// not ported
	return SpawnPlan{}
}
