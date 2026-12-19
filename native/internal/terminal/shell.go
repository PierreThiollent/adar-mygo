package terminal

// What Adar adds to the user's shell in its terminals (zsh, the shell macOS comes with): the shell tells the terminal
// which folder it is in, so a new pane starts where its neighbour is, and what it is running, so its tab says so; and
// file and folder names complete whatever their case ("cd adar" + Tab finds Adar). zsh reads its start-up files from
// $ZDOTDIR, so Adar points that at a folder of its own whose files run the user's own first, exactly as without Adar,
// add these few lines and give $ZDOTDIR back.

// ZshFiles are zsh's start-up files as Adar's terminals read them, by name.
func ZshFiles() map[string]string {
	// not ported
	return nil
}

// Integrates says whether Adar knows how to add to this shell on goos.
func Integrates(shell, goos string) bool {
	// not ported
	return false
}

// ShellIntegration writes the start-up files (only those that changed) and returns what the shell's environment needs
// to read them; ok is false when they could not be written (the shell then starts as without Adar).
func ShellIntegration(userDataDir string, anyCase bool, userZdotdir string) (env map[string]string, ok bool) {
	// not ported
	return nil, false
}
