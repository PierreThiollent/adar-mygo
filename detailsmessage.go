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
