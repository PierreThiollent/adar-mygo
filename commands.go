package main

// The commands of the native menu, the keyboard shortcuts and the command palette
// (src/renderer/src/commands.ts): what each does, its group in the palette, its shortcut, and when it applies.

import (
	"runtime"
	"slices"
	"strings"

	"github.com/PierreThiollent/adar-mygo/internal/shared"
	"github.com/egoist/mygo/ui"
)

// commandGroup is where the palette lists a command.
type commandGroup string

// The palette's groups.
const (
	groupRepository commandGroup = "Repository"
	groupBranch     commandGroup = "Branch"
	groupRemote     commandGroup = "Remote"
	groupStash      commandGroup = "Stash"
	groupView       commandGroup = "View"
	groupApp        commandGroup = "App"
	groupChanges    commandGroup = "Changes"
	groupTerminal   commandGroup = "Terminal"
)

// command is something the user runs by its menu item, its shortcut or its name in the palette.
type command struct {
	id, label string
	group     commandGroup
	// shortcut is written as "Mod+Shift+S": Mod is Cmd on macOS, Ctrl elsewhere.
	shortcut string
	// when hides the command from the palette, and stops it, while it returns false; nil is always.
	when func() bool
	run  func()
}

// zoomSteps are the zoom levels Zoom In and Zoom Out go through, as Electron's.
var zoomSteps = []float64{0.67, 0.75, 0.8, 0.9, 1, 1.1, 1.25, 1.5, 1.75, 2}

// commands are the app's commands, in the order the palette lists them within a group.
func (a *app) commands() []command {
	hasRepo := func() bool { return a.activeRepo() != "" }
	repo := func() string { return ui.Untrack(a.activeRepo) }
	withRepo := func(f func(string)) func() {
		return func() {
			if r := repo(); r != "" {
				f(r)
			}
		}
	}
	// The terminals in front are a repository's, or a group's in its view.
	hasTerminals := func() bool { return a.active.Get() != "" }
	withTerminals := func(f func(owner string)) func() {
		return func() {
			if owner := a.active.Peek(); owner != "" {
				f(owner)
			}
		}
	}
	operating := func() bool {
		t, ok := a.activeTab()
		return ok && t.Info.State != "" && t.Info.State != shared.RepoOperationStateNone
	}
	terminalShowing := func() bool {
		r := a.active.Get()
		return r != "" && a.terminalView(r) != shared.TerminalViewModeGraph && activeTermTab(a.terms.workspaces[r]) != nil
	}
	hosting := func() bool {
		t, ok := a.activeTab()
		if !ok {
			return false
		}
		_, ok = repoHosting(t.Info, knownServersOf(a.settings.Get()))
		return ok
	}
	return []command{
		{id: "open-repo", label: "Open Repository…", group: groupApp, shortcut: "Mod+O", run: a.openRepoDialog},
		{id: "open-repo-wsl", label: "Open Repository in WSL…", group: groupApp, when: onWindows, run: a.openWSLRepoDialog},
		{id: "clone-repo", label: "Clone Repository…", group: groupApp, shortcut: "Mod+Shift+N", run: func() { a.cloneOpen.Set(true) }},
		{id: "init-repo", label: "Init Repository…", group: groupApp, shortcut: "Mod+Alt+N", run: func() { a.initOpen.Set(true) }},
		{id: "close-tab", label: "Close Tab", group: groupApp, shortcut: "Mod+W", when: hasRepo, run: withRepo(a.closeTab)},
		{id: "new-draft", label: "New Draft", group: groupApp, shortcut: "Mod+N", when: hasRepo, run: withRepo(a.newDraft)},
		{id: "open-file", label: "Open File…", group: groupApp, run: a.openFileDialog},
		{id: "open-markdown", label: "Open Markdown File…", group: groupApp, run: a.openMarkdownDialog},
		{id: "next-tab", label: "Next Tab", group: groupApp, shortcut: "Ctrl+Tab", run: func() { a.stepTab(1) }},
		{id: "prev-tab", label: "Previous Tab", group: groupApp, shortcut: "Ctrl+Shift+Tab", run: func() { a.stepTab(-1) }},
		{id: "settings", label: "Settings…", group: groupApp, shortcut: "Mod+,", run: func() { a.settingsOpen.Set(true) }},
		{id: "check-for-updates", label: "Check for Updates…", group: groupApp, run: a.checkForUpdates},
		{id: "install-cli", label: "Install Command Line Tool…", group: groupApp, when: onMac, run: func() { a.installCli(false, nil) }},
		{id: "markdown-default-app", label: "Open Markdown Files with Adar by Default…", group: groupApp, when: onMac, run: a.openMarkdownWithAdar},
		{id: "command-palette", label: "Command Palette", group: groupApp, shortcut: "Mod+P", run: func() { a.paletteOpen.Set(true) }},
		{id: "find", label: "Find…", group: groupView, shortcut: "Mod+F", when: func() bool { return hasRepo() || a.sheet.Get() != "" }, run: a.findInCurrentView},
		{id: "search-commits", label: "Find Commit…", group: groupView, when: hasRepo, run: withRepo(func(r string) {
			a.showGraph(r)
			a.searchOpen.Set(true)
		})},
		{id: "fetch", label: "Fetch All", group: groupRemote, shortcut: "Mod+Shift+F", when: hasRepo, run: withRepo(a.FetchAll)},
		{id: "pull", label: "Pull", group: groupRemote, shortcut: "Mod+Shift+Down", when: hasRepo, run: withRepo(a.Pull)},
		{id: "pull-ff", label: "Pull (fast-forward only)", group: groupRemote, when: hasRepo, run: withRepo(func(r string) { a.pull(r, shared.PullFFOnly) })},
		{id: "pull-merge", label: "Pull (merge)", group: groupRemote, when: hasRepo, run: withRepo(func(r string) { a.pull(r, shared.PullMerge) })},
		{id: "pull-rebase", label: "Pull (rebase)", group: groupRemote, when: hasRepo, run: withRepo(func(r string) { a.pull(r, shared.PullRebase) })},
		{id: "push", label: "Push", group: groupRemote, shortcut: "Mod+Shift+Up", when: hasRepo, run: withRepo(func(r string) { a.Push(r, "") })},
		{id: "force-push", label: "Force Push (with lease)", group: groupRemote, when: hasRepo, run: withRepo(func(r string) { a.forcePush(r, a.currentBranch(r)) })},
		{id: "create-pull-request", label: "Create Pull Request…", group: groupRemote, when: hosting, run: withRepo(func(r string) { a.StartPullRequest(r, "", "") })},
		{id: "pull-requests", label: "Pull Requests", group: groupRemote, shortcut: "Mod+Shift+R", when: hasRepo, run: withRepo(a.openInbox)},
		{id: "manage-remotes", label: "Manage Remotes…", group: groupRemote, when: hasRepo, run: withRepo(a.ManageRemotes)},
		{id: "create-branch", label: "Create Branch…", group: groupBranch, shortcut: "Mod+B", when: hasRepo, run: withRepo(func(r string) { a.CreateBranch(r, "") })},
		{id: "clean-up-branches", label: "Clean Up Branches…", group: groupBranch, when: hasRepo, run: withRepo(a.CleanUpBranches)},
		{id: "kept-branches", label: "Branches Never Cleaned Up…", group: groupBranch, when: hasRepo, run: withRepo(a.KeptBranches)},
		{id: "new-worktree", label: "New Worktree…", group: groupBranch, when: hasRepo, run: withRepo(func(r string) { a.NewWorktree(r, "") })},
		{id: "stash", label: "Stash Changes", group: groupStash, shortcut: "Mod+Shift+S", when: hasRepo, run: withRepo(func(r string) { a.Stash(r, false) })},
		{id: "stash-message", label: "Stash Changes with Message…", group: groupStash, when: hasRepo, run: withRepo(func(r string) { a.Stash(r, true) })},
		{id: "pop-stash", label: "Pop Stash", group: groupStash, shortcut: "Mod+Alt+S", when: hasRepo, run: withRepo(func(r string) { a.PopStash(r, 0) })},
		{id: "stage-all", label: "Stage All Changes", group: groupChanges, shortcut: "Mod+Shift+A", when: hasRepo, run: withRepo(a.StageAll)},
		{id: "unstage-all", label: "Unstage All Changes", group: groupChanges, when: hasRepo, run: withRepo(a.UnstageAll)},
		{id: "discard-all", label: "Discard All Changes…", group: groupChanges, when: hasRepo, run: withRepo(a.DiscardAll)},
		{id: "commit", label: "Go to Commit Message", group: groupChanges, when: hasRepo, run: withRepo(func(r string) {
			a.showGraph(r)
			a.selectRow(r, selection{Kind: selectWip})
		})},
		{id: "undo", label: "Undo", group: groupRepository, shortcut: "Mod+Z", when: hasRepo, run: withRepo(a.Undo)},
		{id: "redo", label: "Redo", group: groupRepository, shortcut: "Mod+Shift+Z", when: hasRepo, run: withRepo(a.Redo)},
		{id: "recover-lost-commits", label: "Recover Lost Commits…", group: groupRepository, when: hasRepo, run: withRepo(func(r string) { a.openReflog(r, reflogLost) })},
		{id: "show-reflog", label: "Show Reflog", group: groupRepository, when: hasRepo, run: withRepo(func(r string) { a.openReflog(r, reflogMoves) })},
		{id: "refresh", label: "Refresh", group: groupView, shortcut: "Mod+R", when: hasRepo, run: withRepo(func(r string) {
			a.refresh(r)
			a.loadStatus(r)
		})},
		{id: "show-files", label: "Edit Files", group: groupView, shortcut: "Mod+Shift+E", when: hasRepo, run: withRepo(a.toggleFiles)},
		{id: "toggle-terminal", label: "Switch Between Graph and Terminal", group: groupView, shortcut: "Mod+E", when: hasRepo, run: withRepo(a.toggleTerminal)},
		{id: "view-graph", label: "Show the Graph Only", group: groupView, when: hasRepo, run: withRepo(func(r string) { a.setTerminalView(r, shared.TerminalViewModeGraph) })},
		{id: "view-both", label: "Show the Graph and the Terminal", group: groupView, when: hasRepo, run: withRepo(func(r string) { a.setTerminalView(r, shared.TerminalViewModeBoth) })},
		{id: "view-terminal", label: "Show the Terminal Only", group: groupView, when: hasRepo, run: withRepo(func(r string) { a.setTerminalView(r, shared.TerminalViewModeTerminal) })},
		{id: "terminal-new", label: "New Terminal", group: groupTerminal, shortcut: termSpec("T", false), when: hasTerminals, run: withTerminals(func(r string) { a.newTerminal(r, shared.ShellLauncher) })},
		{id: "terminal-split-right", label: "Split Terminal Right", group: groupTerminal, shortcut: termSpec("D", false), when: terminalShowing, run: withTerminals(func(r string) { a.splitTerminal(r, a.terminalFolder(r), paneAxisRow) })},
		{id: "terminal-split-down", label: "Split Terminal Down", group: groupTerminal, shortcut: termSplitDown(), when: terminalShowing, run: withTerminals(func(r string) { a.splitTerminal(r, a.terminalFolder(r), paneAxisColumn) })},
		{id: "terminal-zoom", label: "Zoom Terminal Pane", group: groupTerminal, shortcut: termSpec("Enter", true), when: terminalShowing, run: withTerminals(a.toggleTermZoom)},
		{id: "terminal-find", label: "Find in Terminal…", group: groupTerminal, when: terminalShowing, run: withTerminals(func(r string) { a.findInTerminal(r) })},
		{id: "terminal-next-pane", label: "Next Terminal Pane", group: groupTerminal, shortcut: termSpec("]", false), when: terminalShowing, run: withTerminals(func(r string) { a.moveTermFocus(r, "next") })},
		{id: "terminal-previous-pane", label: "Previous Terminal Pane", group: groupTerminal, shortcut: termSpec("[", false), when: terminalShowing, run: withTerminals(func(r string) { a.moveTermFocus(r, "previous") })},
		{id: "terminal-next-tab", label: "Next Terminal Tab", group: groupTerminal, when: terminalShowing, run: withTerminals(func(r string) { a.stepTermTab(r, 1) })},
		{id: "terminal-previous-tab", label: "Previous Terminal Tab", group: groupTerminal, when: terminalShowing, run: withTerminals(func(r string) { a.stepTermTab(r, -1) })},
		{id: "terminal-equalize", label: "Equalize Terminal Splits", group: groupTerminal, when: terminalShowing, run: withTerminals(a.equalizeTerms)},
		{id: "terminal-clear", label: "Clear Terminal", group: groupTerminal, when: terminalShowing, run: withTerminals(a.clearTerm)},
		{id: "terminal-close", label: "Close Terminal Pane", group: groupTerminal, when: terminalShowing, run: withTerminals(func(r string) {
			if id := a.terms.currentTerminal(r); id != "" {
				a.closeTerminal(id)
			}
		})},
		{id: "show-graph", label: "Show Graph", group: groupView, when: hasRepo, run: withRepo(a.showGraph)},
		{id: "toggle-left-panel", label: "Toggle Left Panel", group: groupView, shortcut: "Mod+J", run: func() {
			hidden := a.leftHidden
			if a.showingFiles() {
				hidden = a.treeHidden
			}
			hidden.Set(!hidden.Peek())
		}},
		{id: "toggle-right-panel", label: "Toggle Right Panel", group: groupView, shortcut: "Mod+K", run: func() { a.rightHidden.Set(!a.rightHidden.Peek()) }},
		{id: "zoom-in", label: "Zoom In", group: groupView, shortcut: "Mod+=", run: func() { a.zoomStep(1) }},
		{id: "zoom-out", label: "Zoom Out", group: groupView, shortcut: "Mod+-", run: func() { a.zoomStep(-1) }},
		{id: "zoom-reset", label: "Actual Size", group: groupView, shortcut: "Mod+0", run: func() { a.setZoom(1) }},
		{id: "open-in-terminal", label: "Open in External Terminal", group: groupRepository, shortcut: "Mod+Alt+T", when: hasRepo, run: withRepo(a.openInTerminal)},
		{id: "open-in-editor", label: "Open in Editor", group: groupRepository, when: hasRepo, run: withRepo(a.openInEditor)},
		{id: "open-in-finder", label: revealLabel(), group: groupRepository, shortcut: "Mod+Alt+R", when: hasRepo, run: withRepo(a.showInFolder)},
		{id: "git-console", label: "Git Console", group: groupRepository, shortcut: "Ctrl+`", when: hasRepo, run: func() { a.consoleOpen.Set(!a.consoleOpen.Peek()) }},
		{id: "review-work", label: "Review the Work in This Worktree", group: groupRepository, when: hasRepo, run: withRepo(func(r string) { a.openWorkReview(r, r) })},
		{id: "identity", label: "Set Author Identity…", group: groupRepository, when: hasRepo, run: withRepo(func(r string) { a.identityOpen.Set(&r) })},
		{id: "abort-operation", label: "Abort Merge/Rebase/Cherry-pick", group: groupRepository, when: operating, run: withRepo(a.AbortOperation)},
		{id: "continue-operation", label: "Continue Merge/Rebase/Cherry-pick", group: groupRepository, when: operating, run: withRepo(a.ContinueOperation)},
	}
}

// commandByID is the command named id.
func (a *app) commandByID(id string) (command, bool) {
	list := a.commands()
	i := slices.IndexFunc(list, func(c command) bool { return c.id == id })
	if i < 0 {
		return command{}, false
	}
	return list[i], true
}

// runCommand runs a command, when it applies.
func (a *app) runCommand(id string) {
	c, ok := a.commandByID(id)
	if !ok || c.when != nil && !ui.Untrack(c.when) {
		return
	}
	c.run()
}

// showGraph puts the graph back in a repository's tab, closing what shows in its place.
func (a *app) showGraph(repo string) {
	a.closeFiles(repo)
	a.closeDiff(repo)
	a.closeFileView(repo)
	a.closeReflog(repo)
	a.closeInbox(repo)
	a.closeReview(repo)
}

// zoomStep zooms in (1) or out (-1) to the next of zoomSteps.
func (a *app) zoomStep(dir int) {
	cur := a.settings.Peek().Zoom
	if cur == 0 {
		cur = 1
	}
	i := slices.IndexFunc(zoomSteps, func(z float64) bool { return z >= cur-0.001 })
	if i < 0 {
		i = 4
	}
	a.setZoom(zoomSteps[max(0, min(len(zoomSteps)-1, i+dir))])
}

// shortcutKeys are the keys commands' shortcuts use.
var shortcutKeys = map[string]ui.Key{
	"A": ui.KeyA, "B": ui.KeyB, "D": ui.KeyD, "E": ui.KeyE, "F": ui.KeyF, "J": ui.KeyJ, "K": ui.KeyK, "N": ui.KeyN,
	"O": ui.KeyO, "P": ui.KeyP, "R": ui.KeyR, "S": ui.KeyS, "T": ui.KeyT, "W": ui.KeyW, "Z": ui.KeyZ, "0": ui.Key0,
	",": ui.KeyComma, "=": ui.KeyEqual, "-": ui.KeyMinus, "`": ui.KeyBackquote, "[": ui.KeyBracketLeft,
	"]": ui.KeyBracketRight, "Up": ui.KeyUp, "Down": ui.KeyDown, "Tab": ui.KeyTab, "Enter": ui.KeyEnter,
}

// parseShortcut reads "Mod+Shift+S" as MyGo's modifiers and key.
func parseShortcut(spec string) (ui.Modifiers, ui.Key, bool) {
	parts := strings.Split(spec, "+")
	var mods ui.Modifiers
	for _, p := range parts[:len(parts)-1] {
		switch p {
		case "Mod":
			mods |= ui.Cmd
		case "Shift":
			mods |= ui.Shift
		case "Alt":
			mods |= ui.Alt
		case "Ctrl":
			mods |= ui.Ctrl
		default:
			return 0, 0, false
		}
	}
	key, ok := shortcutKeys[parts[len(parts)-1]]
	return mods, key, ok
}

// accelerator is a shortcut as the native menu writes it.
func accelerator(spec string) string {
	if spec == "" {
		return ""
	}
	return strings.ReplaceAll(spec, "Mod+", "CmdOrCtrl+")
}

// shortcutLabel is a shortcut as menus and the palette show it: "⌘⇧S" on macOS, "Ctrl+Shift+S" elsewhere.
func shortcutLabel(spec string) string {
	return shortcutLabelOn(spec, runtime.GOOS)
}

func shortcutLabelOn(spec, goos string) string {
	parts := strings.Split(spec, "+")
	if goos != "darwin" {
		for i, p := range parts {
			if p == "Mod" {
				parts[i] = "Ctrl"
			}
		}
		return strings.Join(parts, "+")
	}
	signs := map[string]string{"Mod": "⌘", "Shift": "⇧", "Alt": "⌥", "Ctrl": "⌃", "Enter": "↩", "Up": "↑", "Down": "↓"}
	var b strings.Builder
	for _, p := range parts {
		if sign, ok := signs[p]; ok {
			b.WriteString(sign)
		} else {
			b.WriteString(p)
		}
	}
	return b.String()
}

// menuCommands are the ids of the commands whose shortcuts the native menu takes.
var menuCommands = map[string]bool{}

// commandShortcuts registers the commands' shortcuts in the window: those the native menu takes (when it is
// installed) are left to it.
func (a *app) commandShortcuts() {
	for _, c := range ui.Untrack(a.commands) {
		if c.shortcut == "" || a.nativeMenu && menuCommands[c.id] {
			continue
		}
		mods, key, ok := parseShortcut(c.shortcut)
		if !ok {
			continue
		}
		id := c.id
		ui.Shortcut(mods, key, func() { a.runCommand(id) })
	}
}

// withShortcut is "Label (⌘X)", with the shortcut of a command.
func (a *app) withShortcut(text, id string) string {
	if c, ok := a.commandByID(id); ok && c.shortcut != "" {
		return text + " (" + shortcutLabel(c.shortcut) + ")"
	}
	return text
}

// termSpec is a terminal command's shortcut: Mod on macOS, as other terminals have it; Ctrl+Shift elsewhere, where Ctrl
// is the shell's.
func termSpec(key string, shift bool) string {
	if runtime.GOOS == "darwin" {
		if shift {
			return "Mod+Shift+" + key
		}
		return "Mod+" + key
	}
	return "Ctrl+Shift+" + key
}

// termSplitDown is Split Down's shortcut: macOS only, Ctrl+Shift+D being Split Right elsewhere.
func termSplitDown() string {
	if runtime.GOOS == "darwin" {
		return "Mod+Shift+D"
	}
	return ""
}
