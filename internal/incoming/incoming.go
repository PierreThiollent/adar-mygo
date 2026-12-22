// Package incoming tells which commits a fetch brought to the local branches.
package incoming

import (
	"fmt"
	"strings"

	"github.com/PierreThiollent/adar-mygo/internal/shared"
)

// Commits is what a fetch brought to a local branch.
type Commits struct {
	Branch, Remote string
	Added          int
	// Head: the branch is the one checked out.
	Head bool
}

// upstream is where a branch's remote branch is.
type upstream struct {
	sha, remote string
	head        bool
	behind      int
}

// upstreams are those of the local branches that have one, by branch, in the order of the refs.
func upstreams(refs shared.RefsResult) (byBranch map[string]upstream, order []string) {
	remotes := map[string]shared.Ref{}
	for _, r := range refs.Remotes {
		remotes[r.Name] = r
	}
	byBranch = map[string]upstream{}
	for _, b := range refs.Branches {
		r, ok := remotes[b.Upstream]
		if !ok || b.UpstreamGone || b.Upstream == "" {
			continue
		}
		u := upstream{sha: r.SHA, remote: r.Remote, head: b.IsHead}
		if u.remote == "" {
			u.remote, _, _ = strings.Cut(b.Upstream, "/")
		}
		if b.Behind != nil {
			u.behind = *b.Behind
		}
		byBranch[b.Name] = u
		order = append(order, b.Name)
	}
	return byBranch, order
}

// Between is what came to each local branch between the refs before a fetch and those after it. A branch checked out
// or left meanwhile says nothing: its counts are not comparable.
func Between(before, after shared.RefsResult) []Commits {
	was, _ := upstreams(before)
	now, order := upstreams(after)
	var out []Commits
	for _, name := range order {
		u, b := now[name], was[name]
		if b.sha == "" || b.sha == u.sha || b.head != u.head || u.behind <= b.behind {
			continue
		}
		out = append(out, Commits{Branch: name, Remote: u.remote, Added: u.behind - b.behind, Head: u.head})
	}
	return out
}

// Text says it in a sentence or two, the checked-out branch first.
func Text(list []Commits) string {
	var head *Commits
	var others []string
	for i, c := range list {
		if c.Head || len(list) == 1 {
			head = &list[i]
			continue
		}
		others = append(others, fmt.Sprintf("%s (%d)", c.Branch, c.Added))
	}
	names := strings.Join(others, ", ")
	switch n := len(others); {
	case n > 3:
		names = fmt.Sprintf("%s and %d more", strings.Join(others[:3], ", "), n-3)
	case n >= 2:
		names = strings.Join(others[:n-1], ", ") + " and " + others[n-1]
	}
	if head == nil {
		return "New commits on " + names + "."
	}
	word := "commits"
	if head.Added == 1 {
		word = "commit"
	}
	text := fmt.Sprintf("%d new %s on %s from %s.", head.Added, word, head.Branch, head.Remote)
	if names != "" {
		text += " Also on " + names + "."
	}
	return text
}
