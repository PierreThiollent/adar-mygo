package main

// Worktrees (src/renderer/src/actions/worktrees.tsx, components/modals/NewWorktreeDialog.tsx): each repository's
// list, read again when its branches move; opening one in a tab, in the group of the tab it came from; making one
// for a branch or a new one; removing one (with Undo), locking it, forgetting those whose folder is gone, and
// finishing one whose pull request was merged.

import (
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/PierreThiollent/adar-mygo/internal/shared"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// newWorktreeRequest is the "New worktree" dialog's repository, and the branch it proposes first.
type newWorktreeRequest struct {
	repo, branch string
}

// mainWorktreeOf is the main worktree of a repository tab: the tab's own folder when it is the main one.
func (a *app) mainWorktreeOf(repo string) string {
	if m := a.tabInfo(repo).MainWorktree; m != nil {
		return *m
	}
	return repo
}

// loadWorktrees reads a repository tab's worktrees.
func (a *app) loadWorktrees(repo string) {
	var list []shared.Worktree
	var err error
	a.run(func() { list, err = a.b.Worktrees(repo) }, func() {
		if err != nil {
			return
		}
		m := maps.Clone(a.worktreeLists.Peek())
		m[repo] = list
		a.worktreeLists.Set(m)
	})
}

// reloadWorktrees reads again the worktrees of every open tab of a repository: they share them.
func (a *app) reloadWorktrees(main string) {
	for _, t := range a.tabs.Peek() {
		if t.Path == main || (t.Info.MainWorktree != nil && *t.Info.MainWorktree == main) {
			a.loadWorktrees(t.Path)
		}
	}
}

// sidebarWorktreesFor is the left panel's worktrees of a tab, with the merged pull request of each branch.
func (a *app) sidebarWorktreesFor(repo string, refs *shared.RefsResult) *sidebarWorktrees {
	list, ok := a.worktreeLists.Get()[repo]
	if !ok {
		return nil
	}
	merged := map[string]shared.PullRequest{}
	if data := a.pulls.Get()[repo].Data; data != nil {
		index := indexPulls(data, refs)
		for _, w := range list {
			if w.Branch == nil {
				continue
			}
			if pr, ok := index.byLocal[*w.Branch]; ok && pr.State == shared.PullStateMerged {
				merged[*w.Branch] = pr
			}
		}
	}
	return &sidebarWorktrees{list: list, merged: merged}
}

// OpenWorktree opens a worktree in a tab (or shows its tab), in the group of the tab it was opened from.
func (a *app) OpenWorktree(from, path string) { a.openWorktreeThen(from, path, nil) }

// openWorktreeThen is OpenWorktree, then calls then with the worktree's tab.
func (a *app) openWorktreeThen(from, path string, then func(repo string)) {
	group := ""
	if g := groupOf(a.groupsPeek(), from); g != nil {
		group = g.ID
	}
	a.openRepoThen(path, func(info shared.RepoInfo) {
		if group != "" && groupOf(a.groupsPeek(), info.Path) == nil {
			a.setMembership(info.Path, group)
		}
		if then != nil {
			then(info.Path)
		}
	})
}

// NewWorktree asks for a new worktree, proposing branch first ("" for any).
func (a *app) NewWorktree(repo, branch string) {
	a.newWorktreeFor.Set(&newWorktreeRequest{repo: repo, branch: branch})
}

// createWorktree makes a worktree, then opens it when asked.
func (a *app) createWorktree(repo string, opts shared.AddWorktreeOptions, open bool, done func(error)) {
	var path string
	var err error
	a.run(func() { path, err = a.b.AddWorktree(repo, opts) }, func() {
		done(err)
		if err != nil {
			return
		}
		detail := opts.Branch
		if open {
			detail += " · opened in a new tab"
		}
		a.notify(toastSuccess, "Created worktree "+folderName(path), toastOpts{detail: detail})
		a.loadRefs(repo)
		a.reloadWorktrees(a.mainWorktreeOf(repo))
		if open {
			a.OpenWorktree(repo, path)
		}
	})
}

// worktreeOf is a tab's worktree at path, if it lists one.
func (a *app) worktreeOf(repo, path string) (shared.Worktree, bool) {
	list := a.worktreeLists.Peek()[repo]
	i := slices.IndexFunc(list, func(w shared.Worktree) bool { return w.Path == path })
	if i < 0 {
		return shared.Worktree{}, false
	}
	return list[i], true
}

// RemoveWorktreeAt removes the worktree at path, one of repo's, as the graph names it.
func (a *app) RemoveWorktreeAt(repo, path string) {
	if wt, ok := a.worktreeOf(repo, path); ok {
		a.removeWorktree(repo, wt)
		return
	}
	a.toastError(&shared.AdarError{AdarErrorPayload: shared.AdarErrorPayload{Message: "The worktree " + path + " is no longer there"}})
}

// worktreeChanges says which files of a worktree have changes not committed: "2 files have changes that are not
// committed: a.ts, b.ts."
func worktreeChanges(wt shared.Worktree) string {
	n := deref(wt.Changes)
	more := ""
	if n > len(wt.ChangedFiles) {
		more = " and " + strconv.Itoa(n-len(wt.ChangedFiles)) + " more"
	}
	have := "1 file has"
	if n != 1 {
		have = strconv.Itoa(n) + " files have"
	}
	return have + " changes that are not committed: " + strings.Join(wt.ChangedFiles, ", ") + more + "."
}

// removeWorktree removes a worktree once confirmed, saying what it would lose; Undo brings it back on its branch.
func (a *app) removeWorktree(repo string, wt shared.Worktree) {
	dirty := deref(wt.Changes) > 0
	message := "Its folder " + wt.Path + " is deleted."
	if wt.Branch != nil {
		message += " The branch " + *wt.Branch + " stays, with all its commits."
	}
	if dirty {
		message += "\n\n" + worktreeChanges(wt) + " Removing the worktree loses them."
	}
	label := "Remove"
	if dirty {
		label = "Remove anyway"
	}
	a.confirmAction("Remove worktree "+wt.Name+"?", message, label, true, func() {
		main := a.mainWorktreeOf(repo)
		a.closeTabIfOpen(wt.Path)
		var err error
		a.run(func() { err = a.b.RemoveWorktree(main, wt.Path, shared.ForceOptions{Force: dirty}) }, func() {
			a.reloadWorktrees(main)
			a.loadRefs(main)
			if err != nil {
				a.toastError(err)
				return
			}
			if wt.Branch == nil {
				a.toastSuccess("Removed worktree " + wt.Name)
				return
			}
			branch := *wt.Branch
			a.pushHistory(main, "Remove worktree "+wt.Name, func() error {
				defer a.reloadLater(main)
				_, err := a.b.AddWorktree(main, shared.AddWorktreeOptions{Path: wt.Path, Branch: branch})
				return err
			}, func() error {
				defer a.reloadLater(main)
				return a.b.RemoveWorktree(main, wt.Path, shared.ForceOptions{Force: true})
			})
			a.notify(toastSuccess, "Removed worktree "+wt.Name, toastOpts{detail: branch + " stays", action: "Undo", onAction: func() { a.Undo(main) }})
		})
	})
}

// reloadLater reads a repository's worktrees and refs again on the window's thread, after an undo or a redo.
func (a *app) reloadLater(main string) {
	if a.window == nil {
		return
	}
	a.window.Post(func() {
		a.reloadWorktrees(main)
		a.loadRefs(main)
	})
}

// closeTabIfOpen closes the tab of a folder, if one shows it.
func (a *app) closeTabIfOpen(path string) {
	if slices.ContainsFunc(a.tabs.Peek(), func(t openTab) bool { return t.Path == path }) {
		a.closeTab(path)
	}
}

// setWorktreeLocked locks a worktree, which git then keeps even when its folder is away, or unlocks it.
func (a *app) setWorktreeLocked(repo string, wt shared.Worktree, locked bool) {
	main := a.mainWorktreeOf(repo)
	var err error
	a.run(func() { err = a.b.SetWorktreeLocked(main, wt.Path, locked) }, func() {
		a.reloadWorktrees(main)
		switch {
		case err != nil:
			a.toastError(err)
		case locked:
			a.toastSuccess("Locked " + wt.Name + ": git keeps it even when its folder is away")
		default:
			a.toastSuccess("Unlocked " + wt.Name)
		}
	})
}

// ForgetMissingWorktrees forgets the worktrees whose folder is gone.
func (a *app) ForgetMissingWorktrees(repo string) {
	main := a.mainWorktreeOf(repo)
	var err error
	a.run(func() { err = a.b.PruneWorktrees(main) }, func() {
		a.reloadWorktrees(main)
		a.loadRefs(main)
		if err != nil {
			a.toastError(err)
			return
		}
		a.toastSuccess("Forgot the worktrees whose folder is gone")
	})
}

// finishWorktree, once a worktree's pull request is merged: removes the worktree and deletes its branch here and
// (unless the service did) on the remote, then opens the main folder. Uncommitted changes go only once confirmed.
func (a *app) finishWorktree(repo string, wt shared.Worktree, pr shared.PullRequest) {
	run := func() {
		main := a.mainWorktreeOf(repo)
		data := a.pulls.Peek()[repo].Data
		a.closeTabIfOpen(wt.Path)
		a.OpenWorktree(repo, main)
		var done []string
		var err error
		a.run(func() {
			if err = a.b.RemoveWorktree(main, wt.Path, shared.ForceOptions{Force: deref(wt.Changes) > 0}); err != nil || wt.Branch == nil {
				return
			}
			branch := *wt.Branch
			if a.b.DeleteBranch(main, branch, shared.ForceOptions{Force: true}) == nil {
				done = append(done, branch+" deleted here")
			}
			if data != nil && pr.HeadFork == nil && !data.DeleteBranchOnMerge && a.b.DeleteRemoteBranch(main, data.Remote, pr.HeadRef) == nil {
				done[len(done)-1] = branch + " deleted here and on " + data.Remote
			}
		}, func() {
			a.reloadWorktrees(main)
			a.refresh(main)
			if err != nil {
				a.toastError(err)
				return
			}
			a.notify(toastSuccess, "Removed worktree "+wt.Name, toastOpts{detail: strings.Join(done, " · ")})
		})
	}
	if deref(wt.Changes) == 0 {
		run()
		return
	}
	message := "Its folder " + wt.Path + " is deleted"
	if wt.Branch != nil {
		message += ", and " + *wt.Branch + " with it"
	}
	a.confirmAction("Remove worktree "+wt.Name+"?", message+".\n\n"+worktreeChanges(wt)+" Removing the worktree loses them.", "Remove anyway", true, run)
}

// worktreeMenu is the menu of a worktree of the left panel.
func (a *app) worktreeMenu(repo string, wt shared.Worktree, merged *shared.PullRequest) []menuItem {
	here := wt.IsCurrent
	open := "Open in a new tab"
	if here {
		open = "This tab"
	}
	items := []menuItem{
		{Kind: menuHeader, Label: wt.Name},
		{Label: open, Icon: "external-link", Disabled: here || wt.Missing, OnClick: func() { a.OpenWorktree(repo, wt.Path) }},
		{Label: revealLabel(), Icon: "folder-open", Disabled: wt.Missing, OnClick: func() { a.showInFolder(wt.Path) }},
		{Label: "Open in external terminal", Icon: "square-terminal", Disabled: wt.Missing, OnClick: func() { a.openInTerminal(wt.Path) }},
		{Label: "Review its work", Icon: "scan-eye", Disabled: wt.Missing, OnClick: func() { a.later("Reviewing a worktree's work") }},
		sep,
		{Label: "Copy path", Icon: "copy", OnClick: func() { a.CopyText(wt.Path, "Copied the worktree path") }},
	}
	if wt.IsMain {
		return items
	}
	lock := "Lock (keep it if the folder goes away)"
	if wt.Locked {
		lock = "Unlock"
	}
	items = append(items, menuItem{Label: lock, Icon: "lock", OnClick: func() { a.setWorktreeLocked(repo, wt, !wt.Locked) }}, sep)
	switch {
	case merged != nil && wt.Branch != nil:
		pr := *merged
		items = append(items, menuItem{Label: "Remove worktree and " + *wt.Branch + "…", Icon: "trash-2", Danger: true, OnClick: func() { a.finishWorktree(repo, wt, pr) }})
	case wt.Missing:
		items = append(items, menuItem{Label: "Forget missing worktrees", Icon: "trash-2", OnClick: func() { a.ForgetMissingWorktrees(repo) }})
	default:
		items = append(items, menuItem{Label: "Remove worktree…", Icon: "trash-2", Danger: true, Disabled: here || wt.Locked, OnClick: func() { a.removeWorktree(repo, wt) }})
	}
	return items
}

// worktreeRow is a worktree of the left panel: its folder and its state, then its branch.
func (a *app) worktreeRow(repo string, r sidebarRow, indent float64, label func(string, s.Attr)) {
	wt := *r.node.worktree
	merged := r.node.merged
	tip := wt.Path
	if wt.Branch != nil {
		tip += "\nBranch " + *wt.Branch
	} else {
		tip += "\nDetached HEAD"
	}
	if wt.IsMain {
		tip += "\nThe main folder"
	}
	if wt.Locked {
		tip += "\nLocked"
	}
	ui.Row().Style(sbRow, s.Height(38), s.PaddingLeft(indent+14), s.Cursor(s.CursorPointer)).Tooltip(tip).OnClick(func() {
		if !wt.IsCurrent && !wt.Missing {
			a.OpenWorktree(repo, wt.Path)
		}
	}).Children(func() {
		ui.Icon(icon("folder-git-2")).Style(s.Width(13), s.Height(13), s.NoShrink(true), s.TextColor(tk.Text2))
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4), s.Justify(s.Center)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(6), s.MinWidth(0)).Children(func() {
				look := s.Of()
				switch {
				case wt.IsCurrent:
					look = s.TextColor(tk.Accent)
				case wt.Missing:
					look = s.Of(s.TextColor(tk.Text3), s.Strikethrough(true))
				}
				label(r.node.label, look)
				note := s.Of(s.FontSize(10.5), s.NoShrink(true), s.MarginEnd(4))
				if wt.Locked {
					ui.Icon(icon("lock")).Style(s.Width(11), s.Height(11), s.NoShrink(true), s.TextColor(tk.Text3)).Tooltip("Locked: git keeps it even when its folder is away")
				}
				switch {
				case wt.Missing:
					ui.Text("folder missing").Style(note, s.TextColor(tk.Warning))
				case wt.IsCurrent:
					ui.Text("this tab").Style(note, s.TextColor(tk.Text3))
				case deref(wt.Changes) > 0:
					n := deref(wt.Changes)
					ui.Text("● "+strconv.Itoa(n)).Style(note, s.TextColor(tk.Warning)).Tooltip(pluralize(n, "file has", "files have") + " changes")
				}
			})
			ui.Row().Style(s.Align(s.Center), s.Gap(3), s.MinWidth(0)).Children(func() {
				if merged != nil {
					ui.Row().Style(s.Align(s.Center), s.Gap(3), s.Height(16), s.Padding(0, 5), s.Radius(4), s.Background(tk.Lane4.Alpha(0.14)), s.BorderWidth(1), s.BorderColor(tk.Lane4.Alpha(0.4)), s.TextColor(tk.Lane4Ink)).
						Tooltip(pullRef(*merged) + " " + merged.Title + " was merged: the worktree can go").Children(func() {
						ui.Icon(icon("git-merge")).Style(s.Width(10), s.Height(10))
						ui.Text("merged").Style(s.FontSize(10), s.FontWeight(s.Medium))
					})
					return
				}
				ui.Icon(icon("git-branch")).Style(s.Width(10), s.Height(10), s.NoShrink(true), s.TextColor(tk.Text3))
				branch := "detached HEAD"
				if wt.Branch != nil {
					branch = *wt.Branch
				}
				ui.Text(branch).Style(s.Font(fontMono), s.FontSize(10.5), s.FontWeight(s.Medium), s.TextColor(tk.Text3), s.MaxLines(1))
			})
		})
		switch {
		case wt.Missing:
			searchButton("trash-2", "Forget missing worktrees", func() { a.ForgetMissingWorktrees(repo) })
		case wt.IsCurrent:
		case merged != nil:
			pr := *merged
			ui.ButtonBase().Style(s.NoShrink(true), s.Height(18), s.Padding(0, 6), s.Radius(5), s.Background(tk.Bg3), s.TextColor(tk.Text1), s.FontSize(10.5), s.FontWeight(s.Medium), s.Align(s.Center), s.Cursor(s.CursorPointer), s.Hover(s.Background(tk.Bg4), s.TextColor(tk.Text0))).
				Label("Remove").OnClick(func() { a.finishWorktree(repo, wt, pr) }).Children(func() { ui.Text("Remove") })
		default:
			searchButton("external-link", "Open in a new tab", func() { a.OpenWorktree(repo, wt.Path) })
		}
	})
}

// newWorktreeDialog is "New worktree": another folder of the repository with its own branch checked out, an
// existing branch (local, or a remote one Adar makes a tracking branch for) or a new one from any branch, in a
// folder proposed next to the main one and named after the branch.
func (a *app) newWorktreeDialog() {
	ui.DialogFor(a.newWorktreeFor, func(req *newWorktreeRequest, panel ui.Element) {
		repo := req.repo
		refs := a.refs.Peek()[repo]
		main := a.mainWorktreeOf(repo)
		// Branches free to check out: local ones nobody has checked out, and remote ones without a local branch.
		type choice struct{ label, branch, from string }
		var choices []choice
		taken := map[string]bool{}
		tracked := map[string]bool{}
		head := ""
		for _, b := range refs.Branches {
			taken[b.Name] = true
			if b.Upstream != "" {
				tracked[b.Upstream] = true
			}
			if b.IsHead {
				head = b.Name
			}
			if !b.IsHead && b.Worktree == "" {
				choices = append(choices, choice{label: b.Name, branch: b.Name})
			}
		}
		var bases []string
		for _, b := range refs.Branches {
			bases = append(bases, b.Name)
		}
		for _, r := range refs.Remotes {
			if r.IsSymbolic {
				continue
			}
			bases = append(bases, r.Name)
			if name := remoteBranchName(r); !taken[name] && !tracked[r.Name] {
				choices = append(choices, choice{label: r.Name, branch: name, from: r.Name})
			}
		}
		labels := make([]string, len(choices))
		for i, c := range choices {
			labels[i] = c.label
		}
		initialMode := 0
		if len(choices) == 0 {
			initialMode = 1
		}
		mode := ui.NewSignal(initialMode)
		first := ""
		if len(labels) > 0 {
			first = labels[0]
		}
		if slices.Contains(labels, req.branch) {
			first = req.branch
		}
		picked := ui.NewSignal(first)
		name := ui.NewSignal("")
		initialFrom := cmpOr(head, first)
		if initialFrom == "" && len(bases) > 0 {
			initialFrom = bases[0]
		}
		from := ui.NewSignal(initialFrom)
		folder := ui.NewSignal("")
		edited := ui.NewSignal(false)
		open := ui.NewSignal(true)
		busy := ui.NewSignal(false)
		failure := ui.NewSignal("")
		chosen := func() (choice, bool) {
			i := slices.Index(labels, picked.Get())
			if i < 0 {
				return choice{}, false
			}
			return choices[i], true
		}
		branch := func() string {
			if mode.Get() == 0 {
				c, _ := chosen()
				return c.branch
			}
			return strings.TrimSpace(name.Get())
		}
		// The folder follows the branch until the user types one.
		ui.Watch(branch, func(b, _ string) {
			if !edited.Peek() {
				folder.Set(map[bool]string{true: worktreeFolder(main, b, 1), false: ""}[b != ""])
			}
		})
		nameProblem := func() string {
			n := strings.TrimSpace(name.Get())
			if mode.Get() != 1 || n == "" {
				return ""
			}
			if p := validateRefName(n); p != "" {
				return p
			}
			if taken[n] {
				return "A branch with this name already exists"
			}
			return ""
		}
		ready := func() bool {
			_, ok := chosen()
			return branch() != "" && strings.TrimSpace(folder.Get()) != "" && nameProblem() == "" && (mode.Get() == 1 && from.Get() != "" || mode.Get() == 0 && ok) && !busy.Get()
		}
		submit := func() {
			if !ui.Untrack(ready) {
				return
			}
			opts := shared.AddWorktreeOptions{Path: strings.TrimSpace(folder.Peek()), Branch: ui.Untrack(branch)}
			if mode.Peek() == 1 {
				opts.From = from.Peek()
			} else if c := ui.Untrack(func() choice { c, _ := chosen(); return c }); c.from != "" {
				opts.From, opts.Track = c.from, true
			}
			busy.Set(true)
			failure.Set("")
			a.createWorktree(repo, opts, open.Peek(), func(err error) {
				busy.Set(false)
				if err != nil {
					failure.Set(shared.DescribeError(err))
					return
				}
				a.newWorktreeFor.Set(nil)
			})
		}
		choose := func() {
			var dir string
			var err error
			a.run(func() {
				dir, err = a.b.PickDirectory(shared.PickDirectoryOptions{Title: "Where to put the worktree", DefaultPath: parentFolder(folder.Peek())})
			}, func() {
				switch {
				case err != nil:
					failure.Set(shared.DescribeError(err))
				case dir != "":
					edited.Set(true)
					folder.Set(filepath.Join(dir, cmpOr(folderName(folder.Peek()), "worktree")))
				}
			})
		}
		panel.Label("New worktree").Style(s.Width(560), s.Gap(14))
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Icon(icon("folder-git-2")).Style(s.Width(16), s.Height(16))
			ui.Text("New worktree").Style(s.FontSize(fsLG), s.FontWeight(s.Semibold))
		})
		ui.Text("Another folder of "+cmpOr(a.tabInfo(repo).Name, folderName(main))+" with its own branch checked out, so your work here stays as it is. It shares commits, branches and remotes with this one.").
			Style(s.TextColor(tk.Text1), s.LineHeight(1.45))
		ui.Column().Style(s.Gap(6), s.Width(s.Fill)).Children(func() {
			ui.Text("Branch").Style(fieldLabel)
			ui.Segmented(mode, "Existing branch", "New branch")
		})
		ui.Dynamic(func() {
			if mode.Get() == 0 {
				ui.Column().Style(s.Gap(6), s.Width(s.Fill)).Children(func() {
					if len(labels) > 0 {
						ui.Select(picked, labels).Label("Existing branch").Style(s.Width(s.Fill))
						ui.Text("Local and remote branches. One checked out here or in another worktree is not offered.").Style(fieldHint)
					} else {
						ui.Text("Every branch is checked out somewhere: make a new one.").Style(fieldHint)
					}
				})
				return
			}
			ui.Row().Style(s.Gap(10), s.Width(s.Fill), s.Align(s.Start)).Children(func() {
				ui.Column().Style(s.Gap(6), s.Grow(1), s.Basis(0), s.MinWidth(0)).Children(func() {
					in := ui.TextInput(name).Placeholder("feature/my-change").OnSubmit(submit)
					in.Label("New branch name").Style(s.Width(s.Fill), s.Font(fontMono), s.FontSize(fsSM))
					in.Focus()
					ui.Show(func() bool { return nameProblem() != "" }, func() { ui.Text(nameProblem).Style(fieldError) })
				})
				ui.Column().Style(s.Gap(6), s.Grow(1), s.Basis(0), s.MinWidth(0)).Children(func() {
					ui.Select(from, bases).Label("Start from").Style(s.Width(s.Fill))
				})
			})
		})
		ui.Column().Style(s.Gap(6), s.Width(s.Fill)).Children(func() {
			ui.Text("Folder").Style(fieldLabel)
			ui.Row().Style(s.Gap(8), s.Width(s.Fill), s.Align(s.Center)).Children(func() {
				in := ui.TextInput(folder).Placeholder("Choose a branch first").OnSubmit(submit).OnChange(func() { edited.Set(true) })
				in.Label("Folder").Style(s.Grow(1), s.MinWidth(0), s.Font(fontMono), s.FontSize(fsSM))
				ui.Button("Choose…").OnClick(choose)
			})
			ui.Text("Next to the repository, named after the branch. It must not exist yet.").Style(fieldHint)
		})
		ui.Checkbox(open, "Open it in a new tab, in the same tab group")
		ui.Show(func() bool { return failure.Get() != "" }, func() {
			ui.Text(failure.Get).Style(s.Padding(8, 10), s.Radius(radius), s.Background(tk.WarningSoft), s.TextColor(tk.Warning), s.FontSize(fsSM), s.Width(s.Fill))
		})
		ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
			ui.Button("Cancel").OnClick(func() { a.newWorktreeFor.Set(nil) })
			ui.PrimaryButton("Create worktree").OnClick(submit).Disabled(func() bool { return !ready() })
		})
	})
}
