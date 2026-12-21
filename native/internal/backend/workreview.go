package backend

import (
	"strings"
)

// CountStatus counts the files of git status --porcelain -z (a rename's second path is not a file of its own).
func CountStatus(out string) int {
	n := 0
	skip := false
	for p := range strings.SplitSeq(out, "\x00") {
		if skip {
			skip = false
			continue
		}
		if len(p) < 4 {
			continue
		}
		n++
		skip = p[0] == 'R' || p[0] == 'C'
	}
	return n
}
