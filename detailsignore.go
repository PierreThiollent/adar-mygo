package main

// The .gitignore patterns of the staging area's Ignore submenu (src/renderer/src/components/details/ignore.ts):
// this file, all files with its extension, or its folder.

import (
	"regexp"
	"strings"
)

// ignoreOption pairs a menu label with its literal gitignore pattern.
type ignoreOption struct{ label, pattern string }

var (
	globChars      = regexp.MustCompile(`[\\*?\[\]]`)
	trailingSpaces = regexp.MustCompile(`( +)$`)
)

// escapeGitignore escapes a literal path so gitignore takes it as it is: its glob characters, a leading "#" or "!"
// and its trailing spaces get a backslash.
func escapeGitignore(path string) string {
	out := globChars.ReplaceAllString(path, `\$0`)
	if strings.HasPrefix(out, "#") || strings.HasPrefix(out, "!") {
		out = `\` + out
	}
	return trailingSpaces.ReplaceAllStringFunc(out, func(spaces string) string { return strings.ReplaceAll(spaces, " ", `\ `) })
}

// fileExtension returns the last extension of a name ("tar.gz" gives "gz"), "" for dotfiles and names without one.
func fileExtension(name string) string {
	i := strings.LastIndex(name, ".")
	if i <= 0 || i == len(name)-1 {
		return ""
	}
	return name[i+1:]
}

// ignoreOptions suggests rules for a repository-relative path: the file (or the folder, for a path ending in
// "/"), its extension, then its folder.
func ignoreOptions(path string) []ignoreOption {
	clean := strings.TrimRight(path, "/")
	if clean == "" {
		return nil
	}
	dir, name := "", clean
	if i := strings.LastIndex(clean, "/"); i >= 0 {
		dir, name = clean[:i], clean[i+1:]
	}
	var out []ignoreOption
	if strings.HasSuffix(path, "/") {
		out = append(out, ignoreOption{"Ignore folder " + clean + "/", "/" + escapeGitignore(clean) + "/"})
	} else {
		out = append(out, ignoreOption{"Ignore " + name, "/" + escapeGitignore(clean)})
		if ext := fileExtension(name); ext != "" {
			out = append(out, ignoreOption{"Ignore all *." + ext + " files", "*." + escapeGitignore(ext)})
		}
	}
	if dir != "" {
		out = append(out, ignoreOption{"Ignore folder " + dir + "/", "/" + escapeGitignore(dir) + "/"})
	}
	return out
}
