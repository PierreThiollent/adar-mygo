package shared

// Terminals inside Adar: a shell of the user's own in each project and tab group, run by the backend and drawn by
// the UI. This file is what both sides share: what a terminal is, the launchers ("Claude Code" → claude), the
// signals read from a terminal's output (its title, a bell, what an agent says about itself) and the rules that
// turn them into the state a tab's dot shows: working, needs you or finished.

import (
	"cmp"
	"net/url"
	"regexp"
	"strings"
	"unicode/utf8"
)

// AgentRunState is what the agent in a terminal is doing; a nil *AgentRunState stands for TS null (a plain
// shell, or already seen).
type AgentRunState string

// The states an agent in a terminal can be in.
const (
	AgentRunStateWorking  AgentRunState = "working"   // AgentRunStateWorking: it is working.
	AgentRunStateNeedsYou AgentRunState = "needs-you" // AgentRunStateNeedsYou: it waits for the user.
	AgentRunStateFinished AgentRunState = "finished"  // AgentRunStateFinished: its turn is over.
)

// TerminalLauncher is a program a new terminal can start with, besides the shell.
type TerminalLauncher struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Command is run in the user's login shell, as typed ("claude", "codex --full-auto").
	Command string `json:"command"`
}

// ShellLauncher is the launcher id of a plain shell.
const ShellLauncher = "shell"

// DefaultTerminalLaunchers are the launchers Adar starts with.
var DefaultTerminalLaunchers = []TerminalLauncher{
	{ID: "claude", Name: "Claude Code", Command: "claude"},
	{ID: "codex", Name: "Codex", Command: "codex"},
}

// MaxTerminalLaunchers is how many launchers the settings keep.
const MaxTerminalLaunchers = 12

// MaxTerminals is how many terminals may run at once.
const MaxTerminals = 64

// TerminalCursor is the shape of a terminal's cursor.
type TerminalCursor string

// The cursor shapes a terminal can draw.
const (
	TerminalCursorBlock     TerminalCursor = "block"
	TerminalCursorBar       TerminalCursor = "bar"
	TerminalCursorUnderline TerminalCursor = "underline"
)

// TerminalCursors lists every TerminalCursor, in the settings' order.
var TerminalCursors = []TerminalCursor{TerminalCursorBlock, TerminalCursorBar, TerminalCursorUnderline}

// TerminalViewMode is what a project's tab shows: the graph, the terminal, or the graph with the terminal docked
// below.
type TerminalViewMode string

// The views a project's tab can show.
const (
	TerminalViewModeGraph    TerminalViewMode = "graph"
	TerminalViewModeBoth     TerminalViewMode = "both"
	TerminalViewModeTerminal TerminalViewMode = "terminal"
)

// TerminalViews lists every TerminalViewMode, in order.
var TerminalViews = []TerminalViewMode{TerminalViewModeGraph, TerminalViewModeBoth, TerminalViewModeTerminal}

// TerminalInfo is what a terminal is and what runs in it.
type TerminalInfo struct {
	ID string `json:"id"`
	// Owner is whose it is: a repository's folder (its tab), or "group:<id>" for a tab group's.
	Owner string `json:"owner"`
	// Cwd is the folder it started in.
	Cwd string `json:"cwd"`
	// Launcher is the launcher it started with (ShellLauncher for a plain shell).
	Launcher string `json:"launcher"`
	// Name is the launcher's name ("Claude Code"); "" for a plain shell.
	Name string `json:"name"`
	// Process is the program in front now ("zsh", "claude", "node"); "" where the system does not say.
	Process string `json:"process"`
	// Title is the title the program gave its terminal, if any.
	Title string `json:"title"`
	// Command is the command line the shell is running, as typed; "" at its prompt, and where the shell does not say.
	Command string `json:"command"`
	// Busy is true while a program other than the shell runs in it (closing asks first).
	Busy bool `json:"busy"`
	// State is nil when nothing says what the agent does.
	State *AgentRunState `json:"state"`
	// Message is what it asked, while it needs you.
	Message string `json:"message"`
	// Reminders is what the agent in it has set for later (a reminder, a task that repeats): gone with the terminal.
	Reminders []TerminalReminder `json:"reminders"`
	// StartedAt is when it started (ms since the epoch).
	StartedAt int64 `json:"startedAt"`
}

// TerminalOpen is what the UI asks for when it opens a terminal.
type TerminalOpen struct {
	Owner string `json:"owner"`
	Cwd   string `json:"cwd"`
	Cols  int    `json:"cols"`
	Rows  int    `json:"rows"`
	// Launcher is a launcher's id; a plain shell when empty.
	Launcher string `json:"launcher,omitempty"`
}

// TerminalImage is a picture a terminal links to, read to be shown in Adar: a data: URL, and its size in bytes.
type TerminalImage struct {
	URL  string `json:"url"`
	Size int64  `json:"size"`
}

// TerminalAttach is a terminal the UI starts drawing: what it is, and its recent output to paint first.
type TerminalAttach struct {
	Info   TerminalInfo `json:"info"`
	Replay string       `json:"replay"`
}

// TerminalNotice is a notification the UI asks the backend to show; a click sends an 'open-terminal' event with
// Open.
type TerminalNotice struct {
	Title    string             `json:"title"`
	Subtitle string             `json:"subtitle"`
	Body     string             `json:"body"`
	Open     TerminalNoticeOpen `json:"open"`
}

// TerminalNoticeOpen names the terminal a TerminalNotice opens (the TS inline type { owner; id }).
type TerminalNoticeOpen struct {
	Owner string `json:"owner"`
	ID    string `json:"id"`
}

// TerminalAgent is an agent a command starts (the TS 'claude' | 'codex', returned by agentOfCommand).
type TerminalAgent string

// The agents Adar knows by their command.
const (
	TerminalAgentClaude TerminalAgent = "claude"
	TerminalAgentCodex  TerminalAgent = "codex"
)

// AgentNames is what an agent is called when nothing else names it (typed by hand into a shell).
var AgentNames = map[TerminalAgent]string{TerminalAgentClaude: "Claude Code", TerminalAgentCodex: "Codex"}

// ── Files dropped on a terminal ────────────────────────────────────────────

// PathShell is the kind of shell a PathStyle describes (the discriminant "shell" of the TS union).
type PathShell string

// The shells a terminal can run.
const (
	PathShellPOSIX      PathShell = "posix"
	PathShellPowerShell PathShell = "powershell"
	PathShellWSL        PathShell = "wsl"
)

// PathStyle is how the shell of a terminal takes a path: a POSIX shell, PowerShell, or a POSIX shell inside a WSL
// distribution. The TS discriminated union { shell } | { shell: 'wsl'; distro } as one struct: Distro is set only
// for PathShellWSL.
type PathStyle struct {
	Shell  PathShell `json:"shell"`
	Distro string    `json:"distro,omitempty"`
}

// TypedPaths is what dropping files on a terminal types (the TS inline result of typedPaths): Text, and Left, how
// many paths were left out.
type TypedPaths struct {
	Text string `json:"text"`
	Left int    `json:"left"`
}

// terminalWSLShare matches a \\wsl.localhost\<distro>\… (or \\wsl$\…) path: the distribution, then the rest.
var terminalWSLShare = regexp.MustCompile(`(?i)^(?:\\\\|//)(?:wsl\.localhost|wsl\$)[\\/]+([^\\/]+)(?:[\\/]+(.*))?$`)

// terminalPOSIXPlain matches the characters a POSIX shell takes as they are in a word; every other one of ASCII is
// written behind a backslash.
var terminalPOSIXPlain = regexp.MustCompile(`[A-Za-z0-9_\-./:@%+,=~]`)

// ── Signals in a terminal's output ─────────────────────────────────────────

// AdarOSC is the OSC number Adar's own messages use: ESC ] 7717 ; adar ; <what> [; <text>] BEL.
const AdarOSC = "7717"

// TerminalSignalKind is the discriminant ("kind") of a TerminalSignal.
type TerminalSignalKind string

// The kinds of signal read from a terminal's output.
const (
	// TerminalSignalKindAgent is the agent's own word (What, Message, App).
	TerminalSignalKindAgent TerminalSignalKind = "agent"
	// TerminalSignalKindAttention is a bell or a desktop notification (Message).
	TerminalSignalKindAttention TerminalSignalKind = "attention"
	// TerminalSignalKindTitle is a new title (Title).
	TerminalSignalKindTitle TerminalSignalKind = "title"
	// TerminalSignalKindCwd is the shell's folder (Cwd).
	TerminalSignalKindCwd TerminalSignalKind = "cwd"
	// TerminalSignalKindCommand is the command the shell started (Command).
	TerminalSignalKindCommand TerminalSignalKind = "command"
	// TerminalSignalKindReminders is what the session has set for later (Reminders).
	TerminalSignalKindReminders TerminalSignalKind = "reminders"
)

// TerminalSignalWhat is what an agent says of itself in a TerminalSignalKindAgent signal.
type TerminalSignalWhat string

// What an agent can say of itself.
const (
	TerminalSignalWhatWorking  TerminalSignalWhat = "working"
	TerminalSignalWhatAsks     TerminalSignalWhat = "asks"   // TerminalSignalWhatAsks: a question, it needs you.
	TerminalSignalWhatNotify   TerminalSignalWhat = "notify" // TerminalSignalWhatNotify: it says it waits.
	TerminalSignalWhatFinished TerminalSignalWhat = "finished"
	TerminalSignalWhatIdle     TerminalSignalWhat = "idle"
)

// TerminalSignal is something read from a terminal's output. The TS discriminated union as one struct with Kind
// and every variant's fields:
//   - agent: the agent's own word (What, Message, App), from Claude Code's hooks or from an agent that tells its
//     terminal (Codex, OSC 7501; App says which it is);
//   - attention: a bell or a desktop notification (OSC 9, OSC 777) from whatever runs there (Message);
//   - title: Title; cwd: Cwd;
//   - command: the shell started what was typed (Command), "" when it is back at its prompt;
//   - reminders: what the agent's session has set for later, all of it, as it says when a turn ends (Reminders).
type TerminalSignal struct {
	Kind      TerminalSignalKind `json:"kind"`
	What      TerminalSignalWhat `json:"what,omitempty"`
	Message   string             `json:"message,omitempty"`
	App       string             `json:"app,omitempty"`
	Title     string             `json:"title,omitempty"`
	Cwd       string             `json:"cwd,omitempty"`
	Command   string             `json:"command,omitempty"`
	Reminders []ReminderSeen     `json:"reminders,omitempty"`
}

// The modes of the reader of a terminal's output (ScanState.Mode).
const (
	terminalScanNormal    = 0
	terminalScanEscape    = 1
	terminalScanOSC       = 2
	terminalScanOSCEscape = 3
	// terminalScanString is DCS, APC, PM, SOS: a string up to ST that is none of ours (it may hold a BEL).
	terminalScanString       = 4
	terminalScanStringEscape = 5
)

// terminalMaxOSC is the longest OSC body kept.
const terminalMaxOSC = 2048

// ScanState is where the reader of a terminal's output is, between chunks.
type ScanState struct {
	Mode int    `json:"mode"`
	Buf  string `json:"buf"`
	// Over is true when the sequence is longer than anything of ours: read to its end, keep nothing.
	Over bool `json:"over"`
}

// AgentStateOSC is the OSC number an agent tells its terminal about itself with, as Codex does:
// "state=working:app=codex", "state=blocked:app=codex:kind=permission" (it waits for an approval), "state=done",
// "state=idle", "state=clear". Claude Code only asks whether the terminal takes it ("?"), and its hooks tell Adar
// instead.
const AgentStateOSC = "7501"

// terminalAgentStates maps an OSC 7501 state to what the agent says.
var terminalAgentStates = map[string]TerminalSignalWhat{
	"working": TerminalSignalWhatWorking,
	"blocked": TerminalSignalWhatAsks,
	"done":    TerminalSignalWhatFinished,
	"idle":    TerminalSignalWhatIdle,
	"clear":   TerminalSignalWhatIdle,
}

// ── From signals to the state a dot shows ──────────────────────────────────

// RunStateBy is who said a RunState: the agent's own hooks, or only a bell or a notification from whatever runs
// there; a nil *RunStateBy stands for TS null.
type RunStateBy string

// Who can say a RunState.
const (
	RunStateByAgent RunStateBy = "agent"
	RunStateByBell  RunStateBy = "bell"
)

// RunState is the state a terminal's dot shows, and who said it.
type RunState struct {
	// State is "" when the terminal is idle.
	State   AgentRunState `json:"state"`
	Message string        `json:"message"`
	// By is who set State: an agent saying so, or a bell ("" when idle).
	By RunStateBy `json:"by"`
}

// IdleRun is the state of a terminal nothing is said about.
var IdleRun = RunState{}

// terminalTurnEnded matches a notification that only says a turn is over.
var terminalTurnEnded = regexp.MustCompile(`(?i)^agent turn complete`)

// terminalReports matches what a terminal sends by itself, not typed: focus reports (a program can ask to hear when
// its pane takes or loses the keyboard, and Claude Code and Codex do) and mouse reports.
var terminalReports = regexp.MustCompile(`\x1b\[[IO]|\x1b\[<\d+;\d+;\d+[Mm]|\x1b\[M[\s\S]{3}`)

// terminalUrgency ranks the states for topState: the most urgent wins.
var terminalUrgency = map[AgentRunState]int{AgentRunStateNeedsYou: 3, AgentRunStateFinished: 2, AgentRunStateWorking: 1}

// StateLabel is each state in words.
var StateLabel = map[AgentRunState]string{
	AgentRunStateWorking:  "working",
	AgentRunStateNeedsYou: "needs you",
	AgentRunStateFinished: "finished",
}

// TerminalWindowMethod is a call about the window a terminal is drawn in (not the backend's).
type TerminalWindowMethod string

// The calls about a terminal's window.
const (
	TerminalWindowMethodTerminalFocusChanged TerminalWindowMethod = "terminalFocusChanged"
)

// TerminalWindowMethods lists every TerminalWindowMethod.
var TerminalWindowMethods = []TerminalWindowMethod{TerminalWindowMethodTerminalFocusChanged}

// TerminalWindowAPI is what the window a terminal is drawn in answers.
type TerminalWindowAPI interface {
	// TerminalFocusChanged says a terminal took or lost the keyboard: elsewhere than macOS the menu's Ctrl
	// shortcuts then go to the shell.
	TerminalFocusChanged(focused bool) error
}

// ParseTerminalNotice validates a notice the UI sends (it reaches a system notification and, when clicked, the UI
// again). v is decoded JSON; ok is false when it is no notice.
func ParseTerminalNotice(v any) (n TerminalNotice, ok bool) {
	r := obj(v)
	o := r.o("open")
	if !noticeFields(r) || o.s("owner") == "" || o.s("id") == "" {
		return TerminalNotice{}, false
	}
	return TerminalNotice{
		Title:    shortText(r.s("title"), 200),
		Subtitle: shortText(r.s("subtitle"), 200),
		Body:     shortText(r.s("body"), 500),
		Open:     TerminalNoticeOpen{Owner: shortText(o.s("owner"), 4096), ID: shortText(o.s("id"), 64)},
	}, true
}

var (
	terminalDrive     = regexp.MustCompile(`(?i)^([a-z]):(?:[\\/](.*))?$`)
	powershellPlain   = regexp.MustCompile(`^[A-Za-z0-9_\-./\\:]+$`)
	commandAssignment = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*=`)
	terminalApp       = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,30}$`)
)

// oscSignal only interprets metadata; terminal output never becomes input.
func oscSignal(body string) TerminalSignal {
	if shortText(body, terminalMaxOSC) != body {
		return TerminalSignal{}
	}
	code, rest, _ := strings.Cut(body, ";")
	switch code {
	case "0", "2":
		return TerminalSignal{Kind: "title", Title: CleanText(rest, 120)}
	case "7":
		if u, err := url.Parse(rest); err == nil && u.Scheme == "file" && utf8.ValidString(u.Path) {
			return TerminalSignal{Kind: "cwd", Cwd: u.Path}
		}
	case "9":
		if rest != "" && !strings.HasPrefix(rest, "4;") {
			return TerminalSignal{Kind: "attention", Message: CleanText(rest, 200)}
		}
	case "777":
		verb, more, _ := strings.Cut(rest, ";")
		if verb == "notify" {
			title, detail, _ := strings.Cut(more, ";")
			if detail != "" {
				title += ": " + detail
			}
			return TerminalSignal{Kind: "attention", Message: CleanText(title, 200)}
		}
	case AdarOSC:
		who, more, _ := strings.Cut(rest, ";")
		if who != "adar" {
			break
		}
		what, message, _ := strings.Cut(more, ";")
		switch what {
		case "command":
			return TerminalSignal{Kind: "command", Command: ShownCommand(message)}
		case "working", "asks", "notify", "finished", "idle":
			return TerminalSignal{Kind: "agent", What: TerminalSignalWhat(what), Message: CleanText(message, 200)}
		}
	case AgentStateOSC:
		fields := map[string]string{}
		for part := range strings.SplitSeq(rest, ":") {
			k, v, ok := strings.Cut(part, "=")
			if _, seen := fields[k]; ok && !seen {
				fields[k] = v
			}
		}
		what, ok := terminalAgentStates[fields["state"]]
		if !ok {
			break
		}
		sig := TerminalSignal{Kind: "agent", What: what}
		if what == "asks" && fields["kind"] == "permission" {
			sig.Message = "Waits for your approval"
		}
		if terminalApp.MatchString(fields["app"]) {
			sig.App = fields["app"]
		}
		return sig
	}
	return TerminalSignal{}
}

// SanitizeTerminalLaunchers keeps the well-formed launchers of v, decoded JSON: a valid id, not the shell's and not
// seen before, a name and a command on one line, at most MaxTerminalLaunchers of them. ok is false when v is no
// list.
func SanitizeTerminalLaunchers(v any) (launchers []TerminalLauncher, ok bool) {
	list, ok := v.([]any)
	if !ok {
		return nil, false
	}
	out := []TerminalLauncher{}
	seen := map[string]bool{ShellLauncher: true}
	for _, raw := range list {
		l, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		id, name, command := clipField(l["id"], 40), clipField(l["name"], 40), clipField(l["command"], 500)
		if !launcherIDRe.MatchString(id) || seen[id] || name == "" || command == "" || strings.ContainsAny(command, "\r\n\x00") {
			continue
		}
		seen[id] = true
		out = append(out, TerminalLauncher{ID: id, Name: name, Command: command})
		if len(out) >= MaxTerminalLaunchers {
			break
		}
	}
	return out, true
}

var launcherIDRe = regexp.MustCompile(`(?i)^[a-z0-9][a-z0-9_-]*$`)

// clipField is a string value trimmed and cut to n characters, "" for anything else.
func clipField(v any, n int) string {
	s, _ := v.(string)
	r := []rune(strings.TrimSpace(s))
	if len(r) > n {
		r = r[:n]
	}
	return string(r)
}

// AgentOfCommand returns the agent a command starts, by its first word ("claude --resume" → claude); "" for none.
func AgentOfCommand(command string) TerminalAgent {
	words := strings.Fields(command)
	if len(words) == 0 {
		return ""
	}
	first := words[0]
	base := TerminalAgent(first[strings.LastIndexAny(first, "/\\")+1:])
	if base == "claude" || base == "codex" {
		return base
	}
	return ""
}

// WSLDistroOf returns the distribution a \\wsl.localhost\… (or \\wsl$\…) folder is in; ok is false for any other
// folder.
func WSLDistroOf(folder string) (distro string, ok bool) {
	m := terminalWSLShare.FindStringSubmatch(strings.TrimSpace(folder))
	if m == nil {
		return "", false
	}
	return m[1], true
}

// PathInWSL returns a Windows path as a shell inside distro reaches it (the rule git follows there too): a drive is
// /mnt/<drive>, a path of its own share is that path; ok is false when it cannot (another distribution, a network
// share, a path that goes up with "..").
func PathInWSL(distro, p string) (path string, ok bool) {
	var parts []string
	var rest string
	if m := terminalWSLShare.FindStringSubmatch(strings.TrimSpace(p)); m != nil {
		if !strings.EqualFold(m[1], distro) {
			return "", false
		}
		rest = m[2]
	} else if m := terminalDrive.FindStringSubmatch(p); m != nil {
		parts = []string{"mnt", strings.ToLower(m[1])}
		rest = m[2]
	} else {
		return "", false
	}
	for _, s := range pathSegments.Split(rest, -1) {
		switch s {
		case "", ".":
			continue
		case "..":
			return "", false
		}
		parts = append(parts, s)
	}
	return "/" + strings.Join(parts, "/"), true
}

// TypedPathsOf returns what dropping files on a terminal types: their paths as the shell there reads them back
// whole (a space is "\ " in a POSIX shell, as other terminals type it, and quotes in PowerShell), one after another,
// with a space after the last so that typing goes on. Never a line end: a path with control characters in it is
// left out, as is one the shell cannot reach, and Left counts them. (The TS typedPaths: the name TypedPaths is the
// result's type.)
func TypedPathsOf(paths []string, style PathStyle) TypedPaths {
	var text strings.Builder
	left := len(paths)
	for _, p := range paths {
		if p == "" || controlText.MatchString(p) {
			continue
		}
		if style.Shell == "wsl" {
			var ok bool
			p, ok = PathInWSL(style.Distro, p)
			if !ok {
				continue
			}
		}
		if style.Shell == "powershell" {
			if !powershellPlain.MatchString(p) {
				p = "'" + strings.ReplaceAll(p, "'", "''") + "'"
			}
			text.WriteString(p)
		} else {
			for _, r := range p {
				if r <= 127 && !terminalPOSIXPlain.MatchString(string(r)) {
					text.WriteByte('\\')
				}
				text.WriteRune(r)
			}
		}
		text.WriteByte(' ')
		left--
	}
	return TypedPaths{Text: text.String(), Left: left}
}

// NewScan returns a reader of a terminal's output at its start.
func NewScan() *ScanState {
	return &ScanState{}
}

// CleanText returns text from a terminal, safe to show: no control characters, one line, cut to max characters
// (the TS default is 200).
func CleanText(s string, max int) string {
	if max <= 0 {
		return ""
	}
	s = controlText.ReplaceAllString(shortText(s, max*2), " ")
	return noticeText(s, max)
}

// ShownCommand returns a command line as a terminal's tab shows it: one line, cut, and without the variables set in
// front of it ("TOKEN=… npm test" → "npm test": they say little, and are the part most likely to be a secret).
func ShownCommand(line string) string {
	s := CleanText(line, 400)
	for {
		loc := commandAssignment.FindStringIndex(s)
		if loc == nil {
			break
		}
		i := loc[1]
		var quote byte
		for ; i < len(s); i++ {
			ch := s[i]
			if quote != 0 {
				if ch == quote {
					quote = 0
				} else if ch == '\\' && quote == '"' {
					i++
				}
				continue
			}
			if ch == ' ' {
				break
			}
			if ch == '\\' {
				i++
			} else if ch == '"' || ch == '\'' {
				quote = ch
			}
		}
		s = strings.TrimLeft(s[min(i, len(s)):], " ")
	}
	return shortText(s, 80)
}

// ScanOutput reads a chunk of a terminal's output for what Adar listens to: bells, titles, the folder,
// notifications and an agent's own messages, carrying st from one chunk to the next. Nothing is removed from the
// output (the terminal ignores the sequences it does not know).
func ScanOutput(st *ScanState, chunk string) []TerminalSignal {
	out := []TerminalSignal{}
	if st.Mode == terminalScanNormal && !strings.ContainsAny(chunk, "\a\x1b") {
		return out
	}
	// Collect bytes so an escape sequence can span arbitrary PTY reads.
	buf := []byte(st.Buf)
	finish := func() {
		if !st.Over {
			if sig := oscSignal(string(buf)); sig.Kind != "" {
				out = append(out, sig)
			}
		}
		buf = buf[:0]
		st.Mode = terminalScanNormal
	}
	for i := 0; i < len(chunk); i++ {
		c := chunk[i]
		switch st.Mode {
		case terminalScanNormal:
			if c == '\a' {
				out = append(out, TerminalSignal{Kind: "attention"})
			} else if c == 27 {
				st.Mode = terminalScanEscape
			}
		case terminalScanEscape:
			switch c {
			case ']':
				st.Mode = terminalScanOSC
				buf = buf[:0]
				st.Over = false
			case 'P', '_', '^', 'X':
				st.Mode = terminalScanString
			case 27:
			default:
				st.Mode = terminalScanNormal
			}
		case terminalScanOSC:
			switch {
			case c == '\a':
				finish()
			case c == 27:
				st.Mode = terminalScanOSCEscape
			case st.Over:
			case len(buf) >= terminalMaxOSC*3:
				st.Over = true
				buf = buf[:0]
			default:
				buf = append(buf, c)
			}
		case terminalScanOSCEscape:
			if c == '\\' {
				finish()
			} else {
				buf = buf[:0]
				st.Mode = terminalScanNormal
				if c == 27 {
					st.Mode = terminalScanEscape
				}
			}
		case terminalScanString:
			if c == 27 {
				st.Mode = terminalScanStringEscape
			}
		case terminalScanStringEscape:
			if c == '\\' {
				st.Mode = terminalScanNormal
			} else if c != 27 {
				st.Mode = terminalScanString
			}
		}
	}
	st.Buf = string(buf)
	if !st.Over && utf8.Valid(buf) && shortText(st.Buf, terminalMaxOSC) != st.Buf {
		st.Over = true
		st.Buf = ""
	}
	return out
}

// AfterSignal returns the state after a signal from the terminal's output (cur itself when nothing changes).
func AfterSignal(cur RunState, sig TerminalSignal) RunState {
	switch sig.Kind {
	case "agent":
		switch sig.What {
		case "working":
			return RunState{State: "working", By: "agent"}
		case "asks":
			return RunState{State: "needs-you", By: "agent", Message: sig.Message}
		case "finished":
			return RunState{State: "finished", By: "agent"}
		case "idle":
			return IdleRun
		case "notify":
			if cur.State == "working" || cur.State == "needs-you" {
				return RunState{State: "needs-you", By: "agent", Message: cmp.Or(sig.Message, cur.Message)}
			}
		}
	case "attention":
		if cur.By != "agent" || cur.State == "" {
			if terminalTurnEnded.MatchString(sig.Message) {
				return RunState{State: "finished", By: "bell"}
			}
			return RunState{State: "needs-you", By: "bell", Message: cmp.Or(sig.Message, cur.Message)}
		}
	}
	return cur
}

// TypedOf returns what the user typed, in what a terminal sends: without its focus and mouse reports.
func TypedOf(data string) string {
	if !strings.Contains(data, "\x1b[") {
		return data
	}
	return terminalReports.ReplaceAllString(data, "")
}

// AfterInput returns the state after the user typed into the terminal (moving to another pane or tab is no answer
// to anything).
func AfterInput(cur RunState, sent string) RunState {
	data := TypedOf(sent)
	if data == "" {
		return cur
	}
	switch cur.State {
	case "finished":
		return IdleRun
	case "needs-you":
		if cur.By == "agent" {
			return RunState{State: "working", By: "agent"}
		}
		if strings.Contains(data, "\r") {
			return IdleRun
		}
	case "working":
		if data == "\x1b" || data == "\x03" {
			return IdleRun
		}
	}
	return cur
}

// AfterSeen returns the state once the user looked at the terminal: "finished" and a bell are news only until seen.
func AfterSeen(cur RunState) RunState {
	if cur.State == "finished" || cur.State == "needs-you" && cur.By == "bell" {
		return IdleRun
	}
	return cur
}

// TopState returns the state several terminals show together (a tab's dot): the most urgent one; nil for none.
func TopState(states []AgentRunState) AgentRunState {
	var top AgentRunState
	for _, s := range states {
		if terminalUrgency[s] > terminalUrgency[top] {
			top = s
		}
	}
	return top
}

// GroupOwner returns the key of a tab group's terminals.
func GroupOwner(groupID string) string {
	return "group:" + groupID
}

// IsGroupOwner reports whether owner is a tab group's key rather than a repository's folder.
func IsGroupOwner(owner string) bool {
	return strings.HasPrefix(owner, "group:")
}
