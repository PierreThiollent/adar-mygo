package main

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/PierreThiollent/adar-mygo/native/internal/git"
	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

var (
	followSHAHeader = regexp.MustCompile(`(?i)^[0-9a-f]{7,64}$`)
	followStatus    = regexp.MustCompile(`^[A-Z]\d*\t`)
)

// blameGroup is a half-open run of lines from one commit.
type blameGroup struct {
	start, end int
	line       shared.BlameLine
}

// parseFollowLog maps commits to paths followed across renames.
func parseFollowLog(stdout string) map[string]shared.FileChange {
	out := make(map[string]shared.FileChange)
	for record := range strings.SplitSeq(stdout, "\x01") {
		first, rest, _ := strings.Cut(strings.TrimLeft(record, "\n"), "\n")
		sha := strings.TrimSpace(first)
		if !followSHAHeader.MatchString(sha) {
			continue
		}
		for line := range strings.SplitSeq(rest, "\n") {
			if !followStatus.MatchString(line) {
				continue
			}
			fields := strings.Split(line, "\t")
			change := shared.FileChange{Status: git.StatusFromLetter(fields[0]), Path: fields[1]}
			if len(fields) >= 3 && (change.Status == "renamed" || change.Status == "copied") {
				change.OldPath, change.Path = fields[1], fields[2]
			}
			out[sha] = change
			break
		}
	}
	return out
}

// followLogArgs builds the arguments for file history.
func followLogArgs(path string, maxCount int) []string {
	return []string{
		"log", "--follow", "-M", "--name-status", "--format=%x01%H",
		"--max-count=" + strconv.Itoa(maxCount), "--", path,
	}
}

// groupBlame groups consecutive lines by commit.
func groupBlame(lines []shared.BlameLine) (groups []blameGroup, groupOf []int) {
	groupOf = make([]int, len(lines))
	for i, line := range lines {
		if i == 0 || lines[i-1].SHA != line.SHA {
			groups = append(groups, blameGroup{start: i, line: line})
		}
		groupOf[i] = len(groups) - 1
		groups[groupOf[i]].end = i + 1
	}
	return groups, groupOf
}

// heatScale ranks committed dates for the heat stripe.
func heatScale(lines []shared.BlameLine) func(shared.UnixSeconds) float64 {
	dates := make([]shared.UnixSeconds, 0, len(lines))
	for _, line := range lines {
		if !isUncommittedSHA(line.SHA) {
			dates = append(dates, line.AuthorDate)
		}
	}
	slices.Sort(dates)
	dates = slices.Compact(dates)
	last := len(dates) - 1
	if last < 1 {
		return func(shared.UnixSeconds) float64 { return 1 }
	}
	return func(date shared.UnixSeconds) float64 {
		rank, _ := slices.BinarySearch(dates, date)
		return float64(min(rank, last)) / float64(last)
	}
}

// isUncommittedSHA identifies uncommitted blame lines.
func isUncommittedSHA(sha string) bool {
	return sha != "" && strings.Trim(sha, "0") == ""
}
