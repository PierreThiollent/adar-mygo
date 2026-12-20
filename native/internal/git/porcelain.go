package git

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// ConflictKindFromXY maps the XY of an unmerged path to its kind of conflict.
func ConflictKindFromXY(xy string) shared.ConflictKind {
	switch xy {
	case "DD":
		return shared.ConflictBothDeleted
	case "AU":
		return shared.ConflictAddedByUs
	case "UD":
		return shared.ConflictDeletedByThem
	case "UA":
		return shared.ConflictAddedByThem
	case "DU":
		return shared.ConflictDeletedByUs
	case "AA":
		return shared.ConflictBothAdded
	default:
		return shared.ConflictBothModified
	}
}

// ParseStatusV2 reads git status --porcelain=v2 --branch -z.
func ParseStatusV2(out string) shared.WorkingStatus {
	st := shared.WorkingStatus{Staged: []shared.FileChange{}, Unstaged: []shared.FileChange{}, Conflicted: []shared.ConflictFile{}}
	for out != "" {
		var entry string
		entry, out, _ = strings.Cut(out, "\x00")
		if len(entry) < 2 {
			continue
		}
		var n int
		switch entry[0] {
		case '#':
			statusHeader(&st, entry[2:])
			continue
		case '?':
			if len(entry) > 2 {
				st.Unstaged = append(st.Unstaged, shared.FileChange{Path: entry[2:], Status: shared.FileStatusUntracked})
			}
			continue
		case '1':
			n = 8
		case '2':
			n = 9
		case 'u':
			n = 10
		default:
			continue
		}
		// Split only the fixed fields: even leading spaces are part of the path.
		fields := strings.SplitN(entry, " ", n+1)
		if len(fields) != n+1 {
			continue
		}
		xy, path := fields[1], fields[n]
		if entry[0] == 'u' {
			st.Conflicted = append(st.Conflicted, shared.ConflictFile{Path: path, Kind: ConflictKindFromXY(xy)})
			continue
		}
		var orig string
		if entry[0] == '2' {
			orig, out, _ = strings.Cut(out, "\x00")
		}
		if path == "" || len(xy) < 2 {
			continue
		}
		if xy[0] != '.' {
			st.Staged = append(st.Staged, statusChange(xy[:1], path, orig))
		}
		if xy[1] != '.' {
			st.Unstaged = append(st.Unstaged, statusChange(xy[1:2], path, orig))
		}
	}
	return st
}

// statusChange attaches a rename source only to the side that renamed or copied the file.
func statusChange(code, path, orig string) shared.FileChange {
	f := shared.FileChange{Path: path, Status: StatusFromLetter(code)}
	if code == "R" || code == "C" {
		f.OldPath = orig
	}
	return f
}

var branchCounts = regexp.MustCompile(`^\+(\d+) -(\d+)$`)

// statusHeader reads the optional branch and tracking headers.
func statusHeader(st *shared.WorkingStatus, body string) {
	key, value, ok := strings.Cut(body, " ")
	if !ok {
		return
	}
	switch key {
	case "branch.head":
		st.Branch = nil
		if value != "(detached)" {
			st.Branch = &value
		}
	case "branch.upstream":
		st.Upstream = nil
		if value != "" {
			st.Upstream = &value
		}
	case "branch.ab":
		if m := branchCounts.FindStringSubmatch(strings.TrimSpace(value)); m != nil {
			st.Ahead, _ = strconv.Atoi(m[1])
			st.Behind, _ = strconv.Atoi(m[2])
		}
	}
}
