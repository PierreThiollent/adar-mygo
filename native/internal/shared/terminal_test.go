package shared

import (
	"reflect"
	"strings"
	"testing"
)

func terminalScan(chunks ...string) []TerminalSignal {
	st := NewScan()
	var out []TerminalSignal
	for _, c := range chunks {
		out = append(out, ScanOutput(st, c)...)
	}
	return out
}

func terminalSignalsEqual(got, want []TerminalSignal) bool {
	return len(got) == 0 && len(want) == 0 || reflect.DeepEqual(got, want)
}

func terminalAgentSignal(what TerminalSignalWhat, message string) TerminalSignal {
	return TerminalSignal{Kind: TerminalSignalKindAgent, What: what, Message: message}
}

func terminalBell(message string) TerminalSignal {
	return TerminalSignal{Kind: TerminalSignalKindAttention, Message: message}
}

func TestScanOutput(t *testing.T) {
	title := func(s string) TerminalSignal { return TerminalSignal{Kind: TerminalSignalKindTitle, Title: s} }
	command := func(s string) TerminalSignal { return TerminalSignal{Kind: TerminalSignalKindCommand, Command: s} }
	codex := func(what TerminalSignalWhat, message string) TerminalSignal {
		return TerminalSignal{Kind: TerminalSignalKindAgent, What: what, Message: message, App: "codex"}
	}
	check := func(t *testing.T, chunks []string, want ...TerminalSignal) {
		t.Helper()
		if got := terminalScan(chunks...); !terminalSignalsEqual(got, want) {
			t.Errorf("scan(%q) = %+v, want %+v", chunks, got, want)
		}
	}
	in := func(chunks ...string) []string { return chunks }

	t.Run("hears a bell, but not the one that ends a sequence", func(t *testing.T) {
		check(t, in("done\x07"), terminalBell(""))
		check(t, in("\x1b]0;my title\x07"), title("my title"))
		check(t, in("plain text, colours \x1b[32mok\x1b[0m"))
	})

	t.Run("reads titles, the folder and notifications, whichever way the sequence ends", func(t *testing.T) {
		check(t, in("\x1b]2;vim README.md\x1b\\"), title("vim README.md"))
		check(t, in("\x1b]7;file://mac.local/Users/ana/My%20Projects/landing\x07"), TerminalSignal{Kind: TerminalSignalKindCwd, Cwd: "/Users/ana/My Projects/landing"})
		check(t, in("\x1b]9;Approval requested: npm test\x07"), terminalBell("Approval requested: npm test"))
		check(t, in("\x1b]777;notify;Build;finished in 3 s\x07"), terminalBell("Build: finished in 3 s"))
		// A progress bar is not a message.
		check(t, in("\x1b]9;4;1;40\x07"))
	})

	t.Run("reads an agent’s own messages, also when they arrive in pieces", func(t *testing.T) {
		check(t, in("\x1b]7717;adar;working\x07"), terminalAgentSignal(TerminalSignalWhatWorking, ""))
		check(t, in("out\x1b]77", "17;adar;notify;Claude needs your perm", "ission to use Bash\x07more"),
			terminalAgentSignal(TerminalSignalWhatNotify, "Claude needs your permission to use Bash"))
		check(t, in("\x1b", "]7717;adar;finished\x1b", "\\"), terminalAgentSignal(TerminalSignalWhatFinished, ""))
		check(t, in("\x1b]7717;someone-else;working\x07", "\x1b]7717;adar;dance\x07"))
	})

	t.Run("reads past long sequences and strings that are not its own without ringing", func(t *testing.T) {
		check(t, in("\x1b]52;c;"+strings.Repeat("A", 5000)+"\x07"))
		check(t, in("\x1bPq#0;2;0;0;0\x07#1~~\x1b\\", "after\x07"), terminalBell(""))
		check(t, in("\x1b_Gf=100;AAAA\x1b\\"))
	})

	t.Run("reads what the shell says it runs, and that it is back at its prompt", func(t *testing.T) {
		check(t, in("\x1b]7717;adar;command;npm run dev\x07"), command("npm run dev"))
		check(t, in("\x1b]7717;adar;command;echo a; echo b\x07"), command("echo a; echo b"))
		check(t, in("\x1b]7717;adar;command;\x07", "\x1b]7717;adar;command\x1b\\"), command(""), command(""))
		check(t, in("\x1b]7717;other;command;npm run dev\x07"))
	})

	t.Run("shows a command without the variables set in front of it", func(t *testing.T) {
		for in, want := range map[string]string{
			"npm run dev":             "npm run dev",
			"  git   log\t--oneline ": "git log --oneline",
			"TOKEN=abc123 npm test":   "npm test",
			"NODE_ENV=production API_KEY=\"a b c\" node server.js --port=3000": "node server.js --port=3000",
			"GREETING='it''s me' A=b\\ c ./run.sh x=1":                         "./run.sh x=1",
			// Nothing but a variable, or a quote never closed: nothing to show.
			"TOKEN=abc123":             "",
			"TOKEN=\"abc 123 npm test": "",
		} {
			if got := ShownCommand(in); got != want {
				t.Errorf("ShownCommand(%q) = %q, want %q", in, got, want)
			}
		}
		if got := ShownCommand("echo " + strings.Repeat("x", 300)); len([]rune(got)) != 80 {
			t.Errorf("a long command is shown as %d characters, want 80", len([]rune(got)))
		}
	})

	t.Run("reads what an agent says about itself with OSC 7501, as Codex does", func(t *testing.T) {
		check(t, in("\x1b]7501;state=working:app=codex\x07"), codex(TerminalSignalWhatWorking, ""))
		check(t, in("\x1b]7501;state=blocked:app=codex:kind=permission\x07"), codex(TerminalSignalWhatAsks, "Waits for your approval"))
		check(t, in("\x1b]7501;state=done:app=codex\x07", "\x1b]7501;state=idle:app=codex\x1b\\", "\x1b]7501;state=clear\x07"),
			codex(TerminalSignalWhatFinished, ""), codex(TerminalSignalWhatIdle, ""), terminalAgentSignal(TerminalSignalWhatIdle, ""))
		// Claude Code only asks whether the terminal takes it; states it does not know, and odd names, say nothing more.
		check(t, in("\x1b]7501;?\x07", "\x1b]7501;state=constructor\x07", "\x1b]7501;state=thinking:app=codex\x07"))
		check(t, in("\x1b]7501;state=working:app=Some App\x07"), terminalAgentSignal(TerminalSignalWhatWorking, ""))
	})

	t.Run("cleans what it shows", func(t *testing.T) {
		if got := CleanText("  two\twords\x1b[31m\x00 here  ", 200); got != "two words [31m here" {
			t.Errorf("CleanText = %q", got)
		}
		if got := CleanText(strings.Repeat("x", 500), 200); len(got) != 200 {
			t.Errorf("CleanText of 500 x = %d characters, want 200", len(got))
		}
	})
}

func TestFilesDroppedOnATerminal(t *testing.T) {
	posix := PathStyle{Shell: PathShellPOSIX}
	ps := PathStyle{Shell: PathShellPowerShell}
	wsl := PathStyle{Shell: PathShellWSL, Distro: "Ubuntu"}
	typed := func(t *testing.T, paths []string, style PathStyle, want TypedPaths) {
		t.Helper()
		if got := TypedPathsOf(paths, style); got != want {
			t.Errorf("TypedPathsOf(%q, %s) = %+v, want %+v", paths, style.Shell, got, want)
		}
	}
	text := func(t *testing.T, paths []string, style PathStyle, want string) {
		t.Helper()
		if got := TypedPathsOf(paths, style).Text; got != want {
			t.Errorf("TypedPathsOf(%q, %s).Text = %q, want %q", paths, style.Shell, got, want)
		}
	}

	t.Run("types their paths as a POSIX shell reads them back whole", func(t *testing.T) {
		typed(t, []string{"/Users/ana/Desktop/shot.png"}, posix, TypedPaths{Text: "/Users/ana/Desktop/shot.png "})
		text(t, []string{"/Users/ana/Desktop/Screenshot 2026-11-25 at 10.12.33.png"}, posix, "/Users/ana/Desktop/Screenshot\\ 2026-11-25\\ at\\ 10.12.33.png ")
		// Letters of any alphabet stay as they are; what a shell would act on goes behind a backslash.
		text(t, []string{"/tmp/Captura de pantalla (1) año's $HOME & `x`!.png"}, posix, "/tmp/Captura\\ de\\ pantalla\\ \\(1\\)\\ año\\'s\\ \\$HOME\\ \\&\\ \\`x\\`\\!.png ")
		text(t, []string{"/tmp/a;b|c>d<e*f?g[h]{i}#j\"k\\l"}, posix, "/tmp/a\\;b\\|c\\>d\\<e\\*f\\?g\\[h\\]\\{i\\}\\#j\\\"k\\\\l ")
		// Several: one after another, and typing goes on after the last.
		typed(t, []string{"/a/b.png", "/c d/e.txt"}, posix, TypedPaths{Text: "/a/b.png /c\\ d/e.txt "})
	})

	t.Run("never types a line end: a path with control characters, or none, is left out", func(t *testing.T) {
		typed(t, []string{"", "/tmp/evil\nrm -rf x", "/tmp/esc\x1b[201~", "/tmp/c1\xc2\x9b", "/ok"}, posix, TypedPaths{Text: "/ok ", Left: 4})
		typed(t, []string{""}, posix, TypedPaths{Left: 1})
		typed(t, nil, posix, TypedPaths{})
		for _, style := range []PathStyle{posix, ps, wsl} {
			text(t, []string{"C:\\a\r\nb", "/a\tb"}, style, "")
		}
	})

	t.Run("quotes for PowerShell, and turns Windows paths into the ones a WSL shell reaches", func(t *testing.T) {
		text(t, []string{"C:\\Users\\ana\\shot.png"}, ps, "C:\\Users\\ana\\shot.png ")
		text(t, []string{"C:\\Users\\ana\\My Pictures\\it's.png"}, ps, "'C:\\Users\\ana\\My Pictures\\it''s.png' ")

		text(t, []string{"C:\\Users\\ana\\My Pictures\\shot.png", "\\\\wsl.localhost\\Ubuntu\\home\\ana\\a b.png"}, wsl, "/mnt/c/Users/ana/My\\ Pictures/shot.png /home/ana/a\\ b.png ")
		// Another distribution's files and network shares are not there.
		typed(t, []string{"\\\\wsl.localhost\\Debian\\home\\ana\\a.png", "\\\\server\\share\\a.png", "/home/ana/a.png"}, wsl, TypedPaths{Left: 3})

		for in, want := range map[string]string{
			"\\\\wsl.localhost\\Ubuntu\\home\\ana\\repo": "Ubuntu",
			"\\\\wsl$\\Ubuntu-22.04":                     "Ubuntu-22.04",
			"C:\\code\\repo":                             "",
			"/home/ana/repo":                             "",
		} {
			if got, ok := WSLDistroOf(in); got != want || ok != (want != "") {
				t.Errorf("WSLDistroOf(%q) = %q, %v; want %q", in, got, ok, want)
			}
		}
		for _, c := range []struct{ distro, p, want string }{
			{"Ubuntu", "D:\\", "/mnt/d"},
			{"ubuntu", "//wsl.localhost/Ubuntu/home/ana", "/home/ana"},
			{"Ubuntu", "C:\\a\\..\\b", ""},
		} {
			if got, ok := PathInWSL(c.distro, c.p); got != c.want || ok != (c.want != "") {
				t.Errorf("PathInWSL(%q, %q) = %q, %v; want %q", c.distro, c.p, got, ok, c.want)
			}
		}
	})
}

func TestTheStateOfATerminal(t *testing.T) {
	agent := terminalAgentSignal
	run := func(sigs ...TerminalSignal) RunState {
		st := IdleRun
		for _, s := range sigs {
			st = AfterSignal(st, s)
		}
		return st
	}
	scanRun := func(chunks ...string) RunState { return run(terminalScan(chunks...)...) }
	is := func(t *testing.T, name string, got, want RunState) {
		t.Helper()
		if got != want {
			t.Errorf("%s: got %+v, want %+v", name, got, want)
		}
	}
	stateIs := func(t *testing.T, name string, got RunState, want AgentRunState) {
		t.Helper()
		if got.State != want {
			t.Errorf("%s: state %q, want %q", name, got.State, want)
		}
	}
	working := RunState{State: AgentRunStateWorking, By: RunStateByAgent}

	t.Run("follows an agent through a turn", func(t *testing.T) {
		is(t, "working", run(agent(TerminalSignalWhatWorking, "")), working)
		is(t, "notify", run(agent(TerminalSignalWhatWorking, ""), agent(TerminalSignalWhatNotify, "Claude needs your permission to use Bash")),
			RunState{State: AgentRunStateNeedsYou, Message: "Claude needs your permission to use Bash", By: RunStateByAgent})
		asks := run(agent(TerminalSignalWhatWorking, ""), agent(TerminalSignalWhatAsks, ""))
		if asks.State != AgentRunStateNeedsYou || asks.By != RunStateByAgent {
			t.Errorf("asks: %+v", asks)
		}
		stateIs(t, "finished", run(agent(TerminalSignalWhatWorking, ""), agent(TerminalSignalWhatFinished, "")), AgentRunStateFinished)
		is(t, "idle", run(agent(TerminalSignalWhatWorking, ""), agent(TerminalSignalWhatFinished, ""), agent(TerminalSignalWhatIdle, "")), IdleRun)
	})

	t.Run("follows Codex through a turn and an approval, whatever its bell says", func(t *testing.T) {
		// It rings just before it says it is done or waits (its own notifications): what it says counts.
		is(t, "done", scanRun("\x1b]7501;state=working:app=codex\x07", "\x07", "\x1b]7501;state=done:app=codex\x07"),
			RunState{State: AgentRunStateFinished, By: RunStateByAgent})
		waits := scanRun("\x1b]7501;state=working:app=codex\x07", "\x07", "\x1b]7501;state=blocked:app=codex:kind=permission\x07")
		is(t, "blocked", waits, RunState{State: AgentRunStateNeedsYou, Message: "Waits for your approval", By: RunStateByAgent})
		// Looking at it is no answer; a key is.
		is(t, "seen", AfterSeen(waits), waits)
		is(t, "answered", AfterInput(waits, "y"), working)
		// Starting up, it works a moment and then waits for a prompt.
		is(t, "starting", scanRun("\x1b]7501;state=idle:app=codex\x07", "\x1b]7501;state=working:app=codex\x07", "\x1b]7501;state=idle:app=codex\x07"), IdleRun)
	})

	t.Run("takes no focus or mouse report for an answer", func(t *testing.T) {
		asks := RunState{State: AgentRunStateNeedsYou, Message: "Permission to use Bash", By: RunStateByAgent}
		done := RunState{State: AgentRunStateFinished, By: RunStateByAgent}
		bell := RunState{State: AgentRunStateNeedsYou, By: RunStateByBell}
		// What xterm sends when the pane takes or loses the keyboard, and for the mouse, when the program asked for it.
		for _, report := range []string{"\x1b[I", "\x1b[O", "\x1b[O\x1b[I", "\x1b[<0;12;5M", "\x1b[<64;3;9m", "\x1b[M !!"} {
			for _, st := range []RunState{asks, done, bell} {
				is(t, "report "+report, AfterInput(st, report), st)
			}
		}
		// What is typed along with a report still counts.
		is(t, "typed with a report", AfterInput(asks, "\x1b[I1"), working)
		is(t, "enter with a report", AfterInput(bell, "\x1b[O\r"), IdleRun)
		if got := TypedOf("\x1b[Ihello\x1b[O"); got != "hello" {
			t.Errorf("TypedOf = %q, want hello", got)
		}
		// Keys stay: an arrow, Esc, Shift-Tab.
		if got := TypedOf("\x1b[A\x1b\x1b[Z"); got != "\x1b[A\x1b\x1b[Z" {
			t.Errorf("TypedOf(keys) = %q", got)
		}
	})

	t.Run("takes \"it waits for you\" only in the middle of a turn", func(t *testing.T) {
		// After finishing, agents remind that they wait for a prompt: still finished.
		stateIs(t, "reminder", run(agent(TerminalSignalWhatWorking, ""), agent(TerminalSignalWhatFinished, ""), agent(TerminalSignalWhatNotify, "Claude is waiting for your input")), AgentRunStateFinished)
		is(t, "notify alone", run(agent(TerminalSignalWhatNotify, "")), IdleRun)
	})

	t.Run("lets a bell ask for attention where no agent reports its state", func(t *testing.T) {
		is(t, "bell", run(terminalBell("Build finished")), RunState{State: AgentRunStateNeedsYou, Message: "Build finished", By: RunStateByBell})
		// Codex's notification for the end of a turn means finished; its others ask for the user.
		is(t, "turn complete", run(terminalBell("Agent turn complete")), RunState{State: AgentRunStateFinished, By: RunStateByBell})
		approval := run(terminalBell("Approval requested: npm test"))
		if approval.State != AgentRunStateNeedsYou || approval.Message != "Approval requested: npm test" {
			t.Errorf("approval: %+v", approval)
		}
		is(t, "turn complete seen", AfterSeen(run(terminalBell("Agent turn complete"))), IdleRun)
		// An agent that says what it does needs no bell to repeat it.
		w := run(agent(TerminalSignalWhatWorking, ""))
		is(t, "bell while working", AfterSignal(w, terminalBell("")), w)
	})

	t.Run("moves on when the user answers, interrupts or looks", func(t *testing.T) {
		asked := run(agent(TerminalSignalWhatWorking, ""), agent(TerminalSignalWhatAsks, ""))
		// One key answers an agent's menu; a bell waits for a whole line.
		for _, key := range []string{"2", "\r"} {
			if got := AfterInput(asked, key); got.State != AgentRunStateWorking || got.By != RunStateByAgent {
				t.Errorf("answer %q: %+v", key, got)
			}
		}
		stateIs(t, "one letter after a bell", AfterInput(run(terminalBell("")), "l"), AgentRunStateNeedsYou)
		is(t, "a line after a bell", AfterInput(run(terminalBell("")), "ls\r"), IdleRun)
		is(t, "Esc interrupts", AfterInput(run(agent(TerminalSignalWhatWorking, "")), "\x1b"), IdleRun)
		// An arrow key starts with Esc and interrupts nothing.
		stateIs(t, "an arrow", AfterInput(run(agent(TerminalSignalWhatWorking, "")), "\x1b[A"), AgentRunStateWorking)
		is(t, "typing after finished", AfterInput(run(agent(TerminalSignalWhatWorking, ""), agent(TerminalSignalWhatFinished, "")), "n"), IdleRun)

		is(t, "finished seen", AfterSeen(run(agent(TerminalSignalWhatWorking, ""), agent(TerminalSignalWhatFinished, ""))), IdleRun)
		is(t, "bell seen", AfterSeen(run(terminalBell(""))), IdleRun)
		// What an agent asked stays until answered.
		is(t, "asked seen", AfterSeen(asked), asked)
		stateIs(t, "working seen", AfterSeen(run(agent(TerminalSignalWhatWorking, ""))), AgentRunStateWorking)
	})

	t.Run("shows the most urgent state of several terminals", func(t *testing.T) {
		// "" stands for the TS null and undefined.
		for _, c := range []struct {
			in   []AgentRunState
			want AgentRunState
		}{
			{[]AgentRunState{AgentRunStateWorking, "", AgentRunStateFinished}, AgentRunStateFinished},
			{[]AgentRunState{AgentRunStateFinished, AgentRunStateNeedsYou, AgentRunStateWorking}, AgentRunStateNeedsYou},
			{[]AgentRunState{"", ""}, ""},
		} {
			if got := TopState(c.in); got != c.want {
				t.Errorf("TopState(%q) = %q, want %q", c.in, got, c.want)
			}
		}
	})
}

func TestLaunchersAndNotices(t *testing.T) {
	t.Run("keeps well-formed launchers only", func(t *testing.T) {
		l := func(id, name, command string) map[string]any {
			return map[string]any{"id": id, "name": name, "command": command}
		}
		got, ok := SanitizeTerminalLaunchers([]any{
			l("claude", " Claude Code ", "claude"),
			l("claude", "Twice", "claude"),
			l("shell", "Reserved", "zsh"),
			l("bad id", "x", "x"),
			l("two", "Two lines", "a\nb"),
			l("aider", "Aider", "aider --model sonnet"),
			"nonsense",
		})
		want := []TerminalLauncher{{ID: "claude", Name: "Claude Code", Command: "claude"}, {ID: "aider", Name: "Aider", Command: "aider --model sonnet"}}
		if !ok || !reflect.DeepEqual(got, want) {
			t.Errorf("got %+v, %v; want %+v", got, ok, want)
		}
		if got, ok := SanitizeTerminalLaunchers("claude"); ok {
			t.Errorf("a string: %+v, want refused", got)
		}
	})

	t.Run("knows the agent a command starts", func(t *testing.T) {
		for in, want := range map[string]TerminalAgent{"claude --resume": TerminalAgentClaude, "/opt/homebrew/bin/codex": TerminalAgentCodex, "npx claude": ""} {
			if got := AgentOfCommand(in); got != want {
				t.Errorf("AgentOfCommand(%q) = %q, want %q", in, got, want)
			}
		}
	})

	t.Run("validates a notice from the UI", func(t *testing.T) {
		notice := func(change func(n, open map[string]any)) map[string]any {
			open := map[string]any{"owner": "/p/landing", "id": "t1-abc"}
			n := map[string]any{"title": "Claude Code needs you", "subtitle": "Basoa › landing", "body": "", "open": open}
			if change != nil {
				change(n, open)
			}
			return n
		}
		want := TerminalNotice{Title: "Claude Code needs you", Subtitle: "Basoa › landing", Open: TerminalNoticeOpen{Owner: "/p/landing", ID: "t1-abc"}}
		if got, ok := ParseTerminalNotice(notice(nil)); !ok || got != want {
			t.Errorf("got %+v, %v; want %+v", got, ok, want)
		}
		if got, ok := ParseTerminalNotice(notice(func(_, o map[string]any) { o["owner"] = ""; o["id"] = "t1" })); ok {
			t.Errorf("no owner: %+v, want refused", got)
		}
		if got, ok := ParseTerminalNotice(notice(func(n, _ map[string]any) { n["title"] = 3 })); ok {
			t.Errorf("title 3: %+v, want refused", got)
		}
	})
}
