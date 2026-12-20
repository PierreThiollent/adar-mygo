package main

import "github.com/PierreThiollent/adar-mygo/native/internal/shared"

// blameGroup is a half-open run of lines from one commit.
type blameGroup struct {
	start, end int
	line       shared.BlameLine
}

// parseFollowLog maps commits to paths followed across renames.
func parseFollowLog(stdout string) map[string]shared.FileChange {
	// not ported
	return nil
}

// followLogArgs builds the arguments for file history.
func followLogArgs(path string, maxCount int) []string {
	// not ported
	return nil
}

// groupBlame groups consecutive lines by commit.
func groupBlame(lines []shared.BlameLine) (groups []blameGroup, groupOf []int) {
	// not ported
	return nil, nil
}

// heatScale ranks committed dates for the heat stripe.
func heatScale(lines []shared.BlameLine) func(shared.UnixSeconds) float64 {
	// not ported
	return nil
}

// isUncommittedSHA identifies uncommitted blame lines.
func isUncommittedSHA(sha string) bool {
	// not ported
	return false
}
