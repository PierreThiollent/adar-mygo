package main

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

const summarySoftLimit = 72

// messageParts separates the composer summary and description.
type messageParts struct{ summary, description string }

// splitMessage splits commit text into composer fields.
func splitMessage(message string) messageParts {
	normalized := strings.TrimRightFunc(newlines.Replace(message), unicode.IsSpace)
	// The summary is the first line with something on it.
	rest := leadingBlankLines.ReplaceAllString(normalized, "")
	summary, description, found := strings.Cut(rest, "\n")
	if !found {
		return messageParts{summary: strings.TrimSpace(rest)}
	}
	description = strings.TrimRightFunc(leadingBlankLines.ReplaceAllString(description, ""), unicode.IsSpace)
	return messageParts{summary: strings.TrimSpace(summary), description: description}
}

var (
	// newlines turns Windows and old Mac line endings into "\n".
	newlines          = strings.NewReplacer("\r\n", "\n", "\r", "\n")
	leadingBlankLines = regexp.MustCompile(`^(?:[ \t]*\n)+`)
	lineBreaks        = regexp.MustCompile(`[\r\n]+`)
	trailingBlanks    = regexp.MustCompile(`(?m)[ \t]+$`)
	blankRuns         = regexp.MustCompile(`\n{3,}`)
	wrappedSubject    = regexp.MustCompile(`^[^\n]*\n[ \t]*\S`)
	wipStash          = regexp.MustCompile(`(?is)^WIP on [^:]+:\s*(?:[0-9a-f]{4,40}\s+)?(.*)$`)
	namedStash        = regexp.MustCompile(`(?is)^On [^:]+:\s*(.*)$`)
)

// joinMessage combines nonempty fields with a blank line.
func joinMessage(summary, description string) string {
	s := strings.TrimSpace(lineBreaks.ReplaceAllString(summary, " "))
	d := strings.TrimRightFunc(leadingBlankLines.ReplaceAllString(newlines.Replace(description), ""), unicode.IsSpace)
	switch {
	case d == "":
		return s
	case s == "":
		return d
	}
	return s + "\n\n" + d
}

// summaryLength counts Unicode code points.
func summaryLength(summary string) int { return utf8.RuneCountInString(summary) }

// isSummaryTooLong checks the soft length limit.
func isSummaryTooLong(summary string) bool { return summaryLength(summary) > summarySoftLimit }

// stashTitle shortens the Git stash subject for display.
func stashTitle(message string) string {
	raw := strings.TrimSpace(message)
	if m := wipStash.FindStringSubmatch(raw); m != nil {
		if t := strings.TrimSpace(m[1]); t != "" {
			return "WIP: " + t
		}
		return "WIP"
	}
	if m := namedStash.FindStringSubmatch(raw); m != nil && strings.TrimSpace(m[1]) != "" {
		return strings.TrimSpace(m[1])
	}
	if raw == "" {
		return "Stash"
	}
	return raw
}

// cleanMessage normalises whitespace as git stripspace does.
func cleanMessage(message string) string {
	out := trailingBlanks.ReplaceAllString(newlines.Replace(message), "")
	out = blankRuns.ReplaceAllString(out, "\n\n")
	return strings.Trim(out, "\n")
}

// composeEditedMessage preserves an unchanged wrapped subject.
func composeEditedMessage(original, summary, description string) string {
	first := leadingBlankLines.ReplaceAllString(newlines.Replace(original), "")
	body := strings.TrimRightFunc(newlines.Replace(description), unicode.IsSpace)
	// git's subject is the whole first paragraph: keep a wrapped one as it was when the summary is unchanged.
	if wrappedSubject.MatchString(first) && body != "" && strings.TrimSpace(summary) == splitMessage(original).summary {
		return strings.TrimSpace(summary) + "\n" + body
	}
	return joinMessage(summary, description)
}
