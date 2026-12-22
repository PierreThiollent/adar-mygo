<p align="center">
  <img src="resources/icon.png" width="128" height="128" alt="Adar logo">
</p>

<h1 align="center">Adar</h1>

<p align="center">
  <b>Adar is a free, open-source Git GUI for macOS, Windows and Linux, built for developers working with Git, pull requests and AI coding agents like Claude Code and Codex.</b><br>
  GitHub, GitLab, Bitbucket, Azure DevOps or your own server.
</p>

<p align="center">
  <a href="https://github.com/PierreThiollent/adar-mygo/releases/latest"><img alt="Latest release" src="https://img.shields.io/github/v/release/PierreThiollent/adar-mygo?label=download"></a>
  <a href="https://github.com/PierreThiollent/adar-mygo/actions/workflows/ci.yml"><img alt="CI" src="https://github.com/PierreThiollent/adar-mygo/actions/workflows/ci.yml/badge.svg"></a>
  <a href="LICENSE"><img alt="MIT license" src="https://img.shields.io/badge/license-MIT-blue"></a>
</p>

> *Adar* means **branch** — and **antler** — in Basque (euskara). The logo is both: antlers drawn with git lanes.

![Adar screenshot](docs/screenshot.png)

Adar drives the `git` already installed on your machine, so it works with exactly the same credentials you use in
the terminal — SSH keys, the macOS Keychain, `gh auth`, credential helpers, Git LFS and hooks. No accounts, no
proxy servers, no restrictions on which repositories you can open. When git needs a username, token or SSH
passphrase, Adar asks for it in a dialog and git stores it with your usual credential helper.

Adar is an independent, clean-room project inspired by GitKraken's UX. It contains no GitKraken code, assets or
branding and is not affiliated with GitKraken or Axosoft.

This is the native version of [Adar](https://github.com/mikelgarciaurbina/adar) by Mikel García, ported from Electron
and React to Go with [MyGo](https://github.com/egoist/mygo): its interface is drawn on the GPU, with no web view.

## Work on parallel branches

- Create a Git worktree to fix a bug in another tab while your unfinished edits stay in place.
- Run Claude Code or Codex in the built-in terminal and see when a session needs your input.
- Review an agent's changes before a pull request, copy your line comments into its chat, then review only what changed.
- Recover lost commits after a reset or branch deletion by creating a branch from the reflog.

## Features

- **Commit graph** with coloured lanes, avatars, branch/tag/remote labels, a `// WIP` node and stashes; search by
  message, author, SHA, content or path; smooth scrolling through tens of thousands of commits.
- **Drag & drop** a branch onto another to merge, rebase, fast-forward or push.
- **Pull request reviews** on GitHub, GitLab, Bitbucket and Azure DevOps. Follow threads, mark files as viewed and
  see incoming reviews across open repositories in one inbox.
- **Left panel**: local and remote branches grouped in folders, tags, stashes and submodules, with filtering,
  ahead/behind counters and hide/solo branches in the graph.
- **Staging** by file, hunk or individual lines; discard changes; ignore files.
- **Commits**: summary + description, amend, "stage all & commit", pre-filled merge messages, and **edit the message of
  any commit on your branch** in place (with a warning and a force-push shortcut when it was already pushed).
- **Diffs** unified or side by side, changed hunks or the full file, syntax highlighting and intra-line changes;
  image diffs; file history and blame.
- **Markdown preview**: read a `.md` file as it will look — a plan your agent just wrote, a README — with its outline,
  tables, task lists and highlighted code, following the file while it is being written. Open one from the Finder
  (*Open With → Adar*), with `adar notes.md`, with ⌘-click on its path in Adar's terminal, or with *Preview* on a
  changed file's diff.
- **Edit files in Adar**: a quick fix, a `.env` your agent will not touch, a line you spotted while reviewing — without
  opening another editor. The *Files* view has the repository's tree on the left (ignored files included), the file
  in the middle and the changes panel on the right, so you edit, save, see it among the changes and commit. Open a
  file from *Edit* on its diff, by name in the palette (⌘P), with ⌘-click on a path your agent printed
  (`src/main/index.ts:120` opens at that line) or with *Open With → Adar* from the Finder. Syntax colours, find and
  replace, several cursors; a file an agent rewrites meanwhile is never written over without telling you. It is an
  editor, not an IDE: no completion, no language server.
- **Merge conflict tool** (A / B / editable output) and a banner to continue, skip or abort merges, rebases,
  cherry-picks and reverts.
- **Visual interactive rebase**: pick, reword, edit, squash, fixup, drop and drag to reorder.
- **Remotes**: fetch (also in the background), pull (ff-only / merge / rebase), push with upstream, force-push with lease,
  remote management, clone with progress.
- **Undo / redo** for git actions (checkout, commits, branches, tags, resets, stashes…).
- **Tab groups**: keep a project's repositories (say api, app and landing) together under a named, coloured chip;
  collapse them, and reopen the whole group in one click from the welcome screen, the **+** menu or the palette.
- **Menu bar icon** (macOS): the antlers move while git talks to a remote and show a dot when there are commits to pull;
  their menu lists the open repositories with their branch and changes, with Fetch, Pull and Push. Optional
  notifications when a fetch brings new commits.
- **Command palette** (⌘P), built-in **git console** (⌃\`), tabs for several repositories, dark and light themes,
  keyboard shortcuts.
- **In-app updates** from GitHub Releases (*Adar → Check for Updates…*).
- **Safe by default**: destructive actions ask first and can be undone, and repositories whose configuration would make
  git run commands (hooks, `core.fsmonitor`, credential helpers…) are only opened after you trust them.

## Download

Grab the build for your system from the [Releases page](https://github.com/PierreThiollent/adar-mygo/releases/latest).
Every platform needs Git 2.26 or newer.

- **macOS 13 or later**: `adar-<version>-arm64.dmg` (Apple Silicon) or `adar-<version>-amd64.dmg` (Intel). The app is
  not notarized yet: the first time, right-click it and choose **Open**.
- **Windows 10 and 11**: `adar-setup-<version>-<arch>.exe`. The installer is not signed yet, so SmartScreen may warn:
  **More info**, then **Run anyway**.
- **Linux**: the `.deb`, the `.rpm`, or `install.sh` with the `.tar.gz`.

Adar then keeps itself up to date (*Adar → Check for Updates…*). Updates are signed with Ed25519 and with ML-DSA-65, a
post-quantum signature, and Adar installs one only when both are right.

## Command line

Open a repository in Adar from your terminal, like `code .` or GitKraken's `gk`:

```bash
adar              # the repository of the current folder
adar ~/code/app   # any folder inside a repository
adar ~/code/shop  # a folder holding several repositories: opens them as a tab group
adar docs/plan.md # a Markdown file: shows its preview
adar src/app.ts   # any other file of text: opens it to edit
```

Install the command once from **Adar → Install Command Line Tool…** (or *Settings → Integrations*). It links
`adar` into `/opt/homebrew/bin` or `/usr/local/bin` (asking for your password only if neither is writable). If Adar is
already running the repository opens in a new tab. You can also drop a folder on Adar's Dock icon.

## Keyboard shortcuts

| Action | Shortcut |
| --- | --- |
| Command palette | ⌘P |
| Find commit | ⌘F |
| Open / clone repository | ⌘O / ⇧⌘N |
| Fetch / pull / push | ⇧⌘F / ⇧⌘↓ / ⇧⌘↑ |
| Create branch | ⌘B |
| Stash / pop | ⇧⌘S / ⌥⌘S |
| Stage all | ⇧⌘A |
| Commit (from the message box) | ⌘↩ |
| Undo / redo git action | ⌘Z / ⇧⌘Z |
| Toggle left / right panel | ⌘J / ⌘K |
| Next / previous change in a diff | N / P or ⌥↓ / ⌥↑ |
| Next / previous file in a diff | ] / [ |
| Git console | ⌃\` |

## Development

```bash
git clone https://github.com/PierreThiollent/adar-mygo.git
cd adar-mygo
make dev     # the app, rebuilt when a file changes
make test    # unit and integration tests, against temporary git repositories
make check   # build, gofmt, go vet for macOS, Linux and Windows, mygo vet and the tests
make app     # the app as released, in dist/
```

It takes Go 1.27 and git, no cgo. What Adar does and its security rules are in [AGENTS.md](AGENTS.md); see
[CONTRIBUTING.md](CONTRIBUTING.md) for the workflow.

### Releasing

Set `version` in `mygo.json`, write its section in `CHANGELOG.md`, then push the tag:

```bash
git tag v0.36.0
git push origin v0.36.0
```

GitHub Actions builds the apps of every platform and uploads them, with their signed updates, to a draft release.
Installed copies update once the draft is published. The workflow signs with two repository secrets, the keys that
`go tool mygo keygen` made: `MYGO_UPDATER_PRIVATE_KEY` and `MYGO_UPDATER_PRIVATE_KEY_ML_DSA_65`. Losing either strands
the copies already installed.

## Roadmap

See [ROADMAP.md](ROADMAP.md) for what has shipped and what's planned next.

## Contributing

Bug reports, ideas and pull requests are welcome — please read [CONTRIBUTING.md](CONTRIBUTING.md) and our
[Code of Conduct](CODE_OF_CONDUCT.md). Security issues: see [SECURITY.md](SECURITY.md).

## Credits

- [Adar](https://github.com/mikelgarciaurbina/adar) by Mikel García: the design, the features and the code this version was
  ported from, under the MIT license.
- [MyGo](https://github.com/egoist/mygo) by EGOIST: the native interface, the editor and the updates.
- [Ghostty](https://ghostty.org): the terminal emulator, through MyGo's terminal plugin.
- [Lucide](https://lucide.dev): the icons ([license](resources/icons/LICENSE)).
- [Geist](https://vercel.com/font) and Instrument Serif: the fonts, under the SIL Open Font License
  ([Geist](resources/fonts/OFL-Geist.txt), [Instrument Serif](resources/fonts/OFL-InstrumentSerif.txt)).

## License

[MIT](LICENSE) © Mikel García
