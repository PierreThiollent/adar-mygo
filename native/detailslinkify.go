package main

// linkKind distinguishes plain text from a web address.
type linkKind string

const (
	linkText linkKind = "text"
	linkURL  linkKind = "url"
)

// linkSegment preserves the displayed text separately from its destination.
type linkSegment struct {
	kind       linkKind
	text, href string
}

// linkify splits commit text into plain text and web links.
func linkify(text string) []linkSegment {
	// not ported
	return nil
}
