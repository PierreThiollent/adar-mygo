package backend

import (
	"github.com/PierreThiollent/adar-mygo/native/internal/markdown"
	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
	"path/filepath"
	"strings"
)

// PickFile asks for a file to edit.
func (b *Backend) PickFile(opts shared.PickFileOptions) (string, error) {
	if b.opts.Platform == nil {
		return "", nil
	}
	return b.opts.Platform.PickFile(PickFileDialog{DefaultPath: opts.DefaultPath})
}

// PickSaveFile asks where the draft should be saved.
func (b *Backend) PickSaveFile(opts shared.PickFileOptions) (string, error) {
	if b.opts.Platform == nil {
		return "", nil
	}
	if !filepath.IsAbs(opts.DefaultPath) || strings.ContainsRune(opts.DefaultPath, 0) {
		opts.DefaultPath = ""
	}
	return b.opts.Platform.PickSaveFile(opts.DefaultPath)
}

// ReadMarkdownFile reads an updated preview.
func (b *Backend) ReadMarkdownFile(path string, opts shared.ReadMarkdownOptions) (*shared.MarkdownFile, error) {
	return markdown.ReadFile(path, opts.Unless)
}

// MarkdownImage loads a local picture.
func (b *Backend) MarkdownImage(doc, src string) (string, error) {
	data, _ := markdown.ReadImage(doc, src)
	return data, nil
}

// MarkdownLink resolves a local preview link.
func (b *Backend) MarkdownLink(doc, href string) (*shared.MarkdownLink, error) {
	return markdown.ResolveLink(doc, href)
}

// PickMarkdownFile asks for a Markdown document.
func (b *Backend) PickMarkdownFile(opts shared.PickFileOptions) (string, error) {
	if b.opts.Platform == nil {
		return "", nil
	}
	return b.opts.Platform.PickFile(PickFileDialog{DefaultPath: opts.DefaultPath, Filters: []FileFilter{{Name: "Markdown", Extensions: shared.MarkdownExtensions}}})
}

type installedApp interface{ BundleID() string }

// MarkdownDefaultApp reports whether the installed app opens Markdown.
func (b *Backend) MarkdownDefaultApp() (*bool, error) {
	app, ok := b.opts.Platform.(installedApp)
	if !ok || app.BundleID() == "" {
		return nil, nil
	}
	id, e := markdown.Handler()
	if e != nil || id == "" {
		return nil, nil
	}
	v := id == app.BundleID()
	return &v, nil
}

// SetMarkdownDefaultApp registers the installed app for Markdown.
func (b *Backend) SetMarkdownDefaultApp() error {
	app, ok := b.opts.Platform.(installedApp)
	if !ok || app.BundleID() == "" {
		return invalidArgument("Install Adar first")
	}
	return markdown.SetHandler(app.BundleID())
}
