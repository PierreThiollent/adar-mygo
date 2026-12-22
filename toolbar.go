package main

// The toolbar of a repository's tab: the repository and its branch, undo and redo, pull and push, branch, stash
// and pop, and the tools on the right (src/renderer/src/components/layout/Toolbar.tsx). The actions come with
// their features: until then the buttons show, disabled.

import (
	"slices"
	"strconv"

	"github.com/PierreThiollent/adar-mygo/internal/shared"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	toolbarLook = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Height(toolbarH), s.NoShrink(true), s.Width(s.Fill), s.Padding(0, 10, 0, 18), s.Gap(4), s.Background(tk.Bg2), s.BorderWidth(0, 0, 1, 0), s.BorderColor(tk.Border))
	toolButton  = s.Of(s.Direction(s.Vertical), s.Align(s.Center), s.Justify(s.Center), s.Gap(3), s.MinWidth(48), s.Height(42), s.Padding(0, 6), s.Radius(radius), s.TextColor(tk.Text1), s.FontSize(fsXS), s.Hover(s.Background(tk.Bg3), s.TextColor(tk.Text0)), s.Disabled(s.Opacity(0.4)))
	toolIcon    = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center), s.Width(32), s.Height(32), s.Radius(radius), s.TextColor(tk.Text1), s.Hover(s.Background(tk.Bg3), s.TextColor(tk.Text0)), s.Disabled(s.Opacity(0.4)))
	toolLabel   = s.Of(s.FontSize(10), s.LetterSpacing(0.8), s.TextColor(tk.Text3))
	// toolBadge is a count over a toolbar icon's top right corner.
	toolBadge = s.Of(s.Position(s.Absolute), s.Top(-6), s.Left(14), s.MinWidth(16), s.Height(14), s.Padding(0, 4), s.Radius(7), s.Background(tk.AccentFill), s.TextColor(tk.AccentText), s.Font(fontMono), s.FontSize(9.5), s.FontWeight(s.Bold), s.TextAlign(s.Center))
	// toolCaret is the arrow beside a toolbar button that opens its options.
	toolCaret    = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center), s.Width(16), s.Height(42), s.Radius(radius), s.TextColor(tk.Text2), s.Hover(s.Background(tk.Bg4), s.TextColor(tk.Text0)))
	toolDivider  = s.Of(s.Width(1), s.Height(24), s.MarginX(8), s.Background(tk.Border))
	toolPickName = s.Of(s.FontWeight(s.Semibold), s.FontSize(fsMD), s.TextColor(tk.Text0), s.MaxLines(1), s.MaxWidth(180))
)

// undoMenu is Undo's own menu: the last action, and the reflog for what Undo cannot bring back.
func (a *app) undoMenu(repo string) []menuItem {
	last := menuItem{Label: "Nothing to undo since Adar opened", Disabled: true}
	if l := a.lastLabel(repo, false); l != "" {
		last = menuItem{Label: "Undo: " + l, Icon: "undo-2", OnClick: func() { a.Undo(repo) }}
	}
	return []menuItem{
		last,
		sep,
		{Label: "Recover lost commits…", Icon: "history", OnClick: func() { a.openReflog(repo, reflogLost) }},
	}
}

// toolbar shows the active repository's toolbar.
func (a *app) toolbar() {
	// Its empty room moves the window, as the tab bar's (Electron's -webkit-app-region: drag).
	ui.Row().DragWindow().Style(toolbarLook).Children(func() {
		ui.Row().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Align(s.Center), s.Gap(10)).Children(func() {
			ui.ButtonBase().Label("Repository").Style(s.Radius(radiusSM), s.Padding(2, 4), s.Margin(-2, -4), s.Hover(s.Background(tk.Bg3))).
				Menu(func(m *ui.Menu) { t, _ := a.activeTab(); fillMenu(m, a.repoMenu(t.Path)) }).
				Children(func() { a.picker("REPOSITORY", func() string { t, _ := a.activeTab(); return t.Info.Name }, false) })
			ui.Text("/").Style(s.FontSize(16), s.TextColor(tk.Text3))
			a.branchPicker()
			a.toolbarPullChip()
		})
		ui.Row().Style(s.NoShrink(true), s.Align(s.Center), s.Gap(2)).Children(func() {
			active := func() string { t, _ := a.activeTab(); return t.Path }
			// With nothing to undo, Undo is dim and leads to the commits git still remembers.
			ui.ButtonBase().Style(toolButton, s.Dynamic(func() s.Attr {
				if a.lastLabel(active(), false) == "" {
					return s.Opacity(0.45)
				}
				return s.Of()
			})).Label("Undo").Tooltip(func() string {
				if l := a.lastLabel(active(), false); l != "" {
					return a.withShortcut("Undo: "+l, "undo")
				}
				return "Nothing to undo since Adar opened. Click to recover lost commits"
			}).OnClick(func() {
				if a.lastLabel(active(), false) != "" {
					a.Undo(active())
				} else {
					a.openReflog(active(), reflogLost)
				}
			}).ContextMenu(func(m *ui.Menu) { fillMenu(m, a.undoMenu(active())) }).Children(func() {
				ui.Icon(icon("undo-2")).Style(s.Width(18), s.Height(18))
				ui.Text("Undo")
			})
			toolActionIf("redo-2", "Redo", func() bool { return a.lastLabel(active(), true) != "" }, func() { a.Redo(active()) }).Tooltip(func() string {
				if l := a.lastLabel(active(), true); l != "" {
					return a.withShortcut("Redo: "+l, "redo")
				}
				return "Nothing to redo"
			})
			ui.Box().Style(toolDivider)
			pulling := func() bool { return a.isBusy("pull", active()) || a.isBusy("fetch", active()) }
			pushing := func() bool { return a.isBusy("push", active()) }
			stashing := func() bool { return a.isBusy("stash", active()) }
			ui.Row().Style(s.Align(s.Center)).Children(func() {
				toolBusy("arrow-down-to-line", "Pull", pulling, func() string { _, behind := a.tracking(); return badgeCount(behind) }, nil, func() {
					if !pulling() {
						a.Pull(active())
					}
				}).Tooltip(a.pullTitle)
				ui.ButtonBase().Style(toolCaret).Label("Pull options").Tooltip("Pull options").
					Menu(func(m *ui.Menu) { fillMenu(m, a.pullMenu(active())) }).
					Children(func() { ui.Icon(icon("chevron-down")).Style(s.Width(12), s.Height(12)) })
			})
			toolBusy("arrow-up-from-line", "Push", pushing, func() string { ahead, _ := a.tracking(); return badgeCount(ahead) }, nil, func() {
				if !pushing() {
					a.Push(active(), "")
				}
			}).Tooltip(a.pushTitle)
			ui.Box().Style(toolDivider)
			toolAction("git-branch-plus", "Branch", func() { t, _ := a.activeTab(); a.CreateBranch(t.Path, "") }).Tooltip(a.withShortcut("Create branch", "create-branch"))
			toolBusy("archive", "Stash", stashing, nil, func() bool {
				st := a.status.Get()[active()]
				return len(st.Staged)+len(st.Unstaged)+len(st.Conflicted) > 0
			}, func() {
				if !stashing() {
					a.Stash(active(), false)
				}
			}).Tooltip(func() string {
				st := a.status.Get()[active()]
				if len(st.Staged)+len(st.Unstaged)+len(st.Conflicted) == 0 {
					return "No local changes to stash"
				}
				return a.withShortcut("Stash changes", "stash")
			})
			stashes := func() int { return len(a.refs.Get()[active()].Stashes) }
			toolBusy("archive-restore", "Pop", nil, func() string {
				if n := stashes(); n > 1 {
					return badgeCount(n)
				}
				return ""
			}, func() bool { return stashes() > 0 && !stashing() }, func() { a.PopStash(active(), 0) }).Tooltip(func() string {
				list := a.refs.Get()[active()].Stashes
				if len(list) == 0 {
					return "No stashes"
				}
				return a.withShortcut("Pop stash@{0} — "+list[0].Message, "pop-stash")
			})
			ui.Show(func() bool { return anyPullsOn(a.conns.Get()) }, func() {
				ui.Box().Style(toolDivider)
				toolBusy("inbox", "Reviews", nil, func() string { return badgeCount(needsYou(a.inbox())) }, nil, func() {
					if a.inboxFor.Peek()[active()] {
						a.closeInbox(active())
					} else {
						a.openInbox(active())
					}
				}).Tooltip(func() string {
					switch n := needsYou(a.inbox()); n {
					case 0:
						return "Pull requests of every open repository"
					case 1:
						return "One pull request needs you: waiting for your review or changed since you looked"
					default:
						return strconv.Itoa(n) + " pull requests need you: waiting for your review or changed since you looked"
					}
				})
			})
			// The repository's files, to edit one in Adar; a dot while a file has text that was not saved.
			ui.Box().Style(toolDivider)
			unsaved := func() bool { a.docsRev.Get(); return len(a.unsavedDocs(active())) > 0 }
			ui.ButtonBase().Style(toolButton, s.Dynamic(func() s.Attr {
				if a.showingFiles() {
					return s.Of(s.Background(tk.Bg4), s.TextColor(tk.Text0))
				}
				return s.Of()
			})).Label("Files").Tooltip(func() string {
				if unsaved() {
					return a.withShortcut("Edit this repository’s files (a file has changes that were not saved)", "show-files")
				}
				return a.withShortcut("Edit this repository’s files", "show-files")
			}).OnClick(func() { a.toggleFiles(active()) }).Children(func() {
				ui.Row().Style(s.Height(20), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Icon(icon("file-code-2")).Style(s.Width(18), s.Height(18))
					ui.Show(unsaved, func() {
						ui.Box().Style(s.Position(s.Absolute), s.Top(-2), s.Left(14), s.Width(7), s.Height(7), s.Radius(4), s.Background(tk.Accent))
					})
				})
				ui.Text("Files")
			})
		})
		ui.Row().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Align(s.Center), s.Justify(s.End), s.Gap(4)).Children(func() {
			ui.ButtonBase().Style(toolIcon).Label("Search commits").Tooltip(a.withShortcut("Find commit", "search-commits")).OnClick(func() { a.runCommand("search-commits") }).Children(func() {
				ui.Icon(icon("search")).Style(s.Width(17), s.Height(17))
			})
			a.viewSwitch(a.active.Get)
			ui.ButtonBase().Style(toolIcon, s.Dynamic(func() s.Attr {
				if a.consoleOpen.Get() {
					return s.Of(s.Background(tk.AccentSoft), s.TextColor(tk.Accent))
				}
				return s.Of()
			})).Label("Git console").Tooltip(func() string {
				if a.consoleOpen.Get() {
					return a.withShortcut("Hide Git console", "git-console")
				}
				return a.withShortcut("Show Git console", "git-console")
			}).OnClick(func() { a.consoleOpen.Set(!a.consoleOpen.Peek()) }).Children(func() {
				ui.Icon(icon("terminal")).Style(s.Width(17), s.Height(17))
			})
			ui.ButtonBase().Style(toolIcon).Label("Settings").Tooltip(a.withShortcut("Settings", "settings")).OnClick(func() { a.settingsOpen.Set(true) }).Children(func() {
				ui.Icon(icon("settings")).Style(s.Width(17), s.Height(17))
			})
		})
	})
}

// picker is the repository's or the branch's name under its label.
func (a *app) picker(label string, name func() string, dot bool) {
	ui.Column().Style(s.Gap(2), s.MinWidth(0)).Children(func() {
		ui.Text(label).Style(toolLabel)
		ui.Row().Style(s.Align(s.Center), s.Gap(6), s.MinWidth(0)).Children(func() {
			if dot {
				ui.Box().Style(s.Width(9), s.Height(9), s.Radius(5), s.BorderWidth(2), s.BorderColor(tk.Accent), s.NoShrink(true))
			}
			ui.Text(name).Style(toolPickName)
			ui.Icon(icon("chevron-down")).Style(s.Width(13), s.Height(13), s.TextColor(tk.Text2), s.NoShrink(true))
		})
	})
}

// toolAction is a toolbar button: its icon over its label.
// A nil onClick disables it, until its feature is ported.
func toolAction(iconName, label string, onClick func()) ui.Element {
	b := ui.ButtonBase().Style(toolButton).Label(label)
	if onClick == nil {
		b.Disabled(true)
	} else {
		b.OnClick(onClick)
	}
	b.Children(func() {
		ui.Icon(icon(iconName)).Style(s.Width(18), s.Height(18))
		ui.Text(label)
	})
	return b
}

// toolBusy is a toolbar action whose icon turns to a spinner while busy says so, with a count in a badge (""
// for none) and enabled while enabled says so; nil funcs are never busy, without badge, always enabled.
func toolBusy(iconName, label string, busy func() bool, badge func() string, enabled func() bool, onClick func()) ui.Element {
	is := func(f func() bool) bool { return f != nil && f() }
	b := ui.ButtonBase().Style(toolButton).Label(label).OnClick(onClick)
	if enabled != nil {
		b.Disabled(func() bool { return !enabled() })
	}
	b.Children(func() {
		ui.Row().Style(s.Height(20), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			ui.Show(func() bool { return is(busy) }, func() {
				ui.Spinner().Style(s.Width(18), s.Height(18)).Label(label + "…")
			}, func() {
				ui.Icon(icon(iconName)).Style(s.Width(18), s.Height(18))
			})
			if badge != nil {
				ui.Show(func() bool { return !is(busy) && badge() != "" }, func() {
					ui.Text(badge).Style(toolBadge)
				})
			}
		})
		ui.Text(label)
	})
	return b
}

// pullModeTitles are the pull modes as the toolbar's menu says them.
var pullModeTitles = map[shared.PullMode]string{
	shared.PullMerge:  "Pull (fast-forward if possible)",
	shared.PullFFOnly: "Pull (fast-forward only)",
	shared.PullRebase: "Pull (rebase)",
}

// pullMenu is the menu of Pull's arrow: fetch, pull in a mode, or set the mode Pull uses.
func (a *app) pullMenu(repo string) []menuItem {
	pulling := a.isBusy("pull", repo) || a.isBusy("fetch", repo)
	def := a.settings.Peek().DefaultPullMode
	items := []menuItem{
		{Label: "Fetch All", Icon: "refresh-cw", Shortcut: "⇧⌘F", Disabled: a.isBusy("fetch", repo), OnClick: func() { a.FetchAll(repo) }},
		{Kind: menuSeparator},
	}
	var defaults []menuItem
	for _, m := range pullModes {
		it := menuItem{Label: pullModeTitles[m], Disabled: pulling, OnClick: func() { a.pull(repo, m) }}
		if m == def {
			it.Shortcut = "⇧⌘↓"
		}
		items = append(items, it)
		defaults = append(defaults, menuItem{Label: pullModeTitles[m], Checked: m == def, OnClick: func() { a.update(map[string]any{"defaultPullMode": m}) }})
	}
	return append(items, menuItem{Kind: menuSeparator}, menuItem{Label: "Set Default", Submenu: defaults})
}

// pullTitle is Pull's tooltip: its mode, and how far behind its upstream the branch is.
func (a *app) pullTitle() string {
	title := a.withShortcut(pullModeTitles[a.settings.Get().DefaultPullMode], "pull")
	if _, behind := a.tracking(); behind > 0 {
		if up := a.upstream(); up != "" {
			title += " — " + pluralize(behind, "commit", "commits") + " behind " + up
		}
	}
	return title
}

// pushTitle is Push's tooltip: how far ahead of its upstream the branch is, or that it has none.
func (a *app) pushTitle() string {
	t, _ := a.activeTab()
	refs := a.refs.Get()[t.Path]
	cur := currentBranch(&refs)
	ahead, _ := a.tracking()
	switch {
	case cur != nil && cur.Upstream != "" && ahead > 0:
		return a.withShortcut("Push", "push") + " — " + pluralize(ahead, "commit", "commits") + " ahead of " + cur.Upstream
	case cur != nil && cur.Upstream == "":
		return a.withShortcut("Push", "push") + " — " + cur.Name + " has no upstream yet"
	}
	return a.withShortcut("Push", "push")
}

// upstream is the upstream of the active repository's checked-out branch, "" for none.
func (a *app) upstream() string {
	t, _ := a.activeTab()
	refs := a.refs.Get()[t.Path]
	if cur := currentBranch(&refs); cur != nil {
		return cur.Upstream
	}
	return ""
}

// toolActionIf is a toolbar action enabled while enabled says so.
func toolActionIf(iconName, label string, enabled func() bool, onClick func()) ui.Element {
	return ui.ButtonBase().Style(toolButton).Label(label).Disabled(func() bool { return !enabled() }).OnClick(onClick).Children(func() {
		ui.Icon(icon(iconName)).Style(s.Width(18), s.Height(18))
		ui.Text(label)
	})
}

// branchPickerRow is a row of the branch picker: a header, a local or remote branch, or a note.
type branchPickerRow struct {
	Kind    string // "header", "local", "remote", "empty"
	Label   string
	Ref     shared.Ref
	Indexes []int
}

// branchRows are the picker's rows for a filter: local branches (the checked-out one first), then the remote
// branches no local branch tracks.
func branchRows(refs *shared.RefsResult, query string) []branchPickerRow {
	if refs == nil {
		return []branchPickerRow{{Kind: "empty", Label: "Loading branches…"}}
	}
	locals := slices.Clone(refs.Branches)
	slices.SortStableFunc(locals, func(a, b shared.Ref) int {
		switch {
		case a.IsHead == b.IsHead:
			return 0
		case a.IsHead:
			return -1
		}
		return 1
	})
	tracked := map[string]bool{}
	for _, b := range refs.Branches {
		if b.Upstream != "" {
			tracked[b.Upstream] = true
		}
	}
	var remotes []shared.Ref
	for _, r := range refs.Remotes {
		if !r.IsSymbolic && !tracked[r.Name] {
			remotes = append(remotes, r)
		}
	}
	name := func(r shared.Ref) string { return r.Name }
	localHits := fuzzyFilter(locals, query, name, 1000)
	remoteHits := fuzzyFilter(remotes, query, name, 300)
	out := []branchPickerRow{{Kind: "header", Label: "Local (" + strconv.Itoa(len(refs.Branches)) + ")"}}
	for _, h := range localHits {
		out = append(out, branchPickerRow{Kind: "local", Ref: h.item, Indexes: h.indexes})
	}
	if len(localHits) == 0 {
		label := "No local branches yet"
		if query != "" {
			label = "No matching local branches"
		}
		out = append(out, branchPickerRow{Kind: "empty", Label: label})
	}
	if len(remoteHits) > 0 {
		label := "Remote"
		if query == "" {
			label = "Remote (" + strconv.Itoa(len(remotes)) + " not checked out)"
		}
		out = append(out, branchPickerRow{Kind: "header", Label: label})
		for _, h := range remoteHits {
			out = append(out, branchPickerRow{Kind: "remote", Ref: h.item, Indexes: h.indexes})
		}
	}
	return out
}

var (
	popoverPanel = s.Of(s.Width(340), s.Padding(0), s.Radius(radius), s.Background(tk.Bg1), s.BorderWidth(1), s.BorderColor(tk.BorderStrong))
	popoverRow   = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.Height(28), s.Padding(0, 10), s.Width(s.Fill), s.Radius(radiusSM), s.FontSize(fsSM), s.TextColor(tk.Text1), s.Cursor(s.CursorPointer), s.Hover(s.Background(tk.Bg3), s.TextColor(tk.Text0)))
	popoverHead  = s.Of(s.Height(24), s.Padding(6, 10, 0, 10), s.FontSize(10.5), s.FontWeight(s.Semibold), s.LetterSpacing(0.6), s.TextColor(tk.Text3))
)

// branchPicker is the BRANCH name of the toolbar, which opens the list of branches to check out.
func (a *app) branchPicker() {
	open := ui.NewSignal(false)
	anchor := ui.ButtonBase().Label("Switch branch").Style(s.Radius(radiusSM), s.Padding(2, 4), s.Margin(-2, -4), s.Hover(s.Background(tk.Bg3))).OnClick(func() { open.Set(!open.Peek()) })
	anchor.Children(func() {
		a.picker("BRANCH", func() string { t, _ := a.activeTab(); return headLabel(headOf(t)) }, true)
	})
	ui.Popover(anchor, open, func(panel ui.Element) {
		panel.Style(popoverPanel).Label("Switch branch")
		query := ui.NewSignal("")
		rows := ui.NewMemoFunc(func() []branchPickerRow {
			t, _ := a.activeTab()
			var refs *shared.RefsResult
			if r, ok := a.refs.Get()[t.Path]; ok {
				refs = &r
			}
			return branchRows(refs, query.Get())
		}, deepEqual[[]branchPickerRow])
		choose := func(row branchPickerRow) {
			t, _ := a.activeTab()
			switch row.Kind {
			case "local":
				open.Set(false)
				if !row.Ref.IsHead {
					a.checkout(t.Path, row.Ref.Name)
				}
			case "remote":
				open.Set(false)
				a.checkout(t.Path, row.Ref.FullName)
			}
		}
		ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Padding(8, 10), s.BorderWidth(0, 0, 1, 0), s.BorderColor(tk.Border), s.TextColor(tk.Text2)).Children(func() {
			ui.Icon(icon("search")).Style(s.Width(13), s.Height(13))
			input := ui.TextInput(query).Placeholder("Filter branches…").OnSubmit(func() {
				for _, r := range rows.Peek() {
					if r.Kind == "local" && !r.Ref.IsHead || r.Kind == "remote" {
						choose(r)
						return
					}
				}
			})
			input.Label("Filter branches").Style(s.Grow(1), s.BorderWidth(0), s.Background(s.Transparent), s.Padding(0), s.FontSize(fsSM))
			input.Focus()
		})
		ui.ScrollView().Style(s.MaxHeight(420), s.Padding(4)).Children(func() {
			ui.For(rows, func(r branchPickerRow) string { return r.Kind + ":" + r.Label + r.Ref.FullName }, func(r branchPickerRow) {
				switch r.Kind {
				case "header":
					ui.Text(r.Label).Style(popoverHead)
				case "empty":
					ui.Text(r.Label).Style(s.Padding(6, 10), s.FontSize(fsSM), s.TextColor(tk.Text3))
				default:
					a.branchRow(r, choose)
				}
			})
		})
	}, ui.Placement{Side: ui.SideBottom, Align: s.Start})
}

// branchRow is a branch of the picker: its icon, its name with the letters the filter matched, its tracking.
func (a *app) branchRow(r branchPickerRow, choose func(branchPickerRow)) {
	title := r.Ref.Name
	if r.Ref.Upstream != "" {
		title += " → " + r.Ref.Upstream
	}
	ui.ButtonBase().Style(popoverRow).Label(r.Ref.Name).Tooltip(title).OnClick(func() { choose(r) }).Children(func() {
		iconName := "git-branch"
		switch {
		case r.Kind == "remote":
			iconName = "cloud"
		case r.Ref.IsHead:
			iconName = "check"
		}
		look := s.Of(s.Width(14), s.Height(14), s.NoShrink(true))
		if r.Ref.IsHead {
			look = s.Of(look, s.TextColor(tk.Accent))
		}
		ui.Icon(icon(iconName)).Style(look)
		ui.Row().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
			for _, seg := range highlightSegments(r.Ref.Name, r.Indexes) {
				st := s.Of(s.NoWrap(true))
				if seg.match {
					st = s.Of(st, s.TextColor(tk.Accent), s.FontWeight(s.Semibold))
				}
				if r.Ref.IsHead {
					st = s.Of(st, s.FontWeight(s.Semibold), s.TextColor(tk.Text0))
				}
				ui.Text(seg.text).Style(st)
			}
		})
		if r.Kind == "local" {
			if r.Ref.UpstreamGone {
				ui.Text("gone").Style(s.FontSize(fsXS), s.TextColor(tk.Warning))
			}
			if r.Ref.Ahead != nil && *r.Ref.Ahead > 0 {
				ui.Text("↑"+strconv.Itoa(*r.Ref.Ahead)).Style(s.Font(fontMono), s.FontSize(fsXS), s.TextColor(tk.Text2))
			}
			if r.Ref.Behind != nil && *r.Ref.Behind > 0 {
				ui.Text("↓"+strconv.Itoa(*r.Ref.Behind)).Style(s.Font(fontMono), s.FontSize(fsXS), s.TextColor(tk.Text2))
			}
		}
	})
}

// toolbarPullChip is the checked-out branch's pull request, next to the branch picker.
func (a *app) toolbarPullChip() {
	find := func() *shared.PullRequest {
		t, ok := a.activeTab()
		if !ok {
			return nil
		}
		refs := a.refs.Get()[t.Path]
		cur := currentBranch(&refs)
		if cur == nil {
			return nil
		}
		index, _ := a.pullIndexFor(t.Path)
		return pullForRef(index, *cur)
	}
	ui.DynamicOn(func() pullChipKey { return a.chipKey(a.active.Get(), find()) }, func(k pullChipKey) {
		if k.Number == 0 {
			return
		}
		pr := ui.Untrack(find)
		if pr == nil {
			return
		}
		t, _ := ui.Untrack(func() openTab { t, _ := a.activeTab(); return t }), false
		ui.Row().Style(s.Height(24), s.MarginLeft(2), s.Align(s.Center)).Children(func() {
			news, _ := ui.Untrack(func() pullUpdate { n, _ := a.newsOf(t.Path, *pr); return n }), false
			pullChip(*pr, true, news, func() { a.selectPull(t.Path, pr.Number) })
		})
	})
}

// shouldOfferPullRequest reports whether pushing branch should offer to create a pull request: they are on and
// none is open for it yet.
func (a *app) shouldOfferPullRequest(repo, branch string) bool {
	if !ui.Untrack(func() bool { return a.pullsOnFor(repo) }) {
		return false
	}
	data := a.pulls.Peek()[repo].Data
	if data == nil || branch == data.DefaultBranch {
		return false
	}
	refs := a.refs.Peek()[repo]
	pr, ok := indexPulls(data, &refs).byLocal[branch]
	return !ok || pr.State != shared.PullStateOpen && pr.State != shared.PullStateDraft
}

// viewSwitch is what the tab shows: the graph, the graph with the terminal under it, or the terminal alone.
func (a *app) viewSwitch(repo func() string) {
	ui.Row().Style(s.Align(s.Center), s.Height(28), s.Padding(2), s.Gap(2), s.Radius(radius), s.Background(tk.Bg2), s.BorderWidth(1), s.BorderColor(tk.Border), s.MarginEnd(6)).Label("What this tab shows").Children(func() {
		seg := func(to shared.TerminalViewMode, label, name string, title func() string, extra func()) {
			ui.ButtonBase().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(5), s.Height(22), s.Padding(0, 8), s.Radius(5), s.FontSize(fsSM), s.Cursor(s.CursorPointer), s.Dynamic(func() s.Attr {
				if a.terminalView(repo()) == to {
					return s.Of(s.Background(tk.Bg4), s.TextColor(tk.Text0))
				}
				return s.Of(s.TextColor(tk.Text2), s.Hover(s.TextColor(tk.Text0)))
			})).Label(label).Tooltip(title).OnClick(func() { a.setTerminalView(repo(), to) }).Children(func() {
				ui.Icon(icon(name)).Style(s.Width(14), s.Height(14))
				ui.Text(label)
				if extra != nil {
					extra()
				}
			})
		}
		seg(shared.TerminalViewModeGraph, "Graph", "git-graph", func() string { return "The commit graph" }, nil)
		seg(shared.TerminalViewModeBoth, "Both", "panel-bottom", func() string { return "The graph, with the terminal under it" }, nil)
		seg(shared.TerminalViewModeTerminal, "Terminal", "square-terminal", func() string {
			a.termRev.Get()
			n := ownerCount(a.terms.infos, repo())
			running := "A terminal in this repository"
			if n > 0 {
				running = pluralize(n, "terminal", "terminals") + " running"
			}
			return a.withShortcut(running, "toggle-terminal")
		}, func() {
			// While the terminal is out of sight, what runs there shows here.
			ui.Dynamic(func() {
				a.termRev.Get()
				r := repo()
				n := ownerCount(a.terms.infos, r)
				if a.terminalView(r) != shared.TerminalViewModeGraph || n == 0 {
					return
				}
				if st := ownerState(a.terms.infos, r); st != nil {
					stateDot(*st)
				}
				ui.Text(strconv.Itoa(n)).Style(s.Font(fontMono), s.FontSize(fsXS), s.TextColor(tk.Text2))
			})
		})
	})
}
