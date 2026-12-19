// Package markdown reads the Markdown documents Adar previews, the pictures beside them and where their links lead
// on this machine; and, on macOS, the app Markdown files open with. Nothing a document says is ever run. It mirrors
// src/main/markdown.ts.
package markdown

import "github.com/PierreThiollent/adar-mygo/native/internal/shared"

// ReadFile reads a Markdown file by its full path, by the type of the real file behind any link; nil when its
// version is still unless (unchanged). Anything but a Markdown file is CodeInvalidArgument.
func ReadFile(path, unless string) (*shared.MarkdownFile, error) {
	// not ported
	return nil, nil
}

// Reference is a file a document refers to, and the part after # of the reference.
type Reference struct {
	Path   string
	Anchor string
}

// ResolveReference finds what ref refers to from the document doc: beside it, from its repository's root for
// /paths (as GitHub reads them), from the home for ~/, or a file: URL; ok is false for the web, other schemes and
// what is no reference.
func ResolveReference(doc, ref string) (Reference, bool) {
	// not ported
	return Reference{}, false
}

// ReadImage reads a picture a document shows, as a data: URL; ok is false for anything but a picture.
func ReadImage(doc, src string) (string, bool) {
	// not ported
	return "", false
}

// ResolveLink says where a link of a document leads, when it is a file on this machine that is there.
func ResolveLink(doc, href string) (*shared.MarkdownLink, error) {
	// not ported
	return nil, nil
}

// Handler is the bundle id of the app Markdown files open with on macOS ("" when none).
func Handler() (string, error) {
	// not ported
	return "", nil
}

// SetHandler makes the app with this bundle id the one Markdown files open with; anything that is no bundle id is
// CodeInvalidArgument.
func SetHandler(bundleID string) error {
	// not ported
	return nil
}
