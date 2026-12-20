package main

// The commit graph's context menus: commit rows, a multi-selection, ref pills, stash rows, the WIP row and the
// column header. Every change goes through the user-level actions.

import (
	"fmt"
	"strings"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// graphActions are the user-level actions the graph's menus run (actions/git and actions/worktrees).
type graphActions interface {
	Checkout(repo, ref string)
	// CheckoutRef checks a branch out, a remote one by its local branch (made when there is none).
	CheckoutRef(repo string, ref shared.Ref)
	CreateBranch(repo, at string)
	CreateTag(repo, at string)
	CherryPick(repo string, shas []string)
	Revert(repo string, shas []string)
	// Reset moves the current branch to a commit: mode is "soft", "mixed" or "hard".
	Reset(repo, to, mode string)
	// StartInteractiveRebase rebases from base: a commit, or "ROOT" for the whole history.
	StartInteractiveRebase(repo, base string)
	// EditMessage starts editing a commit's message in the details panel.
	EditMessage(repo, sha string)
	Merge(repo, name string)
	Rebase(repo, onto string)
	FastForward(repo, branch, upstream string)
	Pull(repo string)
	// Push pushes branch, the checked-out one when "".
	Push(repo, branch string)
	SetUpstream(repo string, ref shared.Ref)
	RenameBranch(repo string, ref shared.Ref)
	DeleteBranch(repo string, ref shared.Ref)
	DeleteRemoteBranch(repo string, ref shared.Ref)
	PushTag(repo, name string)
	DeleteTag(repo string, ref shared.Ref)
	ApplyStash(repo string, index int)
	PopStash(repo string, index int)
	DropStash(repo string, index int)
	StageAll(repo string)
	UnstageAll(repo string)
	// Stash stashes every change, asking a message first when ask.
	Stash(repo string, ask bool)
	DiscardAll(repo string)
	// SetRefsHidden hides refs (full names) from the graph, or shows them again.
	SetRefsHidden(repo string, refs []string, hidden bool)
	// SetSoloRef shows only one ref's history in the graph, every ref when "".
	SetSoloRef(repo, ref string)
	// CopyText copies text, saying message.
	CopyText(text, message string)
	OpenWorktree(repo, path string)
	RemoveWorktreeAt(repo, path string)
	ForgetMissingWorktrees(repo string)
}

// graphMenus builds the graph's menus over the open tabs.
type graphMenus struct {
	// Tab is the tab of a repository, nil when none is open.
	Tab     func(repo string) *repoTab
	Actions graphActions
	// WorktreeLocked reports whether the worktree at path is locked.
	WorktreeLocked func(repo, path string) bool
	// Settings are the app's settings, and Update changes some (the header's menu).
	Settings func() shared.AppSettings
	Update   func(patch map[string]any)
	// Refresh reads a repository's log again.
	Refresh func(repo string)
}

// refMenu is the menu of a ref pill.
func (g graphMenus) refMenu(repo string, p pill) []menuItem {
	tab := g.tab(repo)
	act := g.Actions
	ref := p.Ref
	copySHA := menuItem{Label: "Copy commit SHA", Icon: "copy", OnClick: func() { act.CopyText(ref.SHA, "Copied commit SHA") }}
	branchHere := menuItem{Label: "Create branch here…", Icon: "git-branch", OnClick: func() { act.CreateBranch(repo, ref.SHA) }}
	switch {
	case p.Kind == pillDetached:
		return []menuItem{{Kind: menuHeader, Label: "HEAD (detached at " + short(ref.SHA) + ")"}, branchHere, copySHA}
	case p.Kind == pillWorktree && p.Worktree != nil:
		w := *p.Worktree
		locked := g.WorktreeLocked != nil && g.WorktreeLocked(repo, w.Path)
		last := menuItem{Label: "Remove worktree…", Icon: "trash", Danger: true, Disabled: locked, OnClick: func() { act.RemoveWorktreeAt(repo, w.Path) }}
		if w.Missing {
			last = menuItem{Label: "Forget missing worktrees", Icon: "trash", OnClick: func() { act.ForgetMissingWorktrees(repo) }}
		}
		return []menuItem{
			{Kind: menuHeader, Label: "HEAD of " + w.Name + " (detached at " + short(ref.SHA) + ")"},
			{Label: "Open in a new tab", Icon: "external-link", Disabled: w.Missing, OnClick: func() { act.OpenWorktree(repo, w.Path) }},
			branchHere, copySHA, {Kind: menuSeparator}, last,
		}
	}
	var refs *shared.RefsResult
	if tab != nil {
		refs = tab.Refs
	}
	cur := currentBranch(refs)
	name := ref.Name
	isLocal := p.Kind == pillBranch
	isCurrent := isLocal && ref.IsHead
	var items []menuItem
	if !isCurrent {
		items = append(items, menuItem{Label: "Checkout " + name, Icon: "crosshair", OnClick: func() { act.CheckoutRef(repo, ref) }})
	}
	if cur != nil && !isCurrent && cur.Name != name {
		items = append(items,
			menuItem{Label: "Merge " + name + " into " + cur.Name, Icon: "git-merge", OnClick: func() { act.Merge(repo, name) }},
			menuItem{Label: "Rebase " + cur.Name + " onto " + name, Icon: "git-pull-request-arrow", OnClick: func() { act.Rebase(repo, name) }})
	}
	if isLocal && ref.Upstream != "" && !ref.UpstreamGone && deref(ref.Behind) > 0 && deref(ref.Ahead) == 0 {
		upstream := ref.Upstream
		items = append(items, menuItem{Label: "Fast-forward " + name + " to " + upstream, Icon: "download", OnClick: func() { act.FastForward(repo, name, upstream) }})
	}
	switch {
	case isCurrent:
		items = append(items, menuItem{Kind: menuSeparator},
			menuItem{Label: "Pull", Icon: "download", OnClick: func() { act.Pull(repo) }},
			menuItem{Label: "Push", Icon: "upload", OnClick: func() { act.Push(repo, "") }})
	case isLocal && hasRemotes(tab):
		items = append(items, menuItem{Kind: menuSeparator}, menuItem{Label: "Push " + name, Icon: "upload", OnClick: func() { act.Push(repo, name) }})
	}
	// The pull requests of the branch and the keep rule come with their features (10 and 4).
	items = append(items, menuItem{Kind: menuSeparator})
	if isLocal {
		items = append(items,
			menuItem{Label: "Set upstream for " + name + "…", Icon: "link-2", OnClick: func() { act.SetUpstream(repo, ref) }},
			menuItem{Label: "Rename " + name + "…", Icon: "pencil", OnClick: func() { act.RenameBranch(repo, ref) }},
			menuItem{Label: "Delete " + name + "…", Icon: "trash", Danger: true, OnClick: func() { act.DeleteBranch(repo, ref) }})
	}
	remoteRefs := p.Remotes
	if p.Kind == pillRemote {
		remoteRefs = []shared.Ref{ref}
	}
	for _, r := range remoteRefs {
		items = append(items, menuItem{Label: "Delete " + r.Name + " from remote…", Icon: "trash", Danger: true, OnClick: func() { act.DeleteRemoteBranch(repo, r) }})
	}
	if p.Kind == pillTag {
		if hasRemotes(tab) {
			items = append(items, menuItem{Label: "Push tag " + name, Icon: "upload", OnClick: func() { act.PushTag(repo, name) }})
		}
		items = append(items, menuItem{Label: "Delete tag " + name + "…", Icon: "trash", Danger: true, OnClick: func() { act.DeleteTag(repo, ref) }})
	}
	what := "branch"
	if p.Kind == pillTag {
		what = "tag"
	}
	items = append(items, menuItem{Kind: menuSeparator}, branchHere,
		menuItem{Label: "Copy " + what + " name", Icon: "copy", OnClick: func() { act.CopyText(name, "Copied "+name) }},
		menuItem{Kind: menuSeparator})
	all := []string{ref.FullName}
	for _, r := range p.Remotes {
		all = append(all, r.FullName)
	}
	items = append(items, menuItem{Label: "Hide " + name + " from graph", Icon: "eye-off", OnClick: func() { act.SetRefsHidden(repo, all, true) }})
	if tab != nil && tab.SoloRef == ref.FullName {
		items = append(items, menuItem{Label: "Un-solo", Icon: "focus", Checked: true, OnClick: func() { act.SetSoloRef(repo, "") }})
	} else {
		items = append(items, menuItem{Label: "Solo " + name, Icon: "focus", OnClick: func() { act.SetSoloRef(repo, ref.FullName) }})
	}
	return items
}

// tab is a repository's open tab, nil when none.
func (g graphMenus) tab(repo string) *repoTab {
	if g.Tab == nil {
		return nil
	}
	return g.Tab(repo)
}

// short is a commit's abbreviated hash.
func short(sha string) string { return sha[:min(7, len(sha))] }

// deref is what n points at, 0 for nil.
func deref(n *int) int {
	if n == nil {
		return 0
	}
	return *n
}

// hasRemotes says whether a tab's repository has remotes.
func hasRemotes(tab *repoTab) bool { return tab != nil && tab.Info != nil && len(tab.Info.Remotes) > 0 }

// currentBranch is the checked-out branch, nil when HEAD is detached or the refs are not read.
func currentBranch(refs *shared.RefsResult) *shared.Ref {
	if refs == nil {
		return nil
	}
	for i, b := range refs.Branches {
		if b.IsHead {
			return &refs.Branches[i]
		}
	}
	return nil
}

// pillIcon is the icon of a pill's entry in a commit's menu.
func pillIcon(p pill) string {
	switch p.Kind {
	case pillRemote:
		return "cloud"
	case pillTag:
		return "tag"
	case pillDetached:
		return "circle-dot"
	case pillWorktree:
		return "folder-git-2"
	}
	if p.IsHead {
		return "check"
	}
	return "monitor"
}

// commitText is a commit's subject and body, as copied.
func commitText(c shared.Commit) string {
	if body := strings.TrimSpace(c.Body); body != "" {
		return c.Subject + "\n\n" + body
	}
	return c.Subject
}

// commitMenu is the menu of a commit row with its pills.
func (g graphMenus) commitMenu(repo string, c shared.Commit, pills []pill) []menuItem {
	tab := g.tab(repo)
	act := g.Actions
	var head *shared.HeadInfo
	switch {
	case tab != nil && tab.Refs != nil:
		head = &tab.Refs.Head
	case tab != nil && tab.Info != nil:
		head = &tab.Info.Head
	}
	headSHA := ""
	if head != nil && head.SHA != nil {
		headSHA = *head.SHA
	}
	isHead := headSHA == c.SHA
	isMerge := len(c.Parents) > 1
	curLabel := "HEAD"
	if tab != nil {
		if b := currentBranch(tab.Refs); b != nil {
			curLabel = b.Name
		}
	}
	var items []menuItem
	if len(pills) > 0 {
		for _, p := range pills[:min(8, len(pills))] {
			items = append(items, menuItem{Label: pillText(p), Icon: pillIcon(p), Submenu: g.refMenu(repo, p)})
		}
		items = append(items, menuItem{Kind: menuSeparator})
	}
	if !isHead || head == nil || !head.Detached {
		items = append(items, menuItem{Label: "Checkout this commit (detached HEAD)", Icon: "crosshair", OnClick: func() { act.Checkout(repo, c.SHA) }})
	}
	items = append(items,
		menuItem{Label: "Create branch here…", Icon: "git-branch", OnClick: func() { act.CreateBranch(repo, c.SHA) }},
		menuItem{Label: "Create tag here…", Icon: "tag", OnClick: func() { act.CreateTag(repo, c.SHA) }},
		menuItem{Kind: menuSeparator})
	if !isHead && headSHA != "" {
		label := "Cherry-pick commit"
		if isMerge {
			label = "Cherry-pick merge commit (mainline 1)"
		}
		items = append(items, menuItem{Label: label, Icon: "cherry", OnClick: func() { act.CherryPick(repo, []string{c.SHA}) }})
	}
	items = append(items, menuItem{Label: "Revert commit", Icon: "undo-2", OnClick: func() { act.Revert(repo, []string{c.SHA}) }})
	if headSHA != "" {
		items = append(items, menuItem{Kind: menuSeparator}, menuItem{Label: "Reset " + curLabel + " to this commit", Icon: "rotate-ccw", Submenu: []menuItem{
			{Label: "Soft — keep all changes staged", OnClick: func() { act.Reset(repo, c.SHA, "soft") }},
			{Label: "Mixed — keep changes unstaged", OnClick: func() { act.Reset(repo, c.SHA, "mixed") }},
			{Label: "Hard — discard all changes", Danger: true, OnClick: func() { act.Reset(repo, c.SHA, "hard") }},
		}})
		inHistory := tab != nil && isAncestor(tab.Commits, c.SHA, headSHA)
		// Messages of commits on the checked-out branch can be edited in place (HEAD or older).
		if isHead || inHistory {
			items = append(items, menuItem{Label: "Edit commit message…", Icon: "pencil", OnClick: func() { act.EditMessage(repo, c.SHA) }})
		}
		// "From here" edits the commits after this one; a root commit has no parent to use as the base, so it
		// gets its own entry that includes it (git rebase -i --root).
		if !isHead && inHistory {
			items = append(items, menuItem{Label: "Interactive rebase " + curLabel + " from here…", Icon: "list-ordered", OnClick: func() { act.StartInteractiveRebase(repo, c.SHA) }})
		}
		if len(c.Parents) == 0 && inHistory {
			items = append(items, menuItem{Label: "Interactive rebase " + curLabel + " from root…", Icon: "list-ordered", OnClick: func() { act.StartInteractiveRebase(repo, "ROOT") }})
		}
	}
	return append(items, menuItem{Kind: menuSeparator},
		menuItem{Label: "Copy commit SHA", Icon: "copy", OnClick: func() { act.CopyText(c.SHA, "Copied commit SHA") }},
		menuItem{Label: "Copy commit message", Icon: "copy", OnClick: func() { act.CopyText(commitText(c), "Copied commit message") }})
}

// multiCommitMenu is the menu of several selected commits.
func (g graphMenus) multiCommitMenu(repo string, shas []string) []menuItem {
	tab := g.tab(repo)
	if tab == nil {
		return nil
	}
	act := g.Actions
	selected := oldestFirst(tab.Commits, shas)
	n := len(selected)
	all := make([]string, n)
	anyMerge := false
	for i, c := range selected {
		all[i] = c.SHA
		anyMerge = anyMerge || len(c.Parents) > 1
	}
	label := fmt.Sprintf("Cherry-pick %d commits", n)
	if anyMerge {
		label += " (merges use mainline 1)"
	}
	items := []menuItem{
		{Kind: menuHeader, Label: fmt.Sprintf("%d commits selected", n)},
		{Label: label, Icon: "cherry", Disabled: n == 0, OnClick: func() { act.CherryPick(repo, all) }},
	}
	// Comparing two commits comes with the diff (feature 3).
	return append(items, menuItem{Kind: menuSeparator},
		menuItem{Label: "Copy commit SHAs", Icon: "copy", OnClick: func() { act.CopyText(strings.Join(all, "\n"), fmt.Sprintf("Copied %d SHAs", n)) }})
}

// stashMenu is the menu of a stash row.
func (g graphMenus) stashMenu(repo string, s shared.Stash) []menuItem {
	act := g.Actions
	return []menuItem{
		{Kind: menuHeader, Label: s.Ref},
		{Label: "Apply stash", Icon: "archive-restore", OnClick: func() { act.ApplyStash(repo, s.Index) }},
		{Label: "Pop stash", Icon: "archive", OnClick: func() { act.PopStash(repo, s.Index) }},
		{Kind: menuSeparator},
		{Label: "Create branch here…", Icon: "git-branch", OnClick: func() { act.CreateBranch(repo, s.BaseSHA) }},
		{Label: "Copy stash message", Icon: "copy", OnClick: func() { act.CopyText(s.Message, "Copied stash message") }},
		{Kind: menuSeparator},
		{Label: "Delete stash…", Icon: "trash", Danger: true, OnClick: func() { act.DropStash(repo, s.Index) }},
	}
}

// wipMenu is the menu of the WIP row.
func (g graphMenus) wipMenu(repo string) []menuItem {
	act := g.Actions
	var unstaged, staged bool
	if tab := g.tab(repo); tab != nil && tab.Status != nil {
		unstaged, staged = len(tab.Status.Unstaged) > 0, len(tab.Status.Staged) > 0
	}
	return []menuItem{
		{Label: "Stage all changes", Icon: "plus", Disabled: !unstaged, OnClick: func() { act.StageAll(repo) }},
		{Label: "Unstage all changes", Icon: "undo-2", Disabled: !staged, OnClick: func() { act.UnstageAll(repo) }},
		{Kind: menuSeparator},
		{Label: "Stash all changes", Icon: "archive", OnClick: func() { act.Stash(repo, false) }},
		{Label: "Stash with message…", Icon: "archive", OnClick: func() { act.Stash(repo, true) }},
		{Kind: menuSeparator},
		{Label: "Discard all unstaged changes…", Icon: "trash", Danger: true, Disabled: !unstaged, OnClick: func() { act.DiscardAll(repo) }},
	}
}

// headerMenu is the menu of the column header.
func (g graphMenus) headerMenu(repo string, resetWidths func()) []menuItem {
	st := g.Settings()
	cols := st.GraphColumns
	toggle := func(key string, on bool) func() {
		return func() {
			next := map[string]any{"author": cols.Author, "date": cols.Date, "sha": cols.SHA}
			next[key] = !on
			g.Update(map[string]any{"graphColumns": next})
		}
	}
	return []menuItem{
		{Kind: menuHeader, Label: "Columns"},
		{Label: "Author", Checked: cols.Author, OnClick: toggle("author", cols.Author)},
		{Label: "Date", Checked: cols.Date, OnClick: toggle("date", cols.Date)},
		{Label: "SHA", Checked: cols.SHA, OnClick: toggle("sha", cols.SHA)},
		{Kind: menuSeparator},
		{Kind: menuHeader, Label: "Show in graph"},
		{Label: "Remote branches", Checked: st.GraphShowRemotes, OnClick: func() {
			g.Update(map[string]any{"graphShowRemotes": !st.GraphShowRemotes})
			if g.Refresh != nil {
				g.Refresh(repo)
			}
		}},
		{Label: "Tags", Checked: st.GraphShowTags, OnClick: func() { g.Update(map[string]any{"graphShowTags": !st.GraphShowTags}) }},
		{Label: "Stashes", Checked: st.GraphShowStashes, OnClick: func() { g.Update(map[string]any{"graphShowStashes": !st.GraphShowStashes}) }},
		{Kind: menuSeparator},
		{Label: "Reset column widths", OnClick: resetWidths},
	}
}
