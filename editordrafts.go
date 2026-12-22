package main

import (
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/PierreThiollent/adar-mygo/internal/shared"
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

// isOpenDraft tells whether a draft is open to edit.
func (a *app) isOpenDraft(path string) bool {
	d := a.docs[path]
	return d != nil && d.draft
}

// draftMenu is a draft's menu in the tree.
func (a *app) draftMenu(repo, path string) []menuItem {
	return []menuItem{
		{Label: "Save to a File…", Icon: "save", OnClick: func() { a.saveDraftAs(repo, path) }},
		{Label: "Copy Text", Icon: "copy", OnClick: func() { a.copyDraft(path) }},
		sep,
		{Label: "Discard Draft…", Icon: "trash-2", Danger: true, OnClick: func() { a.discardDraft(repo, path) }},
	}
}

func (a *app) newDraft(repo string) {
	if p, ok := strings.CutPrefix(a.filesOpen.Peek()[repo], "draft:"); ok {
		if d := a.docs[p]; d != nil && d.draft {
			if d.phase == docLoading || (d.phase == docReady && textOf(d) == "") {
				return
			}
			a.keepDraft(p, nil)
		}
	}
	var info shared.DraftInfo
	var err error
	a.run(func() { info, err = a.fileDrafts.startDraft(repo) }, func() {
		if err != nil {
			a.toastError(err)
			return
		}
		a.editDraft(repo, info.Path)
	})
}

func (a *app) editDraft(repo, path string) {
	if !a.fileDrafts.isDraft(repo, path) {
		return
	}
	a.editFile(repo, "")
	// Draft files live in user data, outside the working tree.
	d := a.openDoc(path, "")
	d.draft = true
	d.draftRepo = repo
	if d.phase == docReady {
		a.nameDraft(d)
	}
	m := maps.Clone(a.filesOpen.Peek())
	m[repo] = "draft:" + path
	a.filesOpen.Set(m)
}

func (a *app) nameDraft(d *editorDoc) {
	d.draftVersion = d.state.Buffer.Version()
	d.title = shared.DraftTitle(d.state.Buffer.String())
	a.fileDrafts.nameDraft(d.draftRepo, d.key, d.title)
	a.docsChanged()
}

// keepSoon restarts the delay on each edit, not just the first dirty transition.
func (a *app) keepSoon(d *editorDoc) {
	if d.draftVersion == d.state.Buffer.Version() {
		return
	}
	a.nameDraft(d)
	if d.cancelKeep != nil {
		d.cancelKeep()
		d.cancelKeep = nil
	}
	if !d.state.Buffer.Modified() {
		return
	}
	after := a.draftAfter
	if after == nil {
		after = a.window.After
	}
	d.cancelKeep = after(600*time.Millisecond, func() { d.cancelKeep = nil; a.keepDraft(d.key, nil) })
}

func (a *app) keepDraft(path string, done func(bool)) {
	d := a.docs[path]
	if d == nil || !d.draft {
		if done != nil {
			done(true)
		}
		return
	}
	if done != nil {
		d.afterKeep = append(d.afterKeep, done)
	}
	if d.cancelKeep != nil {
		d.cancelKeep()
		d.cancelKeep = nil
	}
	if d.saving {
		return
	}
	if d.phase != docReady || d.disk != diskSame || d.readOnly != "" {
		a.finishKeep(d, false)
		return
	}
	if !d.state.Buffer.Modified() {
		a.finishKeep(d, true)
		return
	}
	a.nameDraft(d)
	a.saveDoc(path)
}

func (a *app) finishKeep(d *editorDoc, ok bool) {
	if ok && d.state.Buffer.Modified() && a.docs[d.key] == d {
		a.keepDraft(d.key, nil)
		return
	}
	callbacks := d.afterKeep
	d.afterKeep = nil
	for _, f := range callbacks {
		f(ok)
	}
}

// keepDrafts writes the open drafts of repo ("" for every one), then calls done with those that could not be.
func (a *app) keepDrafts(repo string, done func([]*editorDoc)) {
	var docs []*editorDoc
	for _, d := range a.docs {
		if d.draft && (repo == "" || repo == d.draftRepo) {
			docs = append(docs, d)
		}
	}
	remaining := len(docs)
	if remaining == 0 {
		done(nil)
		return
	}
	var failed []*editorDoc
	for _, d := range docs {
		a.keepDraft(d.key, func(ok bool) {
			if !ok {
				failed = append(failed, d)
			}
			remaining--
			if remaining == 0 {
				done(failed)
			}
		})
	}
}

func (a *app) draftText(path string, use func(string)) {
	if d := a.docs[path]; d != nil && d.draft && d.phase == docReady {
		use(textOf(d))
		return
	}
	var file *shared.TextFile
	var err error
	a.run(func() { file, err = a.b.ReadTextFile(path, shared.ReadTextFileOptions{}) }, func() {
		if err != nil {
			a.toastError(err)
		} else if file != nil {
			use(file.Text)
		}
	})
}

// copyDraft copies a draft's text.
func (a *app) copyDraft(path string) {
	a.draftText(path, func(text string) { a.CopyText(text, "Draft copied") })
}

func (a *app) removeDraft(repo, path string, done func()) {
	d := a.docs[path]
	if d != nil {
		if d.saving {
			d.afterKeep = append(d.afterKeep, func(ok bool) {
				if ok {
					a.removeDraft(repo, path, done)
				}
			})
			return
		}
		if d.cancelKeep != nil {
			d.cancelKeep()
			d.cancelKeep = nil
		}
		d.state.ReadOnly = true
	}
	var err error
	a.run(func() { err = a.fileDrafts.dropDraft(repo, path) }, func() {
		if err != nil {
			if d != nil {
				d.state.ReadOnly = false
			}
			a.toastError(err)
			return
		}
		a.closeDoc(path)
		if a.filesOpen.Peek()[repo] == "draft:"+path {
			a.editFile(repo, "")
		}
		if a.lastFile[repo] == "draft:"+path {
			delete(a.lastFile, repo)
		}
		a.docsChanged()
		if done != nil {
			done()
		}
	})
}

// discardDraft deletes a draft, once confirmed when it has text.
func (a *app) discardDraft(repo, path string) {
	if !a.fileDrafts.isDraft(repo, path) {
		return
	}
	a.draftText(path, func(text string) {
		drop := func() { a.removeDraft(repo, path, nil) }
		if text == "" {
			drop()
			return
		}
		msg := fmt.Sprintf("“%s” has %s. Adar deletes its text and keeps no copy: this cannot be undone.", cmpOr(shared.DraftTitle(text), "Untitled"), pluralize(strings.Count(text, "\n")+1, "line", "lines"))
		a.confirmAction("Discard this draft?", msg, "Discard", true, drop)
	})
}

func (a *app) saveDraftAs(repo, path string) {
	if !a.fileDrafts.isDraft(repo, path) {
		return
	}
	a.keepDraft(path, func(ok bool) {
		if !ok {
			return
		}
		a.draftText(path, func(text string) {
			def := filepath.Join(repo, shared.DraftFileName(shared.DraftTitle(text)))
			var target string
			var err error
			a.run(func() { target, err = a.b.PickSaveFile(shared.PickFileOptions{DefaultPath: def}) }, func() {
				if err != nil {
					a.toastError(err)
					return
				}
				if target != "" {
					a.writeDraftAs(repo, path, target, text)
				}
			})
		})
	})
}

func (a *app) writeDraftAs(repo, path, target, text string) {
	if filepath.Clean(path) == filepath.Clean(target) {
		return
	}
	save := shared.TextFileSave{Text: text}
	for _, t := range a.tabs.Peek() {
		if rel, err := filepath.Rel(t.Path, target); err == nil && filepath.IsLocal(rel) {
			save.Root = t.Path
			break
		}
	}
	var err error
	a.run(func() {
		var kind shared.PathKind
		kind, err = a.b.PathKind(target)
		if err != nil {
			return
		}
		if kind == shared.PathFolder {
			err = fmt.Errorf("%s is a folder", filepath.Base(target))
			return
		}
		if kind != shared.PathMissing {
			var f *shared.TextFile
			f, err = a.b.ReadTextFile(target, shared.ReadTextFileOptions{Root: save.Root})
			if err != nil || f == nil {
				return
			}
			save.Expected = &f.Version
		}
		_, err = a.b.SaveTextFile(target, save)
	}, func() {
		if err != nil {
			a.toastError(err)
			return
		}
		if save.Root != "" {
			a.loadStatus(save.Root)
		}
		// Never discard changes typed while the dialog or write was pending.
		if d := a.docs[path]; d != nil && (d.phase != docReady || textOf(d) != text) {
			return
		}
		a.removeDraft(repo, path, func() { a.editAnyFile(target) })
	})
}
