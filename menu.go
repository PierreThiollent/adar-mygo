package main

import (
	"sync"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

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
	// IconColor is the icon's when it is not the text's.
	IconColor s.Color
	// Shortcut is the keys shown, as "⌘C".
	Shortcut string
	Disabled bool
	Danger   bool
	Checked  bool
	OnClick  func()
	Submenu  []menuItem
}

var (
	menuIconsMu sync.Mutex
	menuIcons   = map[string]*mygo.MenuIcon{}
)

// menuIcon is a lucide icon as menus show it, drawn once; nil when it cannot be drawn.
func menuIcon(name string) *mygo.MenuIcon {
	menuIconsMu.Lock()
	defer menuIconsMu.Unlock()
	if made, ok := menuIcons[name]; ok {
		return made
	}
	// An item without its icon still works.
	made, _ := mygo.NewMenuIconSVG(icon(name), true)
	menuIcons[name] = made
	return made
}

// fillMenu builds MyGo's menu from items: a header is an item that cannot be chosen.
func fillMenu(m *ui.Menu, items []menuItem) {
	for _, it := range items {
		switch it.Kind {
		case menuSeparator:
			m.Separator()
		case menuHeader:
			m.Item(it.Label).Disabled(true)
		default:
			var mi *ui.MenuItem
			if len(it.Submenu) > 0 {
				sub := it.Submenu
				mi = m.Submenu(it.Label, func(m *ui.Menu) { fillMenu(m, sub) })
			} else {
				mi = m.Item(it.Label)
			}
			if it.OnClick != nil {
				mi.OnClick(it.OnClick)
			}
			if it.Disabled {
				mi.Disabled(true)
			}
			if it.Checked {
				mi.Checked(true)
			}
			if it.Danger {
				mi.Danger()
			}
			if it.Icon != "" {
				mi.Icon(menuIcon(it.Icon))
			}
			if it.IconColor != (s.Color{}) {
				mi.IconColor(it.IconColor)
			}
			if it.Shortcut != "" {
				mi.Trailing(it.Shortcut)
			}
		}
	}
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
