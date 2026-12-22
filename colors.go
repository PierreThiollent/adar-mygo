package main

// The lane colours graph lines, avatars and recent repositories take: the Basoa palette in the website's order
// (fern, moss, sea, heather, ember, sun) (src/renderer/src/lib/colors.ts).

import (
	"strings"

	s "github.com/egoist/mygo/style"
)

// laneCount is how many lane colours there are.
const laneCount = 6

var (
	laneColors = [laneCount]s.Color{tk.Lane1, tk.Lane2, tk.Lane3, tk.Lane4, tk.Lane5, tk.Lane6}
	laneInks   = [laneCount]s.Color{tk.Lane1Ink, tk.Lane2Ink, tk.Lane3Ink, tk.Lane4Ink, tk.Lane5Ink, tk.Lane6Ink}
)

// lanePaletteIndex is the place (0…5) of a lane in the palette.
func lanePaletteIndex(lane int) int {
	return (lane%laneCount + laneCount) % laneCount
}

// laneColor is a lane's colour: lines, nodes and washes.
func laneColor(lane int) s.Color { return laneColors[lanePaletteIndex(lane)] }

// laneInk is the colour of text on a lane's wash (deeper than the lane by day).
func laneInk(lane int) s.Color { return laneInks[lanePaletteIndex(lane)] }

// laneForString is a stable lane for a name (an author, a remote, a path): FNV-1a of its UTF-16 code units, lower
// case, as JavaScript hashes it.
func laneForString(str string) int {
	h := uint32(2166136261)
	for _, r := range strings.ToLower(str) {
		if r >= 0x10000 {
			r -= 0x10000
			for _, u := range []rune{0xD800 + r>>10, 0xDC00 + r&0x3FF} {
				h ^= uint32(u)
				h *= 16777619
			}
			continue
		}
		h ^= uint32(r)
		h *= 16777619
	}
	return int(h % laneCount)
}
