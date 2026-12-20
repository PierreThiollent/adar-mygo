package main

import "github.com/PierreThiollent/adar-mygo/native/internal/shared"

// indexedTab identifies a repository in the original tab strip.
type indexedTab struct {
	path  string
	index int
}

// tabSegment is either one tab or a run of tabs in a group.
type tabSegment struct {
	tab   indexedTab
	group *shared.TabGroup
	tabs  []indexedTab
}

// tabPlacement describes the new index and optional group after a drop.
type tabPlacement struct {
	to      int
	groupID string
}

// suggestedGroup names a folder and its open repositories.
type suggestedGroup struct {
	folder, name string
	paths        []string
}

// arrangeTabs brings group members together, preserving the slice when possible.
func arrangeTabs(tabs []string, groups []*shared.TabGroup) []string {
	// not ported
	return nil
}

// syncGroupOrder orders open members first, preserving unchanged groups.
func syncGroupOrder(groups []*shared.TabGroup, tabs []string) []*shared.TabGroup {
	// not ported
	return nil
}

// tabSegments partitions an arranged strip into runs.
func tabSegments(tabs []string, groups []*shared.TabGroup) []tabSegment {
	// not ported
	return nil
}

// dropPlacement resolves group boundaries, including collapsed groups.
func dropPlacement(tabs []string, groups []*shared.TabGroup, from, over int, after bool, activePath string) tabPlacement {
	// not ported
	return tabPlacement{}
}

// moveGroupTabs moves a complete run without splitting another group.
func moveGroupTabs(tabs []string, groups []*shared.TabGroup, groupID string, over int, after bool) []string {
	// not ported
	return nil
}

// withMembership assigns path to a group or removes it for an empty ID.
func withMembership(groups []*shared.TabGroup, path, groupID string) []*shared.TabGroup {
	// not ported
	return nil
}

// nextGroupColor selects a Basoa palette entry.
func nextGroupColor(groups []*shared.TabGroup) shared.TabGroupColor {
	// not ported
	return ""
}

// parentFolder returns the enclosing folder without a trailing separator.
func parentFolder(path string) string {
	// not ported
	return ""
}

// folderName returns the last folder component.
func folderName(path string) string {
	// not ported
	return ""
}

// groupSuggestion finds open siblings outside the home directory.
func groupSuggestion(tabs []string, groups []*shared.TabGroup, path, homeDir string) *suggestedGroup {
	// not ported
	return nil
}

// groupForFolder finds the saved group for a folder.
func groupForFolder(groups []*shared.TabGroup, folder string) *shared.TabGroup {
	// not ported
	return nil
}
