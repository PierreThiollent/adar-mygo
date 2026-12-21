package main

// The context menus of the right panel's file lists (src/renderer/src/components/details/menus.tsx): a file of a
// commit, a comparison or a stash; a file of the staging area, alone or with the others chosen; a conflict.

import (
	"path/filepath"
	"strconv"
	"strings"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// absPath is a repository file's path on disk.
func absPath(repo, path string) string { return filepath.Join(repo, filepath.FromSlash(path)) }

// filesLabel is one when n is 1, else many with {n} replaced.
func filesLabel(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return strings.ReplaceAll(many, "{n}", strconv.Itoa(n))
}

// pathItems copy a file's path or full path, and show it in the file manager.
func (a *app) pathItems(repo string, paths []string) []menuItem {
	full := make([]string, len(paths))
	for i, p := range paths {
		full[i] = absPath(repo, p)
	}
	copied, fullCopied := "Path copied", "Full path copied"
	if len(paths) > 1 {
		copied, fullCopied = "Paths copied", "Full paths copied"
	}
	return []menuItem{
		{Label: "Copy path", Icon: "copy", OnClick: func() { a.CopyText(strings.Join(paths, "\n"), copied) }},
		{Label: "Copy full path", Icon: "clipboard-copy", OnClick: func() { a.CopyText(strings.Join(full, "\n"), fullCopied) }},
	}
}

// readOnlyFileMenu is the menu of a file of a commit, a comparison or a stash.
func (a *app) readOnlyFileMenu(repo string, f shared.FileChange, target shared.DiffTarget) []menuItem {
	items := []menuItem{
		{Label: "Open diff", Icon: "file-diff", OnClick: func() { a.openDiff(repo, target) }},
		sep,
		{Label: "File history", Icon: "rotate-ccw-clock", OnClick: func() { a.openFileHistory(repo, f.Path) }},
		{Label: "Blame", Icon: "scan-text", OnClick: func() { a.openBlame(repo, f.Path, blameRevOf(target, f.Status)) }},
		sep,
		{Label: "Edit", Icon: "square-pen", Disabled: f.Status == shared.FileStatusDeleted, OnClick: func() { a.editFile(repo, f.Path) }},
		{Label: "Open in your editor", Icon: "external-link", OnClick: func() { a.later("Opening files in your editor") }},
		{Label: "Show in folder", Icon: "folder-open", OnClick: func() { a.showInFolder(absPath(repo, f.Path)) }},
		sep,
	}
	return append(items, a.pathItems(repo, []string{f.Path})...)
}

// wipFileMenu is the menu of a file of the staging area; paths are the files its actions take (the others
// chosen with it, or itself).
func (a *app) wipFileMenu(repo string, kind shared.DiffTargetKind, f shared.FileChange, paths []string) []menuItem {
	n := len(paths)
	tracked := f.Status != shared.FileStatusUntracked && f.Status != shared.FileStatusAdded
	deleted := f.Status == shared.FileStatusDeleted
	items := []menuItem{{Label: "Open diff", Icon: "file-diff", OnClick: func() { a.openDiff(repo, shared.DiffTarget{Kind: kind, Path: f.Path}) }}, sep}
	if kind == shared.DiffUnstaged {
		items = append(items,
			menuItem{Label: filesLabel(n, "Stage file", "Stage {n} files"), Icon: "plus", OnClick: func() { a.stageFiles(repo, paths) }},
			menuItem{Label: filesLabel(n, "Discard changes…", "Discard changes to {n} files…"), Icon: "undo-2", Danger: true, OnClick: func() { a.discardFiles(repo, paths) }})
	} else {
		items = append(items, menuItem{Label: filesLabel(n, "Unstage file", "Unstage {n} files"), Icon: "minus", OnClick: func() { a.unstageFiles(repo, paths) }})
	}
	items = append(items, menuItem{Label: filesLabel(n, "Stash this file", "Stash {n} files"), Icon: "archive-restore", OnClick: func() { a.later("Stashing") }})
	if kind == shared.DiffUnstaged && n == 1 {
		if opts := ignoreOptions(f.Path); len(opts) > 0 {
			var sub []menuItem
			for _, o := range opts {
				sub = append(sub, menuItem{Label: o.label, OnClick: func() { a.ignorePath(repo, o.pattern) }})
			}
			items = append(items, sep, menuItem{Label: "Ignore", Icon: "ban", Submenu: sub})
		}
	}
	items = append(items, sep,
		menuItem{Label: "Edit", Icon: "square-pen", Disabled: deleted, OnClick: func() { a.editFile(repo, f.Path) }},
		menuItem{Label: "Open in your editor", Icon: "external-link", Disabled: deleted, OnClick: func() { a.later("Opening files in your editor") }},
		menuItem{Label: "Show in folder", Icon: "folder-open", OnClick: func() { a.showInFolder(absPath(repo, f.Path)) }},
		sep,
		menuItem{Label: "File history", Icon: "rotate-ccw-clock", Disabled: !tracked, OnClick: func() { a.openFileHistory(repo, f.Path) }},
		menuItem{Label: "Blame", Icon: "scan-text", Disabled: !tracked || deleted, OnClick: func() { a.openBlame(repo, f.Path, "") }},
		sep)
	return append(items, a.pathItems(repo, paths)...)
}

// conflictMenu is the menu of a conflicted file.
func (a *app) conflictMenu(repo, path string) []menuItem {
	items := []menuItem{
		{Label: "Resolve conflict…", Icon: "triangle-alert", OnClick: func() { a.OpenConflict(repo, path) }},
		{Label: "Mark as resolved", Icon: "circle-check", OnClick: func() { a.stageFiles(repo, []string{path}) }},
		sep,
		{Label: "Open in your editor", Icon: "external-link", OnClick: func() { a.later("Opening files in your editor") }},
		{Label: "Show in folder", Icon: "folder-open", OnClick: func() { a.showInFolder(absPath(repo, path)) }},
		{Label: "File history", Icon: "rotate-ccw-clock", OnClick: func() { a.openFileHistory(repo, path) }},
		sep,
	}
	return append(items, a.pathItems(repo, []string{path})[:1]...)
}

// ignorePath adds a pattern to the repository's .gitignore.
func (a *app) ignorePath(repo, pattern string) {
	a.changeIndex(repo, func() error { return a.b.AddToGitignore(repo, pattern) })
}
