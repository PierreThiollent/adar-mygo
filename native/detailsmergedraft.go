package main

import (
	"strings"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// The merge message (MERGE_MSG) the composer prefills during a merge (src/renderer/src/components/details/
// mergeDraft.ts): once per merge, so that clearing it sticks, and taken away again when the merge ends some other
// way (aborted, committed from a terminal…) instead of leaking into the next commit.

// mergeMessageReader supplies the prepared message without touching the index.
type mergeMessageReader interface {
	MergeMessage(repo string) (string, error)
}

// commitDraft keeps the composer's text and amend choice.
type commitDraft struct {
	messageParts
	amend bool
}

// mergeTab adds the draft and latest refresh error to a repository tab.
type mergeTab struct {
	repoTab
	draft   commitDraft
	readErr error
}

// mergeDrafts tracks prefills independently of the mounted composer.
// MyGo tab signals will trigger tabsChanged and apply read results via c.Post.
type mergeDrafts struct {
	reader   mergeMessageReader
	tabs     map[string]*mergeTab
	prefills map[string]messageParts
}

// prefillMergeMessage loads MERGE_MSG once into an empty draft.
func (s *mergeDrafts) prefillMergeMessage(repo string) {
	empty := func() bool {
		t, ok := s.tabs[repo]
		return ok && strings.TrimSpace(t.draft.summary) == "" && strings.TrimSpace(t.draft.description) == ""
	}
	if _, ok := s.prefills[repo]; ok || !empty() {
		return
	}
	msg, err := s.reader.MergeMessage(repo)
	if err != nil || msg == "" || !empty() {
		return // the user typed something while it was read: theirs wins
	}
	if _, ok := s.prefills[repo]; ok {
		return
	}
	split := splitMessage(msg)
	s.prefills[repo] = split
	s.tabs[repo].draft.messageParts = split
}

// hasMergePrefill reports a pending prefill.
func (s *mergeDrafts) hasMergePrefill(repo string) bool {
	_, ok := s.prefills[repo]
	return ok
}

// dropMergePrefill forgets a merge and clears untouched text.
func (s *mergeDrafts) dropMergePrefill(repo string) {
	p, ok := s.prefills[repo]
	if !ok {
		return
	}
	delete(s.prefills, repo)
	if t, ok := s.tabs[repo]; ok && t.draft.messageParts == p {
		t.draft.messageParts = messageParts{}
	}
}

// tabsChanged observes merge completion and tab closure.
// A tab whose repository cannot be read keeps its prefill: its info is stale, not proof that the merge ended.
func (s *mergeDrafts) tabsChanged() {
	for repo := range s.prefills {
		t, ok := s.tabs[repo]
		switch {
		case !ok:
			delete(s.prefills, repo)
		case t.Info != nil && t.readErr == nil && t.Info.State != shared.RepoOperationStateMerge:
			s.dropMergePrefill(repo)
		}
	}
}
