package main

import (
	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func actionGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := runTestGit(dir, args...)
	if err != nil {
		t.Fatal(args, err, out)
	}
	return strings.TrimSpace(out)
}
func actionRepo(t *testing.T) string {
	r := realTempDir(t)
	actionGit(t, r, "init", "-b", "main")
	actionGit(t, r, "config", "user.name", "Test")
	actionGit(t, r, "config", "user.email", "test@example.org")
	actionGit(t, r, "commit", "--allow-empty", "-m", "base")
	return r
}
func actionApp(t *testing.T, r string) *app {
	a, _ := newTestApp(t, nil)
	a.openRepo(r)
	a.loadRefs(r)
	if a.repoTab(r) == nil {
		t.Fatal("repository not open")
	}
	return a
}
func answerAction(t *testing.T, a *app, label, value string) {
	t.Helper()
	q := a.question.Peek()
	if q == nil || q.confirm != label {
		t.Fatalf("expected %s, got %+v", label, q)
	}
	a.question.Set(nil)
	q.onConfirm(value)
}

func TestGitActionFlow(t *testing.T) {
	names := []string{"offers a force push with lease before pushing a diverged branch",
		"does not push when the force push is cancelled",
		"pushes right away when the branch is not behind",
		"asks once when a force push was requested explicitly",
		"offers a force push when the remote rejects a push the refs did not foresee",
		"asks which branch to check out, preselecting the remote default branch, then deletes",
		"does nothing when cancelled or when the checkout fails",
		"refuses when it is the only local branch",
		"still confirms and deletes another branch directly",
		"deletes without a second question when every commit is in another branch",
		"says how many commits would be lost, and deletes only on a yes",
		"deletes a branch whose pull request was merged with this very commit, and says so",
		"still asks when the branch moved on after its pull request, or the pull request is not merged",
		"asks as before when the commits could not be counted",
		"reports any other failure without counting or forcing"}
	for i, name := range names {
		t.Run(name, func(t *testing.T) {
			r := actionRepo(t)
			git := func(args ...string) string { return actionGit(t, r, args...) }
			commit := func(msg string) { git("commit", "--allow-empty", "-m", msg) }
			if i < 5 {
				remote := realTempDir(t)
				actionGit(t, remote, "init", "--bare")
				git("remote", "add", "origin", remote)
				git("checkout", "-b", "next")
				commit("remote")
				commit("remote2")
				git("push", "-u", "origin", "next")
				before := git("rev-parse", "HEAD")
				if i != 2 {
					git("reset", "--hard", "main")
				}
				commit("local")
				a := actionApp(t, r)
				if i == 4 {
					refs := a.refs.Peek()[r]
					for j := range refs.Branches {
						refs.Branches[j].Behind = new(0)
					}
				}
				if i == 3 {
					a.forcePush(r, "next")
				} else {
					a.Push(r, "next")
				}
				tip := func() string { return actionGit(t, remote, "rev-parse", "next") }
				if i != 2 {
					q := a.question.Peek()
					if q == nil || !q.danger || tip() != before {
						t.Fatalf("confirmation %+v", q)
					}
					if i == 4 && q.title != "Push rejected" {
						t.Fatal(q.title)
					}
					if i == 1 {
						if !strings.Contains(q.message, "origin/next has 2 commits") {
							t.Fatal(q.message)
						}
						a.question.Set(nil)
						return
					}
					answerAction(t, a, "Force push", "")
				}
				if tip() != git("rev-parse", "next") || a.question.Peek() != nil {
					t.Fatalf("push failed: %+v", a.question.Peek())
				}
				return
			}
			if i <= 8 {
				git("checkout", "-b", "pre")
				if i == 7 {
					git("branch", "-D", "main")
				}
				if i == 5 {
					git("branch", "develop")
					git("branch", "feature/x")
					git("remote", "add", "origin", realTempDir(t))
					for _, b := range []string{"develop", "pre"} {
						git("update-ref", "refs/remotes/origin/"+b, "HEAD")
						git("branch", "--set-upstream-to=origin/"+b, b)
					}
					git("symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/develop")
				}
				if i == 8 {
					git("checkout", "main")
				}
				a := actionApp(t, r)
				var ref shared.Ref
				for _, b := range a.refs.Peek()[r].Branches {
					if b.Name == "pre" {
						ref = b
					}
				}
				a.DeleteBranch(r, ref)
				q := a.question.Peek()
				if i == 7 {
					if q != nil || !a.hasBranch(r, "pre") {
						t.Fatal(q)
					}
					return
				}
				if i == 8 {
					answerAction(t, a, "Delete", "")
				} else {
					if q == nil || !q.danger {
						t.Fatal(q)
					}
					if i == 6 {
						if q.choices[q.choice] != "main" {
							t.Fatal(q)
						}
						a.question.Set(nil)
						a.DeleteBranch(r, ref)
						git("branch", "-D", "main")
						answerAction(t, a, "Check out and delete", "main")
						if git("branch", "--show-current") != "pre" {
							t.Fatal("lost branch")
						}
						return
					}
					if len(q.choices) != 3 || q.choices[q.choice] != "develop" || !strings.Contains(q.message, "origin/pre") {
						t.Fatal(q)
					}
					answerAction(t, a, "Check out and delete", "main")
				}
				if git("branch", "--show-current") != "main" || git("branch", "--list", "pre") != "" {
					t.Fatal("delete failed")
				}
				return
			}
			git("checkout", "-b", "feat")
			commit("one")
			if i == 12 {
				commit("two")
			}
			sha := git("rev-parse", "HEAD")
			git("checkout", "main")
			if i == 9 {
				git("branch", "other", "feat")
			}
			a := actionApp(t, r)
			ref := shared.Ref{Name: "feat", SHA: sha}
			if i == 11 || i == 12 {
				pr := shared.PullRequest{Provider: "gitlab", HeadRef: "feat", HeadSha: sha, Number: 12, State: "merged"}
				if i == 12 {
					pr.HeadSha = git("rev-parse", "feat^")
				}
				a.pulls.Set(map[string]repoPulls{r: {Data: &shared.RepoPullRequests{Pulls: []shared.PullRequest{pr}}}})
			}
			if i == 13 {
				if err := os.WriteFile(filepath.Join(r, ".git", "refs", "heads", "broken"), []byte(strings.Repeat("a", 40)+"\n"), 0644); err != nil {
					t.Fatal(err)
				}
			}
			if i == 14 {
				git("branch", "-D", "feat")
			}
			a.DeleteBranch(r, ref)
			answerAction(t, a, "Delete", "")
			q := a.question.Peek()
			if i == 10 || i == 12 || i == 13 {
				if q == nil || !q.danger || git("branch", "--list", "feat") == "" {
					t.Fatal(q)
				}
				if i == 12 {
					if !strings.Contains(q.message, "2 commits") {
						t.Fatal(q.message)
					}
					return
				}
				if i == 13 {
					if !strings.HasPrefix(q.message, "Deleting it may lose") {
						t.Fatal("missing fallback")
					}
					return
				}
				if !strings.Contains(q.message, "1 commit that is") {
					t.Fatal(q.message)
				}
				answerAction(t, a, "Force delete", "")
			}
			if a.question.Peek() != nil || git("branch", "--list", "feat") != "" {
				t.Fatal("unexpected question or retained branch", q)
			}
		})
	}
}
