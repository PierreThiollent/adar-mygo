### New
- **The graph says which worktree keeps a commit.** When another worktree has a detached HEAD (no branch checked
  out), the graph now labels its commit **HEAD · folder-name**, with a dashed border and the worktree icon. Before,
  its commits appeared with no label, as if they came from nowhere. Double-click the label to open that worktree in a
  tab, or right-click it to create a branch there, copy the SHA or remove the worktree.
- **Commits in no branch are drawn dashed.** Commits that no branch, remote branch or tag contains, and that only a
  detached HEAD keeps (this repository's or another worktree's), have dashed lines and faded text. Hover over a
  commit or select it to read it normally.
- **Removing a worktree warns about commits you would lose.** If a detached worktree is the only thing keeping some
  commits, the confirmation says how many and suggests creating a branch first.

### Good to know
- A typical case is a branch that was squashed before merging while a worktree still sits on its original commits.
  Remove the worktree, or create a branch on it, and they disappear from the graph or get a name.
- A commit made in a detached worktree appears in the graph the next time Adar refreshes the branches.

### Install
**macOS** (Apple Silicon) — Download `Adar-0.35.0-arm64.dmg` and drag Adar to Applications.
If you already use Adar, choose **Adar → Check for Updates…**.

**Windows** (64-bit) — Download and run `Adar-0.35.0-win-x64.exe`. The installer is unsigned and may trigger a
SmartScreen warning. Install Git for Windows for local repositories. Repositories in WSL use the distribution's Git.

**Linux** (64-bit) — Download `Adar-0.35.0-linux-x86_64.AppImage`, make it executable with `chmod +x` and run it
(requires `libfuse2`), or install `Adar-0.35.0-linux-amd64.deb` with `sudo apt install ./Adar-0.35.0-linux-amd64.deb`.

Requires Git 2.26 or newer.
