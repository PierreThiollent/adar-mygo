package incoming

import (
	"slices"
	"testing"

	"github.com/PierreThiollent/adar-mygo/internal/shared"
)

type branch struct {
	name, upstream string
	behind         int
	head           bool
}

func refs(branches ...branch) shared.RefsResult {
	var r shared.RefsResult
	for _, b := range branches {
		r.Branches = append(r.Branches, shared.Ref{Name: b.name, IsHead: b.head, Upstream: "origin/" + b.name, Behind: &b.behind})
		r.Remotes = append(r.Remotes, shared.Ref{Name: "origin/" + b.name, SHA: b.upstream, Remote: "origin"})
	}
	return r
}

func TestBetween(t *testing.T) {
	main := branch{name: "main", upstream: "up1", head: true}
	for _, c := range []struct {
		name          string
		before, after shared.RefsResult
		want          []Commits
	}{
		{"tells of new commits on the checked-out branch", refs(main), refs(branch{"main", "up2", 3, true}), []Commits{{"main", "origin", 3, true}}},
		{"and on another one", refs(main, branch{name: "release", upstream: "r1"}), refs(main, branch{"release", "r2", 2, false}), []Commits{{"release", "origin", 2, false}}},
		{"says nothing when nothing came", refs(main), refs(main), nil},
		{"nor when the branch was checked out meanwhile", refs(branch{name: "main", upstream: "up1"}), refs(branch{"main", "up2", 3, true}), nil},
		{"nor of a branch that was not there", refs(), refs(branch{"main", "up2", 3, true}), nil},
		{"nor when the remote branch went back", refs(branch{"main", "up2", 3, true}), refs(branch{"main", "up1", 1, true}), nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := Between(c.before, c.after); !slices.Equal(got, c.want) {
				t.Errorf("got %+v, want %+v", got, c.want)
			}
		})
	}
}

func TestText(t *testing.T) {
	for _, c := range []struct {
		list []Commits
		want string
	}{
		{[]Commits{{"main", "origin", 3, true}}, "3 new commits on main from origin."},
		{[]Commits{{"release/1.0", "origin", 2, false}}, "2 new commits on release/1.0 from origin."},
		{[]Commits{{"release/1.0", "origin", 1, false}, {"main", "origin", 1, true}, {"feature/x", "origin", 2, false}}, "1 new commit on main from origin. Also on release/1.0 (1) and feature/x (2)."},
		{[]Commits{{"a", "origin", 1, false}, {"b", "origin", 1, false}, {"c", "origin", 1, false}, {"d", "origin", 1, false}}, "New commits on a (1), b (1), c (1) and 1 more."},
	} {
		if got := Text(c.list); got != c.want {
			t.Errorf("got %q, want %q", got, c.want)
		}
	}
}
