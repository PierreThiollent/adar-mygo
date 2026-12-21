package main

import (
	"cmp"
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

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
	title := cmp.Or(data.title, "Pull requests")
	filter = strings.ToLower(strings.TrimSpace(filter))
	rows := []sidebarPullRow{{kind: "section", id: "pulls", key: "section:pulls", title: title}}
	var hint string
	switch data.state {
	case "off":
		label := "Show " + strings.ToLower(title) + " from " + data.provider + "…"
		rows = append(rows, sidebarPullRow{kind: "pull-prompt", key: "pull-prompt", label: label})
	case "loading":
		hint = "Loading…"
	case "error":
		hint = data.message
	case "on":
		rows[0].count = len(data.pulls)
		for _, pr := range data.pulls {
			search := strings.Join([]string{pullRef(pr), pr.Title, pr.HeadRef, pr.Author, derefString(pr.AuthorName)}, " ")
			if strings.Contains(strings.ToLower(search), filter) {
				rows = append(rows, sidebarPullRow{kind: "pull", key: "pull:" + strconv.Itoa(pr.Number), label: pr.Title})
			}
		}
		if len(data.pulls) == 0 {
			hint = "No open " + strings.ToLower(title)
		}
	}
	if filter != "" && (len(rows) == 1 || data.state != "on") {
		return nil
	}
	if hint != "" {
		rows = append(rows, sidebarPullRow{kind: "hint", text: hint})
	}
	return rows
}

// indexPulls associates requests with the current references.
func indexPulls(data *shared.RepoPullRequests, refs *shared.RefsResult) pullIndex {
	index := pullIndex{
		byLocal:  make(map[string]shared.PullRequest),
		byRemote: make(map[string]shared.PullRequest),
		open:     []shared.PullRequest{},
	}
	if data == nil {
		return index
	}
	if refs == nil {
		refs = &shared.RefsResult{}
	}
	remotes := make(map[string]string)
	for _, ref := range refs.Remotes {
		remotes[ref.Name] = ref.SHA
	}
	for _, pr := range data.Pulls {
		open := openPull(pr)
		if open {
			index.open = append(index.open, pr)
		}
		name := data.Remote + "/" + pr.HeadRef
		if pr.HeadFork == nil && (open || shared.SameCommit(remotes[name], pr.HeadSha)) {
			attachPull(index.byRemote, name, pr)
		}
		for _, branch := range refs.Branches {
			if !open && !shared.SameCommit(branch.SHA, pr.HeadSha) {
				continue // A reused branch name does not belong to an old request.
			}
			if tracksPull(branch, pr, name) {
				attachPull(index.byLocal, branch.Name, pr)
			}
		}
	}
	return index
}

func openPull(pr shared.PullRequest) bool {
	return pr.State == "open" || pr.State == "draft"
}

func attachPull(index map[string]shared.PullRequest, name string, pr shared.PullRequest) {
	if old, ok := index[name]; !ok || !openPull(old) && openPull(pr) {
		index[name] = pr
	}
}

func tracksPull(branch shared.Ref, pr shared.PullRequest, upstream string) bool {
	if pr.HeadFork != nil {
		return branch.Name == forkBranch(pr)
	}
	if branch.Upstream != "" {
		return branch.Upstream == upstream
	}
	return branch.Name == pr.HeadRef
}

// pullForRef finds the request shown on a branch.
func pullForRef(index pullIndex, ref shared.Ref) *shared.PullRequest {
	var pr shared.PullRequest
	var ok bool
	switch ref.Type {
	case "branch":
		pr, ok = index.byLocal[ref.Name]
	case "remote":
		pr, ok = index.byRemote[ref.Name]
	}
	if !ok {
		return nil
	}
	return &pr
}

// localBranchFor finds the local checkout of a request.
func localBranchFor(pr shared.PullRequest, refs *shared.RefsResult, remote string) *shared.Ref {
	if refs == nil {
		return nil
	}
	var fallback *shared.Ref
	for i := range refs.Branches {
		branch := &refs.Branches[i]
		if !tracksPull(*branch, pr, remote+"/"+pr.HeadRef) {
			continue
		}
		if pr.HeadFork != nil || branch.Upstream != "" {
			return branch
		}
		fallback = branch
	}
	return fallback
}

// pushPlan determines whether publishing a request needs a push first.
func pushPlan(branch shared.Ref, remote string) pullPushPlan {
	if branch.Upstream == "" || branch.UpstreamGone {
		return pullPushPlan{kind: pullPublish, head: branch.Name}
	}
	head, ok := strings.CutPrefix(branch.Upstream, remote+"/")
	if !ok {
		return pullPushPlan{kind: pullOtherRemote, head: branch.Name, upstream: branch.Upstream}
	}
	if n := deref(branch.Behind); n > 0 {
		return pullPushPlan{kind: pullPushBehind, head: head, behind: n}
	}
	if n := deref(branch.Ahead); n > 0 {
		return pullPushPlan{kind: pullPushAhead, head: head, ahead: n}
	}
	return pullPushPlan{kind: pullPushNone, head: head}
}

// pullNoun names requests in the provider's vocabulary.
func pullNoun(provider shared.HostingProvider, plural bool) string {
	noun := "pull request"
	if provider == "gitlab" {
		noun = "merge request"
	}
	if plural {
		noun += "s"
	}
	return noun
}

// capitalPullNoun gives the capitalised form for a heading.
func capitalPullNoun(provider shared.HostingProvider, plural bool) string {
	return capitalized(pullNoun(provider, plural))
}

func capitalized(text string) string {
	first, size := utf8.DecodeRuneInString(text)
	if size == 0 {
		return ""
	}
	return string(unicode.ToUpper(first)) + text[size:]
}

func bitbucketPull(pr shared.PullRequest) bool {
	return pr.Provider == "bitbucket-server" || pr.Provider == "bitbucket-cloud"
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
	if pr.State == "closed" && bitbucketPull(pr) {
		return "Declined"
	}
	return capitalized(string(pr.State))
}

// checksLabel summarises the request's builds.
func checksLabel(pr shared.PullRequest) string {
	word, all, verb := "check", "Checks", "are"
	switch {
	case bitbucketPull(pr):
		word, all = "build", "Builds"
	case pr.Provider == "gitlab":
		word, all, verb = "job", "The pipeline", "is"
	}
	total := len(pr.CheckRuns)
	matching := 0
	for _, run := range pr.CheckRuns {
		if string(run.State) == string(pr.Checks) {
			matching++
		}
	}
	switch pr.Checks {
	case "passed":
		switch total {
		case 0:
			return all + " passed"
		case 1:
			return "The " + word + " passed"
		}
		return fmt.Sprintf("All %d %ss passed", total, word)
	case "failed", "running":
		if matching > 0 {
			return fmt.Sprintf("%d of %s %s", matching, pluralize(total, word, word+"s"), pr.Checks)
		}
		if pr.Checks == "running" {
			return all + " " + verb + " running"
		}
		return all + " failed"
	}
	return ""
}

// reviewLabel summarises reviews and pending reviewers.
func reviewLabel(pr shared.PullRequest) string {
	names := func(list []string) string {
		if len(list) > 2 {
			return fmt.Sprintf("%s, %s and %d more", list[0], list[1], len(list)-2)
		}
		return strings.Join(list, " and ")
	}
	switch {
	case len(pr.ChangesRequestedBy) > 0:
		if pr.Provider == "bitbucket-server" {
			return names(pr.ChangesRequestedBy) + " marked it as needing work"
		}
		return "Changes requested by " + names(pr.ChangesRequestedBy)
	case pr.Review == "changes-requested":
		return "Changes requested"
	case pr.Review == "approved" && len(pr.ApprovedBy) == 0:
		return "Approved"
	case pr.Review != "approved" && len(pr.ReviewRequests) > 0:
		return "Waiting for review from " + names(pr.ReviewRequests)
	case pr.Review == "review-required":
		return "Needs a review"
	case len(pr.ApprovedBy) > 0:
		return "Approved by " + names(pr.ApprovedBy)
	}
	return ""
}

// pullTitle describes the request and its source and target.
func pullTitle(pr shared.PullRequest) string {
	head := pr.HeadRef
	if pr.HeadFork != nil {
		owner, _, _ := strings.Cut(*pr.HeadFork, "/")
		head = owner + ":" + head
	}
	parts := []string{
		pullRef(pr) + " " + pr.Title,
		head + " → " + pr.BaseRef,
		stateLabel(pr) + " · " + cmp.Or(derefString(pr.AuthorName), pr.Author),
	}
	if pr.ReviewRequested {
		parts = append(parts, "Your review is requested")
	} else if review := reviewLabel(pr); review != "" {
		parts = append(parts, review)
	}
	if checks := checksLabel(pr); checks != "" {
		parts = append(parts, checks)
	}
	return strings.Join(parts, "\n")
}

// mergeBlocker explains why a merge cannot proceed, or returns an empty string.
func mergeBlocker(pr shared.PullRequest, data shared.RepoPullRequests) string {
	switch {
	case !data.CanMerge:
		return "You do not have permission to merge in this repository."
	case pr.State == "draft":
		return "It is a draft. Mark it ready for review on " + shared.ProviderNames[pr.Provider] + " first."
	case pr.Mergeable == "conflicts":
		return "It conflicts with " + pr.BaseRef + "."
	case !pr.MergeBlocked:
		return ""
	case pr.Checks == "failed":
		return pr.BaseRef + " needs passing checks."
	case pr.Checks == "running":
		return pr.BaseRef + " needs the checks to finish first."
	default:
		return pr.BaseRef + " needs an approving review first."
	}
}

// mergeChecksText combines a service's failed checks into a sentence.
func mergeChecksText(reasons []string, service string) string {
	service = cmp.Or(service, "Bitbucket")
	var parts []string
	for _, reason := range reasons {
		text := strings.TrimRight(strings.TrimSpace(reason), ". \n\t\r")
		if text == "" {
			continue
		}
		// Preserve acronyms such as CI and PR.
		if len(text) > 1 && text[0] >= 'A' && text[0] <= 'Z' && (text[1] < 'A' || text[1] > 'Z') {
			text = strings.ToLower(text[:1]) + text[1:]
		}
		parts = append(parts, text)
	}
	if len(parts) == 0 {
		return service + " says it cannot be merged yet."
	}
	if last := len(parts) - 1; last > 0 {
		parts[last] = "and " + parts[last]
	}
	return service + " says: " + strings.Join(parts, ", ") + "."
}

// suggestTitle proposes a request title from a branch and its commits.
func suggestTitle(branch string, subjects []string) string {
	if len(subjects) == 1 {
		return subjects[0]
	}
	last := branch[strings.LastIndexByte(branch, '/')+1:]
	words := strings.FieldsFunc(last, func(r rune) bool { return r == '-' || r == '_' })
	return cmp.Or(capitalized(strings.TrimSpace(strings.Join(words, " "))), branch)
}

// suggestBody lists the commit subjects in chronological order.
func suggestBody(subjects []string) string {
	if len(subjects) < 2 {
		return ""
	}
	lines := make([]string, len(subjects))
	for i, subject := range subjects {
		lines[len(lines)-1-i] = "- " + subject
	}
	return strings.Join(lines, "\n")
}
