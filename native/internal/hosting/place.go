package hosting

// Where a line of a pull request's diff sits on both sides, as the repository's own diff (base..head) says. Adar's
// review view knows the side and the line a comment is on; GitLab places a comment by its old and new line numbers
// (and the old path of a renamed file), Bitbucket Data Center by whether the line was added, removed or kept.

import "github.com/PierreThiollent/adar-mygo/native/internal/shared"

// Hunk is a hunk of `git diff -U0`.
type Hunk struct {
	OldStart int `json:"oldStart"`
	OldCount int `json:"oldCount"`
	NewStart int `json:"newStart"`
	NewCount int `json:"newCount"`
}

// HunksOf returns the hunks of `git diff -U0` output.
func HunksOf(diff string) []Hunk {
	// not ported
	return nil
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
	// not ported
	return PlacedLine{}
}

// FileLines places the lines of one file of a diff.
type FileLines struct {
	OldPath, NewPath string
	hunks            []Hunk
}

// At says where line of side is on both sides.
func (f FileLines) At(side shared.DiffSide, line int) PlacedLine {
	// not ported
	return PlacedLine{}
}

// ReadFileLines asks the repository how path changed from base to head, following a rename.
func ReadFileLines(repo, base, head, path string) (FileLines, error) {
	// not ported
	return FileLines{}, nil
}
