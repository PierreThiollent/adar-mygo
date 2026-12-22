package shared

import "testing"

func TestDescribeError(t *testing.T) {
	t.Run("prefers the friendly message", func(t *testing.T) {
		err := &AdarError{AdarErrorPayload{Code: CodeDirtyWorktree, Message: "Your local changes to README.md would be overwritten by merge.", Stderr: "error: Your local changes to the following files would be overwritten by merge:\n\tREADME.md"}}
		if got, want := DescribeError(err), "Your local changes to README.md would be overwritten by merge."; got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	})
	t.Run("falls back to the important stderr line", func(t *testing.T) {
		err := &AdarError{AdarErrorPayload{Code: CodeGitFailed, Stderr: "hint: x\nfatal: not a git repository"}}
		if got, want := DescribeError(err), "not a git repository"; got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	})
}
