package system

import (
	"context"
	"os/exec"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"
)

var turnedOff = regexp.MustCompile(`(?i)^(0|false|no)$`)

// PressAndHold reports whether holding a letter offers its accents on this Mac: on, unless the user turned it off
// (ApplePressAndHoldEnabled). It is asked once; other systems have none.
var PressAndHold = sync.OnceValue(func() bool {
	if runtime.GOOS != "darwin" {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "/usr/bin/defaults", "read", "-g", "ApplePressAndHoldEnabled").Output()
	// Never set, defaults fails: the Mac's own default is on.
	return err != nil || !turnedOff.MatchString(strings.TrimSpace(string(out)))
})
