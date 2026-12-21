package terminal

import (
	"os"
	"path/filepath"
)

// What Adar adds to the user's shell in its terminals (zsh, the shell macOS comes with): the shell tells the terminal
// which folder it is in, so a new pane starts where its neighbour is, and what it is running, so its tab says so; and
// file and folder names complete whatever their case ("cd adar" + Tab finds Adar). zsh reads its start-up files from
// $ZDOTDIR, so Adar points that at a folder of its own whose files run the user's own first, exactly as without Adar,
// add these few lines and give $ZDOTDIR back.

// ZshFiles are zsh's start-up files as Adar's terminals read them, by name.
func ZshFiles() map[string]string {
	return map[string]string{".zshenv": `# Adar's terminal: your own .zshenv first.
if [[ -n $ADAR_USER_ZDOTDIR ]]; then ZDOTDIR=$ADAR_USER_ZDOTDIR; else unset ZDOTDIR; fi
[[ -f ${ZDOTDIR:-$HOME}/.zshenv ]] && builtin source "${ZDOTDIR:-$HOME}/.zshenv"
# It may have chosen another folder for the rest of your files.
ADAR_USER_ZDOTDIR=${ZDOTDIR-}
ZDOTDIR=$ADAR_ZDOTDIR
`,
		".zprofile": `# Adar's terminal: your own .zprofile.
if [[ -n $ADAR_USER_ZDOTDIR ]]; then ZDOTDIR=$ADAR_USER_ZDOTDIR; else unset ZDOTDIR; fi
[[ -f ${ZDOTDIR:-$HOME}/.zprofile ]] && builtin source "${ZDOTDIR:-$HOME}/.zprofile"
ZDOTDIR=$ADAR_ZDOTDIR
`,
		".zshrc": `# Adar's terminal: your own .zshrc, then what Adar adds (Settings › Terminal).
# The system's zshrc put the history beside these files: it belongs with yours.
[[ $HISTFILE == "$ADAR_ZDOTDIR/.zsh_history" ]] && HISTFILE=${ADAR_USER_ZDOTDIR:-$HOME}/.zsh_history
if [[ -n $ADAR_USER_ZDOTDIR ]]; then ZDOTDIR=$ADAR_USER_ZDOTDIR; else unset ZDOTDIR; fi
[[ -f ${ZDOTDIR:-$HOME}/.zshrc ]] && builtin source "${ZDOTDIR:-$HOME}/.zshrc"

# The folder this shell is in, told to the terminal (OSC 7): a new pane starts where this one is.
_adar_report_cwd() {
  emulate -L zsh
  setopt no_multibyte
  local i c out=
  for (( i = 1; i <= ${#PWD}; i++ )); do
    c=$PWD[i]
    if [[ $c == [a-zA-Z0-9/._~-] ]]; then out+=$c; else out+=%${(l:2::0:)$(( [##16] #c ))}; fi
  done
  builtin printf '\e]7;file://%s%s\a' "$HOST" "$out"
}
autoload -Uz add-zsh-hook
add-zsh-hook chpwd _adar_report_cwd
_adar_report_cwd

# What this shell runs, told to the terminal (an OSC of Adar's own): its tab says "npm run dev" while that runs,
# and the shell's name or folder again at the prompt. A line that starts with a space is kept out, as zsh's
# history may be told to do. These run before your own hooks, which may give the terminal a title of yours.
_adar_report_command() {
  emulate -L zsh
  local line=${1:-$2}
  [[ $line == ' '* ]] && line=
  line=${line//[[:cntrl:]]/ }
  builtin printf '\e]7717;adar;command;%s\a' "${line[1,400]}"
}
_adar_report_prompt() { builtin printf '\e]7717;adar;command;\a' }
typeset -ga preexec_functions precmd_functions
preexec_functions=(_adar_report_command ${preexec_functions:#_adar_report_command})
precmd_functions=(_adar_report_prompt ${precmd_functions:#_adar_report_prompt})

if [[ -n $ADAR_COMPLETE_ANY_CASE ]]; then
  # File and folder names complete whatever their case; commands and options stay exact. It takes zsh's completion
  # system, started here (its cache beside these files) when your own files did not start it.
  if (( ! $+functions[compdef] )); then
    autoload -Uz compinit && compinit -i -d "$ADAR_ZDOTDIR/.zcompdump"
  fi
  zstyle ':completion:*:*:*:*:(all-|globbed-|)files' matcher 'm:{a-z}={A-Z}'
  zstyle ':completion:*:*:*:*:(local-|path-|)directories' matcher 'm:{a-z}={A-Z}'
fi

if [[ -n $ADAR_CLAUDE_SETTINGS ]]; then
  # Agents typed by hand say what they are doing like the ones a launcher starts (the dot on the tab): Claude Code
  # with Adar's hooks on top of your settings, Codex with its terminal notifications on. Functions of your own win.
  if (( ! $+functions[claude] )); then
    claude() {
      if [[ " $* " == *" --settings"* ]]; then command claude "$@"; else command claude --settings "$ADAR_CLAUDE_SETTINGS" "$@"; fi
    }
  fi
  if (( ! $+functions[codex] )); then
    codex() { command codex -c tui.notifications=true "$@" }
  fi
fi

# A login shell has its .zlogin left to read; for any other this was the last file.
[[ -o login ]] && ZDOTDIR=$ADAR_ZDOTDIR
`,
		".zlogin": `# Adar's terminal: your own .zlogin; from here on $ZDOTDIR is yours again.
if [[ -n $ADAR_USER_ZDOTDIR ]]; then ZDOTDIR=$ADAR_USER_ZDOTDIR; else unset ZDOTDIR; fi
[[ -f ${ZDOTDIR:-$HOME}/.zlogin ]] && builtin source "${ZDOTDIR:-$HOME}/.zlogin"
`}
}

// Integrates says whether Adar knows how to add to this shell on goos.
func Integrates(shell, goos string) bool {
	return goos != "windows" && filepath.Base(shell) == "zsh"
}

// ShellIntegration writes the start-up files (only those that changed) and returns what the shell's environment needs
// to read them; ok is false when they could not be written (the shell then starts as without Adar).
func ShellIntegration(userDataDir string, anyCase bool, userZdotdir string) (env map[string]string, ok bool) {
	dir := filepath.Join(userDataDir, "terminal", "zsh")
	if os.MkdirAll(dir, 0700) != nil {
		return nil, false
	}
	for name, body := range ZshFiles() {
		if writePrivate(filepath.Join(dir, name), []byte(body)) != nil {
			return nil, false
		}
	}
	env = map[string]string{"ZDOTDIR": dir, "ADAR_ZDOTDIR": dir, "ADAR_USER_ZDOTDIR": userZdotdir}
	if anyCase {
		env["ADAR_COMPLETE_ANY_CASE"] = "1"
	}
	return env, true
}

// Replace generated settings atomically, never writing through a link.
func writePrivate(path string, data []byte) error {
	f, e := os.CreateTemp(filepath.Dir(path), ".adar-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	if _, e = f.Write(data); e != nil {
		f.Close()
		return e
	}
	if e = f.Close(); e != nil {
		return e
	}
	return os.Rename(f.Name(), path)
}
