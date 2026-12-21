package hosting

// Where a line of a pull request's diff sits on both sides, as the repository's own diff (base..head) says. Adar's
// review view knows the side and the line a comment is on; GitLab places a comment by its old and new line numbers
// (and the old path of a renamed file), Bitbucket Data Center by whether the line was added, removed or kept.

import (
	"context"
	"regexp"
	"strconv"

	gitcmd "github.com/PierreThiollent/adar-mygo/native/internal/git"
	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

var hunkHeader = regexp.MustCompile(`(?m)^@@ -(\d+)(?:,(\d+))? \+(\d+)(?:,(\d+))? @@`)
var commitID = regexp.MustCompile(`^[a-fA-F0-9]{40}$`)

func hunkRange(start, count string) (int, int, bool) {
	s, err := strconv.Atoi(start)
	if err != nil {
		return 0, 0, false
	}
	if count == "" {
		return s, 1, true
	}
	n, err := strconv.Atoi(count)
	return s, n, err == nil
}

// Hunk is a hunk of `git diff -U0`.
type Hunk struct {
	OldStart int `json:"oldStart"`
	OldCount int `json:"oldCount"`
	NewStart int `json:"newStart"`
	NewCount int `json:"newCount"`
}

// HunksOf returns the hunks of `git diff -U0` output.
func HunksOf(diff string) []Hunk {
	out := []Hunk{}
	for _, m := range hunkHeader.FindAllStringSubmatch(diff, -1) {
		a, b, oldOK := hunkRange(m[1], m[2])
		c, d, newOK := hunkRange(m[3], m[4])
		if oldOK && newOK {
			out = append(out, Hunk{a, b, c, d})
		}
	}
	return out
}

// PlacedLine is where a line is on both sides of a diff.
type PlacedLine struct {
	// OldPath and NewPath are the file's path in the base (its old path when it was renamed) and in the head.
	OldPath string `json:"oldPath"`
	NewPath string `json:"newPath"`
	// OldLine is its number in the base, nil for an added line; NewLine in the head, nil for a removed line.
	OldLine *int `json:"oldLine"`
	NewLine *int `json:"newLine"`
	// OldPos and NewPos are the numbers a unified diff shows next to it: for an added line the old line that follows
	// it, for a removed one the new line.
	OldPos int `json:"oldPos"`
	NewPos int `json:"newPos"`
}

// PlaceLine says where line of side is on both sides, given the file's hunks without context (-U0).
func PlaceLine(hunks []Hunk, side shared.DiffSide, line int, oldPath, newPath string) PlacedLine {
	p := PlacedLine{OldPath: oldPath, NewPath: newPath, OldPos: line, NewPos: line}
	shift := 0
	for _, h := range hunks {
		start, count := h.OldStart, h.OldCount
		if side == shared.DiffSideRight {
			start, count = h.NewStart, h.NewCount
		}
		// An empty range starts on the line before the change.
		if line < start || count == 0 && line == start {
			continue
		}
		if line-start < count {
			if side == shared.DiffSideRight {
				p.NewLine = &line
				p.OldPos = h.OldStart + max(1, h.OldCount)
			} else {
				p.OldLine = &line
				p.NewPos = h.NewStart
				if h.NewCount == 0 {
					p.NewPos++
				}
			}
			return p
		}
		shift += h.NewCount - h.OldCount
	}
	if side == shared.DiffSideRight {
		p.OldPos -= shift
	} else {
		p.NewPos += shift
	}
	p.OldLine = new(p.OldPos)
	p.NewLine = new(p.NewPos)
	return p
}

// FileLines places the lines of one file of a diff.
type FileLines struct {
	OldPath, NewPath string
	hunks            []Hunk
}

// At says where line of side is on both sides.
func (f FileLines) At(side shared.DiffSide, line int) PlacedLine {
	return PlaceLine(f.hunks, side, line, f.OldPath, f.NewPath)
}

// ReadFileLines asks the repository how path changed from base to head, following a rename.
func ReadFileLines(repo, base, head, path string) (FileLines, error) {
	if !commitID.MatchString(base) || !commitID.MatchString(head) {
		return FileLines{}, hostingError(shared.CodeInvalidArgument, "Invalid commit")
	}
	opts := gitcmd.RunOptions{Dir: repo, AllowFailure: true, Env: map[string]string{"GIT_LITERAL_PATHSPECS": "1"}}
	diff := func(args ...string) (gitcmd.Result, error) {
		return gitcmd.RunGit(context.Background(), append([]string{"diff", "--no-color", "--no-ext-diff", "-M"}, args...), opts)
	}
	renames, err := diff("--name-status", "-z", "--diff-filter=R", base, head)
	if err != nil {
		return FileLines{}, err
	}
	f := FileLines{OldPath: path, NewPath: path}
	for _, entry := range gitcmd.ParseNameStatusZ(renames.Stdout) {
		if entry.Path == path && entry.OldPath != "" {
			f.OldPath = entry.OldPath
			break
		}
	}
	args := []string{"-U0", base, head, "--", f.OldPath}
	if f.OldPath != path {
		args = append(args, path)
	}
	res, err := diff(args...)
	if err != nil {
		return FileLines{}, err
	}
	if res.Code != 0 {
		return FileLines{}, hostingError(shared.CodeInvalidArgument, "The repository does not have the pull request’s commits. Refresh the review and try again.")
	}
	f.hunks = HunksOf(res.Stdout)
	return f, nil
}
