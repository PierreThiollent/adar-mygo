package git

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// diffBuilder tracks the current file, including header paths overridden by later metadata.
type diffBuilder struct {
	file                                   shared.FileDiff
	oldPath, newPath                       string
	minus, plus                            *string
	renameFrom, renameTo, copyFrom, copyTo *string
	added, deleted, combined, inHunks      bool
}

// ParseUnifiedDiff reads git diff output, retaining line endings for partial staging.
func ParseUnifiedDiff(text string, opts ParseDiffOptions) []shared.FileDiff {
	var files []shared.FileDiff
	var b *diffBuilder
	for text != "" {
		var line string
		line, text, _ = strings.Cut(text, "\n")
		if strings.HasPrefix(line, "diff --git ") || strings.HasPrefix(line, "diff --cc ") || strings.HasPrefix(line, "diff --combined ") {
			if b != nil {
				files = append(files, b.finish())
			}
			b = &diffBuilder{file: shared.FileDiff{Hunks: []shared.DiffHunk{}}}
			if rest, ok := strings.CutPrefix(line, "diff --git "); ok {
				b.oldPath, b.newPath = ParseGitHeaderPaths(rest)
			} else {
				_, path, _ := strings.Cut(line[5:], " ")
				b.combined = true
				b.oldPath = UnquoteGitPath(path)
				b.newPath = b.oldPath
			}
			continue
		}
		if b == nil {
			continue
		}
		if strings.HasPrefix(line, "@@") {
			b.inHunks = true
			text = b.readHunk(line, text, opts.CountOnly)
		} else if !b.inHunks {
			b.extendedHeader(line)
		}
	}
	if b != nil {
		files = append(files, b.finish())
	}
	return CoalesceTypeChanges(files)
}

// patchPath strips Git's trailing tab and side prefix, reserving the empty path for /dev/null.
func patchPath(raw, prefix string) string {
	raw = strings.TrimSuffix(raw, "\t")
	if raw == "/dev/null" {
		return ""
	}
	return strings.TrimPrefix(UnquoteGitPath(raw), prefix)
}

// extendedHeader records metadata preceding the first hunk.
func (b *diffBuilder) extendedHeader(line string) {
	switch {
	case strings.HasPrefix(line, "--- "):
		b.minus = new(patchPath(line[4:], "a/"))
	case strings.HasPrefix(line, "+++ "):
		b.plus = new(patchPath(line[4:], "b/"))
	case strings.HasPrefix(line, "new file mode "):
		b.added = true
		b.file.NewMode = strings.TrimSpace(strings.TrimPrefix(line, "new file mode "))
	case strings.HasPrefix(line, "deleted file mode "):
		b.deleted = true
		b.file.OldMode = strings.TrimSpace(strings.TrimPrefix(line, "deleted file mode "))
	case strings.HasPrefix(line, "old mode "):
		b.file.OldMode = strings.TrimSpace(strings.TrimPrefix(line, "old mode "))
	case strings.HasPrefix(line, "new mode "):
		b.file.NewMode = strings.TrimSpace(strings.TrimPrefix(line, "new mode "))
	case strings.HasPrefix(line, "rename from "):
		b.renameFrom = new(UnquoteGitPath(strings.TrimPrefix(line, "rename from ")))
	case strings.HasPrefix(line, "rename to "):
		b.renameTo = new(UnquoteGitPath(strings.TrimPrefix(line, "rename to ")))
	case strings.HasPrefix(line, "copy from "):
		b.copyFrom = new(UnquoteGitPath(strings.TrimPrefix(line, "copy from ")))
	case strings.HasPrefix(line, "copy to "):
		b.copyTo = new(UnquoteGitPath(strings.TrimPrefix(line, "copy to ")))
	case strings.HasPrefix(line, "Binary files "), strings.HasPrefix(line, "GIT binary patch"):
		b.file.Binary = true
	}
}

// diffPath prefers explicit rename or copy metadata over the patch and file headers.
func diffPath(rename, copyPath, patch *string, header string) string {
	switch {
	case rename != nil:
		return *rename
	case copyPath != nil:
		return *copyPath
	case patch != nil && *patch != "":
		return *patch
	default:
		return header
	}
}

// finish resolves file identity and status after all headers have been read.
func (b *diffBuilder) finish() shared.FileDiff {
	d := b.file
	old := diffPath(b.renameFrom, b.copyFrom, b.minus, b.oldPath)
	d.Path = diffPath(b.renameTo, b.copyTo, b.plus, b.newPath)
	if b.minus != nil && b.plus != nil {
		b.added = b.added || *b.minus == ""
		b.deleted = b.deleted || *b.plus == ""
	}
	if b.deleted || d.Path == "" {
		d.Path = old
	}
	switch {
	case b.combined:
		d.Status = shared.FileStatusConflicted
	case b.renameFrom != nil || b.renameTo != nil:
		d.Status = shared.FileStatusRenamed
	case b.copyFrom != nil || b.copyTo != nil:
		d.Status = shared.FileStatusCopied
	case b.added:
		d.Status = shared.FileStatusAdded
	case b.deleted:
		d.Status = shared.FileStatusDeleted
	default:
		d.Status = shared.FileStatusModified
	}
	if (d.Status == shared.FileStatusRenamed || d.Status == shared.FileStatusCopied) && old != d.Path {
		d.OldPath = old
	}
	d.IsImage = IsImagePath(d.Path)
	return d
}

var unifiedHeader = regexp.MustCompile(`^@@ (-\d+(?:,\d+)?) (\+\d+(?:,\d+)?) @@`)
var hunkRange = regexp.MustCompile(`^[-+](\d+)(?:,(\d+))?$`)

// parseRange reads a signed hunk range; an omitted length means one line.
func parseRange(s string) (start, count int) {
	m := hunkRange.FindStringSubmatch(s)
	if m == nil {
		return 0, 0
	}
	start, _ = strconv.Atoi(m[1])
	count = 1
	if m[2] != "" {
		count, _ = strconv.Atoi(m[2])
	}
	return start, count
}

// hunkHeader returns the ranges of the first parent and result and the marker width.
func hunkHeader(header string, combined bool) (h shared.DiffHunk, parents int) {
	h.Header = header
	h.Lines = []shared.DiffLine{}
	if combined && strings.HasPrefix(header, "@@@") {
		rest := strings.TrimLeft(header, "@")
		width := len(header) - len(rest)
		ranges, _, _ := strings.Cut(rest, header[:width])
		for i, r := range strings.Fields(ranges) {
			if i == 0 {
				h.OldStart, h.OldLines = parseRange(r)
			}
			if strings.HasPrefix(r, "+") {
				h.NewStart, h.NewLines = parseRange(r)
				break
			}
		}
		return h, width - 1
	}
	m := unifiedHeader.FindStringSubmatch(header)
	if m == nil {
		return h, 0
	}
	h.OldStart, h.OldLines = parseRange(m[1])
	h.NewStart, h.NewLines = parseRange(m[2])
	return h, 1
}

// readHunk consumes only this hunk, leaving any subsequent header to the outer loop.
// Count-only mode walks the same lines without allocating per-line metadata.
func (b *diffBuilder) readHunk(header, text string, countOnly bool) string {
	h, parents := hunkHeader(header, b.combined)
	if parents == 0 {
		return text
	}
	oldNo, newNo := h.OldStart, h.NewStart
	oldLeft, newLeft := h.OldLines, h.NewLines
	for text != "" {
		line, rest, _ := strings.Cut(text, "\n")
		if strings.HasPrefix(line, `\`) {
			if n := len(h.Lines); n > 0 {
				h.Lines[n-1].NoNewline = true
			}
			text = rest
			continue
		}
		if parents == 1 && oldLeft <= 0 && newLeft <= 0 {
			break
		}
		// With diff.suppressBlankEmpty a blank context line has no marker.
		cols, content := "", ""
		if line != "" {
			if len(line) < parents {
				break
			}
			cols, content = line[:parents], line[parents:]
			if strings.Trim(cols, " +-") != "" {
				break
			}
		}
		var l shared.DiffLine
		switch {
		case strings.Contains(cols, "-"):
			l.Type = shared.DiffLineDel
			b.file.Deletions++
			if cols[0] == '-' {
				if !countOnly {
					l.OldLine = new(oldNo)
				}
				oldNo++
				oldLeft--
			}
		case strings.Contains(cols, "+"):
			l.Type = shared.DiffLineAdd
			b.file.Additions++
			if !countOnly {
				l.NewLine = new(newNo)
			}
			newNo++
			newLeft--
			if cols[0] != '+' {
				oldNo++
			}
		default:
			l.Type = shared.DiffLineContext
			if !countOnly {
				l.OldLine = new(oldNo)
				l.NewLine = new(newNo)
			}
			oldNo++
			newNo++
			oldLeft--
			newLeft--
		}
		if !countOnly {
			l.Content, l.CRLF = strings.CutSuffix(content, "\r")
			h.Lines = append(h.Lines, l)
		}
		text = rest
	}
	if !countOnly {
		b.file.Hunks = append(b.file.Hunks, h)
	}
	return text
}

// CoalesceTypeChanges combines adjacent deletion/addition pairs for the same path.
func CoalesceTypeChanges(files []shared.FileDiff) []shared.FileDiff {
	out := make([]shared.FileDiff, 0, len(files))
	for _, f := range files {
		if n := len(out); n > 0 && f.Status == shared.FileStatusAdded {
			prev := &out[n-1]
			if prev.Path == f.Path && prev.Status == shared.FileStatusDeleted {
				prev.Status = shared.FileStatusTypechange
				prev.NewMode = f.NewMode
				prev.Binary = prev.Binary || f.Binary
				prev.IsImage = f.IsImage
				prev.Additions += f.Additions
				prev.Deletions += f.Deletions
				// Never append into the input slice's spare capacity.
				prev.Hunks = append(slices.Clip(prev.Hunks), f.Hunks...)
				continue
			}
		}
		out = append(out, f)
	}
	return out
}

// EmptyFileDiff returns a file without textual changes.
func EmptyFileDiff(path string, status shared.FileStatusCode, oldPath string) shared.FileDiff {
	if status == "" {
		status = shared.FileStatusModified
	}
	if oldPath == path {
		oldPath = ""
	}
	return shared.FileDiff{Path: path, Status: status, OldPath: oldPath, IsImage: IsImagePath(path), Hunks: []shared.DiffHunk{}}
}
