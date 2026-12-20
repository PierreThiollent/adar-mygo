package main

import (
	"fmt"
	"strings"
	"testing"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// blameFixtureLine creates a line attributed to one commit.
func blameFixtureLine(n int, sha string, date shared.UnixSeconds) shared.BlameLine {
	return shared.BlameLine{LineNo: n, OrigLineNo: n, Content: fmt.Sprintf("line %d", n), SHA: sha, AuthorName: "A", AuthorEmail: "a@x", AuthorDate: date, Summary: "s"}
}

// blameFixture includes one uncommitted line and a non-contiguous commit.
func blameFixture() []shared.BlameLine {
	return []shared.BlameLine{blameFixtureLine(1, "aaa", 100), blameFixtureLine(2, "aaa", 100), blameFixtureLine(3, "bbb", 300), blameFixtureLine(4, strings.Repeat("0", 40), 999), blameFixtureLine(5, "aaa", 100), blameFixtureLine(6, "ccc", 200)}
}

// historyTarget identifies an image at a known commit.
func historyTarget() shared.DiffTarget {
	return shared.DiffTarget{Kind: "commit", SHA: "0123456789abcdef0123456789abcdef01234567", Path: "img/a.png"}
}

// TestParseFollowLog covers parseFollowLog.
func TestParseFollowLog(t *testing.T) {
	t.Run("maps commits to the file path and status, following renames", func(t *testing.T) {
		a, b, c, d := strings.Repeat("a", 40), strings.Repeat("b", 40), strings.Repeat("c", 40), strings.Repeat("d", 40)
		out := strings.Join([]string{"\x01" + a, "", "M\tsrc/new name.ts", "\x01" + b, "", "R087\tsrc/old.ts\tsrc/new name.ts", "\x01" + c, "", "A\tsrc/old.ts", "\x01" + d, ""}, "\n")
		got := parseFollowLog(out)
		eq(t, "modified", got[a], shared.FileChange{Status: "modified", Path: "src/new name.ts"})
		eq(t, "rename", got[b], shared.FileChange{Status: "renamed", OldPath: "src/old.ts", Path: "src/new name.ts"})
		eq(t, "added", got[c], shared.FileChange{Status: "added", Path: "src/old.ts"})
		_, ok := got[d]
		eq(t, "merge", ok, false)
	})
	t.Run("builds the git arguments", func(t *testing.T) {
		eq(t, "args", followLogArgs("a b.txt", 10), []string{"log", "--follow", "-M", "--name-status", "--format=%x01%H", "--max-count=10", "--", "a b.txt"})
	})
}

// TestBlameHelpers covers blame helpers.
func TestBlameHelpers(t *testing.T) {
	t.Run("groups consecutive lines of the same commit", func(t *testing.T) {
		groups, groupOf := groupBlame(blameFixture())
		var bounds [][2]int
		var shas []string
		for _, g := range groups {
			bounds = append(bounds, [2]int{g.start, g.end})
			shas = append(shas, g.line.SHA)
		}
		eq(t, "bounds", bounds, [][2]int{{0, 2}, {2, 3}, {3, 4}, {4, 5}, {5, 6}})
		eq(t, "commits", shas, []string{"aaa", "bbb", strings.Repeat("0", 40), "aaa", "ccc"})
		eq(t, "membership", groupOf, []int{0, 0, 1, 2, 3, 4})
	})
	t.Run("ranks ages for the heat stripe, ignoring uncommitted lines", func(t *testing.T) {
		eq(t, "zero", isUncommittedSHA(strings.Repeat("0", 40)), true)
		eq(t, "hash", isUncommittedSHA("a0"), false)
		heat := heatScale(blameFixture())
		if heat == nil {
			t.Error("missing heat scale")
		} else {
			for date, want := range map[int64]float64{100: 0, 200: .5, 300: 1, 250: 1} {
				eq(t, "heat", heat(date), want)
			}
		}
		single := heatScale([]shared.BlameLine{blameFixtureLine(1, "a", 5)})
		if single == nil {
			t.Fatal("missing single-date scale")
		}
		eq(t, "single", single(5), 1.0)
	})
}

// TestTargetHelpers covers target helpers.
func TestTargetHelpers(t *testing.T) {
	t.Run("describes targets", func(t *testing.T) {
		eq(t, "unstaged", describeTarget(shared.DiffTarget{Kind: "unstaged", Path: "x"}), "Unstaged changes")
		eq(t, "staged", describeTarget(shared.DiffTarget{Kind: "staged", Path: "x"}), "Staged changes")
		eq(t, "commit", describeTarget(historyTarget()), "commit 0123456")
		eq(t, "compare", describeTarget(shared.DiffTarget{Kind: "compare", From: "main", To: "abcdef0123456789", Path: "x"}), "main ↔ abcdef0")
		eq(t, "stash", describeTarget(shared.DiffTarget{Kind: "stash", Index: new(2), Path: "x"}), "stash@{2}")
		eq(t, "branch", shortRev("feature/x"), "feature/x")
	})
	t.Run("compares targets", func(t *testing.T) {
		c := historyTarget()
		other := c
		eq(t, "same", sameTarget(&c, &other), true)
		other.SHA = strings.Repeat("f", 40)
		eq(t, "changed", sameTarget(&c, &other), false)
		eq(t, "stage", sameTarget(&shared.DiffTarget{Kind: "unstaged", Path: "a"}, &shared.DiffTarget{Kind: "staged", Path: "a"}), false)
		eq(t, "stash", sameTarget(&shared.DiffTarget{Kind: "stash", Index: new(1), Path: "a"}, &shared.DiffTarget{Kind: "stash", Index: new(1), Path: "a"}), true)
	})
	t.Run("resolves content sources per target", func(t *testing.T) {
		c := historyTarget()
		eq(t, "unstaged", contentSources(shared.DiffTarget{Kind: "unstaged", Path: "a.png"}, shared.FileDiff{Status: "modified"}), diffSources{old: &contentSource{path: "a.png", rev: "INDEX"}, new: &contentSource{path: "a.png", rev: "WORKTREE"}})
		eq(t, "added", contentSources(shared.DiffTarget{Kind: "staged", Path: "a.png"}, shared.FileDiff{Status: "added"}).old == nil, true)
		eq(t, "renamed", contentSources(c, shared.FileDiff{Status: "renamed", OldPath: "img/old.png"}), diffSources{old: &contentSource{path: "img/old.png", rev: shared.ContentRev(c.SHA + "^")}, new: &contentSource{path: "img/a.png", rev: shared.ContentRev(c.SHA)}})
		eq(t, "deleted", contentSources(c, shared.FileDiff{Status: "deleted"}).new == nil, true)
		eq(t, "untracked", contentSources(shared.DiffTarget{Kind: "stash", Index: new(0), Path: "n.png"}, shared.FileDiff{Status: "untracked"}).new, &contentSource{path: "n.png", rev: "stash@{0}", fallbackRev: "stash@{0}^3"})
	})
	t.Run("blame revisions, mime types, sizes and mode changes", func(t *testing.T) {
		c := historyTarget()
		eq(t, "commit", diffBlameRev(c), c.SHA)
		eq(t, "working", diffBlameRev(shared.DiffTarget{Kind: "unstaged", Path: "a"}), "")
		eq(t, "compare", diffBlameRev(shared.DiffTarget{Kind: "compare", From: "a", To: "b", Path: "x"}), "b")
		eq(t, "jpg", imageMIME("x/Y.JPG"), "image/jpeg")
		eq(t, "svg", imageMIME("x.svg"), "image/svg+xml")
		eq(t, "bytes", formatBytes(812), "812 B")
		eq(t, "KB", formatBytes(2048), "2.0 KB")
		eq(t, "MB", formatBytes(3*1024*1024), "3.0 MB")
		eq(t, "changed", modeChangeText(shared.FileDiff{OldMode: "100644", NewMode: "100755"}), "File mode changed from 100644 to 100755")
		eq(t, "same", modeChangeText(shared.FileDiff{OldMode: "100644", NewMode: "100644"}), "")
	})
}
