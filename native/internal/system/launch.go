package system

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"unicode"

	"github.com/PierreThiollent/adar-mygo/native/internal/git"
)

// StartApp starts a GUI application without waiting for its window to close.
func StartApp(dir, command string, args ...string) error {
	cmd := exec.Command(command, args...)
	cmd.Dir = dir
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() /* reap the independent application */ }()
	return nil
}

// editorArgs understands quoting, but never expands variables or runs a shell.
func editorArgs(command string) []string {
	var args []string
	var word strings.Builder
	var quote rune
	started := false
	chars := []rune(command)
	for i := 0; i < len(chars); i++ {
		c := chars[i]
		switch {
		case quote != 0 && c == quote:
			quote = 0
		case quote == 0 && (c == '\'' || c == '"'):
			quote = c
		case quote == 0 && unicode.IsSpace(c):
			if started {
				args = append(args, word.String())
				word.Reset()
				started = false
			}
			continue
		case c == '\\' && i+1 < len(chars) && ((quote == 0 && runtime.GOOS != "windows") || (quote == '"' && strings.ContainsRune("\"\\$`", chars[i+1]))):
			i++
			word.WriteRune(chars[i])
		default:
			word.WriteRune(c)
		}
		started = true
	}
	if started {
		args = append(args, word.String())
	}
	return args
}

// OpenEditor passes the absolute path as a single final argument to the user's editor.
func OpenEditor(command, path string) error {
	if runtime.GOOS == "darwin" && strings.HasSuffix(strings.ToLower(strings.TrimSuffix(command, "/")), ".app") {
		return exec.Command("open", "-a", command, path).Run()
	}
	args := []string{command}
	if _, err := os.Stat(command); err != nil {
		args = editorArgs(command)
	}
	if len(args) == 0 || args[0] == "" {
		return errors.New("the editor command is empty")
	}
	if err := StartApp("", args[0], append(args[1:], path)...); err != nil {
		return fmt.Errorf("could not run editor (check Settings → Editor): %w", err)
	}
	return nil
}

// OpenTerminal opens a terminal in dir. The directory is never a command line.
func OpenTerminal(dir, app string) error {
	switch runtime.GOOS {
	case "darwin":
		if app = strings.TrimSpace(app); app == "" {
			app = "Terminal"
		}
		return exec.Command("open", "-a", app, dir).Run()
	case "windows":
		if loc, ok := git.WSLTarget(dir, runtime.GOOS); ok {
			return StartApp("", filepath.Join(os.Getenv("SystemRoot"), "System32", "wsl.exe"), "-d", loc.Distro, "--cd", loc.Linux)
		}
		return StartApp(dir, "wt.exe", "-d", ".")
	}
	var err error
	for _, args := range [][]string{{"x-terminal-emulator"}, {"gnome-terminal", "--working-directory=" + dir}, {"konsole", "--workdir", dir}, {"xfce4-terminal", "--working-directory=" + dir}, {"kitty", "--directory", dir}, {"alacritty", "--working-directory", dir}, {"xterm"}} {
		if err = StartApp(dir, args[0], args[1:]...); err == nil {
			return nil
		}
	}
	return fmt.Errorf("could not open a terminal: %w", err)
}
