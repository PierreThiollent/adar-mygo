package main

// terminalPath locates a path within a terminal line.
type terminalPath struct {
	start, end int
	text       string
}

// terminalTargetKind selects the safe handler for a terminal link.
type terminalTargetKind string

const (
	terminalLinkWeb      terminalTargetKind = "web"
	terminalLinkImage    terminalTargetKind = "image"
	terminalLinkPage     terminalTargetKind = "page"
	terminalLinkMarkdown terminalTargetKind = "markdown"
	terminalLinkCode     terminalTargetKind = "code"
	terminalLinkFile     terminalTargetKind = "file"
)

// terminalTarget describes a safe link destination and optional editor position.
type terminalTarget struct {
	kind         terminalTargetKind
	path, url    string
	line, column int
}

// findPaths locates file links in terminal output.
func findPaths(text string) []terminalPath {
	// not ported
	return nil
}

// linkTarget resolves a link without opening it.
func linkTarget(raw, cwd, home string) *terminalTarget {
	// not ported
	return nil
}

// terminalFileName extracts the last component of a terminal path.
func terminalFileName(path string) string {
	// not ported
	return ""
}
