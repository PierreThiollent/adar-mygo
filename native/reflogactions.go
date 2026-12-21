package main

// Getting lost commits back (src/renderer/src/actions/reflog.tsx): moving a reset branch back, restoring a
// deleted branch, and a branch for any lost commit, each with Undo.

import (
	"regexp"
	"strings"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// reflogAmend tells an amend among a reflog's moves.
var reflogAmend = regexp.MustCompile("amend")

// branchFromLost asks a name for a new branch at a lost commit, recovered/<its subject> by default, and makes it
// without checking it out.
func (a *app) branchFromLost(repo, sha, subject string) {
	var taken []string
	for _, b := range a.refs.Peek()[repo].Branches {
		taken = append(taken, b.Name)
	}
	q := &question{title: "Create branch", message: "New branch at " + shortRev(sha), confirm: "Create branch"}
	q.field.label, q.field.placeholder, q.field.mono = "Branch name", "recovered/my-work", true
	q.field.value = recoveredName(shared.LostCommit{SHA: sha, Subject: subject}, taken)
	q.field.validate = func(v string) string {
		if p := validateRefName(v); p != "" {
			return p
		}
		if a.hasBranch(repo, strings.TrimSpace(v)) {
			return "A branch with this name already exists"
		}
		return ""
	}
	q.onConfirm = func(name string) {
		name = strings.TrimSpace(name)
		create := func() error { return a.b.CreateBranch(repo, name, sha, shared.CreateBranchOptions{}) }
		a.actRecorded(repo, "Created branch "+name, create, "Create branch "+name, func() error {
			return a.b.DeleteBranch(repo, name, shared.ForceOptions{Force: true})
		}, create)
	}
	a.ask(q)
}

// moveBranchBack puts a reset branch back where it was, when nothing it has now would be left behind (a
// fast-forward), once confirmed.
func (a *app) moveBranchBack(repo string, g shared.LostGroup) {
	if g.Branch == nil || len(g.Commits) == 0 {
		return
	}
	branch, tip := *g.Branch, g.Commits[0].SHA
	now := ""
	for _, b := range a.refs.Peek()[repo].Branches {
		if b.Name == branch {
			now = b.SHA
		}
	}
	if now == "" {
		return
	}
	n := len(g.Commits)
	its := "its commit is"
	if n != 1 {
		its = "its " + pluralize(n, "commit", "commits") + " are"
	}
	message := branch + " goes back to where it was before the reset " + relativeTime(g.Date, a.now.Peek().Unix()) + ", and " + its +
		" on it again. Uncommitted changes stay as they are; if one is in the way, nothing moves. Undo puts " + branch + " back where it is now."
	a.confirmAction("Move "+branch+" back to "+shortRev(tip)+"?", message, "Move "+branch+" back", false, func() {
		forward := func() error { return a.b.FastForwardBranch(repo, branch, tip) }
		a.actRecorded(repo, branch+" is back at "+shortRev(tip), forward, "Move "+branch+" back", func() error {
			if a.currentBranch(repo) == branch {
				return a.b.Reset(repo, now, shared.ResetKeep)
			}
			return a.b.MoveBranch(repo, branch, now, tip)
		}, forward)
	})
}

// restoreLostBranch brings a deleted branch back, with its name, at its last commit.
func (a *app) restoreLostBranch(repo string, g shared.LostGroup) {
	if g.Branch == nil || len(g.Commits) == 0 {
		return
	}
	branch, tip := *g.Branch, g.Commits[0].SHA
	create := func() error { return a.b.CreateBranch(repo, branch, tip, shared.CreateBranchOptions{}) }
	a.actRecorded(repo, branch+" is back", create, "Restore "+branch, func() error {
		return a.b.DeleteBranch(repo, branch, shared.ForceOptions{Force: true})
	}, create)
}
