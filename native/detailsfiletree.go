package main

import (
	"path"
	"slices"
	"strings"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// detailsViewMode selects the flat path list or the folder tree.
type detailsViewMode string

const (
	detailsPath detailsViewMode = "path"
	detailsTree detailsViewMode = "tree"
)

// detailsFileKind distinguishes directory and file rows.
type detailsFileKind string

const (
	detailsDir  detailsFileKind = "dir"
	detailsFile detailsFileKind = "file"
)

// detailsNode supplies a stable key and homogeneous children for ui.Tree.
// Children are nil for files and non-nil even for empty folders.
type detailsNode struct {
	key, name, path string
	count           int
	file            *shared.FileChange
	children        []detailsNode
}

// detailsRow describes a visible entry in either mode.
type detailsRow struct {
	kind            detailsFileKind
	key, path, name string
	file            shared.FileChange
	depth, count    int
	collapsed       bool
}

// fileBaseName returns the last component ignoring a trailing slash.
func fileBaseName(path string) string {
	c := strings.TrimSuffix(path, "/")
	return c[strings.LastIndex(c, "/")+1:]
}

// fileDirName returns the enclosing repository folder.
func fileDirName(path string) string {
	c := strings.TrimSuffix(path, "/")
	if i := strings.LastIndex(c, "/"); i >= 0 {
		return c[:i]
	}
	return ""
}

// comparePaths compares paths in natural order.
func comparePaths(a, b string) int { return naturalCompare(a, b) }

// sortByPath returns a sorted copy.
func sortByPath(files []shared.FileChange) []shared.FileChange {
	out := slices.Clone(files)
	slices.SortStableFunc(out, func(a, b shared.FileChange) int { return comparePaths(a.Path, b.Path) })
	return out
}

// buildDetailsTree groups changes and optionally compacts folder chains.
func buildDetailsTree(files []shared.FileChange, compact bool) detailsNode {
	type dir struct {
		name, path string
		dirs       map[string]*dir
		files      []shared.FileChange
	}
	root := &dir{dirs: map[string]*dir{}}
	for _, f := range files {
		node := root
		if d := fileDirName(f.Path); d != "" {
			acc := ""
			for _, part := range strings.Split(d, "/") {
				acc = path.Join(acc, part)
				next, ok := node.dirs[part]
				if !ok {
					next = &dir{name: part, path: acc, dirs: map[string]*dir{}}
					node.dirs[part] = next
				}
				node = next
			}
		}
		node.files = append(node.files, f)
	}
	var finish func(d *dir) detailsNode
	finish = func(d *dir) detailsNode {
		var dirs []detailsNode
		for _, c := range d.dirs {
			dirs = append(dirs, finish(c))
		}
		slices.SortFunc(dirs, func(a, b detailsNode) int { return comparePaths(a.name, b.name) })
		own := slices.Clone(d.files)
		slices.SortStableFunc(own, func(a, b shared.FileChange) int { return comparePaths(fileBaseName(a.Path), fileBaseName(b.Path)) })
		out := detailsNode{key: "d:" + d.path, name: d.name, path: d.path, children: []detailsNode{}}
		out.children = append(out.children, dirs...)
		for _, f := range own {
			f := f
			out.children = append(out.children, detailsNode{key: "f:" + f.Path, name: fileBaseName(f.Path), path: f.Path, file: &f, count: 1})
		}
		for _, c := range out.children {
			out.count += c.count
		}
		// A folder holding only one folder shows as one row: "src/renderer/src".
		for compact && d.path != "" && len(out.children) == 1 && out.children[0].file == nil {
			only := out.children[0]
			only.name = out.name + "/" + only.name
			out = only
		}
		return out
	}
	return finish(root)
}

// allDirPaths lists directory paths in tree order.
func allDirPaths(root detailsNode) []string {
	var out []string
	var walk func(n detailsNode)
	walk = func(n detailsNode) {
		for _, c := range n.children {
			if c.file == nil {
				out = append(out, c.path)
				walk(c)
			}
		}
	}
	walk(root)
	return out
}

// flattenDetailsTree walks visible rows depth first.
func flattenDetailsTree(root detailsNode, collapsed map[string]bool) []detailsRow {
	var rows []detailsRow
	var walk func(n detailsNode, depth int)
	walk = func(n detailsNode, depth int) {
		for _, c := range n.children {
			if c.file != nil {
				rows = append(rows, detailsRow{kind: detailsFile, key: c.key, path: c.path, name: c.name, file: *c.file, depth: depth})
				continue
			}
			rows = append(rows, detailsRow{kind: detailsDir, key: c.key, path: c.path, name: c.name, depth: depth, collapsed: collapsed[c.path], count: c.count})
			if !collapsed[c.path] {
				walk(c, depth+1)
			}
		}
	}
	walk(root, 0)
	return rows
}

// buildRows builds visible rows for the selected mode.
func buildRows(files []shared.FileChange, mode detailsViewMode, collapsed map[string]bool) []detailsRow {
	if mode == detailsTree {
		return flattenDetailsTree(buildDetailsTree(files, true), collapsed)
	}
	var rows []detailsRow
	for _, f := range sortByPath(files) {
		rows = append(rows, detailsRow{kind: detailsFile, key: "f:" + f.Path, path: f.Path, name: fileBaseName(f.Path), file: f})
	}
	return rows
}

// displayOrder orders files as displayed.
func displayOrder(files []shared.FileChange, mode detailsViewMode) []shared.FileChange {
	if mode != detailsTree {
		return sortByPath(files)
	}
	var out []shared.FileChange
	for _, r := range flattenDetailsTree(buildDetailsTree(files, true), nil) {
		if r.kind == detailsFile {
			out = append(out, r.file)
		}
	}
	return out
}

// filesUnder selects files under an exact folder prefix.
func filesUnder(files []shared.FileChange, dir string) []shared.FileChange {
	prefix := ""
	if dir != "" {
		prefix = dir + "/"
	}
	var out []shared.FileChange
	for _, f := range files {
		if strings.HasPrefix(f.Path, prefix) {
			out = append(out, f)
		}
	}
	return out
}
