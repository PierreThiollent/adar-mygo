package git

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

var blameHeader = regexp.MustCompile(`^([0-9a-f]{40}|[0-9a-f]{64}) (\d+) (\d+)(?: \d+)?$`)

// ParseBlamePorcelain reads git blame --porcelain. Later lines from the same
// commit omit metadata, so start them with the last known values for that SHA.
func ParseBlamePorcelain(out string) []shared.BlameLine {
	result := []shared.BlameLine{}
	commits := make(map[string]shared.BlameLine)
	var line shared.BlameLine
	for raw := range strings.SplitSeq(out, "\n") {
		if line.SHA == "" {
			m := blameHeader.FindStringSubmatch(raw)
			if m == nil {
				continue
			}
			line = commits[m[1]]
			line.SHA = m[1]
			line.OrigLineNo, _ = strconv.Atoi(m[2])
			line.LineNo, _ = strconv.Atoi(m[3])
			continue
		}
		if content, ok := strings.CutPrefix(raw, "\t"); ok {
			commits[line.SHA] = line
			line.Content = strings.TrimSuffix(content, "\r")
			result = append(result, line)
			line = shared.BlameLine{}
			continue
		}
		key, value, _ := strings.Cut(raw, " ")
		switch key {
		case "author":
			line.AuthorName = value
		case "author-mail":
			line.AuthorEmail = strings.TrimSuffix(strings.TrimPrefix(value, "<"), ">")
		case "author-time":
			line.AuthorDate, _ = strconv.ParseInt(value, 10, 64)
		case "summary":
			line.Summary = value
		}
	}
	return result
}
