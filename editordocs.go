package main

// The files open to edit (src/renderer/src/components/editor/editorStore.ts): one per repository's Files view, and
// one in the sheet over the window, each with its editor's state (text, undo history, scroll), kept while the file
// is open whether or not it shows. Text that was not saved lives in memory only.

import (
	"errors"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/PierreThiollent/adar-mygo/internal/shared"
	"github.com/egoist/mygo/ui/editor"
)

// docPhase is where opening a file is.
type docPhase uint8

// The phases of a file opened to edit.
const (
	docLoading docPhase = iota
	docReady
	docFailed
)

// docDisk is what happened to a file on disk under its text.
type docDisk string

// What a file on disk did while it was open.
const (
	diskSame    docDisk = ""
	diskChanged docDisk = "changed"
	diskGone    docDisk = "gone"
)

// utf8BOM is the byte order mark a file may start with, which a save keeps.
const utf8BOM = "\xef\xbb\xbf"

// editorDoc is a file open to edit.
type editorDoc struct {
	// key is its full path, as it was asked for: what names it.
	key          string
	draft        bool
	draftRepo    string
	title        string
	draftVersion uint64
	cancelKeep   func()
	afterKeep    []func(bool)
	// repo is the repository whose Files view edits it, "" for a file on its own (the sheet).
	repo  string
	name  string
	phase docPhase
	err   string
	// missing: it could not be opened because there is no such file.
	missing bool
	// real is the file itself, behind any link among its folders; version the version the text started from.
	real, version string
	bom           bool
	// readOnly says why the text can be read here but not changed.
	readOnly string
	disk     docDisk
	saving   bool
	// dirty: the text has changes not saved.
	dirty bool
	// preview shows a Markdown file as it reads, in place of its text.
	preview bool
	// updated is when the text last followed what something else wrote.
	updated time.Time
	state   *editor.State
	// goTo is where to put the caret once the text is read.
	goTo *editor.Pos
}

// docsChanged publishes a change of the open files.
func (a *app) docsChanged() { a.docsRev.Set(a.docsRev.Peek() + 1) }

// openDoc opens a file to edit, in repo's Files view ("" for the sheet); a file open already stays as it is.
func (a *app) openDoc(key, repo string) *editorDoc {
	if d := a.docs[key]; d != nil {
		return d
	}
	st := &editor.State{Buffer: editor.NewBuffer(""), Font: editor.Font{Family: fontMono, Size: 13}, ReadOnly: true}
	d := &editorDoc{key: key, repo: repo, name: filepath.Base(key), state: st}
	a.docs[key] = d
	a.docsChanged()
	a.readDoc(d)
	return d
}

// readDoc reads a file's text into its editor.
func (a *app) readDoc(d *editorDoc) {
	var file *shared.TextFile
	var err error
	a.run(func() { file, err = a.b.ReadTextFile(d.key, shared.ReadTextFileOptions{Root: d.repo}) }, func() {
		switch {
		case err != nil:
			d.phase, d.err = docFailed, shared.DescribeError(err)
			var e *shared.AdarError
			d.missing = errors.As(err, &e) && e.Code == shared.CodeNotFound
		case file != nil:
			a.takeDisk(d, file)
			d.phase, d.err, d.missing = docReady, "", false
			if d.goTo != nil {
				d.state.GoTo(*d.goTo)
				d.goTo = nil
			}
		}
		a.docsChanged()
	})
}

// takeDisk puts what is on disk in a file's editor.
func (a *app) takeDisk(d *editorDoc, file *shared.TextFile) {
	d.real, d.version, d.bom = file.Real, file.Version, file.BOM
	d.state.Buffer.SetLanguage(editor.LanguageForText(d.name, file.Text))
	d.state.Buffer.Reset(file.Text)
	d.state.ReadOnly = d.readOnly != ""
	d.disk, d.dirty = diskSame, false
	if d.draft {
		a.nameDraft(d)
	}
}

// textOf is a file's text as it is written: its own line endings and byte order mark.
func textOf(d *editorDoc) string {
	var b strings.Builder
	if d.bom {
		b.WriteString(utf8BOM)
	}
	// A strings.Builder does not fail.
	_, _ = d.state.Buffer.WriteTo(&b)
	return b.String()
}

// saveDoc writes a file's text, unless something else wrote the file since its text was read.
func (a *app) saveDoc(key string) {
	d := a.docs[key]
	if d == nil || d.phase != docReady || d.saving || d.readOnly != "" || d.disk != diskSame {
		return
	}
	save := shared.TextFileSave{Text: textOf(d), Root: d.repo}
	if d.version != "" {
		v := d.version
		save.Expected = &v
	}
	path := cmpOr(d.real, d.key)
	d.saving = true
	a.docsChanged()
	at := d.state.Buffer.Version()
	var saved shared.SavedFile
	var err error
	a.run(func() { saved, err = a.b.SaveTextFile(path, save) }, func() {
		d.saving = false
		var e *shared.AdarError
		switch {
		case errors.As(err, &e) && e.Code == shared.CodeConflict:
			d.disk = diskChanged
		case err != nil:
			a.toastError(err)
		default:
			d.version = saved.Version
			// What was typed while it saved stays to save.
			if d.state.Buffer.Version() == at {
				d.state.Buffer.MarkSaved()
			}
			d.dirty = d.state.Buffer.Modified()
			if d.repo != "" && !d.draft {
				a.loadStatus(d.repo)
			}
		}
		a.docsChanged()
		if d.draft {
			a.finishKeep(d, err == nil)
		}
	})
}

// checkDisk looks at a file on disk: unchanged text follows what something else wrote; changed text is warned of.
func (a *app) checkDisk(key string) {
	d := a.docs[key]
	if d == nil || d.draft || d.phase != docReady || d.saving || d.disk != diskSame {
		return
	}
	var file *shared.TextFile
	var err error
	version := d.version
	a.run(func() { file, err = a.b.ReadTextFile(d.key, shared.ReadTextFileOptions{Root: d.repo, Unless: version}) }, func() {
		if a.docs[key] != d || d.version != version {
			return
		}
		var e *shared.AdarError
		switch {
		case errors.As(err, &e) && e.Code == shared.CodeNotFound:
			if d.version == "" {
				return
			}
			d.disk = diskGone
		case err != nil || file == nil:
			return
		case d.state.Buffer.Modified():
			d.disk = diskChanged
		default:
			a.takeDisk(d, file)
			d.updated = time.Now()
		}
		a.docsChanged()
	})
}

// reloadDoc gives up a file's text for what is on disk.
func (a *app) reloadDoc(key string) {
	if d := a.docs[key]; d != nil {
		d.disk = diskSame
		a.readDoc(d)
	}
}

// keepMine keeps a file's text over what changed on disk: the next save writes over it, or puts a deleted one back.
func (a *app) keepMine(key string) {
	d := a.docs[key]
	if d == nil {
		return
	}
	if d.disk == diskGone {
		d.disk, d.version, d.dirty = diskSame, "", true
		a.docsChanged()
		return
	}
	var file *shared.TextFile
	var err error
	a.run(func() { file, err = a.b.ReadTextFile(d.key, shared.ReadTextFileOptions{Root: d.repo}) }, func() {
		if err != nil {
			a.toastError(err)
			return
		}
		if file != nil {
			d.version = file.Version
		}
		d.disk = diskSame
		a.docsChanged()
	})
}

// closeDoc forgets a file open to edit, and its text.
func (a *app) closeDoc(key string) {
	if _, ok := a.docs[key]; !ok {
		return
	}
	delete(a.docs, key)
	a.docsChanged()
}

// unsavedDocs are the files of a repository (every one for "") whose text was not saved.
func (a *app) unsavedDocs(repo string) []*editorDoc {
	keys := slices.Sorted(maps.Keys(a.docs))
	var out []*editorDoc
	for _, k := range keys {
		if d := a.docs[k]; !d.draft && d.state.Buffer.Modified() && (repo == "" || d.repo == repo) {
			out = append(out, d)
		}
	}
	return out
}
