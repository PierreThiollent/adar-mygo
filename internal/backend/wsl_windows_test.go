package backend

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/PierreThiollent/adar-mygo/internal/shared"
)

// TestRepositoryInWSL goes through what Adar does in a repository inside a real distribution, the one ADAR_WSL_DISTRO
// names (it needs git): the continuous integration has one.
func TestRepositoryInWSL(t *testing.T) {
	distro := os.Getenv("ADAR_WSL_DISTRO")
	if distro == "" {
		t.Skip("set ADAR_WSL_DISTRO to a WSL distribution with git")
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	b, _, _ := newBackend(t)
	home, err := b.WSLHomeFolder()
	must(err)
	if !strings.HasPrefix(home, `\\wsl.localhost\`) {
		t.Errorf("home folder: %q", home)
	}
	base := `\\wsl.localhost\` + distro + `\tmp\adar-` + strconv.FormatInt(time.Now().UnixNano(), 36)
	t.Cleanup(func() { os.RemoveAll(base) })
	repo := base + `\my repo`

	info, err := b.InitRepo(repo, shared.InitRepoOptions{})
	must(err)
	if info.Path != repo || info.GitDir != repo+`\.git` || info.WSL == nil || info.WSL.Distro != distro || info.WSL.GitVersion == "" {
		t.Fatalf("info: %+v (WSL %+v)", info, info.WSL)
	}
	must(b.SetIdentity(repo, "Ane", "ane@example.com", shared.ScopeLocal))
	commit := func(name, text, message string) string {
		t.Helper()
		must(os.WriteFile(filepath.Join(repo, name), []byte(text), 0o644))
		st, err := b.Status(repo)
		must(err)
		if len(st.Unstaged) != 1 || st.Unstaged[0].Path != name {
			t.Fatalf("status: %+v", st)
		}
		must(b.StageAll(repo))
		sha, err := b.Commit(repo, shared.CommitOptions{Message: message})
		must(err)
		return sha
	}
	first := commit("a.txt", "one\n", "First")
	commit("b.txt", "two\n", "Second $HOME \"quoted\" \\ é")
	last := commit("c.txt", "three\n", "Third")

	subjects := func() []string {
		t.Helper()
		page, err := b.Log(repo, shared.LogOptions{})
		must(err)
		var out []string
		for _, c := range page.Commits {
			out = append(out, c.Subject)
		}
		return out
	}
	if got := strings.Join(subjects(), "|"); got != "Third|Second $HOME \"quoted\" \\ é|First" {
		t.Errorf("log: %s", got)
	}
	d, err := b.Diff(repo, shared.DiffTarget{Kind: shared.DiffCommit, Path: "c.txt", SHA: last}, shared.DiffOptions{})
	must(err)
	if d.Additions != 1 {
		t.Errorf("diff: %+v", d)
	}

	// The commit-msg hook's file and the rebase's todo are Windows files the distribution reads.
	if res, err := b.RewordCommit(repo, last, "Third again"); err != nil || !res.OK {
		t.Fatalf("reword: %+v, %v", res, err)
	}
	commits, err := b.RebaseCommits(repo, first)
	must(err)
	todo := []shared.RebaseTodoItem{
		{Action: shared.RebasePick, SHA: commits[1].SHA},
		{Action: shared.RebaseReword, SHA: commits[0].SHA, Message: "Second again"},
	}
	if res, err := b.InteractiveRebase(repo, first, todo, shared.InteractiveRebaseOptions{}); err != nil || !res.OK {
		t.Fatalf("rebase: %+v, %v", res, err)
	}
	if got := strings.Join(subjects(), "|"); got != "Second again|Third again|First" {
		t.Errorf("after the rebase: %s", got)
	}

	linked, err := b.AddWorktree(repo, shared.AddWorktreeOptions{Path: base + `\linked`, Branch: "side", From: first})
	must(err)
	side, err := b.OpenRepo(linked)
	must(err)
	if side.Path != linked || side.MainWorktree == nil || *side.MainWorktree != repo {
		t.Errorf("worktree: %+v", side)
	}
	must(os.WriteFile(filepath.Join(linked, "draft.txt"), []byte("draft\n"), 0o644))
	// The snapshot's index is a Windows file too.
	work, err := b.PrepareWorkReview(linked, shared.WorkReviewOptions{})
	must(err)
	if work.Uncommitted != 1 || work.Head == work.Tip {
		t.Errorf("work: %+v", work)
	}
	must(b.RemoveWorktree(repo, linked, shared.ForceOptions{Force: true}))

	// The remote's address is the distribution's own.
	source := "/tmp/" + filepath.Base(base) + "/my repo"
	clone, err := b.CloneRepo(source, base, shared.CloneOptions{DirName: "clone"})
	must(err)
	if clone.Path != base+`\clone` || clone.WSL == nil {
		t.Errorf("clone: %+v", clone)
	}
	must(b.Fetch(clone.Path, shared.FetchOptions{All: true}))
}
