package main

const summarySoftLimit = 72

// messageParts separates the composer summary and description.
type messageParts struct{ summary, description string }

// splitMessage splits commit text into composer fields.
func splitMessage(message string) messageParts {
	// not ported
	return messageParts{}
}

// joinMessage combines nonempty fields with a blank line.
func joinMessage(summary, description string) string {
	// not ported
	return ""
}

// summaryLength counts Unicode code points.
func summaryLength(summary string) int {
	// not ported
	return 0
}

// isSummaryTooLong checks the soft length limit.
func isSummaryTooLong(summary string) bool {
	// not ported
	return false
}

// stashTitle shortens the Git stash subject for display.
func stashTitle(message string) string {
	// not ported
	return ""
}

// cleanMessage normalises whitespace as git stripspace does.
func cleanMessage(message string) string {
	// not ported
	return ""
}

// composeEditedMessage preserves an unchanged wrapped subject.
func composeEditedMessage(original, summary, description string) string {
	// not ported
	return ""
}
