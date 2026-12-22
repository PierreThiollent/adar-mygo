package git

import (
	"os/exec"
	"syscall"
)

// hideWindow keeps git's console window from showing.
func hideWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
}
