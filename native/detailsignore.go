package main

// ignoreOption pairs a menu label with its literal gitignore pattern.
type ignoreOption struct{ label, pattern string }

// escapeGitignore escapes special characters in a literal gitignore path.
func escapeGitignore(path string) string {
	// not ported
	return ""
}

// fileExtension returns the last extension except for dotfiles.
func fileExtension(name string) string {
	// not ported
	return ""
}

// ignoreOptions suggests rules for the file, extension and folder.
func ignoreOptions(path string) []ignoreOption {
	// not ported
	return nil
}
