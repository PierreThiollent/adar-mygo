package main

import "github.com/PierreThiollent/adar-mygo/native/internal/shared"

// keepRules combines repository patterns and provider protections.
type keepRules struct{ mine, protected []string }

// keepKind identifies which protection took precedence.
type keepKind string

const (
	keepBase       keepKind = "base"
	keepEverywhere keepKind = "everywhere"
	keepMine       keepKind = "mine"
	keepProtected  keepKind = "protected"
)

// keptReason identifies the policy excluding a branch and any matching pattern.
type keptReason struct {
	kind keepKind
	rule string
}

// cleanupKind distinguishes the evidence supporting a deletion.
type cleanupKind string

const (
	cleanupMerged cleanupKind = "merged"
	cleanupPull   cleanupKind = "pull"
	cleanupGone   cleanupKind = "gone"
)

// cleanupScope identifies where a branch would be removed.
type cleanupScope string

const (
	cleanupHere     cleanupScope = "local"
	cleanupOnRemote cleanupScope = "remote"
)

// cleanupReason records a merge, merged request or vanished upstream.
type cleanupReason struct {
	kind          cleanupKind
	ref, upstream string
	unique        int
}

// cleanupItem describes a deletion candidate and the commits at risk.
type cleanupItem struct {
	key                       string
	scope                     cleanupScope
	name, label, sha, subject string
	date                      shared.UnixSeconds
	reason                    cleanupReason
	isHead                    bool
	loses                     int
	environment, ticked       bool
}

// keptSummary groups exclusions by policy.
type keptSummary struct {
	base                        string
	everywhere, protected, mine []string
}

// branchCleanup groups candidates separately from excluded worktrees and rules.
type branchCleanup struct {
	base, remoteName     string
	inBase, gone, remote []cleanupItem
	kept                 keptSummary
	inWorktrees          []string
}

// cleanupPlan classifies local and remote branches without changing them.
func cleanupPlan(info shared.BranchCleanupInfo, pulls *shared.RepoPullRequests, rules keepRules) branchCleanup {
	// not ported
	return branchCleanup{}
}

// defaultSelection returns the initially selected keys.
func defaultSelection(plan branchCleanup) map[string]struct{} {
	// not ported
	return nil
}

// keepMatches checks a branch against a name or pattern.
func keepMatches(pattern, name string) bool {
	// not ported
	return false
}

// keptMatches lists matching branches without repeating local names.
func keptMatches(pattern string, locals []string, remote string, remotes []string) []string {
	// not ported
	return nil
}

// keptBy identifies the applicable protection, if any.
func keptBy(name, base string, rules keepRules) *keptReason {
	// not ported
	return nil
}

// cleanupBase chooses the reference branch for cleanup.
func cleanupBase(refs *shared.RefsResult, pulls *shared.RepoPullRequests, mainLocal *shared.Ref) string {
	// not ported
	return ""
}

// cleanupSummary describes how many branches were removed.
func cleanupSummary(local, remote int, remoteName string) string {
	// not ported
	return ""
}
