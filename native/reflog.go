package main

import "github.com/PierreThiollent/adar-mygo/native/internal/shared"

// groupTitle summarises how commits were lost.
func groupTitle(g shared.LostGroup) string {
	// not ported
	return ""
}

// groupDetail describes the move that left commits behind.
func groupDetail(g shared.LostGroup) string {
	// not ported
	return ""
}

// moveTarget extracts the checkout destination.
func moveTarget(move string) string {
	// not ported
	return ""
}

// moveDetail describes a move without repeating the subject.
func moveDetail(m shared.ReflogEntry) string {
	// not ported
	return ""
}

// keptText describes remaining reflog retention.
func keptText(days *int) string {
	// not ported
	return ""
}

// recoveredName suggests a free recovery branch name.
func recoveredName(commit shared.LostCommit, taken []string) string {
	// not ported
	return ""
}

// splitGroups separates rewritten commits from other losses.
func splitGroups(groups []shared.LostGroup) (shown, rewritten []shared.LostGroup) {
	// not ported
	return nil, nil
}

// rewrittenText labels the folded group of rewritten commits.
func rewrittenText(count int) string {
	// not ported
	return ""
}

// reflogGroupOf finds the group containing a lost commit.
func reflogGroupOf(groups []shared.LostGroup, sha string) *shared.LostGroup {
	// not ported
	return nil
}
