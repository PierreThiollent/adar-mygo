package main

import "github.com/PierreThiollent/adar-mygo/native/internal/shared"

// groupColorChoice names a custom colour and the group using it, if any.
type groupColorChoice struct {
	color shared.CustomGroupColor
	group string
}

// groupLine selects the theme line colour using shared.GroupColorVariantsOf for custom colours.
func groupLine(color shared.GroupColor) string {
	// not ported
	return ""
}

// groupInk selects the readable text colour for a group.
func groupInk(color shared.GroupColor) string {
	// not ported
	return ""
}

// groupColorLabel names a palette colour or displays its hex code.
func groupColorLabel(color shared.GroupColor) string {
	// not ported
	return ""
}

// customColorsInUse lists distinct custom colours in group order.
func customColorsInUse(groups []shared.TabGroup) []groupColorChoice {
	// not ported
	return nil
}

// recentColorChoices fills the remaining slots with recent colours.
func recentColorChoices(groups []shared.TabGroup, recent []shared.CustomGroupColor, max int) []groupColorChoice {
	// not ported
	return nil
}

// rememberGroupColor updates the six most recent custom colours.
func rememberGroupColor(recent []shared.CustomGroupColor, color shared.GroupColor) []shared.CustomGroupColor {
	// not ported
	return nil
}
