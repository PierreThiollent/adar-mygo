package terminal

import (
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// The smallest PNG there is: one transparent pixel.
var png1 = []byte{0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a, 0x00, 0x00, 0x00, 0x0d, 0x49, 0x48, 0x44, 0x52, 0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01, 0x08, 0x06, 0x00, 0x00, 0x00, 0x1f, 0x15, 0xc4, 0x89, 0x00, 0x00, 0x00, 0x0d, 0x49, 0x44, 0x41, 0x54, 0x78, 0x9c, 0x63, 0x60, 0x00, 0x00, 0x00, 0x02, 0x00, 0x01, 0xe2, 0x21, 0xbc, 0x33, 0x00, 0x00, 0x00, 0x00, 0x49, 0x45, 0x4e, 0x44, 0xae, 0x42, 0x60, 0x82}

func code(err error) shared.AdarErrorCode {
	var e *shared.AdarError
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

func TestFilesATerminalLinksTo(t *testing.T) {
	dir, _ := filepath.EvalSymlinks(t.TempDir())
	at := func(name string) string { return filepath.Join(dir, name) }
	mustDo := func(err error) {
		if err != nil {
			t.Fatal(err)
		}
	}
	mustDo(os.WriteFile(at("pic.png"), png1, 0o644))
	mustDo(os.WriteFile(at("guía.html"), []byte("<!doctype html><title>x</title>"), 0o644))
	mustDo(os.WriteFile(at("notes.txt"), []byte("hello"), 0o644))
	mustDo(os.WriteFile(at("run.sh"), []byte("#!/bin/sh\necho ran\n"), 0o755))
	mustDo(os.Mkdir(at("folder.png"), 0o755))
	if err := os.Symlink(at("pic.png"), at("link.png")); err != nil {
		t.Skip("no symbolic links:", err)
	}
	// A link named like a web page that leads to a script.
	mustDo(os.Symlink(at("run.sh"), at("trap.html")))
	f, err := os.Create(at("huge.png"))
	mustDo(err)
	mustDo(f.Truncate(MaxImageBytes + 1))
	f.Close()

	t.Run("reads a picture to show it, and nothing else", func(t *testing.T) {
		img, ok := ReadTerminalImage(at("pic.png"))
		if want := (shared.TerminalImage{URL: "data:image/png;base64," + base64.StdEncoding.EncodeToString(png1), Size: int64(len(png1))}); !ok || img != want {
			t.Errorf("got %+v, %v", img, ok)
		}
		if linked, ok := ReadTerminalImage(at("link.png")); !ok || linked != img {
			t.Errorf("link %+v", linked)
		}
		// The TS test also refuses 42: Go's types rule it out.
		for _, p := range []string{at("guía.html"), at("notes.txt"), at("folder.png"), at("missing.png"), at("huge.png"), "pic.png", "", at("pic.png") + "\x00"} {
			if got, ok := ReadTerminalImage(p); ok {
				t.Errorf("%s: %+v", p, got)
			}
		}
	})

	t.Run("opens pictures, web pages and PDFs with their app, never a program or a script", func(t *testing.T) {
		if got, err := OpenableFile(at("guía.html")); err != nil || got != at("guía.html") {
			t.Errorf("html %q, %v", got, err)
		}
		if got, err := OpenableFile(at("link.png")); err != nil || got != at("pic.png") {
			t.Errorf("link %q, %v", got, err)
		}
		for _, p := range []string{at("notes.txt"), at("trap.html"), at("run.sh"), at("folder.png"), "guía.html"} {
			if _, err := OpenableFile(p); code(err) != shared.CodeInvalidArgument {
				t.Errorf("%s: %v", p, err)
			}
		}
		if _, err := OpenableFile(at("missing.html")); code(err) != shared.CodeNotFound {
			t.Errorf("missing: %v", err)
		}
	})
}

func TestQuittingWithNoWindow(t *testing.T) {
	terminal := func(over func(*shared.TerminalInfo)) shared.TerminalInfo {
		ti := shared.TerminalInfo{ID: "t1", Owner: "/Users/ana/Projects/landing", Cwd: "/Users/ana/Projects/landing", Launcher: "claude", Name: "Claude Code", Process: "claude", Busy: true}
		if over != nil {
			over(&ti)
		}
		return ti
	}
	// Monday 30 November 2026, 18:31.
	now := time.Date(2026, 11, 30, 18, 31, 0, 0, time.Local)

	t.Run("asks nothing when no agent has anything set for later", func(t *testing.T) {
		if q := QuitQuestion(nil, now, "en-GB"); q != "" {
			t.Errorf("got %q", q)
		}
		shell := terminal(func(ti *shared.TerminalInfo) { ti.ID, ti.Name, ti.Process, ti.Launcher = "t2", "", "npm", "shell" })
		if q := QuitQuestion([]shared.TerminalInfo{terminal(nil), shell}, now, "en-GB"); q != "" {
			t.Errorf("got %q", q)
		}
	})

	t.Run("names what each terminal would lose, and where", func(t *testing.T) {
		since := now.UnixMilli()
		text := QuitQuestion([]shared.TerminalInfo{
			terminal(func(ti *shared.TerminalInfo) {
				ti.Reminders = []shared.TerminalReminder{{ReminderSeen: shared.ReminderSeen{ID: "a1", Schedule: "0 9 1 12 *"}, Since: since}}
			}),
			terminal(func(ti *shared.TerminalInfo) { ti.ID = "t2" }),
			terminal(func(ti *shared.TerminalInfo) {
				ti.ID, ti.Owner, ti.Name = "t3", "group:g1", ""
				ti.Reminders = []shared.TerminalReminder{{ReminderSeen: shared.ReminderSeen{ID: "b2", Schedule: "*/5 * * * *", Recurring: true}, Since: since}}
			}),
		}, now, "en-GB")
		want := "Its terminals end with it. This would be lost:\n\n• A reminder for tomorrow at 9:00, set by Claude Code in landing\n• A repeating task (next: today at 18:35), set by an agent in a tab group\n\n" +
			"What an agent set for later comes back when its session is resumed in time (claude --resume)."
		if text != want {
			t.Errorf("got %q", text)
		}
	})
}
