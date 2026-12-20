package shared

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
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
	return strings.HasPrefix(string(color), "#")
}

// colorChannels normalises sRGB bytes to the unit interval.
func colorChannels(c CustomGroupColor) (float64, float64, float64) {
	n, _ := strconv.ParseUint(strings.TrimPrefix(string(c), "#"), 16, 24)
	return float64(n>>16) / 255, float64(n>>8&255) / 255, float64(n&255) / 255
}

// colorHex clamps and rounds the three sRGB channels.
func colorHex(r, g, b float64) CustomGroupColor {
	channel := func(x float64) byte { return byte(math.Round(min(1, max(0, x)) * 255)) }
	return CustomGroupColor(fmt.Sprintf("#%02x%02x%02x", channel(r), channel(g), channel(b)))
}

// linear removes the sRGB transfer curve.
func linear(x float64) float64 {
	if x <= .04045 {
		return x / 12.92
	}
	return math.Pow((x+.055)/1.055, 2.4)
}

// gammaChannel restores the sRGB transfer curve.
func gammaChannel(x float64) float64 {
	if x <= .0031308 {
		return 12.92 * x
	}
	return 1.055*math.Pow(x, 1/2.4) - .055
}

// Scaling both chromatic axes of OKLab preserves the hue. Only reduce
// chroma when the new lightness would put the colour outside sRGB.
func groupShade(light, a, b float64) CustomGroupColor {
	cube := func(x float64) float64 { return x * x * x }
	rgb := func(scale float64) [3]float64 {
		l := cube(light + scale*(.3963377774*a+.2158037573*b))
		m := cube(light - scale*(.1055613458*a+.0638541728*b))
		s := cube(light - scale*(.0894841775*a+1.291485548*b))
		return [3]float64{4.0767416621*l - 3.3077115913*m + .2309699292*s, -1.2684380046*l + 2.6097574011*m - .3413193965*s, -.0041960863*l - .7034186147*m + 1.707614701*s}
	}
	fits := func(c [3]float64) bool {
		for _, v := range c {
			if v < -1e-4 || v > 1.0001 {
				return false
			}
		}
		return true
	}
	c := rgb(1)
	if !fits(c) {
		lo, hi := 0., 1.
		for range 24 {
			mid := (lo + hi) / 2
			if fits(rgb(mid)) {
				lo = mid
			} else {
				hi = mid
			}
		}
		c = rgb(lo)
	}
	return colorHex(gammaChannel(c[0]), gammaChannel(c[1]), gammaChannel(c[2]))
}

// GroupColorVariantsOf draws a custom colour in each theme: same hue and chroma, lightness moved into the range of
// the Basoa group colours (the TS groupColorVariants).
func GroupColorVariantsOf(color CustomGroupColor) GroupColorVariants {
	r, g, b := colorChannels(color)
	r, g, b = linear(r), linear(g), linear(b)
	l := math.Cbrt(.4122214708*r + .5363325363*g + .0514459929*b)
	m := math.Cbrt(.2119034982*r + .6806995451*g + .1073969566*b)
	s := math.Cbrt(.0883024619*r + .2817188376*g + .6299787005*b)
	light := .2104542553*l + .793617785*m - .0040720468*s
	a := 1.9779984951*l - 2.428592205*m + .4505937099*s
	blue := .0259040371*l + .7827717662*m - .808675766*s
	at := func(bounds groupColorRange) CustomGroupColor {
		return groupShade(max(bounds[0], min(light, bounds[1])), a, blue)
	}
	return GroupColorVariants{Night: at(groupColorNight), Day: at(groupColorDayLine), DayInk: at(groupColorDayInk)}
}

// HexToHSV converts #rrggbb to hue, saturation and brightness.
func HexToHSV(color CustomGroupColor) HSV {
	r, g, b := colorChannels(color)
	v := max(r, g, b)
	d := v - min(r, g, b)
	if d == 0 {
		return HSV{V: v}
	}
	var h float64
	switch v {
	case r:
		h = (g - b) / d
	case g:
		h = (b-r)/d + 2
	default:
		h = (r-g)/d + 4
	}
	return HSV{H: math.Mod(h*60+360, 360), S: d / v, V: v}
}

// HSVToHex converts hue, saturation and brightness to #rrggbb.
func HSVToHex(c HSV) CustomGroupColor {
	f := func(n float64) float64 { k := math.Mod(n+c.H/60, 6); return c.V - c.V*c.S*max(0, min(k, 4-k, 1)) }
	return colorHex(f(5), f(3), f(1))
}
