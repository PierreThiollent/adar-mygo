package main

import (
	"fmt"
	"os/exec"
	"strings"
	"testing"

	"github.com/PierreThiollent/adar-mygo/internal/shared"
	"github.com/egoist/mygo/ui"
)

// A branch chosen in the left panel shows its commit in the graph, however far down, page after page.
func TestBranchChosenShowsItsCommit(t *testing.T) {
	for _, c := range []struct {
		name     string
		pageSize int
	}{{"in the page read", 2000}, {"pages further", 100}} {
		t.Run(c.name, func(t *testing.T) {
			a, tt, repo, _, _ := newNoticeApp(t)
			var stream strings.Builder
			for i := range 600 {
				fmt.Fprintf(&stream, "commit refs/heads/main\ncommitter A <a@x> %d +0000\ndata <<E\ncommit %d\nE\n", 1700000000+i*60, i)
				if i == 0 {
					stream.WriteString("from refs/heads/main^0\n")
				}
				if i == 80 {
					stream.WriteString("\nreset refs/heads/old\nfrom refs/heads/main\n")
				}
				stream.WriteString("\n")
			}
			cmd := exec.Command("git", "fast-import", "--quiet")
			cmd.Dir, cmd.Stdin = repo, strings.NewReader(stream.String())
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("%v: %s", err, out)
			}
			a.logs.Set(map[string][]shared.Commit{})
			a.update(map[string]any{"graphPageSize": c.pageSize})
			a.refresh(repo)
			tt.Frame()
			eq(t, "page", len(a.logs.Peek()[repo]) <= c.pageSize, true)

			choose := func() {
				t.Helper()
				if err := tt.Click("old"); err != nil {
					t.Fatal(err)
				}
				for range 12 {
					tt.Frame()
				}
			}
			// The commit's neighbour in the graph: its own message also shows in the details.
			shown := func() bool { return tt.HasExactText("commit 79") }
			if shown() {
				t.Fatal("the commit shows before its branch is chosen")
			}
			choose()
			if !shown() {
				t.Fatal("choosing the branch does not scroll to its commit")
			}
			shot(t, tt, "graph-reveal")
			for range 40 {
				tt.Scroll(ui.Point{X: 650, Y: 500}, 0, -900)
				tt.Frame()
			}
			if shown() {
				t.Fatal("the graph did not scroll away")
			}
			choose()
			if !shown() {
				t.Error("choosing the same branch again does not bring its commit back")
			}
		})
	}
}
