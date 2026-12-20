package main

import (
	"strings"
	"testing"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// remoteHead builds a symbolic default branch.
func remoteHead(remote, target string) shared.Ref {
	return shared.Ref{Name: remote + "/HEAD", FullName: "refs/remotes/" + remote + "/HEAD", Type: "remote", SHA: strings.Repeat("a", 40), Remote: remote, IsSymbolic: true, Target: target}
}

// checkMain checks a repository whose last branch may have an upstream.
func checkMain(t *testing.T, names []string, upstream string, remotes []shared.Ref, exclude, want string) {
	t.Helper()
	sha := strings.Repeat("a", 40)
	refs := shared.RefsResult{Head: shared.HeadInfo{SHA: &sha, Branch: &names[0]}, Remotes: remotes}
	for _, name := range names {
		refs.Branches = append(refs.Branches, shared.Ref{Name: name, FullName: "refs/heads/" + name, Type: "branch", SHA: sha})
	}
	refs.Branches[len(names)-1].Upstream = upstream
	got := mainBranch(&refs, exclude)
	if got == nil && want != "" || got != nil && (want == "" || got.Name != want) {
		t.Errorf("mainBranch(%v, %q) = %v, want %q", names, exclude, got, want)
	}
}

// TestMainBranch covers mainBranch.
func TestMainBranch(t *testing.T) {
	t.Run("prefers the local branch of the remote default branch, by upstream or by name", func(t *testing.T) {
		checkMain(t, []string{"main", "dev"}, "origin/develop", []shared.Ref{remoteHead("origin", "origin/develop")}, "", "dev")
		checkMain(t, []string{"main", "develop"}, "", []shared.Ref{remoteHead("origin", "origin/develop")}, "", "develop")
		checkMain(t, []string{"main", "trunk"}, "", []shared.Ref{remoteHead("team/a", "team/a/trunk")}, "", "trunk")
	})
	t.Run("prefers origin over other remotes", func(t *testing.T) {
		checkMain(t, []string{"main", "develop"}, "", []shared.Ref{remoteHead("fork", "fork/main"), remoteHead("origin", "origin/develop")}, "", "develop")
	})
	t.Run("falls back to main, master, develop or trunk, then the first branch, never the excluded one", func(t *testing.T) {
		checkMain(t, []string{"feature", "master"}, "", nil, "", "master")
		checkMain(t, []string{"main", "master"}, "", nil, "main", "master")
		checkMain(t, []string{"develop", "pre"}, "", []shared.Ref{remoteHead("origin", "origin/develop")}, "develop", "pre")
		checkMain(t, []string{"pre"}, "", nil, "pre", "")
		checkModel(t, mainBranch(nil, ""), nil)
	})
}
