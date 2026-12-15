### Fixed
- **Closing a terminal keeps your project open.** In Terminal view, press ⌘W on macOS or choose **Close Terminal Pane**
  in the command palette to close the active pane. Closing the last pane brings back the commit graph. In a tab group,
  it returns you to the project behind the group.
- On macOS, ⌘W also takes you back to the graph if you're still choosing what to start in an empty Terminal view.
- **Ignored folders appear only once in the file tree.** When looking for empty folders, Adar now skips ignored
  directories such as `node_modules` and repositories nested inside your project.

### Good to know
- To close the project directly from Terminal view, choose **Close Tab** in the command palette.

### Install
**macOS** (Apple Silicon) — Download `Adar-0.34.2-arm64.dmg` and drag Adar to Applications.
If you already use Adar, choose **Adar → Check for Updates…**.

**Windows** (64-bit) — Download and run `Adar-0.34.2-win-x64.exe`. The installer is unsigned and may trigger a
SmartScreen warning. Install Git for Windows for local repositories. Repositories in WSL use the distribution's Git.

**Linux** (64-bit) — Download `Adar-0.34.2-linux-x86_64.AppImage`, make it executable with `chmod +x` and run it
(requires `libfuse2`), or install `Adar-0.34.2-linux-amd64.deb` with `sudo apt install ./Adar-0.34.2-linux-amd64.deb`.

Requires Git 2.26 or newer.
