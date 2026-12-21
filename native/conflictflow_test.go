package main

import (
	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func conflictFixture(t *testing.T, n int, cherry bool) (*app, string) {
	r := actionRepo(t)
	git := func(args ...string) { actionGit(t, r, args...) }
	change := func(text string) {
		for _, file := range []string{"a.txt", "b.txt", "c.txt"}[:n] {
			if err := os.WriteFile(filepath.Join(r, file), []byte(text+"\n"), 0644); err != nil {
				t.Fatal(err)
			}
		}
		git("add", ".")
		git("commit", "-m", text)
	}
	change("base")
	git("checkout", "-b", "feature")
	change("feature")
	git("checkout", "main")
	change("main")
	op := "merge"
	if cherry {
		op = "cherry-pick"
	}
	if _, err := runTestGit(r, op, "feature"); err == nil {
		t.Fatal("expected conflicts")
	}
	a := actionApp(t, r)
	a.OpenConflict(r, "a.txt")
	if len(a.conflictedPaths(r)) != n {
		t.Fatal(a.conflictedPaths(r))
	}
	return a, r
}
func TestConflictResolveFlow(t *testing.T) {
	names := []string{"opens the next file in the original order and reports how many are left",
		"stays quiet when the caller already toasted, and never steers a user who navigated away",
		"goes back to the graph when everything is resolved and offers \"Continue <operation>\"",
		"has no Continue action for operations without a continue step",
		"is withdrawn once the merge was committed elsewhere (e.g. from the composer)",
		"re-checks the state when clicked: nothing in progress → an info toast, no continue",
		"continues with the drafted merge message while the merge is still in progress",
		"is withdrawn when a continue starts from the banner/composer, the tab closes, or conflicts come back",
		"survives unrelated store updates and a fresh status without conflicts",
		"replaces an older offer for the same repository, and stops watching once the toast expired",
		"commits a merge with the drafted message and clears the draft once the merge is done",
		"keeps the draft when the merge did not complete, and sends no message for other operations",
		"writes the resolution, refreshes and advances; busy is cleared afterwards",
		"reports a failed write and does not advance",
		"uses the shared markResolved action (which toasts) and advances quietly",
		"recognises only the CONFLICT refusal of a content resolution that carried `expected`",
		"asks before overwriting; \"Overwrite\" saves again without the check",
		"\"Reload from disk\" reloads instead of writing; cancelling writes nothing either",
		"other failures are reported as before, without asking"}
	for i, name := range names {
		t.Run(name, func(t *testing.T) {
			n := 1
			if i < 2 {
				n = 3
			}
			if i >= 12 {
				n = 2
			}
			a, r := conflictFixture(t, n, i == 2)
			git := func(args ...string) string { return actionGit(t, r, args...) }
			open := func() string { return a.conflictOpen.Peek()[r] }
			ours := shared.ConflictResolution{Kind: shared.ResolveOurs}
			save := func(file string) { a.resolveConflict(r, file, ours, nil) }
			defer func() {
				if len(a.busy.Peek().keys) != 0 {
					t.Error("still busy")
				}
			}()
			draft := func(summary, body string) {
				a.drafts.Set(map[string]commitDraft{r: {messageParts: messageParts{summary: summary, description: body}}})
			}
			switch i {
			case 0:
				a.OpenConflict(r, "b.txt")
				save("b.txt")
				if open() != "c.txt" || len(a.conflictedPaths(r)) != 2 {
					t.Fatal(open())
				}
			case 1:
				a.closeConflict(r)
				a.markResolvedAndAdvance(r, "a.txt")
				if open() != "" || len(a.conflictedPaths(r)) != 2 {
					t.Fatal(open())
				}
			case 11:
				draft("Keep me", "")
				a.ContinueOperation(r)
				if a.drafts.Peek()[r].summary != "Keep me" {
					t.Fatal("lost draft")
				}
			case 12, 14:
				if i == 12 {
					save("a.txt")
				} else {
					a.markResolvedAndAdvance(r, "a.txt")
				}
				if open() != "b.txt" || len(a.conflictedPaths(r)) != 1 {
					t.Fatal(open())
				}
			case 13, 18:
				bad := shared.ConflictResolution{Kind: shared.ResolveTheirs}
				if i == 18 {
					bad = shared.ConflictResolution{Kind: shared.ResolveContent, Content: "text", Expected: new("old")}
				}
				a.resolveConflict(r, "../invalid", bad, nil)
				if open() != "a.txt" || a.question.Peek() != nil || len(a.conflictedPaths(r)) != 2 {
					t.Fatal("advanced")
				}
			case 15, 16, 17:
				res := shared.ConflictResolution{Kind: shared.ResolveContent, Content: "resolved\n", Expected: new("old")}
				if i == 15 {
					err := a.b.ResolveConflict(r, "a.txt", res)
					if !isChangedOnDisk(err, res) || isChangedOnDisk(err, ours) || isChangedOnDisk(err, shared.ConflictResolution{Kind: shared.ResolveContent}) || isChangedOnDisk(os.ErrPermission, res) {
						t.Fatal(err)
					}
					return
				}
				calls := 0
				attempt := func() { a.resolveConflict(r, "a.txt", res, func() { calls++ }) }
				attempt()
				q := a.question.Peek()
				if q == nil || q.title != "a.txt changed on disk" || len(q.choices) != 2 {
					t.Fatal(q)
				}
				if i == 16 {
					answerAction(t, a, "Continue", "Overwrite")
					if git("show", ":a.txt") != "resolved" || open() != "b.txt" || calls != 0 {
						t.Fatal(open())
					}
				} else {
					answerAction(t, a, "Continue", "Reload from disk")
					attempt()
					a.question.Set(nil)
					if calls != 1 || open() != "a.txt" || len(a.conflictedPaths(r)) != 2 {
						t.Fatal(calls)
					}
				}
			default:
				if i == 2 {
					a.resolveConflict(r, "a.txt", shared.ConflictResolution{Kind: shared.ResolveTheirs}, nil)
				} else {
					save("a.txt")
				}
				o := a.continueOffers[r]
				if open() != "" || o == nil || o.toast.Timeout != 10*time.Second {
					t.Fatal(open(), o)
				}
				switch i {
				case 2:
					if o.toast.Action != "Continue cherry-pick" {
						t.Fatal(o.toast.Action)
					}
					draft("unused", "")
					o.toast.OnAction()
					if git("log", "-1", "--format=%s") != "feature" {
						t.Fatal("wrong message")
					}
				case 3:
					git("merge", "--abort")
					a.refresh(r)
					a.offerContinue(r)
				case 4, 5:
					git("commit", "-m", "external")
					a.refresh(r)
					if i == 5 {
						o.toast.OnAction()
						if git("log", "-1", "--format=%s") != "external" {
							t.Fatal("continued")
						}
					}
				case 6, 10:
					draft("Merge feature", "Body text")
					if o.toast.Action != "Continue merge" {
						t.Fatal(o.toast.Action)
					}
					if i == 6 {
						o.toast.OnAction()
					} else {
						a.ContinueOperation(r)
					}
					if git("log", "-1", "--format=%B") != "Merge feature\n\nBody text" || a.drafts.Peek()[r].summary != "" {
						t.Fatal("merge draft")
					}
				case 7:
					git("checkout", "-m", "--", "a.txt")
					a.loadStatus(r)
					if a.continueOffers[r] != nil {
						t.Fatal("new conflicts")
					}
					save("a.txt")
					a.closeTab(r)
				case 8:
					a.refresh(r)
					if a.continueOffers[r] != o {
						t.Fatal("offer lost")
					}
					return
				case 9:
					a.offerContinue(r)
					second := a.continueOffers[r]
					a.expireContinue(r, o)
					if second == o || second == nil || a.continueOffers[r] != second {
						t.Fatal("replacement")
					}
					a.expireContinue(r, second)
				}
				if a.continueOffers[r] != nil {
					t.Fatal("stale offer")
				}
			}
		})
	}
}
