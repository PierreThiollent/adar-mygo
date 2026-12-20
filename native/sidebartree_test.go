package main

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// treeSHA produces a padded hexadecimal fixture ID.
func treeSHA(n int) string { return fmt.Sprintf("%040x", n) }

// treeBranch creates a local ref and optionally marks it as HEAD.
func treeBranch(name string, head bool) shared.Ref {
	return shared.Ref{Name: name, FullName: "refs/heads/" + name, Type: "branch", SHA: treeSHA(len(name)), IsHead: head}
}

// treeFixture contains nested branches, symbolic refs, tags and stashes.
func treeFixture() shared.RefsResult {
	r := shared.RefsResult{Head: shared.HeadInfo{SHA: strp(treeSHA(4)), Branch: strp("main")}}
	for _, name := range []string{"main", "feature/login", "feature/ui/button", "Feature-zeta", "bugfix/crash"} {
		r.Branches = append(r.Branches, treeBranch(name, name == "main"))
	}
	r.Branches[0].Upstream = "origin/main"
	for _, name := range []string{"origin/HEAD", "origin/main", "origin/feature/login", "upstream/main", "fork/dev"} {
		remote, _, _ := strings.Cut(name, "/")
		r.Remotes = append(r.Remotes, shared.Ref{Name: name, FullName: "refs/remotes/" + name, Type: "remote", SHA: treeSHA(len(name) + 100), Remote: remote, IsSymbolic: name == "origin/HEAD"})
	}
	for _, name := range []string{"v1.10.0", "v1.9.0", "v1.2.0"} {
		r.Tags = append(r.Tags, shared.Ref{Name: name, FullName: "refs/tags/" + name, Type: "tag", SHA: treeSHA(len(name) + 200)})
	}
	for i, msg := range []string{"On main: older", "WIP on main: abc123 newer"} {
		index := 1 - i
		r.Stashes = append(r.Stashes, shared.Stash{Index: index, Ref: fmt.Sprintf("stash@{%d}", index), SHA: treeSHA(1000 + index), BaseSHA: treeSHA(1), Message: msg, Branch: "main"})
	}
	return r
}

// treeSections includes configured remotes even without references.
func treeSections() []sidebarNode {
	const up = "git@github.com:up/repo.git"
	return buildTree(treeFixture(), []shared.RemoteInfo{{Name: "upstream", FetchURL: up, PushURL: up}, {Name: "origin", FetchURL: sidebarURL, PushURL: sidebarURL}, {Name: "empty", FetchURL: "https://example.com/empty.git"}}, nil, nil)
}

// teamSections places HEAD two folders deep.
func teamSections() []sidebarNode {
	refs := treeFixture()
	refs.Branches = []shared.Ref{treeBranch("team/a/mine", true), treeBranch("team/b/other", false)}
	return buildTree(refs, nil, nil, nil)
}

// treeFiltered applies a query to the standard fixture.
func treeFiltered(q string) []sidebarRow {
	return flattenTree(treeSections(), flattenOptions{filter: q})
}

// treeAt checks bounds before accessing a model result.
func treeAt[T any](t *testing.T, items []T, i int) T {
	t.Helper()
	if i < 0 || i >= len(items) {
		t.Fatalf("missing index %d in %d items", i, len(items))
	}
	return items[i]
}

// treeRowIndex requires a row with the requested key.
func treeRowIndex(t *testing.T, rows []sidebarRow, key string) int {
	t.Helper()
	i := slices.IndexFunc(rows, func(r sidebarRow) bool { return r.key == key })
	if i < 0 {
		t.Fatalf("missing row %q", key)
	}
	return i
}

// treeNodeLabels projects names with optional node kinds.
func treeNodeLabels(nodes []sidebarNode, kind bool) []string {
	var labels []string
	for _, n := range nodes {
		s := n.label
		if kind {
			s = string(n.kind) + ":" + s
		}
		labels = append(labels, s)
	}
	return labels
}

// treeLabels renders indentation and expansion markers for comparison.
func treeLabels(rows []sidebarRow) []string {
	var labels []string
	for _, r := range rows {
		prefix := strings.Repeat("  ", r.depth)
		label := r.node.label
		switch r.kind {
		case "section":
			label = "[" + r.title + "]"
		case "folder", "remote":
			if r.expanded {
				label = "v " + label
			} else {
				label = "> " + label
			}
		case "hint":
			label = "(" + r.text + ")"
		}
		labels = append(labels, prefix+label)
	}
	return labels
}

// TestNaturalCompare covers naturalCompare.
func TestNaturalCompare(t *testing.T) {
	t.Run("sorts numerically and case-insensitively", func(t *testing.T) {
		names := []string{"v1.10", "v1.9", "V1.2"}
		slices.SortFunc(names, naturalCompare)
		eq(t, "order", names, []string{"V1.2", "v1.9", "v1.10"})
		eq(t, "tie", naturalCompare("a", "A") != 0, true)
	})
}

// TestBuildTree covers buildTree.
func TestBuildTree(t *testing.T) {
	t.Run("creates sections in order and skips SUBMODULES when empty", func(t *testing.T) {
		var ids []sectionID
		var totals []int
		for _, s := range treeSections() {
			ids = append(ids, s.id)
			totals = append(totals, s.total)
		}
		eq(t, "sections", ids, []sectionID{"local", "remote", "tags", "stashes"})
		eq(t, "counts", totals, []int{5, 4, 3, 2})
	})
	t.Run("groups local branches into nested folders (folders first, natural order)", func(t *testing.T) {
		local := treeAt(t, treeSections(), 0).children
		eq(t, "local", treeNodeLabels(local, true), []string{"folder:bugfix", "folder:feature", "ref:Feature-zeta", "ref:main"})
		feature := treeAt(t, local, 1)
		eq(t, "key", feature.key, folderKey("local", "feature"))
		eq(t, "leaves", feature.leafCount, 2)
		eq(t, "children", treeNodeLabels(feature.children, true), []string{"folder:ui", "ref:login"})
		ui := treeAt(t, feature.children, 0)
		eq(t, "path", ui.path, "feature/ui")
		button := treeAt(t, ui.children, 0)
		eq(t, "kind", button.kind, sidebarKind("ref"))
		eq(t, "label", button.label, "button")
		eq(t, "key", button.key, "refs/heads/feature/ui/button")
	})
	t.Run("marks folders containing the checked-out branch", func(t *testing.T) {
		team := treeAt(t, treeAt(t, teamSections(), 0).children, 0)
		eq(t, "team", team.containsHead, true)
		eq(t, "a", treeAt(t, team.children, 0).containsHead, true)
		eq(t, "b", treeAt(t, team.children, 1).containsHead, false)
	})
	t.Run("creates one node per remote, origin first, including remotes without branches, excluding symbolic refs", func(t *testing.T) {
		remotes := treeAt(t, treeSections(), 1).children
		var names []string
		for _, r := range remotes {
			names = append(names, r.name)
		}
		eq(t, "names", names, []string{"origin", "empty", "fork", "upstream"})
		origin := treeAt(t, remotes, 0)
		eq(t, "key", origin.key, remoteKey("origin"))
		eq(t, "url", origin.url, sidebarURL)
		eq(t, "leaves", origin.leafCount, 2)
		eq(t, "children", treeNodeLabels(origin.children, true), []string{"folder:feature", "ref:main"})
		eq(t, "folder", treeAt(t, origin.children, 0).key, folderKey("remote", "origin/feature"))
		eq(t, "empty", len(treeAt(t, remotes, 1).children), 0)
		eq(t, "fork", treeAt(t, remotes, 2).url, "")
	})
	t.Run("sorts tags naturally and stashes by index", func(t *testing.T) {
		sections := treeSections()
		eq(t, "tags", treeNodeLabels(treeAt(t, sections, 2).children, false), []string{"v1.2.0", "v1.9.0", "v1.10.0"})
		eq(t, "stashes", treeNodeLabels(treeAt(t, sections, 3).children, false), []string{"WIP on main: abc123 newer", "On main: older"})
	})
	t.Run("adds SUBMODULES when present", func(t *testing.T) {
		refs := treeFixture()
		refs.Submodules = []shared.Submodule{{Path: "libs/core", URL: "git@x:y/core.git", SHA: strp(treeSHA(9)), Status: "initialized"}}
		sections := buildTree(refs, nil, nil, nil)
		eq(t, "present", slices.ContainsFunc(sections, func(s sidebarNode) bool { return s.id == "submodules" }), true)
		sub := treeAt(t, treeAt(t, sections, 4).children, 0)
		eq(t, "kind", sub.kind, sidebarKind("submodule"))
		eq(t, "label", sub.label, "libs/core")
	})
	t.Run("adds a detached HEAD pseudo-row", func(t *testing.T) {
		refs := treeFixture()
		refs.Head = shared.HeadInfo{SHA: strp(treeSHA(77)), Detached: true}
		local := treeAt(t, buildTree(refs, nil, nil, nil), 0)
		head := treeAt(t, local.children, 0)
		eq(t, "kind", head.kind, sidebarKind("head"))
		eq(t, "label", head.label, "HEAD (detached at "+treeSHA(77)[:7]+")")
		eq(t, "detached", head.detached, true)
		eq(t, "total", local.total, 5)
	})
	t.Run("adds an unborn-branch pseudo-row in a fresh repo", func(t *testing.T) {
		refs := shared.RefsResult{Head: shared.HeadInfo{Branch: strp("main"), Unborn: true}}
		local := treeAt(t, buildTree(refs, nil, nil, nil), 0)
		eq(t, "count", len(local.children), 1)
		head := treeAt(t, local.children, 0)
		eq(t, "kind", head.kind, sidebarKind("head"))
		eq(t, "label", head.label, "main (no commits yet)")
		eq(t, "sha", head.sha == nil, true)
	})
}

// TestFlattenTree covers flattenTree.
func TestFlattenTree(t *testing.T) {
	t.Run("renders defaults: sections and remotes open, folders closed", func(t *testing.T) {
		eq(t, "labels", treeLabels(flattenTree(treeSections(), flattenOptions{})), []string{"[Local]",
			"  > bugfix",
			"  > feature",
			"  Feature-zeta",
			"  main",
			"[Remote]",
			"  v origin",
			"    > feature",
			"    main",
			"  v empty",
			"    (No branches)",
			"  v fork",
			"    dev",
			"  v upstream",
			"    main",
			"[Tags]",
			"  v1.2.0",
			"  v1.9.0",
			"  v1.10.0",
			"[Stashes]",
			"  WIP on main: abc123 newer",
			"  On main: older"})
	})
	t.Run("opens folders containing HEAD by default", func(t *testing.T) {
		refs := treeFixture()
		refs.Branches = []shared.Ref{treeBranch("feature/mine", true), treeBranch("other/x", false)}
		rows := flattenTree(buildTree(refs, nil, nil, nil), flattenOptions{})
		labels := treeLabels(rows)
		eq(t, "first", labels[:min(4, len(labels))], []string{"[Local]", "  v feature", "    mine", "  > other"})
		for label, want := range map[string]bool{"feature": true, "other": false} {
			eq(t, label, slices.ContainsFunc(rows, func(r sidebarRow) bool { return r.kind == "folder" && r.node.label == label && r.expanded == want }), true)
		}
		eq(t, "mine", slices.ContainsFunc(rows, func(r sidebarRow) bool { return r.kind == "ref" && r.node.label == "mine" }), true)
	})
	t.Run("keeps folders opened or closed by hand, whichever branch is checked out", func(t *testing.T) {
		feature := folderKey("local", "feature")
		folders := folderChoices{{feature, true}, {remoteKey("origin"), false}}
		out := treeLabels(flattenTree(treeSections(), flattenOptions{folders: folders}))
		eq(t, "first", out[:min(7, len(out))], []string{"[Local]", "  > bugfix", "  v feature", "    > ui", "    login", "  Feature-zeta", "  main"})
		eq(t, "origin", slices.Contains(out, "  > origin"), true)
		eq(t, "hidden", slices.Contains(out, "    > feature"), false)
		openFolders := func(onFeature bool, choices folderChoices) []string {
			refs := treeFixture()
			refs.Branches = []shared.Ref{treeBranch("main", !onFeature), treeBranch("feature/login", onFeature), treeBranch("bugfix/crash", false)}
			var open []string
			for _, r := range flattenTree(buildTree(refs, nil, nil, nil), flattenOptions{folders: choices}) {
				if r.kind == "folder" && r.expanded {
					open = append(open, r.node.label)
				}
			}
			return open
		}
		opened := folderChoices{{feature, true}, {folderKey("local", "bugfix"), true}}
		eq(t, "feature", openFolders(true, opened), []string{"bugfix", "feature"})
		eq(t, "main", openFolders(false, opened), []string{"bugfix", "feature"})
		eq(t, "closed", len(openFolders(true, folderChoices{{feature, false}})), 0)
		eq(t, "default", openFolders(true, nil), []string{"feature"})
	})
	t.Run("collapsed sections hide their children but keep the total count", func(t *testing.T) {
		rows := flattenTree(treeSections(), flattenOptions{collapsedSections: map[sectionID]bool{"local": true, "tags": true}})
		local := treeAt(t, rows, treeRowIndex(t, rows, sectionKey("local")))
		eq(t, "collapsed", local.expanded, false)
		eq(t, "count", local.count, 5)
		eq(t, "remote", treeAt(t, rows, 1).key, sectionKey("remote"))
		idx := treeRowIndex(t, rows, sectionKey("tags"))
		eq(t, "stashes", treeAt(t, rows, idx+1).key, sectionKey("stashes"))
	})
	t.Run("shows empty-section hints", func(t *testing.T) {
		refs := treeFixture()
		refs.Tags = nil
		refs.Stashes = nil
		out := treeLabels(flattenTree(buildTree(refs, nil, nil, nil), flattenOptions{}))
		for _, hint := range []string{"  (No tags)", "  (No stashes)"} {
			eq(t, hint, slices.Contains(out, hint), true)
		}
	})
	t.Run("filters case-insensitively, auto-expands matching folders and drops empty sections", func(t *testing.T) {
		rows := treeFiltered("  LOGIN ")
		eq(t, "labels", treeLabels(rows), []string{"[Local]", "  v feature", "    login", "[Remote]", "  v origin", "    v feature", "      login"})
		for _, i := range []int{0, 3} {
			r := treeAt(t, rows, i)
			eq(t, "section", r.kind, sidebarKind("section"))
			eq(t, "count", r.count, 1)
		}
	})
	t.Run("filter ignores collapsed sections and toggles, but honours filterCollapsed", func(t *testing.T) {
		opts := flattenOptions{filter: "login", collapsedSections: map[sectionID]bool{"local": true}, folders: folderChoices{{remoteKey("origin"), false}}}
		sections := treeSections()
		eq(t, "matches", len(flattenTree(sections, opts)), 7)
		opts.filterCollapsed = map[string]bool{folderKey("local", "feature"): true, sectionKey("remote"): true}
		rows := flattenTree(sections, opts)
		eq(t, "labels", treeLabels(rows), []string{"[Local]", "  > feature", "[Remote]"})
		eq(t, "count", treeAt(t, rows, 1).count, 1)
	})
	t.Run("matches remote branches by their full name, including the remote", func(t *testing.T) {
		eq(t, "upstream", treeLabels(treeFiltered("upstream")), []string{"[Remote]", "  v upstream", "    main"})
	})
	t.Run("shows a remote without branches when its name matches", func(t *testing.T) {
		eq(t, "empty", treeLabels(treeFiltered("empt")), []string{"[Remote]", "  v empty"})
	})
	t.Run("matches stashes by message, ref and branch", func(t *testing.T) {
		eq(t, "ref", treeLabels(treeFiltered("stash@{1}")), []string{"[Stashes]", "  On main: older"})
		eq(t, "message", treeLabels(treeFiltered("newer")), []string{"[Stashes]", "  WIP on main: abc123 newer"})
	})
	t.Run("returns no rows when nothing matches", func(t *testing.T) {
		eq(t, "no match", len(treeFiltered("zzz-nothing")), 0)
	})
	t.Run("produces unique keys", func(t *testing.T) {
		sections := treeSections()
		var choices folderChoices
		for _, n := range collectContainerKeys(sections, "") {
			choices = append(choices, folderChoice{n.key, true})
		}
		for _, opts := range []flattenOptions{{folders: choices}, {filter: "a"}} {
			rows := flattenTree(sections, opts)
			seen := map[string]bool{}
			for _, r := range rows {
				seen[r.key] = true
			}
			eq(t, "unique", len(seen), len(rows))
		}
	})
}

// TestSidebarTreeQueries covers queries.
func TestSidebarTreeQueries(t *testing.T) {
	t.Run("finds the folders of the checked-out branch, and records folders opened and closed", func(t *testing.T) {
		folders := headFolders(teamSections())
		team := treeAt(t, folders, 0)
		a := treeAt(t, folders, 1)
		eq(t, "keys", []string{team.key, a.key}, []string{folderKey("local", "team"), folderKey("local", "team/a")})
		choices := withToggled(nil, team)
		eq(t, "closed", choices, folderChoices{{team.key, false}})
		choices = withToggled(choices, team)
		eq(t, "open", choices, folderChoices{{team.key, true}})
		eq(t, "recency", withExpanded(folderChoices{{team.key, false}, {"f:local:x", true}}, []sidebarNode{team}, true), folderChoices{{"f:local:x", true}, {team.key, true}})
		eq(t, "none", len(headFolders(treeSections())), 0)
	})
	t.Run("collectRefs returns every ref below a container", func(t *testing.T) {
		sections := treeSections()
		origin := treeAt(t, treeAt(t, sections, 1).children, 0)
		var names []string
		for _, r := range collectRefs(origin) {
			names = append(names, r.Name)
		}
		slices.Sort(names)
		eq(t, "origin", names, []string{"origin/feature/login", "origin/main"})
		eq(t, "local", len(collectRefs(treeAt(t, sections, 0))), 5)
	})
	t.Run("collectContainerKeys lists folders and remotes, optionally per section", func(t *testing.T) {
		sections := treeSections()
		var keys []string
		for _, n := range collectContainerKeys(sections, "local") {
			keys = append(keys, n.key)
		}
		eq(t, "local", keys, []string{folderKey("local", "bugfix"), folderKey("local", "feature"), folderKey("local", "feature/ui")})
		eq(t, "remote", slices.ContainsFunc(collectContainerKeys(sections, ""), func(n sidebarNode) bool { return n.kind == "remote" }), true)
	})
	t.Run("stepIndex skips hint rows and clamps", func(t *testing.T) {
		rows := flattenTree(treeSections(), flattenOptions{})
		idx := treeRowIndex(t, rows, remoteKey("empty"))
		eq(t, "hint", treeAt(t, rows, idx+1).kind, sidebarKind("hint"))
		last := len(rows) - 1
		for _, tc := range []struct{ from, dir, steps, want int }{{idx, 1, 1, idx + 2}, {idx + 2, -1, 1, idx}, {0, -1, 1, 0}, {last, 1, 1, last}, {-1, 1, 1, 0}, {999, -1, 1, last}, {0, 1, 1000, last}} {
			eq(t, "step", stepIndex(rows, tc.from, tc.dir, tc.steps), tc.want)
		}
		eq(t, "empty", stepIndex(nil, -1, 1, 1), -1)
	})
	t.Run("parentIndex finds the enclosing container", func(t *testing.T) {
		rows := flattenTree(treeSections(), flattenOptions{})
		main := treeRowIndex(t, rows, "refs/remotes/origin/main")
		parent := parentIndex(rows, main)
		eq(t, "parent", treeAt(t, rows, parent).key, remoteKey("origin"))
		eq(t, "section", treeAt(t, rows, parentIndex(rows, parent)).key, sectionKey("remote"))
		eq(t, "root", parentIndex(rows, 0), -1)
	})
	t.Run("firstLeafIndex finds the first selectable leaf", func(t *testing.T) {
		rows := treeFiltered("v1.")
		eq(t, "first", treeAt(t, rows, firstLeafIndex(rows)).key, "refs/tags/v1.2.0")
	})
}

// TestSplitMatch covers splitMatch.
func TestSplitMatch(t *testing.T) {
	t.Run("splits around every case-insensitive match", func(t *testing.T) {
		eq(t, "matches", splitMatch("Feature/feat", "FEAT"), []highlightSegment{{"Feat", true}, {"ure/", false}, {"feat", true}})
	})
	t.Run("returns the whole text when there is no query or match", func(t *testing.T) {
		for _, q := range []string{"", "x"} {
			eq(t, q, splitMatch("main", q), []highlightSegment{{"main", false}})
		}
	})
}
