package shared

import (
	"testing"
)

func TestWhichAgent(t *testing.T) {
	t.Run("takes the trailers first, then the branch prefix, then the folder", func(t *testing.T) {
		for _, c := range []struct {
			coAuthors      []string
			branch, folder string
			want           string
		}{
			{[]string{"Codex", "Claude"}, "claude/x", "/p/app", "Codex"},
			{nil, "claude/hold-rooms", "/p/app", "Claude"},
			{nil, "feature/x", "/p/app/.claude/worktrees/x", "Claude"},
			{nil, "feature/x", "/p/app", ""},
			{nil, "", "/p/app", ""},
		} {
			if got := AgentOf(c.coAuthors, c.branch, c.folder); got != c.want {
				t.Errorf("AgentOf(%q, %q, %q) = %q, want %q", c.coAuthors, c.branch, c.folder, got, c.want)
			}
		}
	})
}
