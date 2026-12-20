package main

import "github.com/PierreThiollent/adar-mygo/native/internal/shared"

// sectionID identifies a top-level sidebar section.
type sectionID string

const (
	sectionLocal      sectionID = "local"
	sectionRemote     sectionID = "remote"
	sectionPulls      sectionID = "pulls"
	sectionWorktrees  sectionID = "worktrees"
	sectionTags       sectionID = "tags"
	sectionStashes    sectionID = "stashes"
	sectionSubmodules sectionID = "submodules"
)

// sidebarKind distinguishes sidebar containers, leaves and informational rows.
type sidebarKind string

const (
	sidebarKindSection    sidebarKind = "section"
	sidebarKindFolder     sidebarKind = "folder"
	sidebarKindRemote     sidebarKind = "remote"
	sidebarKindHint       sidebarKind = "hint"
	sidebarKindRef        sidebarKind = "ref"
	sidebarKindHead       sidebarKind = "head"
	sidebarKindStash      sidebarKind = "stash"
	sidebarKindSubmodule  sidebarKind = "submodule"
	sidebarKindPull       sidebarKind = "pull"
	sidebarKindPullPrompt sidebarKind = "pull-prompt"
	sidebarKindWorktree   sidebarKind = "worktree"
)

// sidebarNode is a section, a container or a searchable leaf. Sections and
// containers share children so ref collection can walk either kind.
type sidebarNode struct {
	kind                   sidebarKind
	key, label, search     string
	id, section            sectionID
	title, hint            string
	total                  int
	children               []sidebarNode
	name, path, url        string
	leafCount              int
	containsHead, detached bool
	sha                    *string
	ref                    *shared.Ref
	stash                  *shared.Stash
	submodule              *shared.Submodule
	pull, merged           *shared.PullRequest
	worktree               *shared.Worktree
}

// sidebarRow is one visible section, container, leaf or hint.
type sidebarRow struct {
	kind             sidebarKind
	key, title, text string
	id, section      sectionID
	node             sidebarNode
	count, depth     int
	expanded         bool
}

// flattenOptions separates saved choices from temporary filter overrides.
type flattenOptions struct {
	filter            string
	collapsedSections map[sectionID]bool
	folders           folderChoices
	filterCollapsed   map[string]bool
}

// sectionKey identifies a section row.
func sectionKey(id sectionID) string {
	// not ported
	return ""
}

// remoteKey identifies a remote row.
func remoteKey(name string) string {
	// not ported
	return ""
}

// folderKey identifies a nested folder.
func folderKey(section sectionID, path string) string {
	// not ported
	return ""
}

// naturalCompare compares names numerically with a stable case tie-breaker.
func naturalCompare(a, b string) int {
	// not ported
	return 0
}

// buildTree builds sidebar sections from repository data.
func buildTree(refs shared.RefsResult, remotes []shared.RemoteInfo, pulls *sidebarPulls, worktrees *sidebarWorktrees) []sidebarNode {
	// not ported
	return nil
}

// flattenTree filters and expands sections into visible rows.
func flattenTree(sections []sidebarNode, opts flattenOptions) []sidebarRow {
	// not ported
	return nil
}

// collectRefs collects descendant refs.
func collectRefs(node sidebarNode) []shared.Ref {
	// not ported
	return nil
}

// collectContainerKeys lists folders and remotes for one or all sections.
func collectContainerKeys(sections []sidebarNode, only sectionID) []sidebarNode {
	// not ported
	return nil
}

// headFolders finds the ancestors of the checked-out branch.
func headFolders(sections []sidebarNode) []sidebarNode {
	// not ported
	return nil
}

// withToggled records an explicit expansion toggle.
func withToggled(folders folderChoices, node sidebarNode) folderChoices {
	// not ported
	return nil
}

// withExpanded records the latest bulk expansion choices.
func withExpanded(folders folderChoices, nodes []sidebarNode, expanded bool) folderChoices {
	// not ported
	return nil
}

// stepIndex moves through navigable rows without passing either end.
func stepIndex(rows []sidebarRow, from, dir, steps int) int {
	// not ported
	return 0
}

// parentIndex finds the enclosing container.
func parentIndex(rows []sidebarRow, index int) int {
	// not ported
	return 0
}

// firstLeafIndex finds the first selectable leaf.
func firstLeafIndex(rows []sidebarRow) int {
	// not ported
	return 0
}

// splitMatch marks every case-insensitive occurrence.
func splitMatch(text, query string) []highlightSegment {
	// not ported
	return nil
}
