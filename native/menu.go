package main

// Adar's menus as data: the menu functions build items the tests read, and drawing turns them into MyGo's
// ui.Menu (feature 7).

// menuItemKind tells the items of a menu apart.
type menuItemKind uint8

// The kinds of menu items.
const (
	menuAction menuItemKind = iota
	menuSeparator
	// menuHeader is a title above the items, not chosen.
	menuHeader
)

// menuItem is an item of a context menu.
type menuItem struct {
	Kind  menuItemKind
	Label string
	// Icon names a lucide icon, "" for none.
	Icon string
	// Shortcut is the keys shown, as "⌘C".
	Shortcut string
	Disabled bool
	Danger   bool
	Checked  bool
	OnClick  func()
	Submenu  []menuItem
}

// menuLabels is the labels of a menu's actions.
func menuLabels(items []menuItem) []string {
	out := []string{}
	for _, it := range items {
		if it.Kind == menuAction {
			out = append(out, it.Label)
		}
	}
	return out
}

// findMenuItem is the action labelled label; ok is false when there is none.
func findMenuItem(items []menuItem, label string) (menuItem, bool) {
	for _, it := range items {
		if it.Kind == menuAction && it.Label == label {
			return it, true
		}
	}
	return menuItem{}, false
}
