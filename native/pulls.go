package main

import (
	"strconv"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// pullIndex links requests to local and remote branches.
type pullIndex struct {
	byLocal, byRemote map[string]shared.PullRequest
	open              []shared.PullRequest
}

// pullPushKind identifies the next step before creating a request.
type pullPushKind string

const (
	pullPushNone    pullPushKind = "none"
	pullPublish     pullPushKind = "publish"
	pullPushAhead   pullPushKind = "push"
	pullPushBehind  pullPushKind = "behind"
	pullOtherRemote pullPushKind = "other-remote"
)

// pullPushPlan describes the prerequisite push or its blocker.
type pullPushPlan struct {
	kind           pullPushKind
	head, upstream string
	ahead, behind  int
}

// sidebarPulls describes the pull section's state and provider vocabulary.
type sidebarPulls struct {
	state, provider, title, message string
	pulls                           []shared.PullRequest
}

// sidebarPullRow projects a flattened section, request, prompt or hint.
type sidebarPullRow struct {
	kind, id, key, title, label, text string
	count                             int
}

// sidebarPullRows returns the filtered pull section of the sidebar.
func sidebarPullRows(refs shared.RefsResult, data sidebarPulls, filter string) []sidebarPullRow {
	// not ported
	return nil
}

// indexPulls associates requests with the current references.
func indexPulls(data *shared.RepoPullRequests, refs *shared.RefsResult) pullIndex {
	// not ported
	return pullIndex{}
}

// pullForRef finds the request shown on a branch.
func pullForRef(index pullIndex, ref shared.Ref) *shared.PullRequest {
	// not ported
	return nil
}

// localBranchFor finds the local checkout of a request.
func localBranchFor(pr shared.PullRequest, refs *shared.RefsResult, remote string) *shared.Ref {
	// not ported
	return nil
}

// pushPlan determines whether publishing a request needs a push first.
func pushPlan(branch shared.Ref, remote string) pullPushPlan {
	// not ported
	return pullPushPlan{}
}

// pullNoun names requests in the provider's vocabulary.
func pullNoun(provider shared.HostingProvider, plural bool) string {
	// not ported
	return ""
}

// capitalPullNoun gives the capitalised form for a heading.
func capitalPullNoun(provider shared.HostingProvider, plural bool) string {
	// not ported
	return ""
}

// pullRef formats the request number with its provider prefix.
func pullRef(pr shared.PullRequest) string {
	if pr.Provider == "gitlab" || pr.Provider == "azure" {
		return "!" + strconv.Itoa(pr.Number)
	}
	return "#" + strconv.Itoa(pr.Number)
}

// forkBranch names a local checkout from a fork.
func forkBranch(pr shared.PullRequest) string {
	if pr.Provider == "gitlab" {
		return "mr/" + strconv.Itoa(pr.Number)
	}
	return "pr/" + strconv.Itoa(pr.Number)
}

// stateLabel describes the request's lifecycle state.
func stateLabel(pr shared.PullRequest) string {
	// not ported
	return ""
}

// checksLabel summarises the request's builds.
func checksLabel(pr shared.PullRequest) string {
	// not ported
	return ""
}

// reviewLabel summarises reviews and pending reviewers.
func reviewLabel(pr shared.PullRequest) string {
	// not ported
	return ""
}

// pullTitle describes the request and its source and target.
func pullTitle(pr shared.PullRequest) string {
	// not ported
	return ""
}

// mergeBlocker explains why a merge cannot proceed, or returns an empty string.
func mergeBlocker(pr shared.PullRequest, data shared.RepoPullRequests) string {
	// not ported
	return ""
}

// mergeChecksText combines a service's failed checks into a sentence.
func mergeChecksText(reasons []string, service string) string {
	// not ported
	return ""
}

// suggestTitle proposes a request title from a branch and its commits.
func suggestTitle(branch string, subjects []string) string {
	// not ported
	return ""
}

// suggestBody lists the commit subjects in chronological order.
func suggestBody(subjects []string) string {
	// not ported
	return ""
}
