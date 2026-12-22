package shared

import (
	"reflect"
	"testing"
)

func TestParseOpenRepoArgs(t *testing.T) {
	t.Run("honours only explicit absolute --open-repo= arguments", func(t *testing.T) {
		got := ParseOpenRepoArgs([]string{
			"/Applications/Adar.app/Contents/MacOS/Adar",
			"--open-repo=/Users/me/code/app",
			"-psn_0_12345",
			"/Users/me/other",
			"--open-repo=relative/path",
			"--open-repo=",
			"--open-repo=/Users/me/code/app",
		})
		if want := []string{"/Users/me/code/app"}; !reflect.DeepEqual(got, want) {
			t.Errorf("got %q, want %q", got, want)
		}
	})
	t.Run("accepts paths with spaces and Windows drive paths", func(t *testing.T) {
		got := ParseOpenRepoArgs([]string{"--open-repo=/Users/me/My Repo", `--open-repo=C:\code\x`})
		if want := []string{"/Users/me/My Repo", `C:\code\x`}; !reflect.DeepEqual(got, want) {
			t.Errorf("got %q, want %q", got, want)
		}
	})
}
