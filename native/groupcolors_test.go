package main

import (
	"testing"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// TestGroupColoursInCSS covers group colours in CSS.
func TestGroupColoursInCSS(t *testing.T) {
	t.Run("uses the theme tokens for Basoa colours and light-dark() for custom ones", func(t *testing.T) {
		checkModel(t, groupLine("ember"), "var(--group-ember)")
		checkModel(t, groupInk("ember"), "var(--group-ember-ink)")
		checkModel(t, groupLine("#e8559a"), "light-dark(#e75499, #ff73b1)")
		checkModel(t, groupInk("#e8559a"), "light-dark(#ab1167, #ff73b1)")
		checkModel(t, groupColorLabel("sea"), "Sea")
		checkModel(t, groupColorLabel("#e8559a"), "#E8559A")
	})
	t.Run("offers the colours other groups use, then the recent ones, without repeats", func(t *testing.T) {
		groups := []shared.TabGroup{{Name: "Web", Color: "#e8559a"}, {Color: "#00b8c4"}, {Name: "Adar", Color: "sea"}, {Name: "Blog", Color: "#e8559a"}}
		checkModel(t, customColorsInUse(groups), []groupColorChoice{{color: "#e8559a", group: "Web"}, {color: "#00b8c4", group: "Unnamed group"}})
		var colors []shared.CustomGroupColor
		for _, c := range recentColorChoices(groups, []shared.CustomGroupColor{"#ff3b30", "#00b8c4", "#7a2d8c"}, 4) {
			colors = append(colors, c.color)
		}
		checkModel(t, colors, []shared.CustomGroupColor{"#e8559a", "#00b8c4", "#ff3b30", "#7a2d8c"})
		checkModel(t, rememberGroupColor([]shared.CustomGroupColor{"#ff3b30", "#e8559a"}, "#e8559a"), []shared.CustomGroupColor{"#e8559a", "#ff3b30"})
		checkModel(t, rememberGroupColor([]shared.CustomGroupColor{"#ff3b30"}, "ember"), []shared.CustomGroupColor{"#ff3b30"})
		checkModel(t, len(rememberGroupColor([]shared.CustomGroupColor{"#000001", "#000002", "#000003", "#000004", "#000005", "#000006"}, "#e8559a")), 6)
	})
}
