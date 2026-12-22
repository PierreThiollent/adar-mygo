package system

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestDesktopToolPath(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the PATH of a macOS app")
	}
	got := DesktopToolPath("/usr/bin:/bin:/usr/local/bin", "/Users/pierre")
	want := "/usr/bin:/bin:/usr/local/bin:/opt/homebrew/bin:/Users/pierre/.local/bin"
	if got != want {
		t.Fatalf("desktop PATH = %q; want %q", got, want)
	}
	if got := DesktopToolPath("/usr/bin", "relative"); got != "/usr/bin:/opt/homebrew/bin:/usr/local/bin" {
		t.Fatalf("a relative home must not add relative executable paths: %q", got)
	}
}
func TestAddLoginShellPath(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX shells")
	}
	dir := t.TempDir()
	shell := filepath.Join(dir, "shell")
	// A shell whose start-up files talk, and add a folder.
	if err := os.WriteFile(shell, []byte("#!/bin/sh\necho Welcome\nPATH=\"/opt/node/bin:$PATH\"\nshift\nexec /bin/sh -c \"$@\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SHELL", shell)
	t.Setenv("PATH", "/usr/bin:/bin")
	if err := AddLoginShellPath(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := os.Getenv("PATH"); got != "/usr/bin:/bin:/opt/node/bin" {
		t.Errorf("PATH %q", got)
	}
}
