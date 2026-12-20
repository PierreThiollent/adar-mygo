package main

import (
	"fmt"
	"testing"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// changedFiles creates modified files in input order.
func changedFiles(paths ...string) []shared.FileChange {
	var files []shared.FileChange
	for _, p := range paths {
		files = append(files, shared.FileChange{Path: p, Status: "modified"})
	}
	return files
}

// changedPaths extracts paths in display order.
func changedPaths(files []shared.FileChange) []string {
	var paths []string
	for _, f := range files {
		paths = append(paths, f.Path)
	}
	return paths
}

// detailsTreeFiles contains a compactable chain below src.
func detailsTreeFiles() []shared.FileChange {
	return changedFiles("src/renderer/src/App.tsx", "src/renderer/src/main.tsx", "src/main/index.ts", "README.md", "package.json")
}

// detailsChildren lists directory names or file paths.
func detailsChildren(n detailsNode, dirs bool) []string {
	var out []string
	for _, c := range n.children {
		if dirs && c.file == nil {
			out = append(out, c.name)
		} else if !dirs && c.file != nil {
			out = append(out, c.file.Path)
		}
	}
	return out
}

// detailsChild requires a folder at the requested position.
func detailsChild(t *testing.T, n detailsNode, i int) detailsNode {
	t.Helper()
	if len(n.children) <= i || n.children[i].file != nil {
		t.Fatalf("missing folder %d under %q", i, n.path)
	}
	return n.children[i]
}

// detailsRowKeys collects visible row keys.
func detailsRowKeys(rows []detailsRow) []string {
	var keys []string
	for _, r := range rows {
		keys = append(keys, r.key)
	}
	return keys
}

// TestPathHelpers covers path helpers.
func TestPathHelpers(t *testing.T) {
	t.Run("splits base and dir names, tolerating trailing slashes", func(t *testing.T) {
		for _, tc := range []struct{ path, base, dir string }{{"src/a/b.ts", "b.ts", "src/a"}, {"README.md", "README.md", ""}, {"build/out/", "out", "build"}} {
			eq(t, tc.path, fileBaseName(tc.path), tc.base)
			eq(t, tc.path, fileDirName(tc.path), tc.dir)
		}
	})
	t.Run("compares naturally and case-insensitively", func(t *testing.T) {
		eq(t, "numeric", comparePaths("file2", "file10") < 0, true)
		eq(t, "case", comparePaths("B.ts", "a.ts") > 0, true)
		eq(t, "same", comparePaths("a", "a"), 0)
	})
	t.Run("sortByPath does not mutate its input", func(t *testing.T) {
		input := changedFiles("b", "a")
		eq(t, "sorted", changedPaths(sortByPath(input)), []string{"a", "b"})
		eq(t, "original", changedPaths(input), []string{"b", "a"})
	})
}

// TestDetailsBuildTree covers buildTree.
func TestDetailsBuildTree(t *testing.T) {
	t.Run("nests folders, sorts folders and files, and counts files", func(t *testing.T) {
		root := buildDetailsTree(detailsTreeFiles(), false)
		eq(t, "count", root.count, 5)
		eq(t, "dirs", detailsChildren(root, true), []string{"src"})
		eq(t, "files", detailsChildren(root, false), []string{"package.json", "README.md"})
		src := detailsChild(t, root, 0)
		eq(t, "nested", detailsChildren(src, true), []string{"main", "renderer"})
		eq(t, "src", src.count, 3)
	})
	t.Run("compacts single-child folder chains", func(t *testing.T) {
		root := buildDetailsTree(detailsTreeFiles(), true)
		src := detailsChild(t, root, 0)
		eq(t, "name", src.name, "src")
		eq(t, "dirs", detailsChildren(src, true), []string{"main", "renderer/src"})
		renderer := detailsChild(t, src, 1)
		eq(t, "path", renderer.path, "src/renderer/src")
		names := detailsChildren(renderer, false)
		for i, path := range names {
			names[i] = fileBaseName(path)
		}
		eq(t, "files", names, []string{"App.tsx", "main.tsx"})
	})
	t.Run("compacts a chain starting at the top level", func(t *testing.T) {
		root := buildDetailsTree(changedFiles("a/b/c/d.txt", "a/b/c/e.txt"), true)
		eq(t, "dirs", len(detailsChildren(root, true)), 1)
		dir := detailsChild(t, root, 0)
		eq(t, "name", dir.name, "a/b/c")
		eq(t, "path", dir.path, "a/b/c")
		eq(t, "count", dir.count, 2)
	})
	t.Run("lists all directory paths", func(t *testing.T) {
		eq(t, "paths", allDirPaths(buildDetailsTree(detailsTreeFiles(), true)), []string{"src", "src/main", "src/renderer/src"})
	})
}

// TestFlattenTreeBuildRows covers flattenTree / buildRows.
func TestFlattenTreeBuildRows(t *testing.T) {
	t.Run("produces depth-first rows with folders before files", func(t *testing.T) {
		files := changedFiles("src/b.ts", "src/a.ts", "src/lib/x.ts", "top.md")
		var got []string
		for _, r := range flattenDetailsTree(buildDetailsTree(files, true), nil) {
			label := "D:" + r.path
			if r.kind == "file" {
				label = "F:" + r.file.Path
			}
			got = append(got, fmt.Sprintf("%s@%d", label, r.depth))
		}
		eq(t, "order", got, []string{"D:src@0", "D:src/lib@1", "F:src/lib/x.ts@2", "F:src/a.ts@1", "F:src/b.ts@1", "F:top.md@0"})
	})
	t.Run("hides children of collapsed folders", func(t *testing.T) {
		files := changedFiles("src/b.ts", "src/a.ts", "src/lib/x.ts", "top.md")
		rows := flattenDetailsTree(buildDetailsTree(files, true), map[string]bool{"src": true})
		eq(t, "keys", detailsRowKeys(rows), []string{"d:src", "f:top.md"})
		if len(rows) == 0 || rows[0].kind != "dir" || !rows[0].collapsed || rows[0].count != 3 {
			t.Errorf("expected collapsed src with three files: %v", rows)
		}
	})
	t.Run("path mode is a sorted flat list", func(t *testing.T) {
		files := changedFiles("src/b.ts", "src/a.ts", "src/lib/x.ts", "top.md")
		rows := buildRows(files, "path", nil)
		for _, r := range rows {
			eq(t, r.key, r.kind == "file" && r.depth == 0, true)
		}
		eq(t, "keys", detailsRowKeys(rows), []string{"f:src/a.ts", "f:src/b.ts", "f:src/lib/x.ts", "f:top.md"})
	})
	t.Run("displayOrder matches the visible order of each mode", func(t *testing.T) {
		files := changedFiles("src/b.ts", "src/a.ts", "src/lib/x.ts", "top.md")
		eq(t, "path", changedPaths(displayOrder(files, "path")), []string{"src/a.ts", "src/b.ts", "src/lib/x.ts", "top.md"})
		eq(t, "tree", changedPaths(displayOrder(files, "tree")), []string{"src/lib/x.ts", "src/a.ts", "src/b.ts", "top.md"})
	})
	t.Run("handles an empty list", func(t *testing.T) {
		eq(t, "tree", len(buildRows(nil, "tree", nil)), 0)
		eq(t, "path", len(buildRows(nil, "path", nil)), 0)
	})
}

// TestFilesUnder covers filesUnder.
func TestFilesUnder(t *testing.T) {
	t.Run("matches folder prefixes exactly", func(t *testing.T) {
		files := changedFiles("src/a.ts", "src2/b.ts", "src/x/y.ts")
		eq(t, "src", changedPaths(filesUnder(files, "src")), []string{"src/a.ts", "src/x/y.ts"})
		eq(t, "root", len(filesUnder(files, "")), 3)
	})
}
