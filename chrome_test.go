package main

import (
	"slices"
	"testing"
)

// moveItem moves arr[from] to to, as splice does.
func moveItem[T any](arr []T, from, to int) []T {
	a := slices.Clone(arr)
	x := a[from]
	a = slices.Delete(a, from, from+1)
	return slices.Insert(a, min(max(to, 0), len(a)), x)
}

func TestReorderIndex(t *testing.T) {
	tabs := []string{"a", "b", "c", "d"}
	t.Run("moves a tab right", func(t *testing.T) {
		// Drop "a" on the right half of "c": b c a d; on its left half: b a c d.
		eq(t, "right half", moveItem(tabs, 0, reorderIndex(0, 2, true)), []string{"b", "c", "a", "d"})
		eq(t, "left half", moveItem(tabs, 0, reorderIndex(0, 2, false)), []string{"b", "a", "c", "d"})
	})
	t.Run("moves a tab left", func(t *testing.T) {
		eq(t, "left half", moveItem(tabs, 3, reorderIndex(3, 0, false)), []string{"d", "a", "b", "c"})
		eq(t, "right half", moveItem(tabs, 3, reorderIndex(3, 0, true)), []string{"a", "d", "b", "c"})
	})
	t.Run("is a no-op when dropped on itself or its neighbour edge", func(t *testing.T) {
		eq(t, "itself left", reorderIndex(1, 1, false), 1)
		eq(t, "itself right", reorderIndex(1, 1, true), 1)
		eq(t, "left neighbour", reorderIndex(1, 0, true), 1)
		eq(t, "right neighbour", reorderIndex(1, 2, false), 1)
	})
	t.Run("moves to the end", func(t *testing.T) {
		eq(t, "end", moveItem(tabs, 0, reorderIndex(0, 3, true)), []string{"b", "c", "d", "a"})
	})
}

func TestProgressAndBusy(t *testing.T) {
	t.Run("picks the latest progress for the active repo or global ops", func(t *testing.T) {
		progress := map[string]progressState{
			"fetch-1": {Message: "fetch other", RepoPath: "/other"},
			"push-1":  {Message: "pushing", RepoPath: "/repo", Percent: fp(40)},
			"fetch-2": {Message: "fetch other 2", RepoPath: "/other"},
		}
		ids := []string{"fetch-1", "push-1", "fetch-2"}
		got, ok := pickProgress(progress, ids, "/repo")
		if !ok || got.OpID != "push-1" || got.State.Message != "pushing" {
			t.Errorf("got %+v, %v", got, ok)
		}
		if _, ok := pickProgress(progress, ids, "/none"); ok {
			t.Error("progress for /none")
		}
		if got, ok := pickProgress(map[string]progressState{"clone-1": {Message: "Receiving objects"}}, []string{"clone-1"}, ""); !ok || got.OpID != "clone-1" {
			t.Errorf("clone %+v, %v", got, ok)
		}
	})

	t.Run("finds the latest entry with a prefix", func(t *testing.T) {
		progress := map[string]progressState{"clone-a": {Message: "a"}, "push-x": {Message: "x"}, "clone-b": {Message: "b"}}
		ids := []string{"clone-a", "push-x", "clone-b"}
		if got, ok := latestProgressWithPrefix(progress, ids, "clone"); !ok || got.Message != "b" {
			t.Errorf("clone %+v, %v", got, ok)
		}
		if _, ok := latestProgressWithPrefix(progress, ids, "pull"); ok {
			t.Error("a pull")
		}
	})

	t.Run("lists busy labels for the active repo", func(t *testing.T) {
		busy := map[string]string{"push:/repo": "Pushing…", "fetch:/other": "Fetching…", "clone:clone-1": "Cloning…", "fetch:/repo/sub": "x"}
		keys := []string{"push:/repo", "fetch:/other", "clone:clone-1", "fetch:/repo/sub"}
		eq(t, "/repo", busyLabelsFor(busy, keys, "/repo"), []string{"Pushing…", "Cloning…"})
		eq(t, "none", busyLabelsFor(busy, keys, ""), []string{"Cloning…"})
		eq(t, "push", isBusyFor(busy, "push", "/repo"), true)
		eq(t, "pull", isBusyFor(busy, "pull", "/repo"), false)
	})
}

func TestFormatting(t *testing.T) {
	t.Run("formats git versions", func(t *testing.T) {
		for raw, want := range map[string]string{
			"git version 2.39.5 (Apple Git-154)": "2.39.5",
			"2.47.1":                             "2.47.1",
			"git version 2.45.2.windows.1":       "2.45.2.windows.1",
			"unknown":                            "",
			"":                                   "",
		} {
			eq(t, raw, formatGitVersion(raw), want)
		}
	})

	t.Run("normalises timestamps", func(t *testing.T) {
		eq(t, "seconds", toUnixSeconds(1_760_000_000), int64(1_760_000_000))
		eq(t, "milliseconds", toUnixSeconds(1_760_000_000_123), int64(1_760_000_000))
	})

	t.Run("tildifies paths", func(t *testing.T) {
		eq(t, "inside", tildify("/Users/me/Projects/x", "/Users/me"), "~/Projects/x")
		eq(t, "home", tildify("/Users/me", "/Users/me/"), "~")
		eq(t, "prefix only", tildify("/Users/meow/x", "/Users/me"), "/Users/meow/x")
		eq(t, "no home", tildify("/x", ""), "/x")
	})

	t.Run("labels HEAD", func(t *testing.T) {
		eq(t, "branch", headLabel(&headView{Branch: "main", SHA: "abc"}), "main")
		eq(t, "detached", headLabel(&headView{Detached: true, SHA: "abc"}), "detached HEAD")
		eq(t, "unknown", headLabel(nil), "…")
	})

	t.Run("clamps console height and formats badges", func(t *testing.T) {
		eq(t, "low", clampConsoleHeight(50, 900), 120.0)
		eq(t, "high", clampConsoleHeight(5000, 900), 720.0)
		eq(t, "fits", clampConsoleHeight(240, 900), 240.0)
		eq(t, "0", badgeCount(0), "")
		eq(t, "7", badgeCount(7), "7")
		eq(t, "150", badgeCount(150), "99+")
	})
}

func TestDistinctParents(t *testing.T) {
	t.Run("gives no hint to unique names", func(t *testing.T) {
		eq(t, "hints", len(distinctParents([]namedPath{{"/a/x/one", "one"}, {"/a/x/two", "two"}})), 0)
	})
	t.Run("uses the nearest differing parent folder", func(t *testing.T) {
		m := distinctParents([]namedPath{{"/tmp/fx/demo", "demo"}, {"/tmp/fx2/demo/", "demo"}, {"/tmp/other", "other"}})
		eq(t, "fx", m["/tmp/fx/demo"], "fx")
		eq(t, "fx2", m["/tmp/fx2/demo/"], "fx2")
		if _, ok := m["/tmp/other"]; ok {
			t.Error("a hint for a unique name")
		}
	})
	t.Run("walks up until the labels differ", func(t *testing.T) {
		m := distinctParents([]namedPath{{"/work/a/src/app", "app"}, {"/work/b/src/app", "app"}})
		eq(t, "a", m["/work/a/src/app"], "a/src")
		eq(t, "b", m["/work/b/src/app"], "b/src")
	})
	t.Run("handles different depths, root parents and duplicate paths", func(t *testing.T) {
		m := distinctParents([]namedPath{{"/x/demo", "demo"}, {"/y/x/demo", "demo"}, {"/x/demo", "demo"}})
		eq(t, "x", m["/x/demo"], "x")
		eq(t, "y/x", m["/y/x/demo"], "y/x")
		root := distinctParents([]namedPath{{"/demo", "demo"}, {"/home/demo", "demo"}})
		eq(t, "root", root["/demo"], "/")
		eq(t, "home", root["/home/demo"], "home")
	})
	t.Run("works with Windows paths", func(t *testing.T) {
		m := distinctParents([]namedPath{{`C:\code\one\repo`, "repo"}, {`C:\code\two\repo`, "repo"}})
		eq(t, "one", m[`C:\code\one\repo`], "one")
	})
}

func TestIsFullscreenWindow(t *testing.T) {
	// Electron guessed full screen from the viewport and screen sizes; a MyGo window knows its own state (window
	// state), read at feature 1.
	for _, name := range []string{
		"detects native full screen (viewport exactly covers the screen)",
		"is false for normal and maximised windows (menu bar stays visible)",
		"accounts for the UI zoom (viewport in CSS px, rounded down)",
		"honours the HTML fullscreen API and ignores missing metrics",
	} {
		t.Run(name, func(t *testing.T) { t.Skip("MyGo's window reports full screen itself") })
	}
}

func TestPendingUpdateVersion(t *testing.T) {
	// Updates go through MyGo's updater plugin, which shows its own window: the status bar's pending version is
	// read from it at feature 11.
	for _, name := range []string{"is the new version while available or downloaded", "is null otherwise"} {
		t.Run(name, func(t *testing.T) { t.Skip("updates are MyGo's updater plugin") })
	}
}

func TestTabHints(t *testing.T) {
	t.Run("drops the folder hint inside a group unless two tabs of that group share a name", func(t *testing.T) {
		tabs := []namedPath{{"/w/OBS/api", "api"}, {"/w/Other/api", "api"}, {"/w/OBS/app", "app"}, {"/x/a/app", "app"}}
		hints := tabHints(tabs, [][]string{{"/w/OBS/api", "/w/OBS/app"}})
		for _, p := range []string{"/w/OBS/api", "/w/OBS/app"} {
			if _, ok := hints[p]; ok {
				t.Errorf("a hint for %s", p)
			}
		}
		eq(t, "Other", hints["/w/Other/api"], "Other")
		eq(t, "a", hints["/x/a/app"], "a")

		same := tabHints([]namedPath{{"/p/one/demo", "demo"}, {"/p/two/demo", "demo"}}, [][]string{{"/p/one/demo", "/p/two/demo"}})
		eq(t, "one", same["/p/one/demo"], "one")
		eq(t, "two", same["/p/two/demo"], "two")
	})
}
