package system

import (
	"os/exec"
	"regexp"
	"strings"

	"github.com/PierreThiollent/adar-mygo/internal/shared"
)

// Administrator rights on macOS through osascript (the system's own password dialog), for replacing Adar's bundle
// and installing the adar command where only an administrator may write.

// AdminOptions tune AdminCommand.
type AdminOptions struct {
	// Background returns at once while the script goes on.
	Background bool
	// Prompt is what the dialog says.
	Prompt string
}

// AdminAppleScript is the AppleScript that runs a sh snippet with its arguments, as an administrator.
func AdminAppleScript() []string {
	return []string{"on run argv", `  set cmd to "/bin/sh -c " & quoted form of (item 1 of argv) & " sh"`, "  repeat with i from 4 to count of argv", `    set cmd to cmd & " " & quoted form of (item i of argv)`, "  end repeat", `  if item 2 of argv is "background" then set cmd to cmd & " > /dev/null 2>&1 &"`, `  if item 3 of argv is "" then`, "    do shell script cmd with administrator privileges", "  else", "    do shell script cmd with prompt (item 3 of argv) with administrator privileges", "  end if", "end run"}
}

// AdminCommand is osascript's argument list running script with args (each reaching the snippet untouched);
// privileged false leaves out "with administrator privileges" (tests).
func AdminCommand(script string, args []string, opts AdminOptions, privileged bool) []string {
	var out []string
	for _, line := range AdminAppleScript() {
		if !privileged {
			line = strings.TrimSuffix(line, " with administrator privileges")
		}
		out = append(out, "-e", line)
	}
	mode := "wait"
	if opts.Background {
		mode = "background"
	}
	return append(append(out, script, mode, opts.Prompt), args...)
}

// runAsAdmin runs a sh snippet with args once the user gave an administrator's password; tests replace it.
var runAsAdmin = func(script string, args ...string) error {
	out, err := exec.Command("/usr/bin/osascript", AdminCommand(script, args, AdminOptions{}, true)...).CombinedOutput()
	if err != nil {
		return AdminError(string(out), err, "Could not get administrator rights to install the command")
	}
	return nil
}

// AdminError tells a cancelled dialog (CodeCancelled) from a failure, keeping the reason after what.
func AdminError(stderr string, err error, what string) error {
	s := stderr
	if err != nil {
		s += " " + err.Error()
	}
	if regexp.MustCompile("(?i)-128|user cancell?ed").MatchString(s) {
		return &shared.AdarError{AdarErrorPayload: shared.AdarErrorPayload{Code: shared.CodeCancelled, Message: "Cancelled"}}
	}
	if m := regexp.MustCompile(`(?m)execution error: (.+?)(?: \(-?\d+\))?\s*$`).FindStringSubmatch(s); m != nil {
		what += ": " + m[1]
	}
	return &shared.AdarError{AdarErrorPayload: shared.AdarErrorPayload{Code: shared.CodeUnknown, Message: what, Stderr: strings.TrimSpace(s)}}
}
