package shared

import (
	"encoding/json"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
)

// object reads optional fields in provider responses. Missing or wrongly typed
// data yields the zero value; each mapper checks its required fields separately.
type object map[string]any

// decode reads a provider response; malformed JSON has no usable fields.
func decode(v json.RawMessage) any {
	var x any
	if json.Unmarshal(v, &x) != nil {
		return nil
	}
	return x
}

// obj accepts both raw JSON and already decoded answers.
func obj(v any) object {
	switch x := v.(type) {
	case object:
		return x
	case map[string]any:
		return x
	case json.RawMessage:
		return obj(decode(x))
	}
	return nil
}

// array accepts both decoded arrays and lists collected across API pages.
func array(v any) []any {
	switch a := v.(type) {
	case []any:
		return a
	case []map[string]any:
		out := make([]any, len(a))
		for i, x := range a {
			out[i] = x
		}
		return out
	case json.RawMessage:
		return array(decode(a))
	}
	return nil
}

// objects ignores non-object entries on a page.
func objects(v any) []object {
	var out []object
	for _, x := range array(v) {
		if o := obj(x); o != nil {
			out = append(out, o)
		}
	}
	return out
}

// str reads strings without coercing numbers or booleans.
func str(v any) string { s, _ := v.(string); return s }

// number reads a numeric API field, not a string containing digits.
func number(v any) int {
	switch n := v.(type) {
	case float64:
		return int(n)
	case int:
		return n
	case int64:
		return int(n)
	}
	return 0
}
func (o object) s(k string) string       { return str(o[k]) }
func (o object) n(k string) int          { return number(o[k]) }
func (o object) b(k string) bool         { return o[k] == true }
func (o object) o(k string) object       { return obj(o[k]) }
func (o object) list(k string) []object  { return objects(o[k]) }
func (o object) nodes(k string) []object { return o.o(k).list("nodes") }
func (o object) has(k string) bool       { _, ok := o[k]; return ok }

// firstObj reads the first entry of an optional connection.
func firstObj(list []object) object {
	if len(list) > 0 {
		return list[0]
	}
	return nil
}

// ptr maps a missing or empty string to an absent value.
func ptr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// webLink accepts only HTTPS links without credentials.
func webLink(s string) *string { u, _ := HTTPSURL(s); return ptr(u) }

// firstLine extracts a commit subject before truncation.
func firstLine(s string) string { line, _, _ := strings.Cut(s, "\n"); return line }

// shortText limits text in UTF-16 units like the original UI, without splitting a rune.
func shortText(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for i, r := range s {
		n -= utf16.RuneLen(r)
		if n < 0 {
			return s[:i]
		}
	}
	return s
}

// uniqueNames drops empty names and keeps the first occurrence of each name.
func uniqueNames(names []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, n := range names {
		if n != "" && !seen[n] {
			out = append(out, n)
			seen[n] = true
		}
	}
	return out
}

// isoMillis converts a millisecond timestamp to the services’ common UTC format.
func isoMillis(n int) string {
	if n == 0 {
		return ""
	}
	return time.UnixMilli(int64(n)).UTC().Format("2006-01-02T15:04:05.000Z")
}

// idText normalises numeric and string IDs used in different APIs.
func idText(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	if n := number(v); n != 0 {
		return strconv.Itoa(n)
	}
	return ""
}

// emptyReview starts with non-nil collections so the JSON contract uses arrays, not null.
func emptyReview(features ReviewFeatures) PullReviewData {
	return PullReviewData{
		Features:  features,
		Viewed:    map[string]FileViewed{},
		Threads:   []ReviewThread{},
		Reviews:   []ReviewSummary{},
		Comments:  []ConversationComment{},
		Timeline:  []TimelineEvent{},
		Reviewers: []PullReviewer{},
	}
}

// emptyActivity starts with no commits or discussion.
func emptyActivity() PullActivity {
	return PullActivity{Commits: []PullActivityCommit{}, Others: []PullActivityOther{}}
}

// emptyPull sets the defaults for an unchecked request.
func emptyPull(provider HostingProvider) PullRequest {
	return PullRequest{
		Provider:           provider,
		Checks:             "none",
		CheckRuns:          []PullCheck{},
		Review:             "none",
		ApprovedBy:         []string{},
		ChangesRequestedBy: []string{},
		ReviewRequests:     []string{},
		Mergeable:          "unknown",
	}
}
