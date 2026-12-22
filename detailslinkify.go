package main

// Commit text split into plain text and web addresses (src/renderer/src/components/details/linkify.ts), so the
// addresses show as links opened in the browser.

import (
	"regexp"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// linkedText is a paragraph whose web addresses open in the browser.
func (a *app) linkedText(text string) ui.Element {
	return ui.RichText(func() {
		for _, part := range linkify(text) {
			if part.kind == linkURLKind {
				ui.Link(part.text, part.href).OnClick(func() { a.OpenURL(part.href) }).Style(s.TextColor(tk.Link))
				continue
			}
			ui.Text(part.text)
		}
	})
}

var (
	linkURL       = regexp.MustCompile(`(?i)\b(?:https?://|www\.)[^\s<>"'\x60]+`)
	linkTrailing  = regexp.MustCompile(`[.,;:!?'"*_~]+$`)
	linkBareWWW   = regexp.MustCompile(`(?i)^www\.?$`)
	linkStartsWWW = regexp.MustCompile(`(?i)^www\.`)
)

// linkKind distinguishes plain text from a web address.
type linkKind string

const (
	linkText    linkKind = "text"
	linkURLKind linkKind = "url"
)

// linkSegment preserves the displayed text separately from its destination.
type linkSegment struct {
	kind       linkKind
	text, href string
}

// trimURL takes trailing punctuation and closing brackets that open nowhere off an address.
func trimURL(raw string) string {
	u := linkTrailing.ReplaceAllString(raw, "")
	pairs := [][2]string{{"(", ")"}, {"[", "]"}, {"{", "}"}}
	for changed := true; changed && u != ""; {
		changed = false
		for _, p := range pairs {
			if strings.HasSuffix(u, p[1]) && strings.Count(u, p[1]) > strings.Count(u, p[0]) {
				u = linkTrailing.ReplaceAllString(u[:len(u)-1], "")
				changed = true
			}
		}
	}
	return u
}

// linkify splits commit text into plain text and web links.
func linkify(text string) []linkSegment {
	var out []linkSegment
	last := 0
	for _, m := range linkURL.FindAllStringIndex(text, -1) {
		start := m[0]
		u := trimURL(text[m[0]:m[1]])
		if u == "" || linkBareWWW.MatchString(u) {
			continue
		}
		if start > last {
			out = appendText(out, text[last:start])
		}
		href := u
		if linkStartsWWW.MatchString(u) {
			href = "https://" + u
		}
		out = append(out, linkSegment{kind: linkURLKind, text: u, href: href})
		last = start + len(u)
	}
	if last < len(text) {
		out = appendText(out, text[last:])
	}
	return out
}

// appendText adds text, joined to the text before it.
func appendText(out []linkSegment, text string) []linkSegment {
	if n := len(out); n > 0 && out[n-1].kind == linkText {
		out[n-1].text += text
		return out
	}
	return append(out, linkSegment{kind: linkText, text: text})
}
