package main

// Holding a letter in a terminal (src/renderer/src/components/terminal/accents.ts): the accents the Mac offers for it, as
// in any of its text fields (hold n, press 1: ñ). A terminal gets every repeat of a held key as one more key, so Adar
// offers them itself: the letter typed first gives way to the accent chosen.

import (
	"strconv"
	"strings"
	"unicode"

	"github.com/egoist/mygo/plugins/terminal"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// letterAccents are a held letter's accents, in the Mac's order: the number of each is its place, from 1.
var letterAccents = map[string]string{
	"a": "àáâäæãåā",
	"A": "ÀÁÂÄÆÃÅĀ",
	"c": "çćč",
	"C": "ÇĆČ",
	"e": "èéêëēėę",
	"E": "ÈÉÊËĒĖĘ",
	"i": "îïíīįì",
	"I": "ÎÏÍĪĮÌ",
	"l": "ł",
	"L": "Ł",
	"n": "ñń",
	"N": "ÑŃ",
	"o": "ôöòóœøōõ",
	"O": "ÔÖÒÓŒØŌÕ",
	"s": "ßśš",
	"S": "ŚŠ",
	"u": "ûüùúū",
	"U": "ÛÜÙÚŪ",
	"y": "ÿ",
	"Y": "Ÿ",
	"z": "žźż",
	"Z": "ŽŹŻ",
}

// accentMenu is the accents on offer in a terminal.
type accentMenu struct {
	id, base string
	options  []rune
	// at is the one the arrows reached, -1 for none yet.
	at int
}

// accentAction is what a key does about the accents.
type accentAction int

const (
	// accentPass: nothing to do with them, the terminal takes the key as always.
	accentPass accentAction = iota
	// accentSwallow: theirs, and nothing more to do (the held key repeating while they are offered).
	accentSwallow
	accentOpen
	accentMove
	// accentChoose: an accent takes the place of the letter typed.
	accentChoose
	// accentClose: they go away, and so does the key; with accentClosePass the key then does what it does.
	accentClose
	accentClosePass
)

// accentStep is a key's action, with the menu it opens or moves, or the text it chooses.
type accentStep struct {
	action accentAction
	menu   *accentMenu
	text   string
}

// accentKey is a key pressed in a terminal, as the accents see it.
type accentKey struct {
	key ui.Key
	// letter is what a letter's key types, "" for the other keys; digit is 1 to 9, 0 for the other keys.
	letter string
	digit  int
	// plain: without Control, Command or Option.
	plain, repeat bool
}

// stepAccents is what a key does in terminal id, with menu on offer (there or in another) and holding a key for its
// accents enabled.
func stepAccents(menu *accentMenu, id string, k accentKey, enabled bool) accentStep {
	if menu == nil {
		if options := []rune(letterAccents[k.letter]); enabled && k.repeat && k.plain && len(options) > 0 {
			return accentStep{action: accentOpen, menu: &accentMenu{id: id, base: k.letter, options: options, at: -1}}
		}
		return accentStep{}
	}
	move := func(at int) accentStep {
		m := *menu
		m.at = (at + len(m.options)) % len(m.options)
		return accentStep{action: accentMove, menu: &m}
	}
	switch {
	case menu.id != id:
		return accentStep{action: accentClosePass}
	case k.repeat && k.letter == menu.base:
		return accentStep{action: accentSwallow}
	case k.key == ui.KeyUnknown:
		return accentStep{} // a modifier on its own
	case k.plain && k.digit > 0 && k.digit <= len(menu.options):
		return accentStep{action: accentChoose, text: string(menu.options[k.digit-1])}
	case k.key == ui.KeyRight:
		return move(menu.at + 1)
	case k.key == ui.KeyLeft:
		return move(max(menu.at, 0) - 1)
	case k.key == ui.KeyEnter && menu.at >= 0:
		return accentStep{action: accentChoose, text: string(menu.options[menu.at])}
	case k.key == ui.KeyEscape:
		return accentStep{action: accentClose}
	}
	return accentStep{action: accentClosePass}
}

// accentKeyOf reads a key press; typed is what the terminal was last sent, which tells a letter's case with Caps Lock.
func accentKeyOf(ev ui.KeyEvent, typed string) accentKey {
	k := accentKey{key: ev.Key, repeat: ev.Repeat, plain: ev.Mods&(ui.Ctrl|ui.Alt|ui.Super) == 0}
	if ev.Key >= ui.KeyA && ev.Key <= ui.KeyZ {
		k.letter = string(rune('a' + ev.Key - ui.KeyA))
		switch {
		case strings.EqualFold(typed, k.letter):
			k.letter = typed
		case ev.Mods&ui.Shift != 0:
			k.letter = strings.ToUpper(k.letter)
		}
	}
	// The digits' keys, by what they type or, on a French keyboard, by their place.
	for _, d := range []ui.Key{ev.Key, ev.Physical} {
		if d >= ui.Key1 && d <= ui.Key9 {
			k.digit = int(d-ui.Key1) + 1
			break
		}
	}
	return k
}

// accentKeyPressed gives a key pressed in a terminal to the accents, and reports whether it was theirs.
func (a *app) accentKeyPressed(id string, e *termEntry, ev ui.KeyEvent) bool {
	menu := a.accents.Peek()
	if menu == nil && !ev.Repeat {
		return false
	}
	enabled := a.info.Peek().PressAndHold && a.settings.Peek().TerminalPressAndHold
	step := stepAccents(menu, id, accentKeyOf(ev, e.conn.lastTyped()), enabled)
	switch step.action {
	case accentOpen:
		a.openAccents(e, step.menu)
	case accentMove:
		a.accents.Set(step.menu)
	case accentChoose:
		a.chooseAccent(e, step.text)
	case accentClose:
		a.closeAccents(menu.id)
	case accentClosePass:
		a.closeAccents(menu.id)
		return false
	case accentPass:
		return false
	}
	return true
}

// openAccents offers a letter's accents over it. Only a cursor painter is told where the cursor is: this one draws the
// cursor as the terminal does, while they are offered.
func (a *app) openAccents(e *termEntry, menu *accentMenu) {
	a.accentAt.Set(ui.Rect{})
	a.accents.Set(menu)
	var last ui.Rect
	e.term.SetCursorPainter(func(p *ui.Painter, c terminal.CursorPaint) {
		if c.Layer != terminal.CursorOver {
			return
		}
		if c.Shown {
			p.Fill(c.Rect, c.Color, 0)
			if c.Style == terminal.CursorBlock {
				c.DrawText(p, c.Rect, c.TextColor)
			}
		}
		letter := c.Cell
		letter.W = c.CellSize.Width
		letter.X = max(c.Grid.X, letter.X-letter.W)
		if letter != last {
			last = letter
			// Not while it paints.
			a.window.Post(func() { a.accentAt.Set(letter) })
		}
	})
}

// chooseAccent puts an accent in place of the letter held, typed already.
func (a *app) chooseAccent(e *termEntry, text string) {
	if menu := a.accents.Peek(); menu != nil {
		a.closeAccents(menu.id)
	}
	e.term.Send([]byte("\x7f" + text))
}

// closeAccents takes away the accents offered in terminal id, if any.
func (a *app) closeAccents(id string) {
	if menu := a.accents.Peek(); menu == nil || menu.id != id {
		return
	}
	a.accents.Set(nil)
	if e := a.termObjs[id]; e != nil {
		e.term.SetCursorPainter(nil)
	}
}

var (
	accentsPanel = s.Of(s.Position(s.Absolute), s.Gap(2), s.Padding(4), s.BorderWidth(1), s.BorderColor(tk.BorderStrong), s.Radius(8), s.Background(tk.Bg2), s.Shadow(s.BoxShadow{Y: 4, Blur: 16, Color: s.RGBA(0, 0, 0, 0.35)}))
	accentButton = s.Of(s.Direction(s.Vertical), s.Align(s.Center), s.Gap(1), s.MinWidth(accentW), s.Height(accentH), s.Padding(4, 6, 3, 6), s.Radius(5), s.TextColor(tk.Text0), s.Hover(s.Background(tk.Bg3)))
)

const (
	accentW, accentH = 30, 42
	// accentsH is the height of the panel: a button, its padding and borders.
	accentsH = accentH + 10
)

// accentsView shows the accents on offer in terminal id over the letter held; bounds is where its view is.
func (a *app) accentsView(id string, e *termEntry, bounds func() ui.Rect) {
	ui.DynamicOn(func() *accentMenu {
		if m := a.accents.Get(); m != nil && m.id == id && a.accentAt.Get() != (ui.Rect{}) {
			return m
		}
		return nil
	}, func(menu *accentMenu) {
		if menu == nil {
			return
		}
		// Both are where the window draws them.
		at, view := a.accentAt.Peek(), bounds()
		at.X, at.Y = at.X-view.X, at.Y-view.Y
		w := float32(len(menu.options)*(accentW+2) + 8)
		x := max(4, min(at.X-6, view.W-w-4))
		y := at.Y - accentsH - 4
		if y < 0 {
			y = at.Y + at.H + 4
		}
		ui.Row().Style(accentsPanel, s.Left(x), s.Top(y)).Label("Accents of " + menu.base).Children(func() {
			for i, r := range menu.options {
				look, number := s.Of(), tk.Text3
				if i == menu.at {
					look, number = s.Of(s.Background(tk.AccentFill), s.TextColor(tk.AccentText), s.Hover(s.Background(tk.AccentFill))), tk.AccentText
				}
				// Pressed, it leaves the keyboard to the terminal.
				ui.Column().Style(accentButton, look).Role(ui.RoleButton).Label(string(r)).OnPress(func(down bool) {
					if down {
						a.chooseAccent(e, string(r))
					}
				}).Children(func() {
					ui.Text(string(r)).Style(s.FontSize(17), s.LineHeight(1.2))
					ui.Text(strconv.Itoa(i+1)).Style(s.Font(fontMono), s.FontSize(10), s.TextColor(number))
				})
			}
		})
	})
}

// letterOf is data when it is one letter, as a key types it; "" otherwise.
func letterOf(data string) string {
	if r := []rune(data); len(r) == 1 && unicode.IsLetter(r[0]) {
		return data
	}
	return ""
}
