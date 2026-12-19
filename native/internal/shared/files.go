package shared

import "regexp"

// Limits of what is listed and opened.
const (
	// MaxEditBytes is the largest file opened to edit (bytes).
	MaxEditBytes = 5 * 1024 * 1024
	// MaxListedFiles is the most files listed of a repository; a larger one is cut, and says so.
	MaxListedFiles = 100_000
	// MaxListedIgnored is the most ignored files and folders listed of a repository.
	MaxListedIgnored = 2_000
	// MaxFolderEntries is the most entries listed of one folder.
	MaxFolderEntries = 5_000
	// MaxListedEmpty is the most empty folders listed of a repository, and the most folders looked into to find them.
	MaxListedEmpty = 500
	// MaxRepoDrafts is the most drafts kept for one repository (MAX_DRAFTS in files.ts; review.go has MaxDrafts).
	MaxRepoDrafts = 200
	// DraftTitleBytes is how much of a draft is read to name it (bytes).
	DraftTitleBytes = 4096
	// draftTitleLength is the longest name of a draft.
	draftTitleLength = 80
)

// FileListing is the files of a repository's working tree, as git knows them. Paths are relative to it, with "/".
type FileListing struct {
	// Files are the tracked files that are there, and the ones git does not know and does not ignore.
	Files []string `json:"files"`
	// Ignored are the ignored files (a .env, a local configuration).
	Ignored []string `json:"ignored"`
	// Folders are the ignored folders (node_modules, dist), by name only: the tree reads one when it is opened.
	Folders []string `json:"folders"`
	// Repositories are other repositories inside this one (submodules, a clone git does not track), by name only.
	Repositories []string `json:"repositories"`
	// Empty are the folders with nothing in them: git tracks no folder, so they are found apart.
	Empty []string `json:"empty"`
	// Truncated: there were more than the limits above, some are missing.
	Truncated bool `json:"truncated"`
}

// DraftInfo is a draft: a file with no place yet (a note, some lines to keep for a while), which Adar keeps in a
// folder of its own, never inside a repository, until it is saved somewhere or discarded. It belongs to the
// repository's tab it was started in.
type DraftInfo struct {
	// Path is its file in Adar's folder: what the editor reads and writes.
	Path string `json:"path"`
	// Title is its first line with something on it ("" for one that says nothing yet): what names it.
	Title string `json:"title"`
	// Size is in bytes.
	Size int64 `json:"size"`
}

// FolderEntryKind is what a folder entry is; a link is shown and never followed.
type FolderEntryKind string

// The kinds of folder entries.
const (
	EntryFile   FolderEntryKind = "file"
	EntryFolder FolderEntryKind = "folder"
	EntryLink   FolderEntryKind = "link"
	EntryOther  FolderEntryKind = "other"
)

// FolderEntry is what is in a folder whose content was not listed.
type FolderEntry struct {
	Name string          `json:"name"`
	Kind FolderEntryKind `json:"kind"`
}

// TextFile is a file as read for the editor.
type TextFile struct {
	// Path is its path as it was asked for.
	Path string `json:"path"`
	// Real is the file itself, behind any link among the folders above it: what a save writes.
	Real string `json:"real"`
	// Text is its text, without the byte order mark.
	Text string `json:"text"`
	// Size is its size on disk (bytes).
	Size int64 `json:"size"`
	// Version changes whenever the file does: what a save names to say which text it started from.
	Version string `json:"version"`
	// BOM: it starts with a UTF-8 byte order mark, which a save keeps.
	BOM bool `json:"bom"`
}

// TextFileSave is what the editor sends to save a file.
type TextFileSave struct {
	// Text is the whole text, with the line endings and the byte order mark it is written with.
	Text string `json:"text"`
	// Expected is the version the editor started from (nil: there was no file). The save is refused, with code
	// CONFLICT, when the file is another one now: something else wrote it meanwhile. To write over it all the same,
	// the editor first takes the version that is there now.
	Expected *string `json:"expected"`
	// Root is the repository the file is edited in: the file must be inside it, behind any link too.
	Root string `json:"root,omitempty"`
}

// SavedFile is a file after a save.
type SavedFile struct {
	Version string `json:"version"`
	Size    int64  `json:"size"`
}

// PathKind is where a path given to Adar leads: what opening it shows.
type PathKind string

// The kinds of paths given to Adar.
const (
	PathFolder   PathKind = "folder"
	PathMarkdown PathKind = "markdown"
	PathFile     PathKind = "file"
	PathMissing  PathKind = "missing"
)

// pathSegments splits a path on either separator.
var pathSegments = regexp.MustCompile(`[\\/]+`)

// FilePosition is a position in a file as a program writes it after the path: "index.ts:120:7" → line 120,
// column 7 (from 1); 0 when not given.
type FilePosition struct {
	Line   int `json:"line,omitempty"`
	Column int `json:"column,omitempty"`
}

// PathPosition is a path with the position written after it (splitPosition).
type PathPosition struct {
	Path string `json:"path"`
	FilePosition
}

// DraftTitle names a draft by its first line with something on it, cleaned of what would not show and cut to 80
// characters.
func DraftTitle(text string) string {
	// not ported
	return ""
}

// DraftFileName is the file name offered when a draft with this title is saved.
func DraftFileName(title string) string {
	// not ported
	return ""
}

// CheckNewPath says why what was typed for a new file or folder cannot be its name; "" when it can.
func CheckNewPath(typed string) string {
	// not ported
	return ""
}

// IsGitInternal reports whether a path is inside Git's own files (a .git folder, however a file system spells it).
func IsGitInternal(p string) bool {
	// not ported
	return false
}

// ContentOf returns the content part of a file's version (<hash>.<size>.<time>).
func ContentOf(version string) string {
	// not ported
	return ""
}

// HasLoneCarriageReturn reports whether text has a \r that is not part of a \r\n (an editor would not keep it).
func HasLoneCarriageReturn(text string) bool {
	// not ported
	return false
}

// BaseName names a file by the end of its path, / or \ separated.
func BaseName(p string) string {
	// not ported
	return ""
}

// SplitPosition splits a path from the line and column a program writes after it (index.ts:120:7, a.ts(12,3)).
func SplitPosition(text string) PathPosition {
	// not ported
	return PathPosition{}
}

// ParsePathArgs returns the full paths (or file: URLs) of the files a command line starts Adar with, on Windows
// and Linux; never the program itself.
func ParsePathArgs(argv []string) []string {
	// not ported
	return nil
}
