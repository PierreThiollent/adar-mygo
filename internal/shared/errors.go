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

// adarErrorCodes are the known error codes.
var adarErrorCodes = map[AdarErrorCode]bool{
	CodeGitFailed:       true,
	CodeNotARepo:        true,
	CodeAuthFailed:      true,
	CodeNetwork:         true,
	CodeConflict:        true,
	CodeDirtyWorktree:   true,
	CodeNotFound:        true,
	CodeInvalidArgument: true,
	CodeCancelled:       true,
	CodeGitNotInstalled: true,
	CodeUntrustedRepo:   true,
	CodeUnknown:         true,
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
	gitPrefixRe   = regexp.MustCompile(`(?i)^(fatal|error|warning):\s*`)
	endPunctRe    = regexp.MustCompile(`[:.]\s*$`)
)

// ErrorDetail returns the raw git output worth showing under a friendly message: stderr minus hints, blank lines
// and lines that merely repeat the message; "" when nothing new remains.
func ErrorDetail(err error, message string) string {
	p := ToErrorPayload(err)
	raw := strings.TrimSpace(p.Stderr)
	// The dirty-worktree message already names the files; git's text would only say it again.
	if raw == "" || p.Code == CodeDirtyWorktree || p.Code == CodeCancelled {
		return ""
	}
	norm := func(s string) string {
		return strings.ToLower(strings.TrimSpace(endPunctRe.ReplaceAllString(gitPrefixRe.ReplaceAllString(s, ""), "")))
	}
	msg := norm(message)
	var keep []string
	for _, l := range strings.Split(raw, "\n") {
		l = strings.TrimRight(l, " \t\r")
		if strings.TrimSpace(l) == "" || strings.HasPrefix(strings.ToLower(strings.TrimSpace(l)), "hint:") {
			continue
		}
		if n := norm(l); n != "" && n != msg && !(len(n) > 12 && strings.Contains(msg, n)) {
			keep = append(keep, l)
		}
	}
	return strings.Join(keep, "\n")
}
