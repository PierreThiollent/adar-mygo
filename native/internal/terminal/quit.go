package terminal

import (
	"path/filepath"
	"strings"
)

import (
	"time"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// QuitQuestion is what quitting with no window to ask in would lose, for the system's own dialog: what agents in
// terminals set for later ("" when nothing).
func QuitQuestion(terminals []shared.TerminalInfo, now time.Time, locale string) string {
	lines := shared.ReminderLines(terminals, func(owner string) string {
		if strings.HasPrefix(owner, "group:") {
			return "a tab group"
		}
		return filepath.Base(owner)
	}, now, locale)
	if len(lines) == 0 {
		return ""
	}
	return "Its terminals end with it. This would be lost:\n\n• " + strings.Join(lines, "\n• ") + "\n\nWhat an agent set for later comes back when its session is resumed in time (claude --resume)."
}
