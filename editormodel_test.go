package main

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/PierreThiollent/adar-mygo/internal/shared"
)

// editorFixtureTree contains tracked files, ignored paths and a nested repository.
func editorFixtureTree() *editorNode {
	return buildEditorTree(shared.FileListing{
		Files:   []string{"src/main.ts", "README.md", "src/lib/b10.ts", "src/lib/b2.ts", "src/lib/A.ts", "package.json", "Zebra.txt", "apple.txt"},
		Ignored: []string{".env", "src/local.json"}, Folders: []string{"node_modules", "src/dist"}, Repositories: []string{"vendor/lib"}}, nil)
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

// TestTheTreeOfARepositorysFiles covers the tree of a repository’s files.
func TestTheTreeOfARepositorysFiles(t *testing.T) {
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

// TestWhatTheEditorSays covers what the editor says.
func TestWhatTheEditorSays(t *testing.T) {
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
}
