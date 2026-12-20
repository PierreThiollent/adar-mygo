package main

import (
	"errors"
	"strings"
	"testing"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

const mergeSubject = "Merge branch 'feature'"

// mergeReaderFake can simulate typing while the backend reads the message.
type mergeReaderFake struct {
	calls int
	read  func() (string, error)
}

// MergeMessage records a read and returns its scripted result.
func (f *mergeReaderFake) MergeMessage(repo string) (string, error) {
	f.calls++
	if repo != "/repo" {
		return "", errors.New("unexpected repository")
	}
	return f.read()
}

// mergeFixture starts an independent merge with no existing draft.
func mergeFixture() (*mergeDrafts, *mergeTab, *mergeReaderFake) {
	reader := &mergeReaderFake{read: func() (string, error) { return mergeSubject + "\n\nResolved README", nil }}
	tab := &mergeTab{repoTab: repoTab{Path: "/repo", Name: "repo", Info: &shared.RepoInfo{Path: "/repo", Name: "repo", GitDir: "/repo/.git", Head: shared.HeadInfo{SHA: strp(strings.Repeat("a", 40)), Branch: strp("main")}, State: "merge"}, Status: &shared.WorkingStatus{Branch: strp("main")}}}
	return &mergeDrafts{reader: reader, tabs: map[string]*mergeTab{"/repo": tab}, prefills: map[string]messageParts{}}, tab, reader
}

// TestPrefillMergeMessage covers prefillMergeMessage.
func TestPrefillMergeMessage(t *testing.T) {
	t.Run("fills an empty draft with MERGE_MSG once per merge (clearing it on purpose sticks)", func(t *testing.T) {
		s, tab, reader := mergeFixture()
		s.prefillMergeMessage("/repo")
		eq(t, "message", tab.draft.messageParts, messageParts{mergeSubject, "Resolved README"})
		eq(t, "prefilled", s.hasMergePrefill("/repo"), true)
		tab.draft.messageParts = messageParts{}
		s.prefillMergeMessage("/repo")
		eq(t, "cleared", tab.draft.messageParts, messageParts{})
		eq(t, "reads", reader.calls, 1)
	})
	t.Run("never overwrites a draft, including one typed while the message loads", func(t *testing.T) {
		s, tab, reader := mergeFixture()
		tab.draft.summary = "Mine"
		s.prefillMergeMessage("/repo")
		eq(t, "reads", reader.calls, 0)
		eq(t, "existing", tab.draft.summary, "Mine")
		tab.draft.summary = ""
		reader.read = func() (string, error) { tab.draft.summary = "Typed meanwhile"; return "Merge x", nil }
		s.prefillMergeMessage("/repo")
		eq(t, "typed", tab.draft.summary, "Typed meanwhile")
		eq(t, "prefilled", s.hasMergePrefill("/repo"), false)
	})
	t.Run("ignores an empty message and read failures", func(t *testing.T) {
		s, tab, reader := mergeFixture()
		reader.read = func() (string, error) { return "", nil }
		s.prefillMergeMessage("/repo")
		reader.read = func() (string, error) { return "", errors.New("gone") }
		s.prefillMergeMessage("/repo")
		eq(t, "draft", tab.draft.messageParts, messageParts{})
		eq(t, "prefilled", s.hasMergePrefill("/repo"), false)
	})
}

// TestWhenTheMergeEnds covers when the merge ends.
func TestWhenTheMergeEnds(t *testing.T) {
	t.Run("clears the untouched message after an abort, even with no composer mounted", func(t *testing.T) {
		s, tab, _ := mergeFixture()
		s.prefillMergeMessage("/repo")
		tab.Info.State = "none"
		s.tabsChanged()
		eq(t, "draft", tab.draft.messageParts, messageParts{})
		eq(t, "prefilled", s.hasMergePrefill("/repo"), false)
	})
	t.Run("keeps a message the user edited", func(t *testing.T) {
		s, tab, _ := mergeFixture()
		s.prefillMergeMessage("/repo")
		tab.draft.description = "My notes"
		tab.Info.State = "none"
		s.tabsChanged()
		eq(t, "edited", tab.draft.messageParts, messageParts{mergeSubject, "My notes"})
	})
	t.Run("keeps it while the repository is unreadable (stale info), and prefills again for the next merge", func(t *testing.T) {
		s, tab, _ := mergeFixture()
		s.prefillMergeMessage("/repo")
		tab.readErr = errors.New("Repository folder not found")
		tab.Info.State = "none"
		s.tabsChanged()
		eq(t, "stale", s.hasMergePrefill("/repo"), true)
		eq(t, "kept", tab.draft.summary, mergeSubject)
		tab.readErr = nil
		s.tabsChanged()
		eq(t, "ended", s.hasMergePrefill("/repo"), false)
		eq(t, "cleared", tab.draft.summary, "")
		tab.Info.State = "merge"
		s.tabsChanged()
		s.prefillMergeMessage("/repo")
		eq(t, "next", tab.draft.summary, mergeSubject)
	})
	t.Run("forgets the repository when its tab closes, and dropMergePrefill is safe to repeat", func(t *testing.T) {
		s, _, _ := mergeFixture()
		s.prefillMergeMessage("/repo")
		clear(s.tabs)
		s.tabsChanged()
		eq(t, "closed", s.hasMergePrefill("/repo"), false)
		s.dropMergePrefill("/repo")
	})
}
