package main

import (
	"slices"
	"strings"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// groupColorChoice names a custom colour and the group using it, if any.
type groupColorChoice struct {
	color shared.CustomGroupColor
	group string
}

// groupLine selects the theme line colour using shared.GroupColorVariantsOf for custom colours.
func groupLine(color shared.GroupColor) string {
	if !shared.IsCustomGroupColor(color) {
		return "var(--group-" + string(color) + ")"
	}
	v := shared.GroupColorVariantsOf(shared.CustomGroupColor(color))
	return "light-dark(" + string(v.Day) + ", " + string(v.Night) + ")"
}

// groupInk selects the readable text colour for a group.
func groupInk(color shared.GroupColor) string {
	if !shared.IsCustomGroupColor(color) {
		return "var(--group-" + string(color) + "-ink)"
	}
	v := shared.GroupColorVariantsOf(shared.CustomGroupColor(color))
	return "light-dark(" + string(v.DayInk) + ", " + string(v.Night) + ")"
}

// groupColorLabel names a palette colour or displays its hex code.
func groupColorLabel(color shared.GroupColor) string {
	if shared.IsCustomGroupColor(color) {
		return strings.ToUpper(string(color))
	}
	return groupColorLabels[color]
}

// groupColorLabels are the Basoa colours' names.
var groupColorLabels = map[shared.GroupColor]string{
	"fern": "Fern", "moss": "Moss", "sea": "Sea", "heather": "Heather", "ember": "Ember", "sun": "Sun", "bone": "Bone", "mist": "Mist",
}

// recentGroupColors is how many custom colours the settings keep.
const recentGroupColors = 6

// customColorsInUse lists distinct custom colours in group order.
func customColorsInUse(groups []shared.TabGroup) []groupColorChoice {
	var out []groupColorChoice
	for _, g := range groups {
		if !shared.IsCustomGroupColor(g.Color) {
			continue
		}
		c := shared.CustomGroupColor(g.Color)
		if slices.ContainsFunc(out, func(x groupColorChoice) bool { return x.color == c }) {
			continue
		}
		name := g.Name
		if name == "" {
			name = "Unnamed group"
		}
		out = append(out, groupColorChoice{color: c, group: name})
	}
	return out
}

// recentColorChoices fills the remaining slots with recent colours.
func recentColorChoices(groups []shared.TabGroup, recent []shared.CustomGroupColor, max int) []groupColorChoice {
	out := customColorsInUse(groups)
	for _, c := range recent {
		if !slices.ContainsFunc(out, func(x groupColorChoice) bool { return x.color == c }) {
			out = append(out, groupColorChoice{color: c})
		}
	}
	if len(out) > max {
		out = out[:max]
	}
	return out
}

// rememberGroupColor updates the six most recent custom colours.
func rememberGroupColor(recent []shared.CustomGroupColor, color shared.GroupColor) []shared.CustomGroupColor {
	if !shared.IsCustomGroupColor(color) {
		return slices.Clone(recent)
	}
	c := shared.CustomGroupColor(color)
	out := append([]shared.CustomGroupColor{c}, slices.DeleteFunc(slices.Clone(recent), func(x shared.CustomGroupColor) bool { return x == c })...)
	if len(out) > recentGroupColors {
		out = out[:recentGroupColors]
	}
	return out
}
