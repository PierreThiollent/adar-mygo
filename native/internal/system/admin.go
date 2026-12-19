package system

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
	// not ported
	return nil
}

// AdminCommand is osascript's argument list running script with args (each reaching the snippet untouched);
// privileged false leaves out "with administrator privileges" (tests).
func AdminCommand(script string, args []string, opts AdminOptions, privileged bool) []string {
	// not ported
	return nil
}

// AdminError tells a cancelled dialog (CodeCancelled) from a failure, keeping the reason after what.
func AdminError(stderr string, err error, what string) error {
	// not ported
	return nil
}
