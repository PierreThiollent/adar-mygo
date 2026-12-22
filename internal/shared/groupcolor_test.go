package shared

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"testing"
)

// groupColorContrast is the WCAG contrast of two #rrggbb colours.
func groupColorContrast(a, b string) float64 {
	lum := func(h string) float64 {
		if len(h) != 7 {
			return 0
		}
		var c [3]float64
		for i, at := range []int{1, 3, 5} {
			n, _ := strconv.ParseUint(h[at:at+2], 16, 8)
			v := float64(n) / 255
			if v <= 0.04045 {
				c[i] = v / 12.92
			} else {
				c[i] = math.Pow((v+0.055)/1.055, 2.4)
			}
		}
		return 0.2126*c[0] + 0.7152*c[1] + 0.0722*c[2]
	}
	l := []float64{lum(a), lum(b)}
	sort.Sort(sort.Reverse(sort.Float64Slice(l)))
	return (l[0] + 0.05) / (l[1] + 0.05)
}

// Tab bar backgrounds: Gaua's and Eguna's --chrome.
const (
	groupColorGaua  = "#050706"
	groupColorEguna = "#e6e3d8"
)

func TestGroupColours(t *testing.T) {
	t.Run("reads #rrggbb, rrggbb and #rgb, and nothing else", func(t *testing.T) {
		for in, want := range map[string]CustomGroupColor{"#E8559A": "#e8559a", " e8559a ": "#e8559a", "#E59": "#ee5599"} {
			if got, ok := NormalizeHexColor(in); !ok || got != want {
				t.Errorf("NormalizeHexColor(%q) = %q, %v; want %q", in, got, ok, want)
			}
		}
		// The TS test also refuses 12 and null: Go's types rule those out.
		for _, bad := range []string{"", "#", "#e8559", "#e8559a0", "red", "rgb(0,0,0)"} {
			if got, ok := NormalizeHexColor(bad); ok {
				t.Errorf("NormalizeHexColor(%q) = %q, want refused", bad, got)
			}
		}
	})

	t.Run("draws a colour lighter in Gaua and deeper in Eguna, keeping what is already in range", func(t *testing.T) {
		if got, want := GroupColorVariantsOf("#e8559a"), (GroupColorVariants{Night: "#ff73b1", Day: "#e75499", DayInk: "#ab1167"}); got != want {
			t.Errorf("variants of #e8559a = %+v, want %+v", got, want)
		}
		// A pale yellow and a navy: as picked they would vanish on one of the themes.
		butter := GroupColorVariantsOf("#fff2a6")
		navy := GroupColorVariantsOf("#1f2e7a")
		if c := groupColorContrast("#fff2a6", groupColorEguna); c >= 1.5 {
			t.Errorf("butter on Eguna as picked: contrast %.2f, want < 1.5", c)
		}
		if c := groupColorContrast("#1f2e7a", groupColorGaua); c >= 2 {
			t.Errorf("navy on Gaua as picked: contrast %.2f, want < 2", c)
		}
		if c := groupColorContrast(string(butter.DayInk), groupColorEguna); c <= 4.5 {
			t.Errorf("butter's ink on Eguna: contrast %.2f, want > 4.5", c)
		}
		if c := groupColorContrast(string(navy.Night), groupColorGaua); c <= 7 {
			t.Errorf("navy on Gaua: contrast %.2f, want > 7", c)
		}
		// The Basoa lanes sit in these ranges already: Gaua's fern and ember come back as they are.
		for _, c := range []CustomGroupColor{"#c5f56a", "#ff8c5f"} {
			if got := GroupColorVariantsOf(c).Night; got != c {
				t.Errorf("night of %s = %s, want it unchanged", c, got)
			}
		}
	})

	t.Run("keeps every group name readable on the tab bar, whatever the colour", func(t *testing.T) {
		for h := 0.0; h < 360; h += 15 {
			for _, s := range []float64{0, 0.4, 1} {
				for _, v := range []float64{0.1, 0.5, 1} {
					color := HSVToHex(HSV{H: h, S: s, V: v})
					vs := GroupColorVariantsOf(color)
					if c := groupColorContrast(string(vs.Night), groupColorGaua); c < 7 {
						t.Errorf("%s in Gaua: contrast %.2f, want >= 7", color, c)
					}
					if c := groupColorContrast(string(vs.DayInk), groupColorEguna); c < 4.5 {
						t.Errorf("%s in Eguna: contrast %.2f, want >= 4.5", color, c)
					}
				}
			}
		}
	})

	t.Run("converts to and from hue, saturation and brightness", func(t *testing.T) {
		if got, want := HexToHSV("#ff0000"), (HSV{H: 0, S: 1, V: 1}); got != want {
			t.Errorf("HexToHSV(#ff0000) = %+v, want %+v", got, want)
		}
		if got := HSVToHex(HSV{H: 120, S: 1, V: 1}); got != "#00ff00" {
			t.Errorf("HSVToHex(120, 1, 1) = %s, want #00ff00", got)
		}
		for _, c := range []CustomGroupColor{"#e8559a", "#00b8c4", "#7a2d8c", "#808080", "#000000"} {
			if got := HSVToHex(HexToHSV(c)); got != c {
				t.Errorf("round trip of %s = %s", c, fmt.Sprint(got))
			}
		}
	})
}
