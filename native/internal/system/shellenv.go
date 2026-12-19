package system

// MergePathLists merges PATH lists: the existing order first, then the login shell's, then extra folders, once each.
func MergePathLists(current, login string, extra []string, sep string) string {
	// not ported
	return ""
}

// ExtractMarkedPath reads the PATH a login shell printed between markers, whatever its rc files printed around it.
func ExtractMarkedPath(out string) (string, bool) {
	// not ported
	return "", false
}

// EnsurePrivateDir makes dir owner-only (0700), tightening loose permissions; a link in its place is refused
// ("Unsafe temporary directory").
func EnsurePrivateDir(dir string) error {
	// not ported
	return nil
}
