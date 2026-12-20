package main

import (
	"strings"
	"testing"
)

// TestSplitMessage covers splitMessage.
func TestSplitMessage(t *testing.T) {
	t.Run("splits subject and body separated by a blank line", func(t *testing.T) {
		eq(t, "split", splitMessage("Fix bug\n\nLonger explanation\nsecond line\n"), messageParts{"Fix bug", "Longer explanation\nsecond line"})
	})
	t.Run("handles single-line and empty messages", func(t *testing.T) {
		eq(t, "split", splitMessage("Only subject\n"), messageParts{"Only subject", ""})
		eq(t, "split", splitMessage(""), messageParts{"", ""})
	})
	t.Run("handles a body without a blank separator and CRLF line endings", func(t *testing.T) {
		eq(t, "split", splitMessage("Subject\r\nbody line\r\n"), messageParts{"Subject", "body line"})
	})
	t.Run("skips leading blank lines and keeps body indentation", func(t *testing.T) {
		eq(t, "split", splitMessage("\n\n  Subject  \n\n\n  - item\n"), messageParts{"Subject", "  - item"})
	})
}

// TestJoinMessage covers joinMessage.
func TestJoinMessage(t *testing.T) {
	t.Run("joins with a blank line", func(t *testing.T) {
		eq(t, "message", joinMessage("Subject", "Body"), "Subject\n\nBody")
	})
	t.Run("omits empty parts", func(t *testing.T) {
		eq(t, "message", joinMessage("Subject", "   \n"), "Subject")
		eq(t, "message", joinMessage("  ", "Body only"), "Body only")
		eq(t, "message", joinMessage("", ""), "")
	})
	t.Run("trims the summary, flattens newlines in it and strips trailing whitespace of the body", func(t *testing.T) {
		eq(t, "message", joinMessage("  Sub\nject ", "\n\nline 1\n  line 2  \n\n"), "Sub ject\n\nline 1\n  line 2")
	})
	t.Run("round-trips with splitMessage", func(t *testing.T) {
		const msg = "Add feature\n\nDetails here\n\nMore details"
		parts := splitMessage(msg)
		eq(t, "round trip", joinMessage(parts.summary, parts.description), msg)
	})
}

// TestSummaryLength covers summary length.
func TestSummaryLength(t *testing.T) {
	t.Run("counts code points and flags summaries over the soft limit", func(t *testing.T) {
		eq(t, "code points", summaryLength("héllo 👋"), 7)
		eq(t, "limit", isSummaryTooLong(strings.Repeat("x", summarySoftLimit)), false)
		eq(t, "over", isSummaryTooLong(strings.Repeat("x", summarySoftLimit+1)), true)
	})
}

// TestStashTitle covers stashTitle.
func TestStashTitle(t *testing.T) {
	t.Run("strips the \"On <branch>:\" prefix of named stashes", func(t *testing.T) {
		eq(t, "message", stashTitle("On main: refactor login"), "refactor login")
		eq(t, "message", stashTitle("On feature/x: a: b"), "a: b")
	})
	t.Run("shortens automatic WIP stashes", func(t *testing.T) {
		eq(t, "message", stashTitle("WIP on main: 1a2b3c4 Fix the thing"), "WIP: Fix the thing")
		eq(t, "message", stashTitle("WIP on main: 1a2b3c4"), "WIP: 1a2b3c4")
	})
	t.Run("falls back to the raw message", func(t *testing.T) {
		eq(t, "message", stashTitle("custom message"), "custom message")
		eq(t, "message", stashTitle("  "), "Stash")
	})
}

// TestCleanMessage covers cleanMessage.
func TestCleanMessage(t *testing.T) {
	t.Run("normalises whitespace like git stripspace", func(t *testing.T) {
		eq(t, "strip", cleanMessage("\n\nSubject  \n\n\n\nBody line \t\r\nnext\n\n"), "Subject\n\nBody line\nnext")
		eq(t, "equivalent", cleanMessage("a\n\nb"), cleanMessage("a  \n\n\nb\n"))
		eq(t, "different", cleanMessage("a\nb") != cleanMessage("a\n\nb"), true)
	})
}

// TestComposeEditedMessage covers composeEditedMessage.
func TestComposeEditedMessage(t *testing.T) {
	t.Run("keeps a subject that spans lines when only the body changes", func(t *testing.T) {
		const wrapped = "Fix the frobnicator crash when\nthe widget is null\n\nDetails with a tpyo."
		parts := splitMessage(wrapped)
		eq(t, "wrapped", composeEditedMessage(wrapped, parts.summary, strings.Replace(parts.description, "tpyo", "typo", 1)), "Fix the frobnicator crash when\nthe widget is null\n\nDetails with a typo.")
	})
	t.Run("uses the normal summary/description layout otherwise", func(t *testing.T) {
		const wrapped = "Fix the frobnicator crash when\nthe widget is null\n\nDetails with a tpyo."
		parts := splitMessage(wrapped)
		eq(t, "subject", composeEditedMessage(wrapped, "New subject", parts.description), "New subject\n\nthe widget is null\n\nDetails with a tpyo.")
		eq(t, "body", composeEditedMessage("Subject\n\nBody", "Subject", "Body edited"), "Subject\n\nBody edited")
		eq(t, "added", composeEditedMessage("Subject", "Subject", "New body"), "Subject\n\nNew body")
	})
}
