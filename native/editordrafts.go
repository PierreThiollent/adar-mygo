package main

import (
	"slices"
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
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.repos[repo]
}

// loadDrafts refreshes the list and tidies closed empty drafts once.
// A draft that is open keeps the title typed into it, which its file is a moment behind. Two calls at once share
// one reading.
func (s *editorDrafts) loadDrafts(repo string, keep func(string) bool) []shared.DraftInfo {
	s.mu.Lock()
	if p, ok := s.pending[repo]; ok {
		s.mu.Unlock()
		<-p.done
		return p.list
	}
	p := &draftLoad{done: make(chan struct{})}
	s.pending[repo] = p
	first := !s.tidied[repo]
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.pending, repo)
		s.mu.Unlock()
		close(p.done)
	}()
	list, err := s.backend.ListDrafts(repo)
	if err != nil {
		// No drafts to show: the tree goes without that part.
		p.list = s.draftsOf(repo)
		return p.list
	}
	if first {
		s.mu.Lock()
		s.tidied[repo] = true
		s.mu.Unlock()
		kept := list[:0:0]
		for _, d := range list {
			if d.Size == 0 && (keep == nil || !keep(d.Path)) {
				_ = s.backend.DeleteDraft(repo, d.Path)
				continue
			}
			kept = append(kept, d)
		}
		list = kept
	}
	s.mu.Lock()
	known := s.repos[repo]
	for i, d := range list {
		if keep == nil || !keep(d.Path) {
			continue
		}
		for _, k := range known {
			if k.Path == d.Path && k.Title != d.Title {
				list[i].Title = k.Title
			}
		}
	}
	s.repos[repo] = list
	s.mu.Unlock()
	p.list = list
	return list
}

// nameDraft updates the live title of an open draft.
func (s *editorDrafts) nameDraft(repo, path, title string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	list := s.repos[repo]
	for i, d := range list {
		if d.Path == path {
			if d.Title != title {
				next := slices.Clone(list)
				next[i].Title = title
				s.repos[repo] = next
			}
			return
		}
	}
}

// startDraft creates and appends a draft.
func (s *editorDrafts) startDraft(repo string) (shared.DraftInfo, error) {
	d, err := s.backend.CreateDraft(repo)
	if err != nil {
		return shared.DraftInfo{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tidied[repo] = true
	list := slices.DeleteFunc(slices.Clone(s.repos[repo]), func(x shared.DraftInfo) bool { return x.Path == d.Path })
	s.repos[repo] = append(list, d)
	return d, nil
}

// isDraft checks membership in this repository's list.
func (s *editorDrafts) isDraft(repo, path string) bool {
	return slices.ContainsFunc(s.draftsOf(repo), func(d shared.DraftInfo) bool { return d.Path == path })
}

// dropDraft deletes the draft and removes it from the list.
func (s *editorDrafts) dropDraft(repo, path string) error {
	if err := s.backend.DeleteDraft(repo, path); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.repos[repo] = slices.DeleteFunc(slices.Clone(s.repos[repo]), func(d shared.DraftInfo) bool { return d.Path == path })
	return nil
}

// forgetDrafts discards tab state without deleting files.
func (s *editorDrafts) forgetDrafts(repo string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.tidied, repo)
	delete(s.repos, repo)
}
