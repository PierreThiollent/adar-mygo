package main

import "testing"

// TestLinkify covers linkify.
func TestLinkify(t *testing.T) {
	t.Run("returns plain text untouched", func(t *testing.T) {
		eq(t, "plain", linkify("no links here"), []linkSegment{{kind: "text", text: "no links here"}})
		eq(t, "empty", len(linkify("")), 0)
	})
	t.Run("extracts http(s) URLs", func(t *testing.T) {
		const url = "https://example.com/a?b=1#c"
		eq(t, "url", linkify("See https://example.com/a?b=1#c for details"), []linkSegment{{"text", "See ", ""}, {"url", url, url}, {"text", " for details", ""}})
	})
	t.Run("drops trailing punctuation and unbalanced parentheses", func(t *testing.T) {
		const url = "https://github.com/o/r/issues/1"
		eq(t, "punctuation", linkify("Fixes (https://github.com/o/r/issues/1)."), []linkSegment{{"text", "Fixes (", ""}, {"url", url, url}, {"text", ").", ""}})
	})
	t.Run("keeps balanced parentheses inside URLs", func(t *testing.T) {
		const url = "https://en.wikipedia.org/wiki/Foo_(bar)"
		segments := linkify(url + " ok")
		if len(segments) == 0 {
			t.Fatal("missing URL")
		}
		eq(t, "balanced", segments[0], linkSegment{"url", url, url})
	})
	t.Run("prefixes www. links with https", func(t *testing.T) {
		eq(t, "www", linkify("www.example.org"), []linkSegment{{"url", "www.example.org", "https://www.example.org"}})
	})
	t.Run("handles several URLs across lines", func(t *testing.T) {
		const input = "a http://x.io\nb https://y.io/z,"
		var urls []string
		var joined string
		for _, s := range linkify(input) {
			if s.kind == "url" {
				urls = append(urls, s.text)
			}
			joined += s.text
		}
		eq(t, "urls", urls, []string{"http://x.io", "https://y.io/z"})
		eq(t, "text", joined, input)
	})
}
