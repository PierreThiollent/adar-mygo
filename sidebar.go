package main

// The left panel (src/renderer/src/components/sidebar/LeftPanel.tsx): a filter, then the repository's local
// branches, remotes, tags and stashes as a tree; a click selects the commit a ref points at.

import (
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/PierreThiollent/adar-mygo/internal/shared"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	sbRow     = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.Height(24), s.Width(s.Fill), s.PaddingRight(12), s.FontSize(fsMD), s.TextColor(tk.Text1), s.Hover(s.Background(tk.Bg3)))
	sbSection = s.Of(s.FontSize(fsXS), s.FontWeight(s.Semibold), s.LetterSpacing(0.66), s.TextColor(tk.Text2))
	sbCount   = s.Of(s.FontSize(fsXS), s.TextColor(tk.Text3), s.Font(fontMono))
)

// leftPanel shows the active repository's refs.
func (a *app) leftPanel() {
	filter := ui.NewSignal("")
	ui.Column().Style(s.Height(s.Fill), s.NoShrink(true), s.Width(s.Fill), s.Background(tk.Bg1)).Children(func() {
		ui.Row().Style(s.Padding(8), s.BorderWidth(0, 0, 1, 0), s.BorderColor(tk.Border)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Width(s.Fill), s.Height(26), s.Padding(0, 8), s.Radius(radius), s.BorderWidth(1), s.BorderColor(tk.BorderStrong), s.Background(tk.BgInput), s.TextColor(tk.Text3)).Children(func() {
				ui.Icon(icon("search")).Style(s.Width(13), s.Height(13))
				in := ui.TextInput(filter).Placeholder("Filter")
				in.Label("Filter branches").Style(s.Grow(1), s.BorderWidth(0), s.Background(s.Transparent), s.Padding(0), s.FontSize(fsSM))
			})
		})
		rows := ui.NewMemoFunc(func() []sidebarRow {
			t, ok := a.activeTab()
			if !ok {
				return nil
			}
			refs, ok := a.refs.Get()[t.Path]
			if !ok {
				return nil
			}
			tree := buildTree(refs, t.Info.Remotes, a.sidebarPullsFor(t), a.sidebarWorktreesFor(t.Path, &refs))
			return flattenTree(tree, flattenOptions{filter: filter.Get(), collapsedSections: a.collapsedSections.Get(), folders: a.folders.Get()[t.Path], filterCollapsed: map[string]bool{}})
		}, func(x, y []sidebarRow) bool { return false })
		// The worktrees are read again whenever a branch moves: a commit or a checkout in any of them.
		ui.Watch(func() string {
			t, _ := a.activeTab()
			return t.Path + "\n" + refsKey(a.refs.Get()[t.Path])
		}, func(key, _ string) {
			if repo, _, _ := strings.Cut(key, "\n"); repo != "" {
				a.loadWorktrees(repo)
			}
		})
		ui.List(rows, func(r sidebarRow) string { return r.key }, func(r sidebarRow, _ ui.ListRow) {
			ui.Box().Style(s.Width(s.Fill)).ContextMenu(func(m *ui.Menu) {
				t, _ := a.activeTab()
				fillMenu(m, a.sidebarRowMenu(t, r))
			}).Children(func() { a.sidebarRow(r, filter) })
		}).Label("Branches").Style(s.Grow(1), s.Width(s.Fill), s.PaddingTop(4))
	})
}

// branchColors are a branch's colours: its commit's lane in the graph, so that both show it alike; until the graph has
// that commit, a lane stable for its name, which a local branch shares with its remote one.
func (a *app) branchColors(ref shared.Ref) (line, ink s.Color) {
	lane, ok := a.tipColors.Get()[ref.SHA]
	if !ok {
		name := ref.Name
		if ref.Type == shared.RefTypeRemote {
			name = remoteBranchName(ref)
		}
		lane = laneForString(name)
	}
	return laneColor(lane), laneInk(lane)
}

// sidebarRow is a row of the left panel.
func (a *app) sidebarRow(r sidebarRow, filter *ui.Signal[string]) {
	indent := float64(8 + 14*r.depth)
	chevron := func(open bool) {
		name := "chevron-right"
		if open {
			name = "chevron-down"
		}
		ui.Icon(icon(name)).Style(s.Width(12), s.Height(12), s.NoShrink(true), s.TextColor(tk.Text3))
	}
	label := func(text string, look s.Attr) {
		ui.Row().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
			for _, seg := range splitMatch(text, ui.Untrack(filter.Get)) {
				st := s.Of(look, s.MaxLines(1))
				if seg.match {
					st = s.Of(st, s.TextColor(tk.Accent), s.FontWeight(s.Semibold))
				}
				ui.Text(seg.text).Style(st)
			}
		})
	}
	count := func(n int) {
		if n > 0 {
			ui.Text(strconv.Itoa(n)).Style(sbCount)
		}
	}
	switch r.kind {
	case sidebarKindSection:
		ui.ButtonBase().Label(r.title).Style(sbRow, s.PaddingLeft(8), s.Height(24)).OnClick(func() { a.toggleSection(r.id) }).Children(func() {
			chevron(r.expanded)
			ui.Text(upper(r.title)).Style(sbSection, s.Grow(1))
			count(r.count)
		})
	case sidebarKindFolder, sidebarKindRemote:
		iconName := "folder"
		if r.kind == sidebarKindRemote {
			iconName = "cloud"
		}
		ui.ButtonBase().Label(r.node.label).Style(sbRow, s.PaddingLeft(indent-14)).OnClick(func() { a.toggleFolder(r.node) }).Children(func() {
			chevron(r.expanded)
			ui.Icon(icon(iconName)).Style(s.Width(14), s.Height(14), s.NoShrink(true), s.TextColor(tk.Text2))
			label(r.node.label, s.Of())
			count(r.count)
		})
	case sidebarKindRef:
		ref := *r.node.ref
		// The colours come with the graph, after the row is made.
		inLine := func(look func(line s.Color) s.Attr) s.Attr {
			return s.Dynamic(func() s.Attr { line, _ := a.branchColors(ref); return look(line) })
		}
		inInk := s.Dynamic(func() s.Attr { _, ink := a.branchColors(ref); return s.TextColor(ink) })
		row := ui.ButtonBase().Label(ref.Name).Tooltip(ref.Name).Style(sbRow, s.PaddingLeft(indent)).OnClick(func() { a.revealRef(ref) })
		a.refDragging(row, a.active.Peek(), ref)
		row.Children(func() {
			switch {
			case ref.Type == shared.RefTypeTag:
				ui.Icon(icon("tag")).Style(s.Width(13), s.Height(13), s.NoShrink(true), s.TextColor(tk.RefTag))
			case ref.IsHead:
				ui.Box().Style(s.Width(9), s.Height(9), s.Radius(5), s.NoShrink(true), s.MarginX(2), inLine(func(line s.Color) s.Attr { return s.Background(line) }))
			default:
				ui.Box().Style(s.Width(9), s.Height(9), s.Radius(5), s.NoShrink(true), s.BorderWidth(2), s.MarginX(2), inLine(func(line s.Color) s.Attr { return s.BorderColor(line) }))
			}
			look := s.Of()
			if ref.IsHead {
				look = s.Of(s.FontWeight(s.Semibold), s.TextColor(tk.Text0))
			}
			label(r.node.label, look)
			if ref.Ahead != nil && *ref.Ahead > 0 {
				ui.Text("↑"+strconv.Itoa(*ref.Ahead)).Style(s.Font(fontMono), s.FontSize(fsXS), inInk)
			}
			if ref.Behind != nil && *ref.Behind > 0 {
				ui.Text("↓"+strconv.Itoa(*ref.Behind)).Style(s.Font(fontMono), s.FontSize(fsXS), inInk)
			}
		})
	case sidebarKindStash:
		st := *r.node.stash
		ui.ButtonBase().Label(r.node.label).Tooltip(st.Ref).Style(sbRow, s.PaddingLeft(indent)).OnClick(func() {
			t, _ := a.activeTab()
			a.selectRow(t.Path, selection{Kind: selectStash, Index: st.Index, SHA: st.SHA})
		}).Children(func() {
			ui.Icon(icon("archive")).Style(s.Width(13), s.Height(13), s.NoShrink(true), s.TextColor(tk.RefStash))
			label(r.node.label, s.Of())
		})
	case sidebarKindHead:
		ui.Row().Style(sbRow, s.PaddingLeft(indent)).Children(func() {
			ui.Icon(icon("circle-dot")).Style(s.Width(13), s.Height(13), s.NoShrink(true), s.TextColor(tk.Accent))
			label(r.node.label, s.Of(s.FontWeight(s.Semibold)))
		})
	case sidebarKindPull:
		pr := *r.node.pull
		ui.ButtonBase().Label(r.node.label).Tooltip(pullTitle(pr)).Style(sbRow, s.PaddingLeft(indent)).OnClick(func() {
			t, _ := a.activeTab()
			a.selectPull(t.Path, pr.Number)
		}).Children(func() {
			pullStateIcon(pr.State, 13)
			label(r.node.label, s.Of())
			t, _ := ui.Untrack(func() openTab { t, _ := a.activeTab(); return t }), false
			if news, ok := ui.Untrack(func() pullUpdate { n, _ := a.newsOf(t.Path, pr); return n }), true; ok && news.updated {
				newsDot(news)
			}
			ui.Text(pullRef(pr)).Style(sbCount, s.NoShrink(true))
		})
	case sidebarKindPullPrompt:
		ui.ButtonBase().Label(r.node.label).Style(sbRow, s.PaddingLeft(indent), s.TextColor(tk.Accent)).OnClick(func() {
			t, _ := a.activeTab()
			a.openConnect(t.Path, nil)
		}).Children(func() {
			ui.Icon(icon("git-pull-request")).Style(s.Width(13), s.Height(13), s.NoShrink(true))
			ui.Text(r.node.label).Style(s.MaxLines(1))
		})
	case sidebarKindWorktree:
		t, _ := ui.Untrack(func() openTab { t, _ := a.activeTab(); return t }), false
		a.worktreeRow(t.Path, r, indent, label)
	case sidebarKindHint:
		ui.Text(r.text).Style(s.Height(24), s.PaddingLeft(indent+6), s.FontSize(fsSM), s.TextColor(tk.Text3))
	default:
		ui.Row().Style(sbRow, s.PaddingLeft(indent)).Children(func() { label(r.node.label, s.Of()) })
	}
}

// upper is text in capitals.
func upper(text string) string {
	out := []rune(text)
	for i, r := range out {
		if r >= 'a' && r <= 'z' {
			out[i] = r - 'a' + 'A'
		}
	}
	return string(out)
}

// toggleSection collapses or opens a section of the left panel.
func (a *app) toggleSection(id sectionID) {
	m := map[sectionID]bool{}
	for k, v := range a.collapsedSections.Peek() {
		m[k] = v
	}
	m[id] = !m[id]
	a.collapsedSections.Set(m)
}

// changeFolders changes which folders of a repository are open in the left panel.
func (a *app) changeFolders(repo string, change func(folderChoices) folderChoices) {
	m := maps.Clone(a.folders.Peek())
	m[repo] = change(m[repo])
	a.folders.Set(m)
}

// toggleFolder opens or closes a folder or remote of the left panel.
func (a *app) toggleFolder(node sidebarNode) {
	a.changeFolders(a.active.Peek(), func(f folderChoices) folderChoices { return withToggled(f, node) })
}

// revealRef selects the commit a ref points at.
func (a *app) revealRef(ref shared.Ref) {
	t, _ := a.activeTab()
	a.showGraph(t.Path)
	a.selectRow(t.Path, selection{Kind: selectCommit, SHA: ref.SHA})
	a.revealed.Set(a.revealed.Peek() + 1)
}

// sidebarRowMenu is the context menu of a row of the left panel.
func (a *app) sidebarRowMenu(t openTab, r sidebarRow) []menuItem {
	menus, c := a.sidebarMenus(), a.menuContext(t.Path)
	n := r.node
	switch r.kind {
	case sidebarKindSection:
		if r.id == sectionPulls {
			noun := "pull request"
			if h, ok := repoHosting(t.Info, knownServersOf(a.settings.Peek())); ok {
				noun = pullNoun(h.Provider, false)
			}
			return []menuItem{
				{Label: "Create " + noun + "…", Icon: "git-pull-request", OnClick: func() { a.StartPullRequest(t.Path, "", "") }},
				{Label: "Refresh", Icon: "refresh-cw", OnClick: func() { a.loadPulls(t.Path, true) }},
			}
		}
		items := menus.sectionMenu(c, r.id, a.containerMenu(t.Path, n))
		if r.id == sectionWorktrees && slices.ContainsFunc(a.worktreeLists.Peek()[t.Path], func(w shared.Worktree) bool { return w.Missing }) {
			items = append(items, menuItem{Label: "Forget missing worktrees", Icon: "trash-2", OnClick: func() { a.ForgetMissingWorktrees(t.Path) }})
		}
		return items
	case sidebarKindPull:
		pr := *n.pull
		return []menuItem{
			{Kind: menuHeader, Label: pullRef(pr) + " " + pr.Title},
			{Label: "Check out", Icon: "check", OnClick: func() { a.checkoutPull(t.Path, pr) }},
			{Label: "Open on " + providerName(pr), Icon: "external-link", OnClick: func() { a.OpenURL(pr.URL) }},
			{Kind: menuSeparator},
			{Label: "Copy link", Icon: "copy", OnClick: func() { a.CopyText(pr.URL, "Copied the link to "+pullRef(pr)) }},
			{Label: "Copy branch name", Icon: "copy", OnClick: func() { a.CopyText(pr.HeadRef, "Copied branch name") }},
		}
	case sidebarKindWorktree:
		return a.worktreeMenu(t.Path, *n.worktree, n.merged)
	case sidebarKindRemote:
		return menus.remoteMenu(c, sidebarRemote{name: n.name, url: n.url, refs: collectRefs(n)}, false)
	case sidebarKindFolder:
		return menus.folderMenu(c, n.label, r.expanded, func() { a.toggleFolder(n) }, a.containerMenu(t.Path, n))
	case sidebarKindRef:
		switch {
		case n.ref.Type == shared.RefTypeTag:
			return menus.tagMenu(c, *n.ref)
		case r.section == sectionRemote:
			return menus.remoteBranchMenu(c, *n.ref)
		}
		return menus.localBranchMenu(c, *n.ref)
	case sidebarKindStash:
		return menus.stashMenu(c, *n.stash)
	case sidebarKindSubmodule:
		return menus.submoduleMenu(c, *n.submodule)
	case sidebarKindHead:
		sha := ""
		if n.sha != nil {
			sha = *n.sha
		}
		return menus.headMenu(c, sha)
	}
	return nil
}

// containerMenu is what a section's or folder's menu acts on: the refs below it and its folders.
func (a *app) containerMenu(repo string, n sidebarNode) sidebarContainerMenu {
	folders := collectContainerKeys([]sidebarNode{n}, "")
	if n.kind == sidebarKindSection {
		folders = collectContainerKeys([]sidebarNode{n}, n.id)
	}
	return sidebarContainerMenu{
		refs:         collectRefs(n),
		canExpandAll: len(folders) > 0,
		expandAll: func() {
			a.changeFolders(repo, func(f folderChoices) folderChoices { return withExpanded(f, folders, true) })
		},
		collapseAll: func() {
			a.changeFolders(repo, func(f folderChoices) folderChoices { return withExpanded(f, folders, false) })
		},
	}
}
