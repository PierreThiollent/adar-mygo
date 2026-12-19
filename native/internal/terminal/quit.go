package terminal

import (
	"time"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// QuitQuestion is what quitting with no window to ask in would lose, for the system's own dialog: what agents in
// terminals set for later ("" when nothing).
func QuitQuestion(terminals []shared.TerminalInfo, now time.Time, locale string) string {
	// not ported
	return ""
}
