# Changelog

The section of a version is what the update window shows: `mygo build` refuses a version without one.

## 1.0.0

Adar's first native release: the same Git client, drawn by [MyGo](https://github.com/egoist/mygo) on the GPU, in one Go
binary in place of Electron.

- The commit graph, staging by line, conflicts, interactive rebase, worktrees, pull request reviews on GitHub, GitLab,
  Bitbucket and Azure DevOps, terminals with their agents, the file editor and the Markdown preview.
- Not here yet, compared with the Electron version: reviewing an agent's work before its pull request, a tab group's
  own terminal, and repositories inside WSL.
- Your settings, tabs and drafts are read from the Electron version's folder. Sign in to your hosting services once
  more.
- Updates are signed twice, with Ed25519 and the post-quantum ML-DSA-65.