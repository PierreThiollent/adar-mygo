package main

import (
	"regexp"
	"slices"
	"strings"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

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
	if !strings.Contains(pattern, "*") {
		return pattern == name
	}
	parts := strings.Split(pattern, "*")
	for i, p := range parts {
		parts[i] = regexp.QuoteMeta(p)
	}
	ok, _ := regexp.MatchString("^"+strings.Join(parts, ".*")+"$", name)
	return ok
}

// keptMatches lists matching branches without repeating local names.
func keptMatches(pattern string, locals []string, remote string, remotes []string) []string {
	var out []string
	for _, n := range locals {
		if keepMatches(pattern, n) {
			out = append(out, n)
		}
	}
	if remote == "" {
		return out
	}
	here := slices.Clone(out)
	for _, n := range remotes {
		if keepMatches(pattern, n) && !slices.Contains(here, n) {
			out = append(out, remote+"/"+n)
		}
	}
	return out
}

// keptBy identifies the applicable protection, if any.
func keptBy(name, base string, rules keepRules) *keptReason {
	switch {
	case name == base:
		return &keptReason{kind: keepBase}
	case slices.Contains(longLived, name):
		return &keptReason{kind: keepEverywhere}
	case slices.Contains(rules.mine, name):
		return &keptReason{kind: keepMine, rule: name}
	}
	if i := slices.IndexFunc(rules.protected, func(p string) bool { return keepMatches(p, name) }); i >= 0 {
		return &keptReason{kind: keepProtected, rule: rules.protected[i]}
	}
	if i := slices.IndexFunc(rules.mine, func(p string) bool { return keepMatches(p, name) }); i >= 0 {
		return &keptReason{kind: keepMine, rule: rules.mine[i]}
	}
	return nil
}

// longLived are the branches kept in every repository.
var longLived = []string{"main", "master", "develop", "development", "dev", "trunk", "staging", "production", "stable"}

// cleanupBase chooses the reference branch for cleanup.
func cleanupBase(refs *shared.RefsResult, pulls *shared.RepoPullRequests, mainLocal *shared.Ref) string {
	if pulls != nil && pulls.DefaultBranch != "" {
		return pulls.DefaultBranch
	}
	if refs != nil {
		if head := defaultRemoteHead(refs); head != nil && head.Remote != "" && strings.HasPrefix(head.Target, head.Remote+"/") {
			return head.Target[len(head.Remote)+1:]
		}
	}
	if mainLocal != nil {
		return mainLocal.Name
	}
	return "main"
}

// cleanupSummary describes how many branches were removed.
func cleanupSummary(local, remote int, remoteName string) string {
	// not ported
	return ""
}
