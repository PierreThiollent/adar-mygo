package main

import (
	"testing"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// dropBranch makes a branch with a distinct commit.
func dropBranch(name string) shared.Ref { return shared.Ref{Name: name, SHA: name, Type: "branch"} }

// dropLabels reads the menu in display order.
func dropLabels(a, b shared.Ref, current string) []string {
	var out []string
	for _, r := range refDropActions(a, b, current, nil) {
		label := r.label
		if r.kind == dropSeparator {
			label = "—"
		}
		out = append(out, label)
	}
	return out
}

// findDrop checks that the requested command exists.
func findDrop(t *testing.T, actions []refDropAction, kind refDropKind) refDropAction {
	t.Helper()
	for _, a := range actions {
		if a.kind == kind {
			return a
		}
	}
	t.Errorf("missing %s", kind)
	return refDropAction{}
}

// TestRefDropActions covers refDropActions.
func TestRefDropActions(t *testing.T) {
	t.Run("drop onto the checked-out branch: merge into it, rebase it onto the dragged branch (GitKraken)", func(t *testing.T) {
		checkModel(t, dropLabels(dropBranch("next"), dropBranch("pepito"), "pepito"), []string{"Fast-forward pepito to next", "Merge next into pepito", "Rebase pepito onto next", "—", "Reset pepito to next…"})
	})
	t.Run("drag the checked-out branch onto another: rebase the checked-out branch onto the target", func(t *testing.T) {
		a, b := dropBranch("pre"), dropBranch("main")
		checkModel(t, dropLabels(a, b, "pre"), []string{"Fast-forward main to pre", "Merge pre into main", "Rebase pre onto main"})
		r := findDrop(t, refDropActions(a, b, "pre", nil), "rebase")
		checkModel(t, r.branch, "pre")
		checkModel(t, r.onto, "main")
	})
	t.Run("neither checked out: the dragged branch is the one rebased", func(t *testing.T) {
		checkModel(t, dropLabels(dropBranch("feature"), dropBranch("main"), "dev"), []string{"Fast-forward main to feature", "Merge feature into main", "Rebase feature onto main"})
	})
	t.Run("drop onto a remote branch: rebase/merge relative to HEAD and push", func(t *testing.T) {
		remote := shared.Ref{Name: "origin/main", Type: "remote", SHA: "r"}
		checkModel(t, dropLabels(dropBranch("pre"), remote, "pre"), []string{"Rebase pre onto origin/main", "Merge origin/main into pre", "—", "Push pre to origin/main"})
		p := findDrop(t, refDropActions(dropBranch("pre"), remote, "pre", nil), "push")
		checkModel(t, p.remote, "origin")
		checkModel(t, p.remoteBranch, "main")
		checkModel(t, dropLabels(dropBranch("x"), remote, "pre"), []string{"Merge origin/main into pre", "—", "Push x to origin/main"})
	})
	t.Run("skips fast-forward when both refs point at the same commit", func(t *testing.T) {
		a, b := dropBranch("a"), dropBranch("b")
		a.SHA = "same"
		b.SHA = "same"
		if labels := dropLabels(a, b, "b"); len(labels) == 0 || labels[0] != "Merge a into b" {
			t.Errorf("unexpected labels %q", labels)
		}
	})
	t.Run("passes full ref names for ambiguous short names and honours remotes with \"/\"", func(t *testing.T) {
		tag := shared.Ref{Name: "v1", FullName: "refs/tags/v1", Type: "tag", SHA: "t"}
		rev := func(r shared.Ref) string {
			if r.Name == "v1" && r.FullName != "" {
				return r.FullName
			}
			return r.Name
		}
		checkModel(t, findDrop(t, refDropActions(tag, dropBranch("main"), "main", rev), "merge").source, "refs/tags/v1")
		remote := shared.Ref{Name: "team/upstream/main", Type: "remote", SHA: "r", Remote: "team/upstream"}
		p := findDrop(t, refDropActions(dropBranch("x"), remote, "", nil), "push")
		checkModel(t, p.remote, "team/upstream")
		checkModel(t, p.remoteBranch, "main")
	})
	t.Run("drop onto a tag, and dropping a ref on itself", func(t *testing.T) {
		checkModel(t, dropLabels(dropBranch("pre"), shared.Ref{Name: "v1.0", Type: "tag", SHA: "t"}, "pre"), []string{"Rebase pre onto v1.0", "Merge v1.0 into pre"})
		checkModel(t, len(refDropActions(dropBranch("main"), dropBranch("main"), "main", nil)), 0)
	})
}
