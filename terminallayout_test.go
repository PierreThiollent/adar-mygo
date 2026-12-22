package main

import (
	"slices"
	"strings"
	"testing"
)

// threePanes splits the right pane vertically.
func threePanes() *paneTree {
	return splitPane(splitPane(pane("a"), "a", "b", "row"), "b", "c", "column")
}

// testLeaf builds an expected leaf independently of pane.
func testLeaf(id string) *paneTree { return &paneTree{Kind: "pane", ID: id} }

// testSplit builds an expected divider.
func testSplit(dir paneAxis, ratio float64, a, b *paneTree) *paneTree {
	return &paneTree{Kind: "split", Dir: dir, Ratio: ratio, A: a, B: b}
}

// terminalIDs joins the tab identifiers.
func terminalIDs(tabs []terminalTab) string {
	var s string
	for _, tab := range tabs {
		s += tab.id
	}
	return s
}

// TestPaneTree covers pane tree.
func TestPaneTree(t *testing.T) {
	t.Run("splits a pane to the right or down, in reading order", func(t *testing.T) {
		eq(t, "split", threePanes(), testSplit("row", .5, testLeaf("a"), testSplit("column", .5, testLeaf("b"), testLeaf("c"))))
		eq(t, "order", panesOf(threePanes()), []string{"a", "b", "c"})
		eq(t, "missing", splitPane(pane("a"), "x", "b", "row"), pane("a"))
	})
	t.Run("gives a closed pane’s room to its neighbour", func(t *testing.T) {
		eq(t, "remove b", removePane(threePanes(), "b"), testSplit("row", .5, pane("a"), pane("c")))
		eq(t, "remove a", removePane(threePanes(), "a"), testSplit("column", .5, pane("b"), pane("c")))
		eq(t, "last", removePane(pane("a"), "a") == nil, true)
		tree := threePanes()
		eq(t, "missing", removePane(tree, "nope") == tree, true)
	})
	t.Run("moves between panes by direction and in order", func(t *testing.T) {
		tree := threePanes()
		eq(t, "direction", neighbour(tree, "a", "right"), "b")
		eq(t, "direction", neighbour(tree, "b", "left"), "a")
		eq(t, "direction", neighbour(tree, "c", "left"), "a")
		eq(t, "direction", neighbour(tree, "b", "down"), "c")
		eq(t, "direction", neighbour(tree, "c", "up"), "b")
		eq(t, "direction", neighbour(tree, "a", "left"), "")
		eq(t, "direction", neighbour(tree, "a", "down"), "")
		eq(t, "direction", neighbour(setRatio(tree, []int{1}, 0.3), "a", "right"), "c")
		eq(t, "direction", stepPane(tree, "c", 1), "a")
		eq(t, "direction", stepPane(tree, "a", -1), "c")
	})
	t.Run("moves a pane to a side of another one", func(t *testing.T) {
		two := setRatio(splitPane(pane("a"), "a", "b", "row"), nil, .3)
		eq(t, "move", movePane(two, "b", "a", "left"), testSplit("row", 0.7, pane("b"), pane("a")))
		eq(t, "move", movePane(two, "a", "b", "right"), testSplit("row", 0.7, pane("b"), pane("a")))
		eq(t, "move", movePane(two, "b", "a", "up"), testSplit("column", 0.5, pane("b"), pane("a")))
		eq(t, "move", movePane(two, "b", "a", "down"), testSplit("column", 0.5, pane("a"), pane("b")))
		eq(t, "unchanged", movePane(two, "b", "a", "right") == two, true)
		eq(t, "unchanged", movePane(two, "a", "b", "left") == two, true)
		eq(t, "unchanged", movePane(two, "a", "a", "left") == two, true)
		eq(t, "unchanged", movePane(two, "x", "a", "left") == two, true)
		eq(t, "unchanged", movePane(two, "a", "x", "left") == two, true)
		left := movePane(threePanes(), "c", "a", "left")
		eq(t, "left", panesOf(left), []string{"c", "a", "b"})
		eq(t, "tree", left, testSplit("row", .5, testSplit("row", .5, pane("c"), pane("a")), pane("b")))
		eq(t, "down", movePane(threePanes(), "a", "c", "down"), testSplit("column", .5, pane("b"), testSplit("column", .5, pane("c"), pane("a"))))
		eq(t, "up", panesOf(movePane(threePanes(), "c", "b", "up")), []string{"a", "c", "b"})
		for _, side := range []string{"left", "right", "up", "down"} {
			ids := panesOf(movePane(threePanes(), "b", "a", side))
			slices.Sort(ids)
			eq(t, side, ids, []string{"a", "b", "c"})
		}
	})
	t.Run("finds the side of a pane a point is nearest to", func(t *testing.T) {
		eq(t, "side", sideAt(0.1, 0.5), "left")
		eq(t, "side", sideAt(0.9, 0.5), "right")
		eq(t, "side", sideAt(0.5, 0.1), "up")
		eq(t, "side", sideAt(0.5, 0.95), "down")
		eq(t, "side", sideAt(0.2, 0.1), "up")
		eq(t, "side", sideAt(0.7, 0.6), "right")
	})
	t.Run("moves a tab before another one, or to the end", func(t *testing.T) {
		tabs := []terminalTab{{id: "a"}, {id: "b"}, {id: "c"}}
		eq(t, "order", terminalIDs(moveBefore(tabs, "c", "a")), "cab")
		eq(t, "order", terminalIDs(moveBefore(tabs, "a", "c")), "bac")
		eq(t, "order", terminalIDs(moveBefore(tabs, "a", "")), "bca")
		eq(t, "order", terminalIDs(moveBefore(tabs, "b", "a")), "bac")
		if got := moveBefore(tabs, "a", "b"); len(got) != len(tabs) || &got[0] != &tabs[0] {
			t.Error("slice replaced")
		}
		if got := moveBefore(tabs, "c", ""); len(got) != len(tabs) || &got[0] != &tabs[0] {
			t.Error("slice replaced")
		}
		if got := moveBefore(tabs, "a", "a"); len(got) != len(tabs) || &got[0] != &tabs[0] {
			t.Error("slice replaced")
		}
		if got := moveBefore(tabs, "x", "a"); len(got) != len(tabs) || &got[0] != &tabs[0] {
			t.Error("slice replaced")
		}
		if got := moveBefore(tabs, "a", "x"); len(got) != len(tabs) || &got[0] != &tabs[0] {
			t.Error("slice replaced")
		}
	})
	t.Run("names a tab after its terminal while its focused pane offers what to start", func(t *testing.T) {
		choice := newChoiceID()
		tree := splitPane(pane("a"), "a", choice, "row")
		for _, id := range []string{"a", choice} {
			eq(t, "name", namingPane(terminalTab{tree: tree, focused: id}, nil), "a")
		}
		more := newChoiceID()
		two := splitPane(splitPane(tree, choice, "b", "column"), choice, more, "row")
		from := map[string]string{choice: "b", more: choice}
		lookup := func(id string) string { return from[id] }
		eq(t, "origin", namingPane(terminalTab{tree: two, focused: more}, lookup), "b")
		eq(t, "fallback", namingPane(terminalTab{tree: removePane(two, "b"), focused: more}, lookup), "a")
		eq(t, "alone", namingPane(terminalTab{tree: pane(choice), focused: choice}, nil), choice)
	})
}

func TestStepTerminalTabPlace(t *testing.T) {
	tabs := []terminalTab{{id: "a"}, {id: "b", name: "Build"}, {id: "c"}}
	left := stepTerminalTabPlace(tabs, "b", -1)
	eq(t, "left", terminalIDs(left), "bac")
	eq(t, "right", terminalIDs(stepTerminalTabPlace(tabs, "b", 1)), "acb")
	eq(t, "first", terminalIDs(stepTerminalTabPlace(tabs, "a", -1)), "abc")
	eq(t, "last", terminalIDs(stepTerminalTabPlace(tabs, "c", 1)), "abc")
	eq(t, "missing", terminalIDs(stepTerminalTabPlace(tabs, "x", 1)), "abc")
	eq(t, "unchanged source", terminalIDs(tabs), "abc")
	eq(t, "preserved name", left[0].name, "Build")
}

func TestRenameTerminalTab(t *testing.T) {
	tabs := []terminalTab{{id: "a", name: "Original"}, {id: "b", name: "Other"}}
	if !renameTerminalTab(tabs, "a", "  Build  ") || tabs[0].name != "Build" || tabs[1].name != "Other" {
		t.Fatalf("renaming should trim and affect only the targeted tab: %#v", tabs)
	}
	if renameTerminalTab(tabs, "missing", "ignored") || renameTerminalTab(tabs, "a", "Build") {
		t.Fatal("missing or unchanged tab should not report an edit")
	}
	if !renameTerminalTab(tabs, "a", "  ") || tabs[0].name != "" {
		t.Fatal("an empty name should restore the automatic label")
	}
	long := strings.Repeat("é", 41)
	if !renameTerminalTab(tabs, "a", long) || tabs[0].name != strings.Repeat("é", 40) {
		t.Fatal("long names should be truncated without splitting Unicode")
	}
}
