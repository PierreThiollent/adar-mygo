package main

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// testPull creates an open request with optional case-specific changes.
func testPull(provider shared.HostingProvider, changes ...func(*shared.PullRequest)) shared.PullRequest {
	p := shared.PullRequest{Provider: provider, Number: 1, Title: "Title", URL: "https://github.com/acme/widgets/pull/1", State: "open", Author: "mikel", AuthorName: new("Mikel Garcia"), HeadRef: "feat/x", HeadSha: strings.Repeat("a", 40), BaseRef: "main", CommitCount: 1, Checks: "none", Review: "none", Mergeable: "clean", ViewerIsAuthor: true}
	for _, change := range changes {
		change(&p)
	}
	return p
}

// pullBranch creates a local ref with an optional upstream.
func pullBranch(name, c, upstream string) shared.Ref {
	return shared.Ref{Name: name, FullName: "refs/heads/" + name, Type: "branch", SHA: strings.Repeat(c, 40), Upstream: upstream}
}

// pullRemote creates a remote ref on origin.
func pullRemote(name, c string) shared.Ref {
	return shared.Ref{Name: name, FullName: "refs/remotes/" + name, Type: "remote", SHA: strings.Repeat(c, 40), Remote: "origin"}
}

// pullData creates a repository with permission to merge.
func pullData(pulls ...shared.PullRequest) shared.RepoPullRequests {
	return shared.RepoPullRequests{Provider: "github", Host: "github.com", Owner: "acme", Name: "widgets", Remote: "origin", WebURL: "https://github.com/acme/widgets", Viewer: "mikel", DefaultBranch: "main", MergeMethods: []shared.MergeMethod{"squash"}, CanMerge: true, ReportsConflicts: true, Pulls: pulls}
}

// pullRuns constructs named checks in service order.
func pullRuns(prefix string, states ...shared.PullCheckState) []shared.PullCheck {
	var runs []shared.PullCheck
	for i, state := range states {
		runs = append(runs, shared.PullCheck{Name: prefix + strconv.Itoa(i), State: state})
	}
	return runs
}

// checkPullText checks the relevant part of a provider message.
func checkPullText(t *testing.T, got, want string) {
	t.Helper()
	if !strings.Contains(got, want) {
		t.Errorf("%q does not contain %q", got, want)
	}
}

// checkPullBranch checks the checkout name without assuming a match.
func checkPullBranch(t *testing.T, p shared.PullRequest, refs *shared.RefsResult, want string) {
	t.Helper()
	if r := localBranchFor(p, refs, "origin"); r == nil || r.Name != want {
		t.Errorf("local branch = %v, want %q", r, want)
	}
}

// isPullRow recognises a request rather than a section or hint.
func isPullRow(r sidebarPullRow) bool { return r.kind == "pull" }

// TestPullRequestsOnBranches covers pull requests on branches.
func TestPullRequestsOnBranches(t *testing.T) {
	t.Run("labels tracking branches and remote branches; open beats merged; merged only on the merged commit", func(t *testing.T) {
		refs := &shared.RefsResult{
			Branches: []shared.Ref{pullBranch("feat/x", "a", "origin/feat/x"), pullBranch("local-name", "b", "origin/feat/y"), pullBranch("old", "c", "origin/old"), pullBranch("reused", "9", "origin/reused"), pullBranch("pr/7", "d", "")},
			Remotes:  []shared.Ref{pullRemote("origin/feat/x", "a"), pullRemote("origin/feat/y", "b"), pullRemote("origin/old", "c")},
		}
		data := pullData(
			testPull("github", func(p *shared.PullRequest) { p.Number = 5; p.HeadRef = "feat/x" }),
			testPull("github", func(p *shared.PullRequest) {
				p.Number = 6
				p.HeadRef = "feat/y"
				p.HeadSha = strings.Repeat("b", 40)
				p.State = "draft"
			}),
			testPull("github", func(p *shared.PullRequest) {
				p.Number = 7
				p.HeadRef = "fix"
				p.HeadFork = new("ane/widgets")
				p.HeadSha = strings.Repeat("d", 40)
			}),
			testPull("github", func(p *shared.PullRequest) { p.Number = 3; p.HeadRef = "feat/x"; p.State = "merged" }),
			testPull("github", func(p *shared.PullRequest) {
				p.Number = 2
				p.HeadRef = "old"
				p.State = "merged"
				p.HeadSha = strings.Repeat("c", 40)
			}),
			testPull("github", func(p *shared.PullRequest) {
				p.Number = 1
				p.HeadRef = "reused"
				p.State = "closed"
				p.HeadSha = strings.Repeat("8", 40)
			}),
		)
		index := indexPulls(&data, refs)
		var numbers []int
		for _, pr := range index.open {
			numbers = append(numbers, pr.Number)
		}
		checkModel(t, numbers, []int{5, 6, 7})
		for _, tc := range []struct {
			name   string
			kind   shared.RefType
			number int
		}{
			{"feat/x", "branch", 5}, {"origin/feat/x", "remote", 5}, {"local-name", "branch", 6}, {"pr/7", "branch", 7}, {"old", "branch", 2}, {"reused", "branch", 0}, {"v1", "tag", 0},
		} {
			got := pullForRef(index, shared.Ref{Name: tc.name, Type: tc.kind})
			if got == nil && tc.number != 0 || got != nil && (tc.number == 0 || got.Number != tc.number) {
				t.Errorf("request for %s = %v, want %d", tc.name, got, tc.number)
			}
		}
		checkPullBranch(t, testPull("github", func(p *shared.PullRequest) { p.Number = 7; p.HeadFork = new("ane/widgets") }), refs, "pr/7")
		checkPullBranch(t, testPull("github", func(p *shared.PullRequest) { p.HeadRef = "feat/y" }), refs, "local-name")
		checkModel(t, len(indexPulls(nil, refs).open), 0)
	})
	t.Run("plans the push a pull request needs first", func(t *testing.T) {
		for _, tc := range []struct {
			branch shared.Ref
			want   pullPushPlan
		}{
			{shared.Ref{Name: "feat/x"}, pullPushPlan{kind: "publish", head: "feat/x"}},
			{shared.Ref{Name: "feat/x", Upstream: "origin/feat/x", UpstreamGone: true}, pullPushPlan{kind: "publish", head: "feat/x"}},
			{shared.Ref{Name: "feat/x", Upstream: "origin/feature-x", Ahead: new(2)}, pullPushPlan{kind: "push", head: "feature-x", ahead: 2}},
			{shared.Ref{Name: "feat/x", Upstream: "origin/feat/x", Ahead: new(1), Behind: new(3)}, pullPushPlan{kind: "behind", head: "feat/x", behind: 3}},
			{shared.Ref{Name: "feat/x", Upstream: "origin/feat/x"}, pullPushPlan{kind: "none", head: "feat/x"}},
			{shared.Ref{Name: "feat/x", Upstream: "fork/feat/x"}, pullPushPlan{kind: "other-remote", head: "feat/x", upstream: "fork/feat/x"}},
		} {
			if got := pushPlan(tc.branch, "origin"); got != tc.want {
				t.Errorf("pushPlan(%+v) = %+v, want %+v", tc.branch, got, tc.want)
			}
		}
	})
	t.Run("says where a pull request stands", func(t *testing.T) {
		checkModel(t, checksLabel(testPull("github", func(p *shared.PullRequest) {
			p.Checks = "passed"
			p.CheckRuns = pullRuns("c", "passed", "passed", "passed", "passed")
		})), "All 4 checks passed")
		checkModel(t, checksLabel(testPull("github", func(p *shared.PullRequest) {
			p.Checks = "failed"
			p.CheckRuns = pullRuns("c", "failed", "passed", "passed", "passed")
		})), "1 of 4 checks failed")
		checkModel(t, checksLabel(testPull("github", func(p *shared.PullRequest) { p.Checks = "running"; p.CheckRuns = pullRuns("c", "running", "passed") })), "1 of 2 checks running")
		checkModel(t, checksLabel(testPull("github", func(p *shared.PullRequest) { p.Checks = "none" })), "")
		checkModel(t, reviewLabel(testPull("github", func(p *shared.PullRequest) { p.Review = "approved"; p.ApprovedBy = []string{"ane"} })), "Approved by ane")
		checkModel(t, reviewLabel(testPull("github", func(p *shared.PullRequest) {
			p.Review = "changes-requested"
			p.ChangesRequestedBy = []string{"ane", "jon", "miren"}
		})), "Changes requested by ane, jon and 1 more")
		checkModel(t, reviewLabel(testPull("github", func(p *shared.PullRequest) { p.Review = "review-required"; p.ReviewRequests = []string{"ane"} })), "Waiting for review from ane")
		checkPullText(t, pullTitle(testPull("github", func(p *shared.PullRequest) {
			p.Number = 41
			p.Title = "Fix"
			p.HeadFork = new("ane/widgets")
			p.HeadRef = "fix"
			p.ReviewRequested = true
		})), "ane:fix → main")
		checkModel(t, mergeBlocker(testPull("github"), pullData()), "")
		checkPullText(t, mergeBlocker(testPull("github", func(p *shared.PullRequest) { p.State = "draft" }), pullData()), "draft")
		checkPullText(t, mergeBlocker(testPull("github", func(p *shared.PullRequest) { p.Mergeable = "conflicts" }), pullData()), "conflicts with main")
		checkPullText(t, mergeBlocker(testPull("github", func(p *shared.PullRequest) { p.MergeBlocked = true; p.Checks = "failed" }), pullData()), "passing checks")
		checkPullText(t, mergeBlocker(testPull("github", func(p *shared.PullRequest) { p.MergeBlocked = true }), pullData()), "approving review")
		checkPullText(t, mergeBlocker(testPull("github"), shared.RepoPullRequests{}), "permission")
	})
	t.Run("uses Bitbucket’s words for Bitbucket pull requests", func(t *testing.T) {
		checkModel(t, stateLabel(testPull("bitbucket-cloud", func(p *shared.PullRequest) { p.State = "closed" })), "Declined")
		checkModel(t, stateLabel(testPull("github", func(p *shared.PullRequest) { p.State = "closed" })), "Closed")
		checkModel(t, checksLabel(testPull("bitbucket-cloud", func(p *shared.PullRequest) {
			p.Checks = "passed"
			p.CheckRuns = []shared.PullCheck{{Name: "ci", State: "passed"}}
		})), "The build passed")
		checkModel(t, checksLabel(testPull("bitbucket-cloud", func(p *shared.PullRequest) { p.Checks = "failed"; p.CheckRuns = nil })), "Builds failed")
		checkModel(t, reviewLabel(testPull("github", func(p *shared.PullRequest) {
			p.Provider = "bitbucket-server"
			p.Review = "changes-requested"
			p.ChangesRequestedBy = []string{"Ane"}
		})), "Ane marked it as needing work")
		checkModel(t, mergeBlocker(testPull("bitbucket-cloud", func(p *shared.PullRequest) { p.State = "draft" }), pullData()), "It is a draft. Mark it ready for review on Bitbucket first.")
		checkPullText(t, pullTitle(testPull("bitbucket-cloud", func(p *shared.PullRequest) { p.State = "closed" })), "Declined · Mikel Garcia")
		checkModel(t, mergeChecksText([]string{"It conflicts with main", "main needs 2 approvals (it has 1)."}, "Bitbucket"), "Bitbucket says: it conflicts with main, and main needs 2 approvals (it has 1).")
		checkModel(t, mergeChecksText([]string{"CI builds are not green"}, "Bitbucket"), "Bitbucket says: CI builds are not green.")
		checkModel(t, mergeChecksText([]string{}, "Bitbucket"), "Bitbucket says it cannot be merged yet.")
	})
	t.Run("writes a title and description from the commits", func(t *testing.T) {
		checkModel(t, suggestTitle("feat/workspaces", []string{"Add the dashboard"}), "Add the dashboard")
		checkModel(t, suggestTitle("feat/group-dashboard", []string{"b", "a"}), "Group dashboard")
		checkModel(t, suggestBody([]string{"newest", "oldest"}), "- oldest\n- newest")
		checkModel(t, suggestBody([]string{"only"}), "")
	})
	t.Run("uses GitLab’s words for merge requests", func(t *testing.T) {
		checkModel(t, pullRef(testPull("gitlab", func(p *shared.PullRequest) { p.Number = 12 })), "!12")
		checkModel(t, pullRef(testPull("github", func(p *shared.PullRequest) { p.Number = 12 })), "#12")
		checkModel(t, forkBranch(testPull("gitlab", func(p *shared.PullRequest) { p.Number = 13 })), "mr/13")
		checkModel(t, stateLabel(testPull("gitlab", func(p *shared.PullRequest) { p.State = "closed" })), "Closed")
		checkModel(t, checksLabel(testPull("gitlab", func(p *shared.PullRequest) { p.Checks = "passed"; p.CheckRuns = pullRuns("j", "passed", "passed") })), "All 2 jobs passed")
		checkModel(t, checksLabel(testPull("gitlab", func(p *shared.PullRequest) {
			p.Checks = "running"
			p.CheckRuns = pullRuns("j", "running", "passed", "passed")
		})), "1 of 3 jobs running")
		checkModel(t, checksLabel(testPull("gitlab", func(p *shared.PullRequest) { p.Checks = "failed"; p.CheckRuns = nil })), "The pipeline failed")
		checkModel(t, checksLabel(testPull("gitlab", func(p *shared.PullRequest) { p.Checks = "running"; p.CheckRuns = nil })), "The pipeline is running")
		checkModel(t, reviewLabel(testPull("gitlab", func(p *shared.PullRequest) { p.Review = "changes-requested" })), "Changes requested")
		checkModel(t, mergeChecksText([]string{"The pipeline must succeed first"}, "GitLab"), "GitLab says: the pipeline must succeed first.")
		checkPullText(t, pullTitle(testPull("gitlab", func(p *shared.PullRequest) { p.Number = 12; p.Title = "Round prices" })), "!12 Round prices")
		checkModel(t, []string{pullNoun("gitlab", false), capitalPullNoun("gitlab", true), pullNoun("github", false), pullNoun("", false)}, []string{"merge request", "Merge requests", "pull request", "pull request"})
		refs := &shared.RefsResult{Branches: []shared.Ref{pullBranch("mr/13", "d", "")}}
		fork := testPull("gitlab", func(p *shared.PullRequest) { p.Number = 13; p.HeadFork = new("ane/widgets") })
		checkPullBranch(t, fork, refs, "mr/13")
		fork.HeadSha = strings.Repeat("d", 40)
		data := pullData(fork)
		data.Provider = "gitlab"
		checkModel(t, indexPulls(&data, refs).byLocal["mr/13"].Number, 13)
		off := sidebarPullRows(*refs, sidebarPulls{state: "off", provider: "GitLab", title: "Merge requests"}, "")
		checkModel(t, slices.ContainsFunc(off, func(r sidebarPullRow) bool {
			return r.kind == "section" && r.id == "pulls" && r.title == "Merge requests"
		}), true)
		checkModel(t, slices.ContainsFunc(off, func(r sidebarPullRow) bool {
			return r.kind == "pull-prompt" && r.label == "Show merge requests from GitLab…"
		}), true)
		on := sidebarPulls{state: "on", title: "Merge requests"}
		empty := sidebarPullRows(*refs, on, "")
		checkModel(t, slices.ContainsFunc(empty, func(r sidebarPullRow) bool { return r.kind == "hint" && r.text == "No open merge requests" }), true)
		on.pulls = []shared.PullRequest{testPull("gitlab", func(p *shared.PullRequest) { p.Number = 12; p.Title = "Round prices" })}
		checkModel(t, slices.ContainsFunc(sidebarPullRows(*refs, on, "!12"), isPullRow), true)
	})
	t.Run("adds a Pull requests section to the left panel for GitHub repositories", func(t *testing.T) {
		refs := shared.RefsResult{Branches: []shared.Ref{pullBranch("main", "a", "")}}
		checkModel(t, slices.Contains(sidebarSectionIDs(refs, false, nil), "pulls"), false)
		off := sidebarPullRows(refs, sidebarPulls{state: "off", provider: "GitHub"}, "")
		checkModel(t, slices.ContainsFunc(off, func(r sidebarPullRow) bool { return r.kind == "pull-prompt" }), true)
		on := sidebarPulls{state: "on", pulls: []shared.PullRequest{
			testPull("github", func(p *shared.PullRequest) { p.Number = 42; p.Title = "Workspaces" }),
			testPull("github", func(p *shared.PullRequest) { p.Number = 41; p.Title = "Rebase todo"; p.HeadRef = "fix" }),
		}}
		rows := sidebarPullRows(refs, on, "")
		checkModel(t, slices.ContainsFunc(rows, func(r sidebarPullRow) bool {
			return r.kind == "section" && r.id == "pulls" && r.title == "Pull requests" && r.count == 2
		}), true)
		var keys []string
		for _, r := range rows {
			if isPullRow(r) {
				keys = append(keys, r.key)
			}
		}
		checkModel(t, keys, []string{"pull:42", "pull:41"})
		on.pulls = on.pulls[:1]
		checkModel(t, slices.ContainsFunc(sidebarPullRows(refs, on, "#42"), isPullRow), true)
		const message = "GitHub did not accept the sign-in"
		failed := sidebarPullRows(refs, sidebarPulls{state: "error", message: message}, "")
		checkModel(t, slices.ContainsFunc(failed, func(r sidebarPullRow) bool { return r.kind == "hint" && r.text == message }), true)
	})
}
