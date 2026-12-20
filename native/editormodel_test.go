package main

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// editorFixtureTree contains tracked files, ignored paths and a nested repository.
func editorFixtureTree() *editorNode {
	return buildEditorTree(shared.FileListing{
		Files:   []string{"src/main.ts", "README.md", "src/lib/b10.ts", "src/lib/b2.ts", "src/lib/A.ts", "package.json", "Zebra.txt", "apple.txt"},
		Ignored: []string{".env", "src/local.json"}, Folders: []string{"node_modules", "src/dist"}, Repositories: []string{"vendor/lib"}}, nil)
}

// editorNames lists the immediate children with a slash on folders.
func editorNames(n *editorNode) []string {
	var names []string
	if n != nil {
		for _, c := range n.children {
			if c == nil {
				continue
			}
			name := c.name
			if c.kind == editorFolder {
				name += "/"
			}
			names = append(names, name)
		}
	}
	return names
}

// requireEditorNode checks lookup before inspecting a node.
func requireEditorNode(t *testing.T, root *editorNode, path string) *editorNode {
	t.Helper()
	n := nodeAt(root, path)
	if n == nil {
		t.Fatalf("missing node %q", path)
	}
	return n
}

// editorSlice mirrors a bounded slice of displayed names.
func editorSlice(list []string, start, end int) []string {
	return list[min(start, len(list)):min(end, len(list))]
}

// editorSearchListing contains both tracked and ignored matches.
func editorSearchListing() shared.FileListing {
	return shared.FileListing{Files: []string{"src/main/index.ts", "src/renderer/index.html", "src/renderer/src/components/editor/FileTree.tsx", "docs/index.md", "README.md", "src/main/files.ts", "in/dex/other.txt"}, Ignored: []string{".env", ".env.local", "dist/index.js"}}
}

// editorFound projects matches to ordered paths, including an empty result.
func editorFound(q string) []string {
	out := []string{}
	for _, f := range findFiles(editorSearchListing(), q, 50) {
		out = append(out, f.path)
	}
	return out
}

// editorHunks contains three distinct changes over two hunks.
func editorHunks() []shared.DiffHunk {
	return []shared.DiffHunk{
		{Header: "@@ -1,5 +1,6 @@", OldStart: 1, OldLines: 5, NewStart: 1, NewLines: 6, Lines: []shared.DiffLine{
			{Type: "context", OldLine: new(1), NewLine: new(1)}, {Type: "del", OldLine: new(2)}, {Type: "add", NewLine: new(2)}, {Type: "add", NewLine: new(3)}, {Type: "context", OldLine: new(3), NewLine: new(4)}, {Type: "del", OldLine: new(4)}, {Type: "context", OldLine: new(5), NewLine: new(5)},
		}},
		{Header: "@@ -20,2 +20,3 @@", OldStart: 20, OldLines: 2, NewStart: 20, NewLines: 3, Lines: []shared.DiffLine{{Type: "context", OldLine: new(20), NewLine: new(20)}, {Type: "add", NewLine: new(21)}, {Type: "context", OldLine: new(21), NewLine: new(22)}}},
	}
}

// editorViewFixture supplies the files and drafts shown in the combined tree.
func editorViewFixture() (editorTreeInput, []shared.DraftInfo) {
	files := shared.FileListing{Files: []string{"README.md", "src/main.ts", "src/lib/rates.ts"}, Ignored: []string{".env"}, Folders: []string{"node_modules"}, Repositories: []string{"vendor/lib"}}
	root := buildEditorTree(files, map[string][]shared.FolderEntry{"node_modules": {{Name: "pkg", Kind: "folder"}, {Name: "index.js", Kind: "file"}}})
	return editorTreeInput{listing: &files, root: root, open: map[string]bool{"src": true}}, []shared.DraftInfo{editorDraftInfo("a", "Check the rate rounding with Ane"), editorDraftInfo("b", ""), editorDraftInfo("c", "curl -s localhost:4321/api/rooms")}
}

// editorTold describes the kind and content of each visible row.
func editorTold(rows []editorShownRow) []string {
	var labels []string
	for _, r := range rows {
		label := string(r.kind)
		switch r.kind {
		case editorRowNode:
			if r.row.node != nil {
				label = r.row.node.path
			}
		case editorRowFound:
			label = "found " + r.file.path
		case editorRowDraft:
			title := r.draft.Title
			if title == "" {
				title = "(untitled)"
			}
			label = "draft " + title
		case editorRowDrafts:
			label = fmt.Sprintf("drafts %d", r.count)
		case editorRowProblem:
			label = "problem " + r.message
		}
		labels = append(labels, label)
	}
	return labels
}

// checkEditorFolder distinguishes the repository root from a forbidden folder.
func checkEditorFolder(t *testing.T, row *editorShownRow, root *editorNode, want string, allowed bool) {
	t.Helper()
	dir, ok := folderFor(row, root)
	if ok != allowed || ok && dir != want {
		t.Errorf("folder = %q,%v; want %q,%v", dir, ok, want, allowed)
	}
}

// TestTheTreeOfARepositorysFiles covers the tree of a repository’s files.
func TestTheTreeOfARepositorysFiles(t *testing.T) {
	t.Run("puts folders first, then files, by name as a person reads it", func(t *testing.T) {
		root := editorFixtureTree()
		eq(t, "root", editorNames(root), []string{"node_modules/", "src/", "vendor/", ".env", "apple.txt", "package.json", "README.md", "Zebra.txt"})
		eq(t, "src", editorNames(nodeAt(root, "src")), []string{"dist/", "lib/", "local.json", "main.ts"})
		eq(t, "lib", editorNames(nodeAt(root, "src/lib")), []string{"A.ts", "b2.ts", "b10.ts"})
	})
	t.Run("shows a folder with nothing in it, which git does not list", func(t *testing.T) {
		root := buildEditorTree(shared.FileListing{Files: []string{"src/a.ts"}, Empty: []string{"src/money/eur", "notes"}}, nil)
		eq(t, "root", editorNames(root), []string{"notes/", "src/"})
		notes := requireEditorNode(t, root, "notes")
		eq(t, "folder", notes.kind == editorFolder, true)
		eq(t, "empty", notes.children != nil && len(notes.children) == 0, true)
		eq(t, "lazy", notes.lazy, false)
		eq(t, "src", editorNames(nodeAt(root, "src")), []string{"money/", "a.ts"})
		eq(t, "money", editorNames(nodeAt(root, "src/money")), []string{"eur/"})
		var paths []string
		for _, r := range visibleRows(root, map[string]bool{"src": true, "src/money": true, "src/money/eur": true}) {
			if r.node == nil {
				t.Fatal("missing node")
			}
			paths = append(paths, r.node.path)
		}
		eq(t, "visible", paths, []string{"notes", "src", "src/money", "src/money/eur", "src/a.ts"})
	})
	t.Run("marks what git ignores, and the folders it does not look into", func(t *testing.T) {
		root := editorFixtureTree()
		env := requireEditorNode(t, root, ".env")
		eq(t, "env", env.kind == editorFile && env.ignored, true)
		eq(t, "ignored", requireEditorNode(t, root, "src/local.json").ignored, true)
		eq(t, "parent", requireEditorNode(t, root, "src").ignored, false)
		for _, path := range []string{"node_modules", "src/dist"} {
			n := requireEditorNode(t, root, path)
			eq(t, path, n.kind == editorFolder && n.lazy && n.ignored, true)
		}
		repo := requireEditorNode(t, root, "vendor/lib")
		eq(t, "repo", repo.kind == editorFolder && repo.lazy && !repo.ignored, true)
		eq(t, "missing", nodeAt(root, "nowhere/x") == nil, true)
		eq(t, "root", nodeAt(root, "") == root, true)
	})
	t.Run("shows what was read of a folder it does not list, each folder inside one more to read", func(t *testing.T) {
		root := buildEditorTree(shared.FileListing{Folders: []string{"node_modules"}}, map[string][]shared.FolderEntry{"node_modules": {{Name: "pkg", Kind: "folder"}, {Name: "a.js", Kind: "file"}, {Name: "link", Kind: "link"}}, "node_modules/pkg": {{Name: "index.js", Kind: "file"}}})
		eq(t, "children", editorNames(nodeAt(root, "node_modules")), []string{"pkg/", "a.js", "link"})
		pkg := requireEditorNode(t, root, "node_modules/pkg")
		eq(t, "pkg", pkg.lazy && pkg.ignored, true)
		file := requireEditorNode(t, root, "node_modules/pkg/index.js")
		eq(t, "index", file.kind == editorFile && file.ignored, true)
		link := requireEditorNode(t, root, "node_modules/link")
		eq(t, "link", link.kind == editorFile && link.special, true)
	})
	t.Run("leaves what a listing names inside a folder it does not list to when that folder is read", func(t *testing.T) {
		odd := shared.FileListing{Files: []string{"a.ts"}, Folders: []string{"gen", "gen/schemas", "gen/schemas/deep", "out"}, Repositories: []string{"out/clone", "vendor/lib"}, Empty: []string{"gen", "out/cache/void", "vendor/lib/void", "notes"}}
		root := buildEditorTree(odd, nil)
		eq(t, "root", editorNames(root), []string{"gen/", "notes/", "out/", "vendor/", "a.ts"})
		gen := requireEditorNode(t, root, "gen")
		eq(t, "gen", gen.lazy && gen.ignored, true)
		for _, path := range []string{"gen", "out", "vendor/lib"} {
			eq(t, path, requireEditorNode(t, root, path).children == nil, true)
		}
		read := buildEditorTree(odd, map[string][]shared.FolderEntry{"gen": {{Name: "schemas", Kind: "folder"}}, "gen/schemas": {{Name: "deep", Kind: "folder"}}})
		eq(t, "gen", editorNames(nodeAt(read, "gen")), []string{"schemas/"})
		eq(t, "schemas", editorNames(nodeAt(read, "gen/schemas")), []string{"deep/"})
		above := buildEditorTree(shared.FileListing{Folders: []string{"gen/schemas", "gen"}}, nil)
		eq(t, "above", editorNames(nodeAt(above, "gen")), []string{"schemas/"})
		eq(t, "listed", requireEditorNode(t, above, "gen").lazy, false)
		schemas := requireEditorNode(t, above, "gen/schemas")
		eq(t, "schemas", schemas.lazy && schemas.ignored, true)
	})
	t.Run("lists the rows of the folders that are open, each under its own", func(t *testing.T) {
		root := editorFixtureTree()
		rows := func(open map[string]bool) []string {
			var out []string
			for _, r := range visibleRows(root, open) {
				if r.node == nil {
					t.Fatal("missing row node")
				}
				label := strings.Repeat("  ", r.depth) + r.node.name
				if r.node.kind == editorFolder {
					if r.open {
						label += " ▾"
					} else {
						label += " ▸"
					}
				}
				out = append(out, label)
			}
			return out
		}
		eq(t, "closed", rows(nil), []string{"node_modules ▸", "src ▸", "vendor ▸", ".env", "apple.txt", "package.json", "README.md", "Zebra.txt"})
		opened := rows(map[string]bool{"src": true, "src/lib": true})
		eq(t, "open", editorSlice(opened, 1, 9), []string{"src ▾", "  dist ▸", "  lib ▾", "    A.ts", "    b2.ts", "    b10.ts", "  local.json", "  main.ts"})
		eq(t, "hidden", rows(map[string]bool{"src/lib": true}), rows(nil))
	})
	t.Run("names the folders to open so that a file shows", func(t *testing.T) {
		eq(t, "ancestors", foldersAbove("a/b/c.ts"), []string{"a", "a/b"})
		eq(t, "root", len(foldersAbove("c.ts")), 0)
	})
	t.Run("tells what changed, and the folders that hold a change", func(t *testing.T) {
		status := &shared.WorkingStatus{Staged: []shared.FileChange{{Path: "src/a.ts", Status: "added"}}, Unstaged: []shared.FileChange{{Path: "src/lib/b.ts", Status: "modified"}, {Path: "gone.ts", Status: "deleted"}, {Path: "new.txt", Status: "untracked"}, {Path: "both.ts", Status: "modified"}}, Conflicted: []shared.ConflictFile{{Path: "both.ts", Kind: "both-modified"}}}
		marks := changeMarks(status)
		eq(t, "files", marks.files, map[string]shared.FileStatusCode{"src/a.ts": "added", "src/lib/b.ts": "modified", "new.txt": "untracked", "both.ts": "conflicted"})
		eq(t, "order", marks.order, []string{"src/a.ts", "src/lib/b.ts", "new.txt", "both.ts"})
		eq(t, "folders", slices.Sorted(maps.Keys(marks.folders)), []string{"src", "src/lib"})
		eq(t, "absent", len(changeMarks(nil).files), 0)
	})
}

// TestFindingAFileByName covers finding a file by name.
func TestFindingAFileByName(t *testing.T) {
	t.Run("reads the name before the folders, and what git tracks before what it ignores", func(t *testing.T) {
		eq(t, "index", editorFound("index"), []string{"docs/index.md", "src/main/index.ts", "src/renderer/index.html", "dist/index.js", "in/dex/other.txt"})
		eq(t, "env", editorFound("env"), []string{".env", ".env.local"})
		eq(t, "ftree", editorFound("ftree"), []string{"src/renderer/src/components/editor/FileTree.tsx"})
		eq(t, "", editorFound(""), []string{})
		eq(t, "zzz", editorFound("zzz"), []string{})
	})
	t.Run("reads a query with a slash against the whole path", func(t *testing.T) {
		eq(t, "main/ind", editorFound("main/ind"), []string{"src/main/index.ts"})
		eq(t, "main/", editorFound("main/"), []string{"src/main/files.ts", "src/main/index.ts"})
	})
	t.Run("says which letters matched, in the path", func(t *testing.T) {
		files := findFiles(editorSearchListing(), "files", 50)
		if len(files) == 0 {
			t.Fatal("missing match")
		}
		first := files[0]
		eq(t, "path", first.path, "src/main/files.ts")
		var letters []byte
		for _, i := range first.indexes {
			if i < 0 || i >= len(first.path) {
				t.Fatalf("invalid index %d", i)
			}
			letters = append(letters, first.path[i])
		}
		eq(t, "letters", string(letters), "files")
		if len(first.indexes) == 0 || first.indexes[0] != len("src/main/") {
			t.Errorf("indexes: %v", first.indexes)
		}
	})
	t.Run("stops at the limit", func(t *testing.T) {
		eq(t, "limit", len(findFiles(editorSearchListing(), "e", 2)), 2)
	})
}

// TestHowAFileIsIndented covers how a file is indented.
func TestHowAFileIsIndented(t *testing.T) {
	t.Run("is read from its lines", func(t *testing.T) {
		eq(t, "indent", detectIndent("function a() {\n  return 1\n}\n"), editorIndent{false, 2})
		eq(t, "indent", detectIndent("def a():\n    if x:\n        return 1\n    return 2\n"), editorIndent{false, 4})
		eq(t, "indent", detectIndent("a {\n\tb {\n\t\tc\n\t}\n}\n"), editorIndent{true, 4})
		eq(t, "indent", detectIndent("no indent\nat all\n"), editorIndent{false, 2})
		eq(t, "indent", detectIndent(""), editorIndent{false, 2})
	})
	t.Run("does not take a comment block’s stars, or one odd line, for the indent", func(t *testing.T) {
		eq(t, "indent", detectIndent("/**\n * A comment\n * of three lines\n */\nfunction a() {\n    return 1\n}\nfunction b() {\n    if (x) {\n        y()\n    }\n}\n"), editorIndent{false, 4})
		eq(t, "indent", detectIndent("a:\n  b:\n    c: 1\n  d:\n    e: 2\n   odd: 3\n"), editorIndent{false, 2})
	})
	t.Run("reads Windows line endings the same", func(t *testing.T) {
		eq(t, "indent", detectIndent("a {\r\n    b\r\n}\r\n"), editorIndent{false, 4})
	})
}

// TestTheLineADiffsEditGoesTo covers the line a diff’s Edit goes to.
func TestTheLineADiffsEditGoesTo(t *testing.T) {
	t.Run("is where the change the view is on starts in the file", func(t *testing.T) {
		hunks := editorHunks()
		for i, want := range []int{2, 5, 21} {
			eq(t, "change", lineOfChange(hunks, i), want)
		}
	})
	t.Run("is the first change when the view is above them all, or names none", func(t *testing.T) {
		hunks := editorHunks()
		eq(t, "above", lineOfChange(hunks, -1), 2)
		eq(t, "after", lineOfChange(hunks, 9), 2)
		eq(t, "none", lineOfChange(nil, 0), 0)
	})
	t.Run("is the top of a file whose first lines were removed", func(t *testing.T) {
		hunks := []shared.DiffHunk{{OldStart: 1, OldLines: 2, NewStart: 1, NewLines: 1, Lines: []shared.DiffLine{{Type: "del", OldLine: new(1)}, {Type: "context", OldLine: new(2), NewLine: new(1)}}}}
		eq(t, "top", lineOfChange(hunks, 0), 1)
	})
}

// TestWhatTheEditorSays covers what the editor says.
func TestWhatTheEditorSays(t *testing.T) {
	t.Run("counts the matches of a search", func(t *testing.T) {
		for _, tc := range []struct {
			count      *editorMatchCount
			text, want string
		}{{&editorMatchCount{12, 3, false}, "x", "3 of 12"}, {&editorMatchCount{12, 0, false}, "x", "12"}, {&editorMatchCount{9999, 1, true}, "x", "1 of 9999+"}, {&editorMatchCount{}, "x", "No results"}, {&editorMatchCount{}, "", ""}, {nil, "x", ""}} {
			eq(t, "count", countLabel(tc.count, tc.text), tc.want)
		}
	})
	t.Run("tells where the cursor is", func(t *testing.T) {
		eq(t, "cursor", positionLabel(12, 4, 0, 0), "Ln 12, Col 4")
		eq(t, "selection", positionLabel(12, 4, 9, 1), "Ln 12, Col 4 (9 selected)")
		eq(t, "lines", positionLabel(12, 4, 90, 3), "Ln 12, Col 4 (90 selected, 3 lines)")
	})
}

// TestWhatTheTreeShows covers what the tree shows.
func TestWhatTheTreeShows(t *testing.T) {
	t.Run("is the files alone when there is no draft", func(t *testing.T) {
		input, _ := editorViewFixture()
		eq(t, "files", editorTold(shownRows(input)), []string{"node_modules", "src", "src/lib", "src/main.ts", "vendor", ".env", "README.md"})
	})
	t.Run("puts the drafts first, under their heading and with a line after them", func(t *testing.T) {
		input, drafts := editorViewFixture()
		input.drafts = drafts
		labels := editorTold(shownRows(input))
		want := []string{"drafts 3", "draft Check the rate rounding with Ane", "draft (untitled)", "draft curl -s localhost:4321/api/rooms", "rule", "node_modules"}
		eq(t, "first", editorSlice(labels, 0, 6), want)
		eq(t, "before listing", editorTold(shownRows(editorTreeInput{drafts: drafts})), want[:5])
	})
	t.Run("finds a draft by the words of its name, and a file by the letters of its own", func(t *testing.T) {
		input, drafts := editorViewFixture()
		input.drafts = drafts
		input.query = " RAT "
		found := shownRows(input)
		eq(t, "found", editorTold(found), []string{"drafts 1", "draft Check the rate rounding with Ane", "rule", "found src/lib/rates.ts", "found src/main.ts"})
		if len(found) < 2 || found[1].kind != "draft" {
			t.Error("missing draft")
		} else {
			eq(t, "indexes", found[1].indexes, []int{10, 11, 12})
		}
		input.query = "rooms"
		eq(t, "rooms", editorTold(shownRows(input)), []string{"drafts 1", "draft curl -s localhost:4321/api/rooms", "rule"})
		input.query = "nothing like it"
		eq(t, "missing", len(shownRows(input)), 0)
		input.query = "main"
		eq(t, "main", editorTold(shownRows(input)), []string{"found src/main.ts"})
	})
	t.Run("puts the row a new name is typed in first in its folder, with what is wrong under it", func(t *testing.T) {
		input, drafts := editorViewFixture()
		input.naming = &editorNaming{}
		eq(t, "root", editorSlice(editorTold(shownRows(input)), 0, 2), []string{"naming", "node_modules"})
		input.naming = &editorNaming{dir: "src", problem: "main.ts is already in src"}
		inside := shownRows(input)
		eq(t, "inside", editorSlice(editorTold(inside), 1, 5), []string{"src", "naming", "problem main.ts is already in src", "src/lib"})
		if len(inside) <= 2 {
			t.Error("missing naming row")
		} else {
			eq(t, "row", inside[2], editorShownRow{kind: "naming", depth: 1})
		}
		input.naming = &editorNaming{}
		input.drafts = drafts[:1]
		eq(t, "draft", editorSlice(editorTold(shownRows(input)), 0, 4), []string{"drafts 1", "draft Check the rate rounding with Ane", "rule", "naming"})
		input.drafts = nil
		input.query = "main"
		eq(t, "query", editorTold(shownRows(input)), []string{"found src/main.ts"})
	})
	t.Run("names each row by its path, and what is no file by something no path can be", func(t *testing.T) {
		input, drafts := editorViewFixture()
		input.drafts = drafts[:1]
		input.naming = &editorNaming{problem: "x"}
		rows := shownRows(input)
		var ids, chosen []string
		unique := map[string]bool{}
		for i := range rows {
			id := rowID(rows[i])
			ids = append(ids, id)
			unique[id] = true
			if isChosen(&rows[i]) {
				chosen = append(chosen, id)
			}
		}
		draft := draftRowID("/adar/drafts/repo/a.txt")
		eq(t, "ids", editorSlice(ids, 0, 5), []string{"//drafts", draft, "//rule", "//naming", "//problem"})
		eq(t, "unique", len(unique), len(ids))
		eq(t, "chosen", chosen, []string{draft, "node_modules", "src", "src/lib", "src/main.ts", "vendor", ".env", "README.md"})
		eq(t, "none", isChosen(nil), false)
	})
	t.Run("makes something new in the folder that was meant, and nothing where the tree did not list", func(t *testing.T) {
		input, drafts := editorViewFixture()
		input.drafts = drafts[:1]
		input.open = map[string]bool{"src": true, "node_modules": true, "vendor": true}
		rows := shownRows(input)
		for _, tc := range []struct {
			path, dir string
			allowed   bool
		}{{"src", "src", true}, {"src/main.ts", "src", true}, {"README.md", "", true}, {".env", "", true}, {"vendor", "vendor", true}, {"node_modules", "", false}, {"node_modules/index.js", "", false}, {"node_modules/pkg", "", false}, {"vendor/lib", "", false}} {
			i := slices.IndexFunc(rows, func(r editorShownRow) bool { return rowID(r) == tc.path })
			if i < 0 {
				t.Errorf("missing %s", tc.path)
				continue
			}
			checkEditorFolder(t, &rows[i], input.root, tc.dir, tc.allowed)
		}
		if len(rows) < 2 {
			t.Error("missing draft")
		} else {
			checkEditorFolder(t, &rows[1], input.root, "", true)
		}
		checkEditorFolder(t, nil, input.root, "", true)
		input, _ = editorViewFixture()
		input.query = "rates"
		found := shownRows(input)
		if len(found) == 0 {
			t.Fatal("missing search result")
		}
		checkEditorFolder(t, &found[0], input.root, "src/lib", true)
	})
}
