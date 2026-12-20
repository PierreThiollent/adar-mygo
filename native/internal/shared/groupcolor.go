package shared

import (
	"regexp"
	"strings"
)

// Custom tab group colours: reading what the user types, and drawing one colour in both themes. Each theme keeps the
// colour's hue and chroma (OKLCH) and moves only its lightness into the range the eight Basoa group colours sit in,
// so a pale or a very dark pick still reads on Gaua and Eguna.

// groupColorRange is a range of OKLCH lightness, [low, high] (the TS private Range tuple as [2]float64).
type groupColorRange [2]float64

// Lightness (OKLCH) of a group's line, dot and name in Gaua; of its line and dot, and of its name, in Eguna.
var (
	groupColorNight   = groupColorRange{0.74, 0.92}
	groupColorDayLine = groupColorRange{0.5, 0.66}
	groupColorDayInk  = groupColorRange{0.4, 0.49}
)

// GroupColorVariants is a custom group colour as each theme draws it.
type GroupColorVariants struct {
	// Night is Gaua's line, dot and name.
	Night CustomGroupColor `json:"night"`
	// Day is Eguna's line and dot.
	Day CustomGroupColor `json:"day"`
	// DayInk is Eguna's name.
	DayInk CustomGroupColor `json:"dayInk"`
}

// HSV is a colour as the picker's square (saturation × brightness) and hue bar show it (the TS Hsv).
type HSV struct {
	// H is the hue, 0…360.
	H float64 `json:"h"`
	// S is the saturation, 0…1.
	S float64 `json:"s"`
	// V is the brightness, 0…1.
	V float64 `json:"v"`
}

// NormalizeHexColor reads #rrggbb, rrggbb and #rgb (spaces around allowed) as lower-case #rrggbb; ok is false for
// anything else.
func NormalizeHexColor(raw string) (c CustomGroupColor, ok bool) {
	m := hexColorRe.FindStringSubmatch(strings.TrimSpace(raw))
	if m == nil {
		return "", false
	}
	hex := m[1]
	if len(hex) == 3 {
		hex = string([]byte{hex[0], hex[0], hex[1], hex[1], hex[2], hex[2]})
	}
	return CustomGroupColor("#" + strings.ToLower(hex)), true
}

var hexColorRe = regexp.MustCompile(`(?i)^#?([0-9a-f]{3}|[0-9a-f]{6})$`)

// IsCustomGroupColor reports whether a group's colour is a custom #rrggbb rather than a Basoa one by name.
func IsCustomGroupColor(color GroupColor) bool {
	// not ported
	return false
}

// GroupColorVariantsOf draws a custom colour in each theme: same hue and chroma, lightness moved into the range of
// the Basoa group colours (the TS groupColorVariants).
func GroupColorVariantsOf(color CustomGroupColor) GroupColorVariants {
	// not ported
	return GroupColorVariants{}
}

// HexToHSV converts #rrggbb to hue, saturation and brightness.
func HexToHSV(color CustomGroupColor) HSV {
	// not ported
	return HSV{}
}

// HSVToHex converts hue, saturation and brightness to #rrggbb.
func HSVToHex(c HSV) CustomGroupColor {
	// not ported
	return ""
}
