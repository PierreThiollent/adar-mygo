package main

import (
	"strconv"
	"strings"
	"testing"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// rebaseCommits builds five commits in chronological order.
func rebaseCommits() []shared.Commit {
	var out []shared.Commit
	for n := 1; n <= 5; n++ {
		id := strconv.Itoa(n)
		sha := strings.Repeat(id, 40)
		date := int64(1700000000 + n)
		c := shared.Commit{SHA: sha, ShortSHA: sha[:7], Subject: "subject " + id, AuthorName: "Ada", AuthorEmail: "ada@example.com", AuthorDate: date, CommitterName: "Ada", CommitterEmail: "ada@example.com", CommitterDate: date}
		if n == 2 {
			c.Body = "body two"
		}
		out = append(out, c)
	}
	return out
}

// rebaseSHAs returns the original commit order.
func rebaseSHAs() []string {
	var out []string
	for _, c := range rebaseCommits() {
		out = append(out, c.SHA)
	}
	return out
}

// withActions applies the user's choices to the oldest commits.
func withActions(actions ...shared.RebaseAction) []rebaseEntry {
	e := initialEntries(rebaseCommits()[:len(actions)])
	for i, a := range actions {
		e = setAction(e, i, a)
	}
	return e
}

// firstSquash requires a group before testing its message.
func firstSquash(t *testing.T, e []rebaseEntry) squashGroup {
	t.Helper()
	gs := computeGroups(e).groups
	if len(gs) == 0 {
		t.Fatal("missing squash group")
	}
	return gs[0]
}

// checkRebaseMessage compares optional messages without indexing missing entries.
func checkRebaseMessage(t *testing.T, e []rebaseEntry, i int, want *string) {
	t.Helper()
	if len(e) <= i {
		t.Errorf("missing entry %d", i)
		return
	}
	eq(t, "message", e[i].message, want)
}

// sameRebaseList checks that a no-op preserves the original slice.
func sameRebaseList[T any](t *testing.T, got, want []T) {
	t.Helper()
	if len(got) == 0 || len(got) != len(want) || &got[0] != &want[0] {
		t.Error("expected original nonempty list")
	}
}

// TestRebaseBasics covers basics.
func TestRebaseBasics(t *testing.T) {
	t.Run("starts with every commit picked, in todo order", func(t *testing.T) {
		commits := rebaseCommits()
		entries := initialEntries(commits)
		var actions []shared.RebaseAction
		var shas []string
		for _, entry := range entries {
			actions = append(actions, entry.action)
			shas = append(shas, entry.commit.SHA)
		}
		eq(t, "picks", actions, []shared.RebaseAction{"pick", "pick", "pick", "pick", "pick"})
		eq(t, "order", shas, rebaseSHAs())
		eq(t, "modified", isModified(entries, commits), false)
	})
	t.Run("maps shortcut keys", func(t *testing.T) {
		for k, want := range map[string]shared.RebaseAction{"p": "pick", "R": "reword", "e": "edit", "s": "squash", "f": "fixup", "d": "drop", "x": ""} {
			eq(t, k, actionForKey(k), want)
		}
	})
	t.Run("builds full messages", func(t *testing.T) {
		for body, want := range map[string]string{"": "s", "b\n\n": "s\n\nb", "\nb": "s\n\nb"} {
			eq(t, "message", fullMessage(shared.Commit{Subject: "s", Body: body}), want)
		}
	})
	t.Run("detects modifications", func(t *testing.T) {
		c := rebaseCommits()
		e := initialEntries(c)
		eq(t, "action", isModified(setAction(e, 0, "drop"), c), true)
		eq(t, "order", isModified(moveEntry(e, 0, 1), c), true)
	})
}

// TestSetAction covers setAction.
func TestSetAction(t *testing.T) {
	t.Run("pre-fills the original message for reword and clears it otherwise", func(t *testing.T) {
		e := setAction(initialEntries(rebaseCommits()), 1, "reword")
		checkRebaseMessage(t, e, 1, strp("subject 2\n\nbody two"))
		e = setAction(e, 1, "pick")
		checkRebaseMessage(t, e, 1, nil)
	})
	t.Run("returns the same array when nothing changes", func(t *testing.T) {
		e := initialEntries(rebaseCommits())
		sameRebaseList(t, setAction(e, 0, "pick"), e)
		sameRebaseList(t, setAction(e, 99, "drop"), e)
	})
	t.Run("hands a custom group message to another squash member when its carrier leaves", func(t *testing.T) {
		e := withActions("pick", "squash", "squash")
		g := firstSquash(t, e)
		e = setGroupMessage(e, g, strp("combined"))
		checkRebaseMessage(t, e, 1, strp("combined"))
		e = setAction(e, 1, "fixup")
		checkRebaseMessage(t, e, 1, nil)
		checkRebaseMessage(t, e, 2, strp("combined"))
		eq(t, "group", customGroupMessage(e, firstSquash(t, e)), strp("combined"))
	})
}

// TestMoveEntryDisplayMapping covers moveEntry / display mapping.
func TestMoveEntryDisplayMapping(t *testing.T) {
	t.Run("moves entries", func(t *testing.T) {
		eq(t, "forward", moveEntry([]string{"a", "b", "c", "d"}, 0, 2), []string{"b", "c", "a", "d"})
		eq(t, "back", moveEntry([]string{"a", "b", "c", "d"}, 3, 0), []string{"d", "a", "b", "c"})
		eq(t, "end", moveEntry([]string{"a", "b"}, 0, 10), []string{"b", "a"})
		same := []string{"a", "b"}
		sameRebaseList(t, moveEntry(same, 1, 1), same)
		sameRebaseList(t, moveEntry(same, 5, 0), same)
	})
	t.Run("maps display ↔ todo indices", func(t *testing.T) {
		eq(t, "index", toDisplayIndex(5, 0), 4)
		eq(t, "index", toDisplayIndex(5, 4), 0)
		eq(t, "index", toDisplayIndex(5, toDisplayIndex(5, 2)), 2)
	})
	t.Run("computes drop targets in display space", func(t *testing.T) {
		eq(t, "index", dropTargetTodoIndex(5, 0, 0), 4)
		eq(t, "index", dropTargetTodoIndex(5, 4, 5), 0)
		eq(t, "index", dropTargetTodoIndex(5, 2, 2), 2)
		eq(t, "index", dropTargetTodoIndex(5, 2, 3), 2)
		eq(t, "index", dropTargetTodoIndex(5, 2, 1), 3)
	})
}

// TestComputeGroups covers computeGroups.
func TestComputeGroups(t *testing.T) {
	t.Run("melds squash/fixup into the nearest older kept commit", func(t *testing.T) {
		g := computeGroups(withActions("pick", "squash", "fixup", "reword", "squash"))
		eq(t, "groups", g.groups, []squashGroup{{0, []int{1, 2}, []int{1}}, {3, []int{4}, []int{4}}})
		eq(t, "targets", g.targetOf, []*int{nil, new(0), new(0), nil, new(3)})
		eq(t, "membership", g.groupOf, []int{0, 0, 0, 1, 1})
	})
	t.Run("skips dropped commits", func(t *testing.T) {
		eq(t, "targets", computeGroups(withActions("pick", "drop", "squash")).targetOf, []*int{nil, nil, new(0)})
	})
	t.Run("has no target for leading melds", func(t *testing.T) {
		g := computeGroups(withActions("fixup", "squash", "pick"))
		eq(t, "targets", g.targetOf, []*int{nil, nil, nil})
		eq(t, "groups", len(g.groups), 0)
	})
}

// TestGroupMessages covers group messages.
func TestGroupMessages(t *testing.T) {
	t.Run("combines head + squash messages, excluding fixups", func(t *testing.T) {
		e := withActions("pick", "squash", "fixup", "squash")
		g := firstSquash(t, e)
		eq(t, "default", defaultGroupMessage(e, g), "subject 1\n\nsubject 2\n\nbody two\n\nsubject 4")
	})
	t.Run("uses a reworded head message", func(t *testing.T) {
		e := withActions("reword", "squash")
		e = setMessage(e, 0, "new head  ")
		g := firstSquash(t, e)
		eq(t, "reword", defaultGroupMessage(e, g), "new head\n\nsubject 2\n\nbody two")
	})
	t.Run("stores custom messages on the first squash member; last provided wins", func(t *testing.T) {
		e := withActions("pick", "squash", "squash")
		g := firstSquash(t, e)
		e = setGroupMessage(e, g, strp("mine"))
		checkRebaseMessage(t, e, 1, strp("mine"))
		checkRebaseMessage(t, e, 2, nil)
		eq(t, "custom", groupMessage(e, g), "mine")
		e = setMessage(e, 2, "later")
		eq(t, "last", groupMessage(e, g), "later")
		e = setGroupMessage(e, g, nil)
		eq(t, "reset", customGroupMessage(e, g) == nil, true)
	})
}

// TestValidateRebase covers validateRebase.
func TestValidateRebase(t *testing.T) {
	t.Run("accepts a plain todo", func(t *testing.T) {
		eq(t, "issues", len(validateRebase(initialEntries(rebaseCommits()))), 0)
	})
	t.Run("rejects squash/fixup on the oldest kept commit", func(t *testing.T) {
		eq(t, "squash", validateRebase(withActions("squash", "pick")), []rebaseIssue{{new(0), "Cannot squash the oldest commit: there is no earlier commit to combine it with."}})
		issues := validateRebase(withActions("drop", "fixup", "pick"))
		if len(issues) != 1 {
			t.Fatalf("issues: %v", issues)
		}
		eq(t, "fixup", issues[0].index, new(1))
		eq(t, "message", strings.Contains(issues[0].message, "Cannot fixup"), true)
	})
	t.Run("requires at least one kept commit", func(t *testing.T) {
		eq(t, "all dropped", validateRebase(withActions("drop", "drop")), []rebaseIssue{{nil, "At least one commit must be kept."}})
	})
	t.Run("requires non-empty messages", func(t *testing.T) {
		e := setMessage(withActions("pick", "reword"), 1, "   ")
		eq(t, "reword", validateRebase(e), []rebaseIssue{{new(1), "The commit message cannot be empty."}})
		s := withActions("pick", "squash")
		s = setGroupMessage(s, firstSquash(t, s), strp("\n"))
		eq(t, "squash", validateRebase(s), []rebaseIssue{{new(1), "The combined commit message cannot be empty."}})
	})
	t.Run("reports an empty list", func(t *testing.T) {
		eq(t, "empty", len(validateRebase(nil)), 1)
	})
}

// TestBuildTodo covers buildTodo.
func TestBuildTodo(t *testing.T) {
	t.Run("keeps todo order and attaches messages", func(t *testing.T) {
		e := withActions("pick", "reword", "pick", "squash", "drop")
		e = setMessage(e, 1, "Better message\n\nDetails\n")
		todo := buildTodo(e)
		var actions []shared.RebaseAction
		var shas []string
		for _, item := range todo {
			actions = append(actions, item.Action)
			shas = append(shas, item.SHA)
		}
		eq(t, "actions", actions, []shared.RebaseAction{"pick", "reword", "pick", "squash", "drop"})
		eq(t, "shas", shas, rebaseSHAs())
		if len(todo) < 5 {
			t.Fatal("missing todo items")
		}
		eq(t, "reword", todo[1].Message, "Better message\n\nDetails")
		eq(t, "squash", todo[3].Message, "subject 3\n\nsubject 4")
		eq(t, "pick", todo[0].Message, "")
		eq(t, "drop", todo[4].Message, "")
		eq(t, "subject", todo[0].Subject, "subject 1")
	})
	t.Run("sends the custom group message on the first squash item only", func(t *testing.T) {
		e := withActions("pick", "squash", "fixup", "squash")
		todo := buildTodo(setMessage(e, 3, "custom combined"))
		if len(todo) < 4 {
			t.Fatal("missing todo items")
		}
		eq(t, "first", todo[1].Message, "custom combined")
		eq(t, "fixup", todo[2].Message, "")
		eq(t, "last", todo[3].Message, "")
	})
	t.Run("sends no message for fixup-only groups", func(t *testing.T) {
		todo := buildTodo(withActions("pick", "fixup"))
		if len(todo) < 2 {
			t.Fatal("missing fixup")
		}
		eq(t, "fixup", todo[1], shared.RebaseTodoItem{Action: "fixup", SHA: rebaseCommits()[1].SHA, Subject: "subject 2"})
	})
	t.Run("always gives reword items a message", func(t *testing.T) {
		todo := buildTodo([]rebaseEntry{{commit: rebaseCommits()[1], action: "reword"}})
		if len(todo) == 0 {
			t.Fatal("missing reword")
		}
		eq(t, "message", todo[0].Message, "subject 2\n\nbody two")
	})
}

// TestSummary covers summary.
func TestSummary(t *testing.T) {
	t.Run("summarises actions in a stable order", func(t *testing.T) {
		eq(t, "several", summarizeRebase(withActions("pick", "squash", "pick", "drop", "pick")), "5 commits: 3 pick, 1 squash, 1 drop")
		eq(t, "one", summarizeRebase(initialEntries(rebaseCommits()[:1])), "1 commit: 1 pick")
		eq(t, "none", summarizeRebase(nil), "0 commits")
	})
	t.Run("counts resulting commits", func(t *testing.T) {
		eq(t, "result", resultCount(withActions("pick", "squash", "fixup", "drop", "edit")), 2)
	})
}
