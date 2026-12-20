package main

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

const draftRepo = "/work/repo"

// draftDisk is an in-memory draft backend with controllable reads.
type draftDisk struct {
	drafts  []shared.DraftInfo
	deleted []string
	fail    bool
	wait    <-chan struct{}
	reads   atomic.Int32
}

// ListDrafts returns an independent snapshot of the draft metadata.
func (d *draftDisk) ListDrafts(repo string) ([]shared.DraftInfo, error) {
	d.reads.Add(1)
	if d.wait != nil {
		<-d.wait
	}
	if d.fail {
		return nil, errors.New("Keeping drafts is only done in the desktop app")
	}
	return slices.Clone(d.drafts), nil
}

// CreateDraft appends a new empty draft.
func (d *draftDisk) CreateDraft(repo string) (shared.DraftInfo, error) {
	draft := editorDraftInfo(fmt.Sprintf("new%d", len(d.drafts)), "")
	d.drafts = append(d.drafts, draft)
	return draft, nil
}

// DeleteDraft records the deletion and removes the draft.
func (d *draftDisk) DeleteDraft(repo, path string) error {
	d.deleted = append(d.deleted, path)
	d.drafts = slices.DeleteFunc(d.drafts, func(v shared.DraftInfo) bool { return v.Path == path })
	return nil
}

// editorDraftInfo names a file in Adar's draft folder.
func editorDraftInfo(name, title string) shared.DraftInfo {
	return shared.DraftInfo{Path: "/adar/drafts/repo/" + name + ".txt", Title: title, Size: int64(len(title))}
}

// draftFixture creates an isolated draft store.
func draftFixture(drafts ...shared.DraftInfo) (*editorDrafts, *draftDisk) {
	d := &draftDisk{drafts: drafts}
	return &editorDrafts{backend: d, repos: map[string][]shared.DraftInfo{}, pending: map[string]*draftLoad{}, tidied: map[string]bool{}}, d
}

// draftTitles returns titles in tree order.
func draftTitles(drafts []shared.DraftInfo) []string {
	var out []string
	for _, d := range drafts {
		out = append(out, d.Title)
	}
	return out
}

// draftPaths returns draft paths in tree order.
func draftPaths(drafts []shared.DraftInfo) []string {
	var out []string
	for _, d := range drafts {
		out = append(out, d.Path)
	}
	return out
}

// TestTheDraftsOfARepository covers the drafts of a repository.
func TestTheDraftsOfARepository(t *testing.T) {
	t.Run("are listed, and the first time the ones that say nothing are deleted", func(t *testing.T) {
		s, disk := draftFixture(editorDraftInfo("a", "Check the rate rounding"), editorDraftInfo("b", ""), editorDraftInfo("c", "   "))
		eq(t, "titles", draftTitles(s.loadDrafts(draftRepo, nil)), []string{"Check the rate rounding", "   "})
		eq(t, "deleted", disk.deleted, []string{"/adar/drafts/repo/b.txt"})
		eq(t, "listed", len(s.draftsOf(draftRepo)), 2)
		disk.drafts = append(disk.drafts, editorDraftInfo("d", ""))
		eq(t, "later", len(s.loadDrafts(draftRepo, nil)), 3)
		eq(t, "deletions", len(disk.deleted), 1)
	})
	t.Run("keep an empty one that is open, the first time too", func(t *testing.T) {
		s, disk := draftFixture(editorDraftInfo("a", ""), editorDraftInfo("b", ""))
		s.loadDrafts(draftRepo, func(path string) bool { return strings.HasSuffix(path, "/a.txt") })
		eq(t, "kept", draftPaths(s.draftsOf(draftRepo)), []string{"/adar/drafts/repo/a.txt"})
		eq(t, "deleted", disk.deleted, []string{"/adar/drafts/repo/b.txt"})
	})
	t.Run("are asked for once when asked for twice at once", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			s, disk := draftFixture(editorDraftInfo("a", "one"))
			release := make(chan struct{})
			disk.wait = release
			results := make(chan []shared.DraftInfo, 2)
			for range 2 {
				go func() { results <- s.loadDrafts(draftRepo, nil) }()
			}
			synctest.Wait()
			close(release)
			first, second := <-results, <-results
			eq(t, "reads", disk.reads.Load(), int32(1))
			if len(first) != 1 || len(second) != 1 || &first[0] != &second[0] {
				t.Error("expected the same loaded list")
			}
		})
	})
	t.Run("have none where there are none to have (the browser)", func(t *testing.T) {
		s, disk := draftFixture()
		disk.fail = true
		eq(t, "loaded", len(s.loadDrafts(draftRepo, nil)), 0)
		eq(t, "known", len(s.draftsOf(draftRepo)), 0)
	})
	t.Run("name an open draft by what is typed, which its file is a moment behind", func(t *testing.T) {
		s, disk := draftFixture(editorDraftInfo("a", "old name"), editorDraftInfo("b", "another"))
		s.loadDrafts(draftRepo, nil)
		const path = "/adar/drafts/repo/a.txt"
		const title = "new name, typed just now"
		s.nameDraft(draftRepo, path, title)
		if got := s.draftsOf(draftRepo); len(got) == 0 || got[0].Title != title {
			t.Error("draft not renamed")
		}
		keep := func(path string) bool { return strings.HasSuffix(path, "/a.txt") }
		s.loadDrafts(draftRepo, keep)
		eq(t, "open", draftTitles(s.draftsOf(draftRepo)), []string{title, "another"})
		disk.drafts[1].Title = "written by something else"
		s.loadDrafts(draftRepo, keep)
		before := s.draftsOf(draftRepo)
		if len(before) < 2 || before[1].Title != "written by something else" {
			t.Error("closed draft not updated")
		}
		s.nameDraft(draftRepo, "/adar/drafts/repo/zzz.txt", "x")
		s.nameDraft(draftRepo, path, title)
		after := s.draftsOf(draftRepo)
		if len(before) == 0 || len(after) != len(before) || &before[0] != &after[0] {
			t.Error("unchanged list replaced")
		}
	})
	t.Run("gain the one that is started, last, and lose the one that is dropped", func(t *testing.T) {
		s, disk := draftFixture(editorDraftInfo("a", "one"))
		s.loadDrafts(draftRepo, nil)
		started, err := s.startDraft(draftRepo)
		if err != nil {
			t.Fatal(err)
		}
		const path = "/adar/drafts/repo/a.txt"
		eq(t, "created", draftPaths(s.draftsOf(draftRepo)), []string{path, started.Path})
		eq(t, "draft", s.isDraft(draftRepo, started.Path), true)
		eq(t, "real", s.isDraft(draftRepo, "/work/repo/README.md"), false)
		eq(t, "other", s.isDraft("/work/other", started.Path), false)
		if err := s.dropDraft(draftRepo, path); err != nil {
			t.Fatal(err)
		}
		eq(t, "remaining", draftPaths(s.draftsOf(draftRepo)), []string{started.Path})
		eq(t, "deleted", disk.deleted, []string{path})
	})
	t.Run("does not delete a draft started before the list was first read", func(t *testing.T) {
		s, disk := draftFixture()
		started, err := s.startDraft(draftRepo)
		if err != nil {
			t.Fatal(err)
		}
		s.loadDrafts(draftRepo, nil)
		eq(t, "deleted", len(disk.deleted), 0)
		eq(t, "kept", draftPaths(s.draftsOf(draftRepo)), []string{started.Path})
	})
	t.Run("are forgotten with the tab, and stay where they are kept", func(t *testing.T) {
		s, disk := draftFixture(editorDraftInfo("a", "one"))
		s.loadDrafts(draftRepo, nil)
		s.forgetDrafts(draftRepo)
		eq(t, "forgotten", len(s.draftsOf(draftRepo)), 0)
		eq(t, "deleted", len(disk.deleted), 0)
		eq(t, "on disk", len(disk.drafts), 1)
	})
}
