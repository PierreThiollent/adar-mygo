package main

import (
	"sync"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// draftBackend is the part of shared.API that manages draft files.
type draftBackend interface {
	ListDrafts(repo string) ([]shared.DraftInfo, error)
	CreateDraft(repo string) (shared.DraftInfo, error)
	DeleteDraft(repo, path string) error
}

// draftLoad shares a list while it is being read.
type draftLoad struct {
	done chan struct{}
	list []shared.DraftInfo
}

// editorDrafts tracks metadata, never file contents. MyGo will publish per-repo
// list changes through signals via c.Post and forget them on tab closure.
type editorDrafts struct {
	backend draftBackend
	mu      sync.Mutex
	repos   map[string][]shared.DraftInfo
	pending map[string]*draftLoad
	tidied  map[string]bool
}

// draftsOf returns the most recent list.
func (s *editorDrafts) draftsOf(repo string) []shared.DraftInfo {
	// not ported
	return nil
}

// loadDrafts refreshes the list and tidies closed empty drafts once.
func (s *editorDrafts) loadDrafts(repo string, keep func(string) bool) []shared.DraftInfo {
	// not ported
	return nil
}

// nameDraft updates the live title of an open draft.
func (s *editorDrafts) nameDraft(repo, path, title string) {
	// not ported

}

// startDraft creates and appends a draft.
func (s *editorDrafts) startDraft(repo string) (shared.DraftInfo, error) {
	// not ported
	return shared.DraftInfo{}, nil
}

// isDraft checks membership in this repository's list.
func (s *editorDrafts) isDraft(repo, path string) bool {
	// not ported
	return false
}

// dropDraft deletes the draft and removes it from the list.
func (s *editorDrafts) dropDraft(repo, path string) error {
	// not ported
	return nil
}

// forgetDrafts discards tab state without deleting files.
func (s *editorDrafts) forgetDrafts(repo string) {
	// not ported

}
