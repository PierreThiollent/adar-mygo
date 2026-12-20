package main

import (
	"golang.org/x/text/unicode/norm"
	"strings"
	"testing"
)

// TestAccentsOfAHeldLetter covers accents of a held letter.
func TestAccentsOfAHeldLetter(t *testing.T) {
	t.Run("offers the Mac’s accents, in its order", func(t *testing.T) {
		for _, tc := range []struct {
			key  string
			i    int
			want string
		}{{"n", 0, "ñ"}, {"a", 1, "á"}, {"e", 1, "é"}, {"i", 2, "í"}, {"o", 3, "ó"}, {"u", 3, "ú"}, {"u", 1, "ü"}} {
			got := accentsOf(tc.key)
			if len(got) <= tc.i || got[tc.i] != tc.want {
				t.Errorf("%s[%d]: %v", tc.key, tc.i, got)
			}
		}
		eq(t, "N", accentsOf("N"), []string{"Ñ", "Ń"})
		eq(t, "x", len(accentsOf("x")), 0)
		eq(t, "constructor", len(accentsOf("constructor")), 0)
		for k, list := range terminalAccents {
			seen := map[rune]bool{}
			for _, r := range list {
				if r > 0xffff || !norm.NFC.IsNormalString(string(r)) || seen[r] {
					t.Errorf("invalid accent %c for %s", r, k)
				}
				seen[r] = true
			}
			if k == strings.ToLower(k) && k != "s" {
				eq(t, k, terminalAccents[strings.ToUpper(k)], strings.ToUpper(list))
			}
		}
	})
	t.Run("offers them on the repeat of a held letter, and only then", func(t *testing.T) {
		held := accentKey{key: "n", repeat: true}
		eq(t, "open", accentStep(nil, "t1", held, true), accentResult{kind: "open", menu: &accentMenu{id: "t1", base: "n", options: []string{"ñ", "ń"}, at: -1}})
		eq(t, "disabled", accentStep(nil, "t1", held, false), accentResult{kind: "pass"})
		for _, ev := range []accentKey{{key: "n"}, {key: "j", repeat: true}, {key: "n", repeat: true, ctrl: true}, {key: "n", repeat: true, meta: true}, {key: "n", repeat: true, alt: true}, {key: "n", repeat: true, composing: true}, {key: "n", up: true}} {
			eq(t, ev.key, accentStep(nil, "t1", ev, true), accentResult{kind: "pass"})
		}
	})
	t.Run("chooses by number, or by the arrows and Enter; Esc or any other key leave the letter", func(t *testing.T) {
		for _, tc := range []struct {
			id   string
			at   int
			ev   accentKey
			want accentResult
		}{
			{"t1", -1, accentKey{key: "a", repeat: true}, accentResult{kind: "swallow"}},
			{"t1", -1, accentKey{key: "2"}, accentResult{kind: "choose", text: "á"}},
			{"t1", -1, accentKey{key: "9"}, accentResult{kind: "close", pass: true}},
			{"t1", -1, accentKey{key: "ArrowRight"}, accentResult{kind: "move", at: 0}},
			{"t1", -1, accentKey{key: "ArrowLeft"}, accentResult{kind: "move", at: 7}},
			{"t1", 7, accentKey{key: "ArrowRight"}, accentResult{kind: "move", at: 0}},
			{"t1", 1, accentKey{key: "Enter"}, accentResult{kind: "choose", text: "á"}},
			{"t1", -1, accentKey{key: "Enter"}, accentResult{kind: "close", pass: true}},
			{"t1", -1, accentKey{key: "Escape"}, accentResult{kind: "close", pass: false}},
			{"t1", -1, accentKey{key: "x"}, accentResult{kind: "close", pass: true}},
			{"t1", -1, accentKey{key: "Shift"}, accentResult{kind: "pass"}},
			{"t1", -1, accentKey{key: "1", meta: true}, accentResult{kind: "close", pass: true}},
			{"t2", -1, accentKey{key: "2"}, accentResult{kind: "close", pass: true}},
		} {
			menu := &accentMenu{id: "t1", base: "a", options: strings.Split(terminalAccents["a"], ""), at: tc.at}
			eq(t, tc.ev.key, accentStep(menu, tc.id, tc.ev, true), tc.want)
		}
	})
}
