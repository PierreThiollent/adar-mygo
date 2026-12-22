package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PierreThiollent/adar-mygo/internal/shared"
	"github.com/egoist/mygo/ui"
)

// newWorkApp is an app on a branch an agent worked on: a commit and a file not committed.
func newWorkApp(t *testing.T) (a *app, tt *ui.Tester, repo string, put func(name, text string)) {
	t.Helper()
	a, tt, repo, _, _ = newNoticeApp(t)
	put = func(name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(repo, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	git := func(args ...string) {
		t.Helper()
		if _, err := runTestGit(repo, append([]string{"-c", "user.name=A", "-c", "user.email=a@x"}, args...)...); err != nil {
			t.Fatal(err)
		}
	}
	git("checkout", "-q", "-b", "feature")
	put("rates.go", "package rates\n\nfunc Round(x float64) int {\n\treturn int(x)\n}\n")
	git("add", ".")
	git("commit", "-q", "-m", "Round the rates")
	put("notes.txt", "to do\n")
	a.refresh(repo)
	frames(tt, 3)
	return a, tt, repo, put
}

func TestReviewAgentsWork(t *testing.T) {
	a, tt, repo, put := newWorkApp(t)
	a.runCommand("review-work")
	frames(tt, 6)
	shot(t, tt, "work-review")

	e := a.reviews.Peek()[reviewKey(repo, ownWork)]
	if e.err != "" || e.work == nil {
		t.Fatalf("review %q", e.err)
	}
	var paths []string
	for _, f := range e.files {
		paths = append(paths, f.Path)
	}
	eq(t, "files", paths, []string{"notes.txt", "rates.go"})
	eq(t, "commits and files not committed", []int{len(e.commits), e.work.Uncommitted}, []int{1, 1})
	for _, text := range []string{"feature", "against main · 1 commit · 1 file not committed", "0 of 2 viewed", "Mark as reviewed"} {
		if !tt.HasText(text) {
			t.Errorf("no %q in %q", text, tt.Texts())
		}
	}

	t.Run("V marks the file viewed, N goes to the next", func(t *testing.T) {
		tt.KeyPress(0, ui.KeyV)
		tt.KeyPress(0, ui.KeyN)
		frames(tt, 3)
		if !tt.HasText("1 of 2 viewed") {
			t.Errorf("texts %q", tt.Texts())
		}
		eq(t, "file", a.reviewFor.Peek()[repo].Path, "rates.go")
	})

	key := workKey(repo, e.work.Branch)
	t.Run("copies the notes for the agent and keeps the version reviewed", func(t *testing.T) {
		a.setDrafts(key, []shared.DraftComment{{Path: "rates.go", Side: shared.DiffSideRight, Line: 4, Body: "Round half up", Quote: []string{"\treturn int(x)"}}})
		frames(tt, 2)
		shot(t, tt, "work-review-note")
		if err := tt.Click("Copy for the agent · 1"); err != nil {
			t.Fatal(err)
		}
		frames(tt, 6)
		if text := tt.Clipboard(); !strings.Contains(text, "your work on feature (compared with main)") || !strings.Contains(text, "Round half up") || !strings.Contains(text, "return int(x)") {
			t.Errorf("copied %q", text)
		}
		if len(a.reviewDrafts.Peek()[key]) != 0 || a.workReviewed.Peek()[key].Head != e.work.Head {
			t.Error("the notes stay, or the version is not kept")
		}
	})

	t.Run("then shows only what the agent changed after it", func(t *testing.T) {
		put("rates.go", "package rates\n\nfunc Round(x float64) int {\n\treturn int(x + 0.5)\n}\n")
		a.openWorkReview(repo, repo)
		frames(tt, 6)
		shot(t, tt, "work-review-since")
		if !tt.HasText("1 file changed since your review") || !tt.HasText("ALREADY REVIEWED · 1") {
			t.Errorf("texts %q", tt.Texts())
		}
	})
}

func TestReviewsAreKept(t *testing.T) {
	path := filepath.Join(t.TempDir(), "palette.json")
	a, _ := newTestApp(t, nil)
	a.store = &fileStorage{path: path}
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()
	note := shared.DraftComment{Path: "a.go", Side: shared.DiffSideRight, Line: 2, Body: "why?"}
	a.setDrafts("gitlab.com/acme/widgets!4", []shared.DraftComment{note})
	a.markViewed("gitlab.com/acme/widgets!4", "a.go", "abc")
	a.setWorkReviewed("work:/w/api#main", shared.WorkReviewMark{Head: "h", Tip: "t", At: "2026-12-22T00:00:00Z"})
	tt.Frame()
	tt.Advance(memoryDelay * 2)

	again, _ := newTestApp(t, nil)
	again.store = &fileStorage{path: path}
	again.recallReviews()
	eq(t, "comments", again.reviewDrafts.Peek(), a.reviewDrafts.Peek())
	eq(t, "viewed", again.viewedMarks.Peek()["gitlab.com/acme/widgets!4"].Files, map[string]string{"a.go": "abc"})
	eq(t, "reviewed", again.workReviewed.Peek(), a.workReviewed.Peek())
}

func TestSuggestionBlock(t *testing.T) {
	lines := []string{"a", "b"}
	eq(t, "GitHub", suggestionBlock(shared.ReviewFeaturesSuggestionsGithub, lines), "```suggestion\na\nb\n```")
	eq(t, "GitLab", suggestionBlock(shared.ReviewFeaturesSuggestionsGitlab, lines), "```suggestion:-1+0\na\nb\n```")
}
