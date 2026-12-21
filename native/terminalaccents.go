package main

// terminalAccents preserves the platform's number-key order.
var terminalAccents = map[string]string{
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

// accentMenu tracks the offered variants and current selection.
type accentMenu struct {
	id, base string
	options  []string
	at       int
}

// accentKey contains only the key event properties used for press and hold.
type accentKey struct {
	key                                    string
	up, repeat, ctrl, meta, alt, composing bool
}

// accentAction describes how to handle the current key.
type accentAction string

const (
	accentPass    accentAction = "pass"
	accentOpen    accentAction = "open"
	accentSwallow accentAction = "swallow"
	accentChoose  accentAction = "choose"
	accentClose   accentAction = "close"
	accentMove    accentAction = "move"
)

// accentResult describes a key's effect on the menu and terminal.
type accentResult struct {
	kind accentAction
	text string
	menu *accentMenu
	at   int
	pass bool
}

// accentsOf lists the accents offered for a letter: none for keys without them.
func accentsOf(key string) []string {
	var out []string
	for _, r := range terminalAccents[key] {
		out = append(out, string(r))
	}
	return out
}

// accentModifiers are the keys that change others: they leave the accents on offer.
var accentModifiers = map[string]bool{"Shift": true, "Control": true, "Alt": true, "Meta": true, "CapsLock": true, "Fn": true}

// accentStep decides whether to pass, swallow, open, move, choose or close, for a key in terminal id with menu on
// offer (in this terminal or another) and holding a key for accents enabled. Only presses count.
func accentStep(menu *accentMenu, id string, ev accentKey, enabled bool) accentResult {
	if ev.up {
		return accentResult{kind: accentPass}
	}
	plain := !ev.ctrl && !ev.meta && !ev.alt && !ev.composing
	if menu != nil && menu.id != id {
		return accentResult{kind: accentClose, pass: true}
	}
	if menu != nil {
		if ev.repeat && ev.key == menu.base {
			return accentResult{kind: accentSwallow}
		}
		if accentModifiers[ev.key] {
			return accentResult{kind: accentPass}
		}
		if plain && len(ev.key) == 1 && ev.key[0] >= '1' && ev.key[0] <= '9' {
			if n := int(ev.key[0] - '0'); n <= len(menu.options) {
				return accentResult{kind: accentChoose, text: menu.options[n-1]}
			}
		}
		last := len(menu.options) - 1
		switch ev.key {
		case "ArrowRight":
			if menu.at >= last {
				return accentResult{kind: accentMove, at: 0}
			}
			return accentResult{kind: accentMove, at: menu.at + 1}
		case "ArrowLeft":
			if menu.at <= 0 {
				return accentResult{kind: accentMove, at: last}
			}
			return accentResult{kind: accentMove, at: menu.at - 1}
		case "Enter":
			if menu.at >= 0 {
				return accentResult{kind: accentChoose, text: menu.options[menu.at]}
			}
		case "Escape":
			return accentResult{kind: accentClose, pass: false}
		}
		return accentResult{kind: accentClose, pass: true}
	}
	if enabled && ev.repeat && plain {
		if options := accentsOf(ev.key); len(options) > 0 {
			return accentResult{kind: accentOpen, menu: &accentMenu{id: id, base: ev.key, options: options, at: -1}}
		}
	}
	return accentResult{kind: accentPass}
}
