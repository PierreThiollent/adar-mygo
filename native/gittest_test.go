package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// TestMain keeps the app's git away from the developer's configuration: a global file of the tests' own, with an
// identity to commit as, and no system one.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "adar-native-git-")
	if err != nil {
		panic(err)
	}
	global := filepath.Join(dir, "gitconfig")
	if err := os.WriteFile(global, []byte("[user]\n\tname = Adar Test\n\temail = test@example.com\n[commit]\n\tgpgsign = false\n"), 0o644); err != nil {
		panic(err)
	}
	os.Setenv("GIT_CONFIG_GLOBAL", global)
	os.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

// runTestGit runs git in dir for a test, away from the developer's configuration.
func runTestGit(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+os.DevNull)
	out, err := cmd.CombinedOutput()
	return string(out), err
}
