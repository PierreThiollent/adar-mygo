package main

import (
	"strings"
	"testing"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// lostFixtureCommit constructs a lost commit with a recognisable hash.
func lostFixtureCommit(c string) shared.LostCommit {
	return shared.LostCommit{SHA: strings.Repeat(c, 40), Subject: "Commit " + c, Author: "Ane", Email: "ane@x", Date: 1}
}

// lostFixture describes a reset that can be undone.
func lostFixture() shared.LostGroup {
	return shared.LostGroup{Kind: "reset", Branch: strp("main"), Date: 1, Move: "reset: moving to HEAD~3", To: strp(strings.Repeat("7", 40)), Commits: []shared.LostCommit{lostFixtureCommit("a"), lostFixtureCommit("b"), lostFixtureCommit("c")}, DaysLeft: new(30), CanMoveBack: true}
}

// TestReflogWords covers reflog words.
func TestReflogWords(t *testing.T) {
	t.Run("says what left each group behind", func(t *testing.T) {
		g := lostFixture()
		eq(t, "reset", groupTitle(g), "main moved back 3 commits")
		eq(t, "detail", groupDetail(g), "From aaaaaaa to 7777777 (reset to HEAD~3)")
		g.Move = "reset: moving to " + strings.Repeat("7", 40)
		eq(t, "hash", groupDetail(g), "From aaaaaaa to 7777777")
		g.Kind = "deleted"
		g.Branch = strp("feat/old-cards")
		g.Move = "checkout: moving from feat/old-cards to main"
		g.Commits = []shared.LostCommit{lostFixtureCommit("e")}
		eq(t, "deleted", groupTitle(g), "feat/old-cards was deleted with 1 commit")
		eq(t, "checkout", groupDetail(g), "Its last commit, eeeeeee, was checked out before you left it for main")
		g.Kind = "detached"
		g.Branch = nil
		g.Move = "checkout: moving from " + strings.Repeat("3", 40) + " to main"
		g.Commits = []shared.LostCommit{lostFixtureCommit("3")}
		eq(t, "detached", groupTitle(g), "1 commit made on a detached HEAD")
		eq(t, "detail", groupDetail(g), "Then you checked out main")
		g = lostFixture()
		g.Kind = "rewritten"
		g.Commits = []shared.LostCommit{lostFixtureCommit("f")}
		eq(t, "rewrite", groupTitle(g), "An old version of a commit you rewrote")
		g = lostFixture()
		g.Kind = "rewritten"
		g.Move = "commit (amend): Fix"
		eq(t, "amend", groupDetail(g), "Amended: the new version is on the branch")
		g.Kind = "other"
		g.Move = ""
		eq(t, "other", groupDetail(g), "No reflog says what left it behind")
		eq(t, "target", moveTarget("checkout: moving from refs/heads/a to refs/heads/b"), "b")
		eq(t, "no target", moveTarget("commit: x"), "")
	})
	t.Run("says what a move did without repeating the subject", func(t *testing.T) {
		for _, tc := range []struct {
			kind                  shared.ReflogKind
			detail, subject, want string
		}{{"commit", "Fix", "Fix", "new commit"}, {"amend", "Fix", "Fix", "amended"}, {"reset", "moving to HEAD~3", "Release", "moving to HEAD~3"}, {"merge", "feat: Fast-forward", "feat: Fast-forward", "feat: Fast-forward"}} {
			eq(t, string(tc.kind), moveDetail(shared.ReflogEntry{Kind: tc.kind, Detail: tc.detail, Subject: tc.subject}), tc.want)
		}
	})
	t.Run("says how long git keeps them", func(t *testing.T) {
		eq(t, "days", keptText(new(24)), "kept 24 more days")
		eq(t, "day", keptText(new(1)), "kept 1 more day")
		eq(t, "expired", keptText(new(0)), "git may forget them at its next cleanup")
		eq(t, "unknown", keptText(nil), "")
	})
	t.Run("names a recovered branch after its commit, free in the repository", func(t *testing.T) {
		for _, tc := range []struct {
			subject string
			taken   []string
			want    string
		}{{"Cards: remember the last one used", nil, "recovered/cards-remember-the-last-one-used"}, {"Fix card icon size", []string{"recovered/fix-card-icon-size"}, "recovered/fix-card-icon-size-2"}, {"Añadir sesión ✨", nil, "recovered/anadir-sesion"}, {"!!!", nil, "recovered/aaaaaaa"}, {strings.Repeat("x", 80), nil, "recovered/" + strings.Repeat("x", 40)}} {
			c := lostFixtureCommit("a")
			c.Subject = tc.subject
			eq(t, tc.subject, recoveredName(c, tc.taken), tc.want)
		}
	})
	t.Run("folds rewritten groups away and finds a commit’s group", func(t *testing.T) {
		groups := []shared.LostGroup{lostFixture(), lostFixture()}
		groups[1].Kind = "rewritten"
		groups[1].Commits = []shared.LostCommit{lostFixtureCommit("f")}
		shown, old := splitGroups(groups)
		eq(t, "shown", shown, groups[:1])
		eq(t, "rewritten", old, groups[1:])
		eq(t, "single", rewrittenText(1), "1 old version of a commit you amended or rebased")
		eq(t, "several", rewrittenText(6), "6 old versions of commits you amended or rebased")
		eq(t, "found", reflogGroupOf(groups, strings.Repeat("f", 40)) == &groups[1], true)
		eq(t, "missing", reflogGroupOf(groups, strings.Repeat("9", 40)) == nil, true)
	})
}
