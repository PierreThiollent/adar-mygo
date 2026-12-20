package main

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

func testCommit(sha string, parents ...string) shared.Commit {
	short := sha
	if len(short) > 7 {
		short = short[:7]
	}
	return shared.Commit{SHA: sha, ShortSHA: short, Parents: parents, AuthorName: "A", AuthorEmail: "a@x", CommitterName: "A", CommitterEmail: "a@x", Subject: "subject " + sha}
}

func testStash(index int, sha, base string) shared.Stash {
	return shared.Stash{Index: index, Ref: fmt.Sprintf("stash@{%d}", index), SHA: sha, BaseSHA: base, Message: fmt.Sprintf("WIP %d", index)}
}

func layoutOf(commits []shared.Commit) graphLayout {
	in := make([]layoutCommit, len(commits))
	for i, c := range commits {
		in[i] = layoutCommit{SHA: c.SHA, Parents: c.Parents}
	}
	return computeGraph(in, nil)
}

// graphOpts tunes testModel.
type graphOpts struct {
	head    string
	showWip bool
	stashes []shared.Stash
}

func testModel(commits []shared.Commit, o graphOpts) displayModel {
	return buildDisplayRows(displayInput{Commits: commits, Layout: layoutOf(commits), HeadSHA: o.head, ShowWip: o.showWip, Stashes: o.stashes})
}

// edgesOf is row i's edges in short, a dashed one marked *; nil when the row is missing.
func edgesOf(m displayModel, i int) []string {
	if i >= len(m.Rows) {
		return nil
	}
	out := []string{}
	for _, e := range m.Rows[i].Edges {
		s := fmtEdge(e)
		if e.Kind == edgePass {
			s = fmt.Sprintf("p%d", e.From)
		}
		if e.Dashed {
			s += "*"
		}
		out = append(out, s)
	}
	slices.Sort(out)
	return out
}

func keysOf(m displayModel) []string {
	out := []string{}
	for _, r := range m.Rows {
		out = append(out, r.Key)
	}
	return out
}

// lane is row i's lane, -1 when the row is missing.
func lane(m displayModel, i int) int {
	if i >= len(m.Rows) {
		return -1
	}
	return m.Rows[i].Lane
}

func color(m displayModel, i int) int {
	if i >= len(m.Rows) {
		return -100
	}
	return m.Rows[i].Color
}

// checkRowContinuity checks the lanes leaving each row are those entering the next (dashed connectors included).
func checkRowContinuity(t *testing.T, m displayModel) {
	t.Helper()
	for i := 0; i+1 < len(m.Rows); i++ {
		var bottom, top []int
		for _, e := range m.Rows[i].Edges {
			if e.Kind != edgeIn && !slices.Contains(bottom, e.To) {
				bottom = append(bottom, e.To)
			}
		}
		for _, e := range m.Rows[i+1].Edges {
			if e.Kind != edgeOut && !slices.Contains(top, e.From) {
				top = append(top, e.From)
			}
		}
		slices.Sort(bottom)
		slices.Sort(top)
		if !slices.Equal(top, bottom) {
			t.Errorf("row %d→%d: %v enter, %v leave", i, i+1, top, bottom)
		}
	}
}

func linearHistory() []shared.Commit {
	return []shared.Commit{testCommit("C", "B"), testCommit("B", "A"), testCommit("A")}
}

func TestBuildDisplayRows(t *testing.T) {
	linear := linearHistory()

	t.Run("maps commits 1:1 without WIP or stashes", func(t *testing.T) {
		m := testModel(linear, graphOpts{})
		eq(t, "keys", keysOf(m), []string{"C", "B", "A"})
		eq(t, "index of B", m.Index["B"], 1)
		eq(t, "max lanes", m.MaxLanes, 1)
	})

	t.Run("puts a WIP row on top with a dashed line straight into HEAD", func(t *testing.T) {
		m := testModel(linear, graphOpts{head: "C", showWip: true})
		eq(t, "keys", keysOf(m), []string{wipKey, "C", "B", "A"})
		eq(t, "WIP lane", lane(m, 0), 0)
		eq(t, "row 0", edgesOf(m, 0), []string{"o0>0*"})
		eq(t, "row 1", edgesOf(m, 1), []string{"i0>0*", "o0>0"})
		checkRowContinuity(t, m)
	})

	t.Run("routes the WIP connector through a free lane when HEAD is further down", func(t *testing.T) {
		// main (lane 0) has newer commits; HEAD is the feature tip F in lane 1.
		m := testModel([]shared.Commit{testCommit("M2", "M1"), testCommit("F", "M1"), testCommit("M1")}, graphOpts{head: "F", showWip: true})
		eq(t, "keys", keysOf(m), []string{wipKey, "M2", "F", "M1"})
		eq(t, "WIP lane", lane(m, 0), 1)
		eq(t, "row 1", edgesOf(m, 1), []string{"o0>0", "p1*"})
		eq(t, "row 2", edgesOf(m, 2), []string{"i1>1*", "o1>1", "p0"})
		eq(t, "WIP colour", color(m, 0), color(m, 2))
		checkRowContinuity(t, m)
	})

	t.Run("uses another lane when HEAD has a child above it (detached HEAD)", func(t *testing.T) {
		m := testModel(linear, graphOpts{head: "B", showWip: true})
		// Lane 0 is busy with C → B, so the WIP line takes lane 1 and curves into B.
		eq(t, "WIP lane", lane(m, 0), 1)
		eq(t, "row 1", edgesOf(m, 1), []string{"o0>0", "p1*"})
		eq(t, "row 2", edgesOf(m, 2), []string{"i0>0", "i1>0*", "o0>0"})
		eq(t, "max lanes", m.MaxLanes, 2)
		checkRowContinuity(t, m)
	})

	t.Run("shows a bare WIP node when HEAD is unborn or not loaded", func(t *testing.T) {
		empty := testModel(nil, graphOpts{showWip: true})
		if len(empty.Rows) != 1 || empty.Rows[0].Kind != rowWip || len(empty.Rows[0].Edges) != 0 {
			t.Errorf("rows %+v", empty.Rows)
		}
		eq(t, "max lanes", empty.MaxLanes, 1)
		missing := testModel(linear, graphOpts{head: "ZZZ", showWip: true})
		eq(t, "row 0", edgesOf(missing, 0), []string{})
		checkRowContinuity(t, missing)
	})

	t.Run("inserts stash rows right above their base commit", func(t *testing.T) {
		m := testModel(linear, graphOpts{stashes: []shared.Stash{testStash(0, "S0", "B")}})
		eq(t, "keys", keysOf(m), []string{"C", stashKey("S0"), "B", "A"})
		if len(m.Rows) == 4 {
			s := m.Rows[1]
			eq(t, "kind", s.Kind, rowStash)
			eq(t, "colour", s.Color, neutralColor)
			// Lane 0 carries C → B, so the stash sits in lane 1 and connects into B.
			eq(t, "lane", s.Lane, 1)
		}
		eq(t, "row 1", edgesOf(m, 1), []string{"o1>1*", "p0"})
		eq(t, "row 2", edgesOf(m, 2), []string{"i0>0", "i1>0*", "o0>0"})
		checkRowContinuity(t, m)
	})

	t.Run("stacks several stashes on the same base in separate lanes, newest first", func(t *testing.T) {
		m := testModel(linear, graphOpts{stashes: []shared.Stash{testStash(1, "S1", "C"), testStash(0, "S0", "C")}})
		eq(t, "keys", keysOf(m), []string{stashKey("S0"), stashKey("S1"), "C", "B", "A"})
		// Even on a tip, stashes branch off to the side instead of sitting inline.
		eq(t, "lanes", []int{lane(m, 0), lane(m, 1)}, []int{1, 2})
		eq(t, "row 1", edgesOf(m, 1), []string{"o2>2*", "p1*"})
		eq(t, "row 2", edgesOf(m, 2), []string{"i1>0*", "i2>0*", "o0>0"})
		checkRowContinuity(t, m)
	})

	t.Run("skips stashes whose base commit is not loaded", func(t *testing.T) {
		eq(t, "rows", len(testModel(linear, graphOpts{stashes: []shared.Stash{testStash(0, "S0", "nope")}}).Rows), 3)
	})

	t.Run("routes the WIP connector around stash rows", func(t *testing.T) {
		m := testModel(linear, graphOpts{head: "C", showWip: true, stashes: []shared.Stash{testStash(0, "S0", "C")}})
		eq(t, "keys", keysOf(m), []string{wipKey, stashKey("S0"), "C", "B", "A"})
		// WIP sits right above HEAD in its lane; the stash branches off to the side.
		eq(t, "lanes", []int{lane(m, 0), lane(m, 1)}, []int{0, 1})
		eq(t, "row 0", edgesOf(m, 0), []string{"o0>0*"})
		eq(t, "row 1", edgesOf(m, 1), []string{"o1>1*", "p0*"})
		eq(t, "row 2", edgesOf(m, 2), []string{"i0>0*", "i1>0*", "o0>0"})
		eq(t, "WIP colour", color(m, 0), color(m, 2))
		checkRowContinuity(t, m)
	})

	t.Run("keeps WIP in HEAD's lane with several stashes on HEAD and a branch beside it", func(t *testing.T) {
		// HEAD = M (lane 0) with stashes on it; feature tip F (lane 1) is older than M.
		commits := []shared.Commit{testCommit("M", "B"), testCommit("F", "B"), testCommit("B", "A"), testCommit("A")}
		m := testModel(commits, graphOpts{head: "M", showWip: true, stashes: []shared.Stash{testStash(0, "S0", "M"), testStash(1, "S1", "M")}})
		eq(t, "keys", keysOf(m), []string{wipKey, stashKey("S0"), stashKey("S1"), "M", "F", "B", "A"})
		eq(t, "lanes", []int{lane(m, 0), lane(m, 1), lane(m, 2)}, []int{0, 1, 2})
		eq(t, "row 3", edgesOf(m, 3), []string{"i0>0*", "i1>0*", "i2>0*", "o0>0"})
		checkRowContinuity(t, m)
	})

	t.Run("reserves the WIP lane in stash rows above a HEAD that is further down", func(t *testing.T) {
		// main tip M2 has a stash; HEAD is the feature tip F (lane 1).
		commits := []shared.Commit{testCommit("M2", "M1"), testCommit("F", "M1"), testCommit("M1")}
		m := testModel(commits, graphOpts{head: "F", showWip: true, stashes: []shared.Stash{testStash(0, "S0", "M2")}})
		eq(t, "keys", keysOf(m), []string{wipKey, stashKey("S0"), "M2", "F", "M1"})
		eq(t, "WIP lane", lane(m, 0), 1)
		// Lane 1 carries the WIP line, so the stash moves one further right.
		eq(t, "stash lane", lane(m, 1), 2)
		eq(t, "row 1", edgesOf(m, 1), []string{"o2>2*", "p1*"})
		checkRowContinuity(t, m)
	})

	t.Run("reuses cached commit rows so unchanged rows keep their identity", func(t *testing.T) {
		layout := layoutOf(linear)
		cache := rowCache{}
		a := buildDisplayRows(displayInput{Commits: linear, Layout: layout, HeadSHA: "C", Cache: cache})
		b := buildDisplayRows(displayInput{Commits: linear, Layout: layout, HeadSHA: "C", ShowWip: true, Cache: cache})
		if len(a.Rows) != 3 || len(b.Rows) != 4 {
			t.Fatalf("%d and %d rows", len(a.Rows), len(b.Rows))
		}
		// Row B is untouched by the WIP connector (HEAD is C): the same row.
		if b.Rows[2] != a.Rows[1] {
			t.Error("row B rebuilt")
		}
		// Row C gets the dashed connector: a new row.
		if b.Rows[1] == a.Rows[0] {
			t.Error("row C kept")
		}
		if b.Rows[1].Commit != &linear[0] {
			t.Error("row C is not of the commit given")
		}
	})

	t.Run("flags merge commits", func(t *testing.T) {
		m := testModel([]shared.Commit{testCommit("M", "A", "B"), testCommit("B", "A"), testCommit("A")}, graphOpts{})
		if len(m.Rows) != 3 || !m.Rows[0].IsMerge || m.Rows[1].IsMerge {
			t.Errorf("rows %+v", m.Rows)
		}
	})
}

func TestLanesInRange(t *testing.T) {
	// Three branches forked from a root and merged back one by one: m2 (lane 0) merges c (2), m1 (0) merges b (1).
	commits := []shared.Commit{
		testCommit("m2", "m1", "c"),
		testCommit("c", "root"),
		testCommit("m1", "a", "b"),
		testCommit("b", "root"),
		testCommit("a", "root"),
		testCommit("root"),
	}
	m := testModel(commits, graphOpts{})

	t.Run("counts the lanes touched by the rows in range (nodes and lines)", func(t *testing.T) {
		eq(t, "all", lanesInRange(m.Rows, 0, len(m.Rows)-1), m.MaxLanes)
		// The root row alone only uses lane 0, but lines from the other lanes converge into it.
		root, ok := m.Index["root"]
		if !ok {
			t.Fatal("no root row")
		}
		eq(t, "root", lanesInRange(m.Rows, root, root), m.MaxLanes)
		// Any single row reaches at least its own node lane.
		for i, r := range m.Rows {
			if n := lanesInRange(m.Rows, i, i); n <= r.Lane {
				t.Errorf("row %d: %d lanes", i, n)
			}
		}
	})

	t.Run("clamps the range and returns 0 when empty", func(t *testing.T) {
		eq(t, "clamped", lanesInRange(m.Rows, -5, 100), m.MaxLanes)
		eq(t, "reversed", lanesInRange(m.Rows, 3, 2), 0)
		eq(t, "no rows", lanesInRange(nil, 0, 10), 0)
	})

	t.Run("includes the lanes of stash and WIP connectors", func(t *testing.T) {
		with := testModel(commits, graphOpts{head: "m2", showWip: true, stashes: []shared.Stash{testStash(0, "s0", "m2")}})
		i := slices.IndexFunc(with.Rows, func(r *displayRow) bool { return r.Kind == rowStash })
		if i < 0 {
			t.Fatal("no stash row")
		}
		eq(t, "stash row", lanesInRange(with.Rows, i, i), with.Rows[i].Lane+1)
		eq(t, "all", lanesInRange(with.Rows, 0, len(with.Rows)-1), with.MaxLanes)
	})
}

func TestSelectionHelpers(t *testing.T) {
	linear := linearHistory()

	t.Run("maps selections to keys and back", func(t *testing.T) {
		m := testModel(linear, graphOpts{head: "C", showWip: true, stashes: []shared.Stash{testStash(0, "S0", "B")}})
		eq(t, "none", selectionKey(selection{}), "")
		eq(t, "wip", findSelectionIndex(m, selection{Kind: selectWip}), 0)
		eq(t, "B", findSelectionIndex(m, selection{Kind: selectCommit, SHA: "B"}), 3)
		eq(t, "stash", findSelectionIndex(m, selection{Kind: selectStash, SHA: "S0"}), 2)
		eq(t, "missing", findSelectionIndex(m, selection{Kind: selectCommit, SHA: "missing"}), -1)
		if len(m.Rows) == 5 {
			eq(t, "stash row", rowSelection(m.Rows[2]), selection{Kind: selectStash, SHA: "S0"})
			eq(t, "C row", rowSelection(m.Rows[1]), selection{Kind: selectCommit, SHA: "C"})
			eq(t, "WIP row", rowSelection(m.Rows[0]), selection{Kind: selectWip})
		} else {
			t.Errorf("%d rows", len(m.Rows))
		}
	})

	t.Run("finds abbreviated shas", func(t *testing.T) {
		m := testModel([]shared.Commit{testCommit("abcdef1234567890abcdef1234567890abcdef12")}, graphOpts{})
		eq(t, "abbreviated", findSelectionIndex(m, selection{Kind: selectCommit, SHA: "abcdef1"}), 0)
	})

	t.Run("finds the nearest commit row for Shift+Arrow ranges (skips WIP / stash rows)", func(t *testing.T) {
		m := testModel(linear, graphOpts{head: "C", showWip: true, stashes: []shared.Stash{testStash(0, "S0", "B")}})
		// rows: wip, C, stash, B, A
		for _, c := range []struct{ from, dir, want int }{{2, 1, 3}, {2, -1, 1}, {0, -1, -1}, {4, 1, 4}, {9, 1, -1}} {
			if got := nearestCommitRow(m.Rows, c.from, c.dir); got != c.want {
				t.Errorf("nearestCommitRow(%d, %d) = %d, want %d", c.from, c.dir, got, c.want)
			}
		}
	})

	t.Run("navigates with keys and clamps", func(t *testing.T) {
		for _, c := range []struct {
			current int
			key     string
			count   int
			want    int
			ok      bool
		}{
			{-1, "ArrowDown", 10, 0, true},
			{3, "ArrowDown", 10, 4, true},
			{9, "ArrowDown", 10, 9, true},
			{0, "ArrowUp", 10, 0, true},
			{4, "Home", 10, 0, true},
			{4, "End", 10, 9, true},
			{4, "PageDown", 10, 9, true},
			{8, "PageUp", 10, 3, true},
			{2, "x", 10, 0, false},
			{0, "ArrowDown", 0, 0, false},
		} {
			got, ok := navigate(c.current, c.key, c.count, 5)
			if ok != c.ok || ok && got != c.want {
				t.Errorf("navigate(%d, %s, %d) = %d, %v; want %d, %v", c.current, c.key, c.count, got, ok, c.want, c.ok)
			}
		}
	})

	t.Run("checks ancestry through loaded commits", func(t *testing.T) {
		commits := []shared.Commit{testCommit("M", "B", "F"), testCommit("F", "A"), testCommit("B", "A"), testCommit("A"), testCommit("X")}
		for _, c := range []struct {
			ancestor, descendant string
			want                 bool
		}{{"A", "M", true}, {"F", "M", true}, {"F", "B", false}, {"X", "M", false}, {"M", "M", true}} {
			if got := isAncestor(commits, c.ancestor, c.descendant); got != c.want {
				t.Errorf("isAncestor(%s, %s) = %v", c.ancestor, c.descendant, got)
			}
		}
	})

	t.Run("orders a multi-selection oldest first", func(t *testing.T) {
		commits := []shared.Commit{testCommit("D", "C"), testCommit("C", "B"), testCommit("B", "A"), testCommit("A")}
		shas := []string{}
		for _, c := range oldestFirst(commits, []string{"D", "B", "C"}) {
			shas = append(shas, c.SHA)
		}
		eq(t, "order", shas, []string{"B", "C", "D"})
	})
}

func TestWipCounters(t *testing.T) {
	t.Run("detects working changes", func(t *testing.T) {
		eq(t, "nil", hasWorkingChanges(nil), false)
		eq(t, "clean", hasWorkingChanges(&shared.WorkingStatus{}), false)
		eq(t, "untracked", hasWorkingChanges(&shared.WorkingStatus{Unstaged: []shared.FileChange{{Path: "x", Status: shared.FileStatusUntracked}}}), true)
		eq(t, "conflicted", hasWorkingChanges(&shared.WorkingStatus{Conflicted: []shared.ConflictFile{{Path: "x", Kind: shared.ConflictBothModified}}}), true)
	})

	t.Run("counts files once across staged and unstaged", func(t *testing.T) {
		c := wipCounts(&shared.WorkingStatus{
			Staged: []shared.FileChange{
				{Path: "new.ts", Status: shared.FileStatusAdded},
				{Path: "mod.ts", Status: shared.FileStatusModified},
				{Path: "gone.ts", Status: shared.FileStatusDeleted},
			},
			Unstaged: []shared.FileChange{
				{Path: "new.ts", Status: shared.FileStatusModified},
				{Path: "mod.ts", Status: shared.FileStatusModified},
				{Path: "untracked.txt", Status: shared.FileStatusUntracked},
				{Path: "ren.ts", OldPath: "old.ts", Status: shared.FileStatusRenamed},
				{Path: "conf.ts", Status: shared.FileStatusConflicted},
			},
			Conflicted: []shared.ConflictFile{{Path: "conf.ts", Kind: shared.ConflictBothModified}},
		})
		eq(t, "counts", c, wipTally{Modified: 2, Added: 2, Deleted: 1, Conflicts: 1})
	})
}

func sref(name string, kind shared.RefType, sha string, change ...func(*shared.Ref)) shared.Ref {
	full := "refs/tags/" + name
	switch kind {
	case shared.RefTypeBranch:
		full = "refs/heads/" + name
	case shared.RefTypeRemote:
		full = "refs/remotes/" + name
	}
	r := shared.Ref{Name: name, FullName: full, Type: kind, SHA: sha}
	for _, c := range change {
		c(&r)
	}
	return r
}

func strp(s string) *string { return &s }

func pillRefs(change ...func(*shared.RefsResult)) *shared.RefsResult {
	r := &shared.RefsResult{
		Head: shared.HeadInfo{SHA: strp("A"), Branch: strp("main")},
		Branches: []shared.Ref{
			sref("feature", shared.RefTypeBranch, "A"),
			sref("main", shared.RefTypeBranch, "A", func(r *shared.Ref) { r.IsHead, r.Upstream = true, "origin/main" }),
			sref("dev", shared.RefTypeBranch, "B", func(r *shared.Ref) { r.Upstream = "origin/dev" }),
		},
		Remotes: []shared.Ref{
			sref("origin/main", shared.RefTypeRemote, "A", func(r *shared.Ref) { r.Remote = "origin" }),
			sref("origin/HEAD", shared.RefTypeRemote, "A", func(r *shared.Ref) { r.Remote, r.IsSymbolic = "origin", true }),
			sref("origin/dev", shared.RefTypeRemote, "C", func(r *shared.Ref) { r.Remote = "origin" }),
			sref("upstream/main", shared.RefTypeRemote, "A", func(r *shared.Ref) { r.Remote = "upstream" }),
		},
		Tags: []shared.Ref{sref("v1.0", shared.RefTypeTag, "A")},
	}
	for _, c := range change {
		c(r)
	}
	return r
}

// pillWords are pills as "kind:label" (or with text, "kind:pillText").
func pillWords(pills []pill, text bool) []string {
	out := []string{}
	for _, p := range pills {
		label := p.Label
		if text {
			label = pillText(p)
		}
		out = append(out, string(p.Kind)+":"+label)
	}
	return out
}

func refNames(refs []shared.Ref) []string {
	out := []string{}
	for _, r := range refs {
		out = append(out, r.Name)
	}
	return out
}

func TestBuildPillMap(t *testing.T) {
	opts := pillOptions{Hidden: map[string]bool{}, ShowRemotes: true, ShowTags: true}

	t.Run("merges same-named remote branches into the local pill and orders HEAD first", func(t *testing.T) {
		m := buildPillMap(pillRefs(), opts)
		a := m["A"]
		eq(t, "A", pillWords(a, false), []string{"branch:main", "branch:feature", "tag:v1.0"})
		if len(a) > 0 {
			eq(t, "HEAD first", a[0].IsHead, true)
			// The upstream first, then other remotes with the same branch name.
			eq(t, "merged remotes", refNames(a[0].Remotes), []string{"origin/main", "upstream/main"})
		}
		// origin/dev is at another commit than dev: not merged.
		eq(t, "B", pillWords(m["B"], false), []string{"branch:dev"})
		eq(t, "C", pillWords(m["C"], false), []string{"remote:origin/dev"})
		eq(t, "local branches", refNames(localBranchesIn(a)), []string{"main", "feature"})
	})

	t.Run("respects hidden refs and the remote / tag settings", func(t *testing.T) {
		hidden := opts
		hidden.Hidden = map[string]bool{"refs/heads/main": true, "refs/tags/v1.0": true}
		// main hidden: its remotes show on their own.
		eq(t, "hidden", pillWords(buildPillMap(pillRefs(), hidden)["A"], false), []string{"branch:feature", "remote:origin/main", "remote:upstream/main"})
		none := buildPillMap(pillRefs(), pillOptions{Hidden: map[string]bool{}})
		eq(t, "no remotes", pillWords(none["A"], false), []string{"branch:main", "branch:feature"})
		if a := none["A"]; len(a) > 0 && len(a[0].Remotes) != 0 {
			t.Errorf("remotes %v", refNames(a[0].Remotes))
		}
		if _, ok := none["C"]; ok {
			t.Error("a pill for a remote branch")
		}
	})

	t.Run("adds a detached HEAD pill", func(t *testing.T) {
		m := buildPillMap(pillRefs(func(r *shared.RefsResult) { r.Head = shared.HeadInfo{SHA: strp("B"), Detached: true} }), opts)
		eq(t, "B", pillWords(m["B"], false), []string{"detached:HEAD", "branch:dev"})
	})

	t.Run("names another worktree's detached HEAD after the local branches", func(t *testing.T) {
		heads := []shared.WorktreeHead{{Path: "/tmp/repo-pre", Name: "repo-pre", SHA: "A"}}
		a := buildPillMap(pillRefs(func(r *shared.RefsResult) { r.WorktreeHeads = heads }), opts)["A"]
		eq(t, "A", pillWords(a, true), []string{"branch:main", "branch:feature", "worktree:HEAD · repo-pre", "tag:v1.0"})
		if len(a) == 4 {
			w := a[2]
			eq(t, "is HEAD", w.IsHead, false)
			eq(t, "key", w.Key, "worktree:/tmp/repo-pre")
			eq(t, "title", pillTitle(w), "HEAD of the worktree repo-pre, detached at A (no branch)\n/tmp/repo-pre")
		}
		eq(t, "local branches", refNames(localBranchesIn(a)), []string{"main", "feature"})
		heads[0].Missing = true
		gone := buildPillMap(pillRefs(func(r *shared.RefsResult) { r.WorktreeHeads = heads }), opts)["A"]
		if len(gone) != 4 {
			t.Fatalf("%d pills", len(gone))
		}
		if title := pillTitle(gone[2]); !strings.Contains(title, "/tmp/repo-pre (its folder is gone)") {
			t.Errorf("title %q", title)
		}
	})

	t.Run("returns an empty map without refs", func(t *testing.T) {
		eq(t, "pills", len(buildPillMap(nil, opts)), 0)
	})
}

func TestLooseCommits(t *testing.T) {
	// main: M → B → A. A worktree's HEAD is on L2 → L1 → B, in no branch.
	commits := []shared.Commit{testCommit("M", "B", "S"), testCommit("L2", "L1"), testCommit("S", "B"), testCommit("L1", "B"), testCommit("B", "A"), testCommit("A")}
	refs := func(change ...func(*shared.RefsResult)) *shared.RefsResult {
		r := &shared.RefsResult{
			Head:     shared.HeadInfo{SHA: strp("M"), Branch: strp("main")},
			Branches: []shared.Ref{{Name: "main", FullName: "refs/heads/main", Type: shared.RefTypeBranch, SHA: "M", IsHead: true}},
		}
		for _, c := range change {
			c(r)
		}
		return r
	}
	withHeads := func(r *shared.RefsResult) {
		r.WorktreeHeads = []shared.WorktreeHead{{Path: "/tmp/pre", Name: "pre", SHA: "L2"}}
	}
	sorted := func(set map[string]bool) []string { return slices.Sorted(maps.Keys(set)) }

	t.Run("are the commits only a detached HEAD keeps", func(t *testing.T) {
		eq(t, "worktree HEAD", sorted(looseCommits(commits, refs(withHeads))), []string{"L1", "L2"})
		// This repository's own detached HEAD keeps commits in no branch too.
		eq(t, "own HEAD", sorted(looseCommits(commits, refs(func(r *shared.RefsResult) { r.Head = shared.HeadInfo{SHA: strp("L2"), Detached: true} }))), []string{"L1", "L2"})
	})

	t.Run("are none without a detached HEAD, or once a ref holds them", func(t *testing.T) {
		eq(t, "no detached HEAD", len(looseCommits(commits, refs())), 0)
		eq(t, "no refs", len(looseCommits(commits, nil)), 0)
		tagged := refs(withHeads, func(r *shared.RefsResult) {
			r.Tags = []shared.Ref{{Name: "old", FullName: "refs/tags/old", Type: shared.RefTypeTag, SHA: "L1"}}
		})
		eq(t, "tagged", sorted(looseCommits(commits, tagged)), []string{"L2"})
		pushed := refs(withHeads, func(r *shared.RefsResult) {
			r.Remotes = []shared.Ref{{Name: "origin/old", FullName: "refs/remotes/origin/old", Type: shared.RefTypeRemote, SHA: "L2"}}
		})
		eq(t, "pushed", len(looseCommits(commits, pushed)), 0)
	})

	t.Run("leave out what other refs keep (a commit no HEAD reaches)", func(t *testing.T) {
		// X is in the log through a ref Adar does not list (refs/pull/1/head): not a HEAD's.
		withPull := append([]shared.Commit{testCommit("X", "B")}, commits...)
		eq(t, "loose", sorted(looseCommits(withPull, refs(withHeads))), []string{"L1", "L2"})
	})

	t.Run("counts what one HEAD alone keeps", func(t *testing.T) {
		loose := looseCommits(commits, refs(withHeads))
		eq(t, "L2", looseFrom(commits, loose, "L2"), 2)
		eq(t, "L1", looseFrom(commits, loose, "L1"), 1)
		eq(t, "M", looseFrom(commits, loose, "M"), 0)
		// Another HEAD on L1 keeps it as well: only L2 is that worktree's alone.
		eq(t, "L2 beside L1", looseFrom(commits, loose, "L2", "L1"), 1)
	})
}

func TestHighlightRanges(t *testing.T) {
	t.Run("finds literal case-insensitive matches", func(t *testing.T) {
		eq(t, "fix", highlightRanges("Fix bug in fix-up", "fix"), [][2]int{{0, 3}, {11, 14}})
		eq(t, "empty", len(highlightRanges("abc", "")), 0)
		eq(t, "aa", highlightRanges("aaaa", "aa"), [][2]int{{0, 2}, {2, 4}})
	})
}
