package system

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestEditorArgs(t *testing.T) {
	got := editorArgs(`"my editor" --new-window 'a b' "" "a\"b" $HOME ;`)
	want := []string{"my editor", "--new-window", "a b", "", `a"b`, "$HOME", ";"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %q", got)
	}
}

func TestOpenEditor(t *testing.T) {
	if output := os.Getenv("ADAR_TEST_EDITOR_OUTPUT"); output != "" {
		if len(os.Args) != 4 || os.Args[2] != "--" {
			t.Fatal(os.Args)
		}
		if err := os.WriteFile(output, []byte(os.Args[3]), 0600); err != nil {
			t.Fatal(err)
		}
		return
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(t.TempDir(), "argument")
	t.Setenv("ADAR_TEST_EDITOR_OUTPUT", output)
	path := filepath.Join(t.TempDir(), "a & b; $HOME.txt")
	if err := OpenEditor(`"`+exe+`" -test.run=^TestOpenEditor$ --`, path); err != nil {
		t.Fatal(err)
	}
	for range 200 {
		if got, err := os.ReadFile(output); err == nil && string(got) == path {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("editor did not receive the exact path")
}
