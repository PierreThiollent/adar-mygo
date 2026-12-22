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

func TestErrorDetail(t *testing.T) {
	for _, c := range []struct {
		name string
		err  *AdarError
		want string
	}{
		{"drops lines that repeat the message and hints",
			&AdarError{AdarErrorPayload{Code: CodeGitFailed, Message: "repository 'x' does not exist", Stderr: "fatal: repository 'x' does not exist\nhint: try again"}}, ""},
		{"keeps new information",
			&AdarError{AdarErrorPayload{Code: CodeGitFailed, Message: "Push rejected", Stderr: " ! [rejected] main -> main (fetch first)\nerror: failed to push some refs"}},
			"! [rejected] main -> main (fetch first)\nerror: failed to push some refs"},
		{"hides git text for dirty-worktree errors (the message already lists the files)",
			&AdarError{AdarErrorPayload{Code: CodeDirtyWorktree, Message: "Your local changes to README.md would be overwritten by merge.", Stderr: "error: Your local changes to the following files would be overwritten by merge:\n\tREADME.md"}}, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := ErrorDetail(c.err, c.err.Message); got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}
