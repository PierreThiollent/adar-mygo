package backend

import "github.com/PierreThiollent/adar-mygo/native/internal/shared"

// DefaultLogRevisions are the revisions the graph walks: every ref but the stash, notes and prefetched refs.
var DefaultLogRevisions = []string{"--exclude=refs/stash", "--exclude=refs/notes/*", "--exclude=refs/prefetch/*", "--all"}

// BuildLogArgs builds git log's arguments for a page of the graph (one more than maxCount, to know whether there
// is more): --exclude before --all, revisions always ended by --; literal says whether the path is literal.
// Option-like revisions are refused.
func BuildLogArgs(opts shared.LogOptions, follow bool, maxCount, skip int) (args []string, literal bool, err error) {
	// not ported
	return nil, false, nil
}
