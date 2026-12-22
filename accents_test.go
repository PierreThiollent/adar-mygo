package main

import (
	"os"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/PierreThiollent/adar-mygo/internal/backend"
	"github.com/PierreThiollent/adar-mygo/internal/shared"
	"github.com/egoist/mygo/ui"
)

// accents.test.ts: the accents the Mac offers for a held letter, and what each key does while they are offered.

func TestAccents(t *testing.T) {
	letter := func(l string) accentKey {
		return accentKey{key: ui.KeyA + ui.Key(strings.ToLower(l)[0]-'a'), letter: l, plain: true}
	}
	held := func(l string) accentKey {
		k := letter(l)
		k.repeat = true
		return k
	}
	digit := func(n int) accentKey { return accentKey{key: ui.Key1 + ui.Key(n-1), digit: n, plain: true} }
	named := func(k ui.Key) accentKey { return accentKey{key: k, plain: true} }

	t.Run("offers the Mac's accents, in its order", func(t *testing.T) {
		at := func(l string, n int) string { return string([]rune(letterAccents[l])[n-1]) }
		// The ones Spanish and French need, at the numbers the Mac gives them.
		eq(t, "ñ", at("n", 1), "ñ")
		eq(t, "à", at("a", 1), "à")
		eq(t, "á", at("a", 2), "á")
		eq(t, "é", at("e", 2), "é")
		eq(t, "í", at("i", 3), "í")
		eq(t, "ó", at("o", 4), "ó")
		eq(t, "ú", at("u", 4), "ú")
		eq(t, "ü", at("u", 2), "ü")
		eq(t, "ç", at("c", 1), "ç")
		eq(t, "x", letterAccents["x"], "")
		// None twice; an uppercase letter offers the uppercase of its lowercase one's (ß has none).
		for l, list := range letterAccents {
			seen := map[rune]bool{}
			for _, r := range list {
				if seen[r] {
					t.Errorf("%s: %c twice", l, r)
				}
				seen[r] = true
			}
			if l == strings.ToLower(l) && l != "s" {
				eq(t, l, letterAccents[strings.ToUpper(l)], strings.ToUpper(list))
			}
			if utf8.RuneCountInString(list) > 9 {
				t.Errorf("%s: more accents than digits", l)
			}
		}
	})

	t.Run("offers them on the repeat of a held letter, and only then", func(t *testing.T) {
		eq(t, "held", stepAccents(nil, "t1", held("n"), true), accentStep{action: accentOpen, menu: &accentMenu{id: "t1", base: "n", options: []rune("ñń"), at: -1}})
		// The first press types the letter; with the setting off, or a key without accents, a held key repeats.
		eq(t, "first press", stepAccents(nil, "t1", letter("n"), true), accentStep{})
		eq(t, "off", stepAccents(nil, "t1", held("n"), false), accentStep{})
		eq(t, "no accents", stepAccents(nil, "t1", held("j"), true), accentStep{})
		control := held("n")
		control.plain = false
		eq(t, "with Control", stepAccents(nil, "t1", control, true), accentStep{})
	})

	t.Run("chooses by number, or by the arrows and Enter; Esc or any other key leave the letter", func(t *testing.T) {
		menu := func(at int) *accentMenu {
			return &accentMenu{id: "t1", base: "a", options: []rune(letterAccents["a"]), at: at}
		}
		step := func(at int, k accentKey) accentStep { return stepAccents(menu(at), "t1", k, true) }
		// The held key goes on repeating: nothing more is typed.
		eq(t, "repeat", step(-1, held("a")), accentStep{action: accentSwallow})
		eq(t, "2", step(-1, digit(2)), accentStep{action: accentChoose, text: "á"})
		eq(t, "9", step(-1, digit(9)), accentStep{action: accentClosePass})
		eq(t, "right", step(-1, named(ui.KeyRight)), accentStep{action: accentMove, menu: menu(0)})
		eq(t, "left", step(-1, named(ui.KeyLeft)), accentStep{action: accentMove, menu: menu(7)})
		eq(t, "right from the last", step(7, named(ui.KeyRight)), accentStep{action: accentMove, menu: menu(0)})
		eq(t, "left from the first", step(0, named(ui.KeyLeft)), accentStep{action: accentMove, menu: menu(7)})
		eq(t, "enter", step(1, named(ui.KeyEnter)), accentStep{action: accentChoose, text: "á"})
		// Enter with none reached is a new line; Esc only closes.
		eq(t, "enter, none reached", step(-1, named(ui.KeyEnter)), accentStep{action: accentClosePass})
		eq(t, "esc", step(-1, named(ui.KeyEscape)), accentStep{action: accentClose})
		eq(t, "x", step(-1, letter("x")), accentStep{action: accentClosePass})
		eq(t, "shift", step(-1, accentKey{plain: true}), accentStep{})
		command := digit(1)
		command.plain = false
		eq(t, "command", step(-1, command), accentStep{action: accentClosePass})
		// A key in another terminal: the offer goes.
		eq(t, "elsewhere", stepAccents(menu(-1), "t2", digit(2), true), accentStep{action: accentClosePass})
	})

	t.Run("reads the case of the letter typed, and a French keyboard's digits", func(t *testing.T) {
		eq(t, "caps lock", accentKeyOf(ui.KeyEvent{Key: ui.KeyE, Repeat: true}, "E").letter, "E")
		eq(t, "shift", accentKeyOf(ui.KeyEvent{Key: ui.KeyE, Mods: ui.Shift}, "").letter, "E")
		eq(t, "lower", accentKeyOf(ui.KeyEvent{Key: ui.KeyE}, "x").letter, "e")
		eq(t, "é's key", accentKeyOf(ui.KeyEvent{Key: ui.KeyUnknown, Physical: ui.Key2}, "e").digit, 2)
	})
}

func TestAccentsInATerminal(t *testing.T) {
	if _, err := os.Stat("/bin/cat"); err != nil {
		t.Skip("no /bin/cat")
	}
	t.Setenv("SHELL", "/bin/sh")
	repo := realTempDir(t)
	if _, err := runTestGit(repo, "init", "-q", "-b", "main"); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(dir+"/trusted.json", []byte(`{"version":1,"repos":[`+quoted(repo)+`]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	events := make(chan shared.AdarEvent, 4096)
	b := backend.New(backend.Options{UserDataDir: dir, AppVersion: "0.9.0", Platform: &testPlatform{}, Emit: func(ev shared.AdarEvent) { events <- ev }})
	t.Cleanup(func() { b.Close() })
	a := newApp(b)
	a.load()
	info := a.info.Peek()
	info.PressAndHold = true
	a.info.Set(info)
	tt := ui.NewTester(a.view, 1440, 900)
	frame := func() {
		for len(events) > 0 {
			a.onEvent(<-events)
		}
		tt.Frame()
	}
	a.openRepo(repo)
	frame()
	a.setTerminalView(repo, shared.TerminalViewModeTerminal)
	a.openTerminal(repo, repo, "", "")
	frame()
	id := a.terms.currentTerminal(repo)
	e := a.termObjs[id]
	if e == nil {
		t.Fatal("no terminal")
	}
	shows := func(text string) {
		t.Helper()
		for deadline := time.Now().Add(10 * time.Second); !strings.Contains(e.term.Text(), text); {
			if time.Now().After(deadline) {
				t.Fatalf("no %q in %q", text, e.term.Text())
			}
			time.Sleep(20 * time.Millisecond)
			frame()
		}
	}
	tt.Type("echo caf")
	shows("echo caf")
	tt.KeyPress(0, ui.KeyE)
	tt.Type("e")
	shows("echo cafe")
	tt.KeyRepeat(0, ui.KeyE)
	tt.KeyRepeat(0, ui.KeyE)
	for range 3 {
		frame()
	}
	shot(t, tt, "terminal-accents")
	if m := a.accents.Peek(); m == nil || m.base != "e" {
		t.Fatalf("no accents offered: %+v", m)
	}
	letter := a.accentAt.Peek()
	// The first line has no room over it: they show just under.
	if r, ok := tt.Find("è"); !ok || r.Y < letter.Y+letter.H || r.Y > letter.Y+letter.H+20 || max(r.X-letter.X, letter.X-r.X) > 20 {
		t.Errorf("the accents are not by the letter: %+v, %+v", r, letter)
	}
	tt.KeyRelease(0, ui.KeyE)
	tt.KeyPress(0, ui.Key2)
	frame()
	shows("echo café")
	if a.accents.Peek() != nil {
		t.Error("the accents still show")
	}
	// A click chooses too.
	tt.KeyPress(0, ui.KeyU)
	tt.Type("u")
	shows("caféu")
	tt.KeyRepeat(0, ui.KeyU)
	for range 3 {
		frame()
	}
	if err := tt.Click("ü"); err != nil {
		t.Fatal(err)
	}
	frame()
	shows("caféü")
	// Turned off, a held key repeats.
	settings := a.settings.Peek()
	settings.TerminalPressAndHold = false
	a.settings.Set(settings)
	tt.KeyRepeat(0, ui.KeyU)
	frame()
	if a.accents.Peek() != nil {
		t.Error("accents offered with the setting off")
	}
}
