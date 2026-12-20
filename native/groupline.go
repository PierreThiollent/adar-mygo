package main

import (
	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
	s "github.com/egoist/mygo/style"
)

// groupColorOf is a tab group's line colour (chip mark, active tab) and ink (its name): the Basoa colour by its
// name, or a custom #rrggbb as it is.
func groupColorOf(c shared.GroupColor) (line, ink s.Color) {
	switch shared.TabGroupColor(c) {
	case shared.TabGroupColorFern:
		return tk.GroupFern, tk.GroupFernInk
	case shared.TabGroupColorMoss:
		return tk.GroupMoss, tk.GroupMossInk
	case shared.TabGroupColorSea:
		return tk.GroupSea, tk.GroupSeaInk
	case shared.TabGroupColorHeather:
		return tk.GroupHeather, tk.GroupHeatherInk
	case shared.TabGroupColorEmber:
		return tk.GroupEmber, tk.GroupEmberInk
	case shared.TabGroupColorSun:
		return tk.GroupSun, tk.GroupSunInk
	case shared.TabGroupColorBone:
		return tk.GroupBone, tk.GroupBoneInk
	}
	if hex, ok := shared.NormalizeHexColor(string(c)); ok {
		color := s.Hex(string(hex))
		return color, color
	}
	return tk.GroupMist, tk.GroupMistInk
}
