package terminal

import (
	"slices"
	"strings"
	"testing"
)

func TestWhatAdarAddsToZsh(t *testing.T) {
	t.Run("only for zsh, and not on Windows", func(t *testing.T) {
		for _, c := range []struct {
			shell, goos string
			want        bool
		}{
			{"/bin/zsh", "darwin", true},
			{"/opt/homebrew/bin/zsh", "linux", true},
			{"/bin/bash", "darwin", false},
			{"zsh", "windows", false},
		} {
			if got := Integrates(c.shell, c.goos); got != c.want {
				t.Errorf("Integrates(%q, %q) = %v", c.shell, c.goos, got)
			}
		}
	})

	t.Run("reads each of the user’s start-up files first and gives $ZDOTDIR back", func(t *testing.T) {
		files := ZshFiles()
		var names []string
		for name := range files {
			names = append(names, name)
		}
		slices.Sort(names)
		if want := []string{".zlogin", ".zprofile", ".zshenv", ".zshrc"}; !slices.Equal(names, want) {
			t.Fatalf("files %q, want %q", names, want)
		}
		for name, text := range files {
			if want := `builtin source "${ZDOTDIR:-$HOME}/` + name + `"`; !strings.Contains(text, want) {
				t.Errorf("%s lacks %q", name, want)
			}
		}
		rc := files[".zshrc"]
		// The history file the system put beside Adar's files goes back with the user's.
		if want := `[[ $HISTFILE == "$ADAR_ZDOTDIR/.zsh_history" ]] && HISTFILE=${ADAR_USER_ZDOTDIR:-$HOME}/.zsh_history`; !strings.Contains(rc, want) {
			t.Errorf(".zshrc lacks %q", want)
		}
		// Names of files and folders in any case, only when asked; commands are left exact.
		if want := `zstyle ':completion:*:*:*:*:(local-|path-|)directories' matcher 'm:{a-z}={A-Z}'`; !strings.Contains(rc, want) {
			t.Errorf(".zshrc lacks %q", want)
		}
		if asked, start := strings.Index(rc, "ADAR_COMPLETE_ANY_CASE"), strings.Index(rc, "compinit"); asked < 0 || start < 0 || asked > start {
			t.Errorf("ADAR_COMPLETE_ANY_CASE at %d, compinit at %d", asked, start)
		}
		// .zlogin is the last one: nothing sets Adar's folder again after it.
		if strings.Contains(files[".zlogin"], "ZDOTDIR=$ADAR_ZDOTDIR") {
			t.Error(".zlogin sets Adar's folder again")
		}
	})
}
