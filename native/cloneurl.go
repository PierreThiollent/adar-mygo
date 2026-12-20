package main

// cloneKind identifies a supported clone transport.
type cloneKind string

const (
	cloneHTTPS cloneKind = "https"
	cloneSSH   cloneKind = "ssh"
	cloneGit   cloneKind = "git"
	cloneFile  cloneKind = "file"
	cloneLocal cloneKind = "local"
)

// isDotGitName recognises names equivalent to Git's private directory.
func isDotGitName(name string) bool {
	// not ported
	return false
}

// repoNameFromURL suggests a safe folder name for a repository.
func repoNameFromURL(raw string) string {
	// not ported
	return ""
}

// validateCloneURL explains why an address cannot be cloned.
func validateCloneURL(raw string) string {
	// not ported
	return ""
}

// cloneURLKind classifies Git addresses and local paths.
func cloneURLKind(raw string) cloneKind {
	// not ported
	return ""
}

// cloneURLWarning warns about credentials and insecure transport.
func cloneURLWarning(raw string) string {
	// not ported
	return ""
}

// joinPath joins paths in the parent's separator style.
func joinPath(parent, name string) string {
	// not ported
	return ""
}

// expandHome expands the current user's home prefix.
func expandHome(path, homeDir string) string {
	// not ported
	return ""
}

// isAbsolutePath checks for an absolute or home-relative path.
func isAbsolutePath(path string) bool {
	// not ported
	return false
}

// validateFolderName validates one destination folder component.
func validateFolderName(raw string) string {
	// not ported
	return ""
}

// validateCloneRemoteName validates a proposed new remote in the clone dialog.
func validateCloneRemoteName(raw string, existing []string) string {
	// not ported
	return ""
}

// urlHost extracts the host from a remote address.
func urlHost(raw string) string {
	// not ported
	return ""
}

// normalizePathInput normalises pasted paths and file URLs.
func normalizePathInput(raw string) string {
	// not ported
	return ""
}
