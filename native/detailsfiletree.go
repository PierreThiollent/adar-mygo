package main

import "github.com/PierreThiollent/adar-mygo/native/internal/shared"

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
	// not ported
	return ""
}

// fileDirName returns the enclosing repository folder.
func fileDirName(path string) string {
	// not ported
	return ""
}

// comparePaths compares paths in natural order.
func comparePaths(a, b string) int {
	// not ported
	return 0
}

// sortByPath returns a sorted copy.
func sortByPath(files []shared.FileChange) []shared.FileChange {
	// not ported
	return nil
}

// buildDetailsTree groups changes and optionally compacts folder chains.
func buildDetailsTree(files []shared.FileChange, compact bool) detailsNode {
	// not ported
	return detailsNode{}
}

// allDirPaths lists directory paths in tree order.
func allDirPaths(root detailsNode) []string {
	// not ported
	return nil
}

// flattenDetailsTree walks visible rows depth first.
func flattenDetailsTree(root detailsNode, collapsed map[string]bool) []detailsRow {
	// not ported
	return nil
}

// buildRows builds visible rows for the selected mode.
func buildRows(files []shared.FileChange, mode detailsViewMode, collapsed map[string]bool) []detailsRow {
	// not ported
	return nil
}

// displayOrder orders files as displayed.
func displayOrder(files []shared.FileChange, mode detailsViewMode) []shared.FileChange {
	// not ported
	return nil
}

// filesUnder selects files under an exact folder prefix.
func filesUnder(files []shared.FileChange, dir string) []shared.FileChange {
	// not ported
	return nil
}
