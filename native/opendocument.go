package main

import "github.com/PierreThiollent/adar-mygo/native/internal/shared"

// openFileDialog asks for any file to open in Adar.
func (a *app) openFileDialog() {
	var path string
	var err error
	a.run(func() { path, err = a.b.PickFile(shared.PickFileOptions{}) }, func() {
		switch {
		case err != nil:
			a.toastError(err)
		case path != "":
			a.openDocument(path)
		}
	})
}

// openMarkdownDialog asks for a Markdown file to read.
func (a *app) openMarkdownDialog() {
	var path string
	var err error
	a.run(func() { path, err = a.b.PickMarkdownFile(shared.PickFileOptions{}) }, func() {
		switch {
		case err != nil:
			a.toastError(err)
		case path != "":
			a.openMarkdown(path, "", false)
		}
	})
}

// openDocument shows a file given to Adar: a Markdown document is read over the window; another file is edited, in
// the Files view of the open repository that holds it, else in the sheet over the window.
func (a *app) openDocument(path string) {
	if shared.IsMarkdownPath(path) {
		a.openMarkdown(path, "", false)
		return
	}
	a.editAnyFile(path)
}
