package backend

// DraftsFolder is where the drafts of the repository at repo are kept: <userData>/drafts/<name>-<hash of its path>,
// never inside a repository.
func DraftsFolder(userData, repo string) string {
	// not ported
	return ""
}

// exclusive runs fn when nothing else of Adar's changes repo, one at a time.
func (b *Backend) exclusive(repo string, fn func() error) error {
	// not ported
	return fn()
}
