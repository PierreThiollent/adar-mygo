package main

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/PierreThiollent/adar-mygo/internal/shared"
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
}

func TestSelectionHelpers(t *testing.T) {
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

}
