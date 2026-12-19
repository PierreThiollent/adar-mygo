package shared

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
	// not ported
	return AdarErrorPayload{}
}

// DescribeError returns a short human message for toasts: the message, else the most relevant stderr line.
func DescribeError(err error) string {
	// not ported
	return ""
}

// ErrorDetail returns the raw git output worth showing under a friendly message: stderr minus hints, blank lines
// and lines that merely repeat the message; "" when nothing new remains.
func ErrorDetail(err error, message string) string {
	// not ported
	return ""
}
