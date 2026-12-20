package main

import "github.com/PierreThiollent/adar-mygo/native/internal/shared"

// mainBranch chooses a local base branch other than exclude, or nil.
func mainBranch(refs *shared.RefsResult, exclude string) *shared.Ref {
	if refs == nil {
		return nil
	}
	var branches []*shared.Ref
	for i := range refs.Branches {
		if refs.Branches[i].Name != exclude {
			branches = append(branches, &refs.Branches[i])
		}
	}
	byName := func(name string) *shared.Ref {
		for _, b := range branches {
			if b.Name == name {
				return b
			}
		}
		return nil
	}
	// The branch tracking the remote's HEAD (origin's first), else the usual names, else the first.
	if head := defaultRemoteHead(refs); head != nil {
		for _, b := range branches {
			if b.Upstream == head.Target {
				return b
			}
		}
		r := *head
		r.Name = head.Target
		if b := byName(remoteBranchName(r)); b != nil {
			return b
		}
	}
	for _, name := range []string{"main", "master", "develop", "trunk"} {
		if b := byName(name); b != nil {
			return b
		}
	}
	if len(branches) == 0 {
		return nil
	}
	return branches[0]
}

// defaultRemoteHead is the symbolic ref of a remote's HEAD with a target, origin's first, nil when there is none.
func defaultRemoteHead(refs *shared.RefsResult) *shared.Ref {
	var first *shared.Ref
	for i, r := range refs.Remotes {
		if !r.IsSymbolic || r.Target == "" {
			continue
		}
		if r.Remote == "origin" {
			return &refs.Remotes[i]
		}
		if first == nil {
			first = &refs.Remotes[i]
		}
	}
	return first
}
