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

// accentsOf lists the accents offered for a letter.
func accentsOf(key string) []string {
	// not ported
	return nil
}

// accentStep decides whether to pass, swallow, open, move, choose or close.
func accentStep(menu *accentMenu, id string, ev accentKey, enabled bool) accentResult {
	// not ported
	return accentResult{}
}
