package shared

import (
	"reflect"
	"strings"
	"testing"
)

func TestWhichAgent(t *testing.T) {
	t.Run("reads the agents named in Co-Authored-By trailers, in the order first seen", func(t *testing.T) {
		got := AgentsNamed([]string{"Claude <noreply@anthropic.com>", "Ane <ane@example.com>", "codex <codex@openai.com>", "Claude Fable <x@y>"})
		if want := []string{"Claude", "Codex"}; !reflect.DeepEqual(got, want) {
			t.Errorf("AgentsNamed = %q, want %q", got, want)
		}
		got = CoAuthorAgents([]string{"Fix it\n\nCo-Authored-By: Claude <noreply@anthropic.com>", "Other\n\nco-authored-by: Cursor Agent <a@b>\nReviewed-by: Claude"})
		if want := []string{"Claude", "Cursor"}; !reflect.DeepEqual(got, want) {
			t.Errorf("CoAuthorAgents = %q, want %q", got, want)
		}
		if got := CoAuthorAgents([]string{"No trailers here"}); len(got) != 0 {
			t.Errorf("CoAuthorAgents(no trailers) = %q, want none", got)
		}
	})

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

func TestAgentNotices(t *testing.T) {
	t.Run("validates the notices the UI asks for", func(t *testing.T) {
		sha := strings.Repeat("a", 40)
		notice := func(change func(n, open map[string]any)) map[string]any {
			open := map[string]any{"path": "/p/landing", "repo": "/p/landing", "view": "commit", "sha": sha}
			n := map[string]any{"title": "Committed to main", "subtitle": "landing", "body": "Fix · 1 file", "open": open}
			if change != nil {
				change(n, open)
			}
			return n
		}
		want := AgentNotice{Title: "Committed to main", Subtitle: "landing", Body: "Fix · 1 file",
			Open: AgentOpen{Path: "/p/landing", Repo: "/p/landing", View: AgentViewCommit, SHA: sha}}
		if got, ok := ParseAgentNotice(notice(nil)); !ok || got != want {
			t.Errorf("ParseAgentNotice(ok) = %+v, %v; want %+v", got, ok, want)
		}
		got, ok := ParseAgentNotice(notice(func(_, o map[string]any) { o["sha"] = "not-a-sha" }))
		if wantOpen := (AgentOpen{Path: "/p/landing", Repo: "/p/landing", View: AgentViewCommit}); !ok || got.Open != wantOpen {
			t.Errorf("a bad SHA: open = %+v, %v; want %+v", got.Open, ok, wantOpen)
		}
		for name, bad := range map[string]any{
			"unknown view": notice(func(_, o map[string]any) { o["view"] = "agents" }),
			"null path":    notice(func(_, o map[string]any) { o["path"] = nil }),
			"title 7":      notice(func(n, _ map[string]any) { n["title"] = 7 }),
			"null":         nil,
		} {
			if got, ok := ParseAgentNotice(bad); ok {
				t.Errorf("%s: ParseAgentNotice = %+v, want refused", name, got)
			}
		}
	})
}
