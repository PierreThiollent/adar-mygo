package main

import (
	"testing"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

func TestGraphRevisions(t *testing.T) {
	refs := &shared.RefsResult{
		Head:     shared.HeadInfo{SHA: strp("a"), Branch: strp("main")},
		Branches: []shared.Ref{{FullName: "refs/heads/main"}, {FullName: "refs/heads/wip"}},
		Remotes:  []shared.Ref{{FullName: "refs/remotes/origin/HEAD", IsSymbolic: true}, {FullName: "refs/remotes/origin/main"}},
		Tags:     []shared.Ref{{FullName: "refs/tags/v1"}},
	}
	eq(t, "all", graphRevisions(refs, nil, "", true), []string(nil))
	eq(t, "solo", graphRevisions(refs, map[string]bool{"refs/heads/main": true}, "refs/heads/wip", true), []string{"refs/heads/wip"})
	eq(t, "hidden", graphRevisions(refs, map[string]bool{"refs/heads/wip": true}, "", true), []string{"refs/heads/main", "refs/remotes/origin/main", "refs/tags/v1"})
	eq(t, "no remotes", graphRevisions(refs, nil, "", false), []string{"refs/heads/main", "refs/heads/wip", "refs/tags/v1"})
	refs.Head.Detached = true
	eq(t, "detached", graphRevisions(refs, nil, "", false), []string{"refs/heads/main", "refs/heads/wip", "refs/tags/v1", "HEAD"})
	all := map[string]bool{"refs/heads/main": true, "refs/heads/wip": true, "refs/tags/v1": true}
	refs.Head.Detached = false
	eq(t, "nothing left", graphRevisions(refs, all, "", false), []string{"HEAD"})
}
