package main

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
	// not ported
	return nil
}
