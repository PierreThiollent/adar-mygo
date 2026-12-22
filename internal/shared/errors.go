package shared

import (
	"errors"
	"regexp"
	"strings"
)

// AdarError is the error the backend returns: its payload is what crosses to the UI.
type AdarError struct {
	AdarErrorPayload
}

// Error returns the message.
func (e *AdarError) Error() string { return e.Message }

// ToErrorPayload returns what an error says to the UI: an *AdarError's payload, else the message with CodeUnknown.
func ToErrorPayload(err error) AdarErrorPayload {
	var e *AdarError
	if errors.As(err, &e) {
		return e.AdarErrorPayload
	}
	if err == nil {
		return AdarErrorPayload{Message: "<nil>", Code: CodeUnknown}
	}
	return AdarErrorPayload{Message: err.Error(), Code: CodeUnknown}
}

// DescribeError returns a short human message for toasts: the message, else the most relevant stderr line.
func DescribeError(err error) string {
	p := ToErrorPayload(err)
	// The backend writes plain-language messages; git's stderr is parsed only without one.
	if m := strings.TrimSpace(p.Message); m != "" {
		return m
	}
	var lines []string
	for _, l := range strings.Split(strings.TrimSpace(p.Stderr), "\n") {
		if l = strings.TrimSpace(l); l != "" && !strings.HasPrefix(l, "hint:") {
			lines = append(lines, l)
		}
	}
	for _, l := range lines {
		if errorPrefixRe.MatchString(l) {
			return errorPrefixRe.ReplaceAllString(l, "")
		}
	}
	if len(lines) > 0 {
		return lines[0]
	}
	return "Something went wrong"
}

var (
	errorPrefixRe = regexp.MustCompile(`(?i)^(fatal|error):\s*`)
)
