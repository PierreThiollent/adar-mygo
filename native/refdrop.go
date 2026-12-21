package main

import (
	"strings"
)

import "github.com/PierreThiollent/adar-mygo/native/internal/shared"

// refDropKind distinguishes menu commands and separators.
type refDropKind string

const (
	dropFastForward refDropKind = "fast-forward"
	dropMerge       refDropKind = "merge"
	dropRebase      refDropKind = "rebase"
	dropReset       refDropKind = "reset"
	dropPush        refDropKind = "push"
	dropSeparator   refDropKind = "separator"
)

// refDropAction holds a label and the arguments of the selected Git operation.
type refDropAction struct {
	kind                                                             refDropKind
	label, branch, to, source, into, onto, sha, remote, remoteBranch string
}

// refDropActions lists commands for a drop, using short names when rev is nil.
func refDropActions(source, target shared.Ref, current string, rev func(shared.Ref) string) []refDropAction {
	s, t := source.Name, target.Name
	if s == t && source.Type == target.Type {
		return nil
	}
	if rev == nil {
		rev = func(r shared.Ref) string { return r.Name }
	}
	var actions []refDropAction
	add := func(a refDropAction) { actions = append(actions, a) }
	rebase := func(a, b shared.Ref) {
		add(refDropAction{kind: dropRebase, label: "Rebase " + a.Name + " onto " + b.Name, branch: a.Name, onto: rev(b)})
	}
	if target.Type == "branch" {
		if source.SHA != target.SHA {
			add(refDropAction{kind: dropFastForward, label: "Fast-forward " + t + " to " + s, branch: t, to: rev(source)})
		}
		add(refDropAction{kind: dropMerge, label: "Merge " + s + " into " + t, source: rev(source), into: t})
		if t == current {
			rebase(target, source)
			add(refDropAction{kind: dropSeparator})
			add(refDropAction{kind: dropReset, label: "Reset " + t + " to " + s + "…", sha: source.SHA})
		} else if source.Type == "branch" {
			rebase(source, target)
		}
		return actions
	}
	if source.Type == "branch" && s == current {
		rebase(source, target)
	}
	if current != "" {
		add(refDropAction{kind: dropMerge, label: "Merge " + t + " into " + current, source: rev(target)})
	}
	if target.Type == "remote" && source.Type == "branch" {
		remote := target.Remote
		if remote == "" || !strings.HasPrefix(t, remote+"/") {
			remote, _, _ = strings.Cut(t, "/")
		}
		add(refDropAction{kind: dropSeparator})
		add(refDropAction{kind: dropPush, label: "Push " + s + " to " + t, branch: s, remote: remote, remoteBranch: strings.TrimPrefix(t, remote+"/")})
	}
	return actions
}
