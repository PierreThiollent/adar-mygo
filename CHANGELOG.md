# Changelog

The section of a version is what the update window shows: `mygo build` refuses a version without one.

## 0.36.1

- Diffs mark their changes along the scroll bar again: green for lines added, red for lines removed, both for lines
  changed. A click on a mark goes to its change. Pull request reviews have them too.
- The bar above a diff stays on one line in a narrow window: its labels leave their icons, the folder is cut before the
  file's name, and Close is no longer drawn over Full file.
- Long file names no longer run under their counts in the lists of changed files.

## 0.36.0

Adar's first native release: the same Git client, drawn by [MyGo](https://github.com/egoist/mygo) on the GPU, in one Go
binary in place of Electron.

- The commit graph, staging by line, conflicts, interactive rebase, worktrees, pull request reviews on GitHub, GitLab,
  Bitbucket and Azure DevOps, terminals with their agents, the file editor and the Markdown preview.
- On Windows, repositories inside WSL run their distribution's own git, with your Linux keys, hooks and credentials.
- Your settings, tabs and drafts are read from the Electron version's folder. Sign in to your hosting services once
  more.
- Updates are signed twice, with Ed25519 and the post-quantum ML-DSA-65.