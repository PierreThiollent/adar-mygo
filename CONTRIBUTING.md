# Contributing to Adar

Thanks for your interest in Adar! Bug reports, ideas, docs and code are all welcome.

## Reporting bugs and requesting features

- Search [existing issues](https://github.com/PierreThiollent/adar-mygo/issues) first.
- Use the issue templates. For bugs include your Adar version (*Adar → About*), macOS version, `git --version`,
  steps to reproduce and, if possible, a screenshot.
- Never paste tokens, passwords or private repository contents in an issue.
- Security problems: follow [SECURITY.md](SECURITY.md) instead of opening a public issue.

## Development setup

```bash
git clone https://github.com/PierreThiollent/adar-mygo.git
cd adar-mygo
make dev     # the app, rebuilt when a file changes
```

Requirements: Go 1.27+, Git 2.26+.

Useful fixtures:

```bash
scripts/make-fixture-repo.sh /tmp/adar-fx            # demo repo with branches, merges, tags, a stash and a remote
scripts/make-fixture-repo.sh /tmp/adar-fx --conflict # same, left in the middle of a merge conflict
node scripts/make-big-repo.mjs /tmp/adar-big 20000   # 20k commits for performance work
```

## Making changes

1. Read [AGENTS.md](AGENTS.md) for what Adar does and its security rules. The app is the `main` package at the root, a
   file per subject; git, the hosting services, terminals and settings are packages of `internal/`.
2. Create a branch and keep pull requests focused on one change.
3. Follow the existing style. Key rules:
   - Use what MyGo has before writing it (`go tool mygo skills`).
   - git is always run with argument arrays, never through a shell.
   - Colors come from the theme; check both dark and light themes.
   - No cgo, and no new dependency without discussing it in an issue first.
4. Add or update tests, next to the code: temporary git repositories for the backend, `ui.NewTester` for the window.
5. Make sure `make check` passes.
6. Open a pull request describing the change, why it's needed and how you tested it.

## Commit messages

Use short, imperative subjects ("Add blame view", "Fix push of new branches"). Reference issues with `#123` in the
body when relevant.

## License

By contributing you agree that your contributions are licensed under the [MIT License](LICENSE).