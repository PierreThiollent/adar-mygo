package main

import "github.com/PierreThiollent/adar-mygo/native/internal/shared"

// repoTab is a repository's tab: what Adar read of it. It grows as the store (store/appStore) is ported; the state
// will live in MyGo signals.
type repoTab struct {
	// Path is the repository's root.
	Path    string
	Name    string
	Status  *shared.WorkingStatus
	Info    *shared.RepoInfo
	Commits []shared.Commit
	Refs    *shared.RefsResult
}
