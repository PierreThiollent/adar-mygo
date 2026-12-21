package main

// The reflog in place of the graph (src/renderer/src/components/reflog/ReflogView.tsx): the lost commits, what no
// branch reaches any more, grouped by what left them behind (a reset, a deleted branch, a detached HEAD; the
// rewritten ones folded away), each group with its way back; or every move of HEAD or of a branch, in words. A
// commit chosen shows in the right panel, with a note saying how it was lost (LostCommitNote.tsx).

import (
	"maps"
	"slices"
	"strconv"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// reflogMode is what the reflog view shows.
type reflogMode string

// The reflog view's modes.
const (
	reflogLost  reflogMode = "lost"
	reflogMoves reflogMode = "moves"
)

// reflogFolded is how many commits a group shows before "N more commits".
const reflogFolded = 5

// loadable is something read from the repository: what was read, whether it is being read, what went wrong.
type loadable[T any] struct {
	data    *T
	loading bool
	err     error
}

// OpenReflog shows the reflog in place of the graph: its lost commits, or every move.
func (a *app) openReflog(repo string, mode reflogMode) {
	a.closeDiff(repo)
	a.closeFiles(repo)
	a.closeFileView(repo)
	m := maps.Clone(a.reflogOpen.Peek())
	m[repo] = mode
	a.reflogOpen.Set(m)
}

// closeReflog puts the graph back.
func (a *app) closeReflog(repo string) {
	if _, ok := a.reflogOpen.Peek()[repo]; !ok {
		return
	}
	m := maps.Clone(a.reflogOpen.Peek())
	delete(m, repo)
	a.reflogOpen.Set(m)
}

// loadLostCommits reads the commits no branch reaches any more, keeping what shows until they come.
func (a *app) loadLostCommits(repo string) {
	set := func(f func(*loadable[shared.LostCommits])) {
		m := maps.Clone(a.lostCommits.Peek())
		l := m[repo]
		f(&l)
		m[repo] = l
		a.lostCommits.Set(m)
	}
	set(func(l *loadable[shared.LostCommits]) { l.loading, l.err = true, nil })
	var lost shared.LostCommits
	var err error
	a.run(func() { lost, err = a.b.LostCommits(repo) }, func() {
		set(func(l *loadable[shared.LostCommits]) {
			l.loading, l.err = false, err
			if err == nil {
				l.data = &lost
			}
		})
	})
}

// lookDeeper finds the commits no reflog remembers either (git fsck).
func (a *app) lookDeeper(repo string) {
	set := func(f func(*loadable[[]shared.DanglingCommit])) {
		m := maps.Clone(a.dangling.Peek())
		l := m[repo]
		f(&l)
		m[repo] = l
		a.dangling.Set(m)
	}
	set(func(l *loadable[[]shared.DanglingCommit]) { l.loading, l.err = true, nil })
	var found []shared.DanglingCommit
	var err error
	a.run(func() { found, err = a.b.FindDanglingCommits(repo) }, func() {
		set(func(l *loadable[[]shared.DanglingCommit]) {
			l.loading, l.err = false, err
			if err == nil {
				l.data = &found
			} else {
				a.toastError(err)
			}
		})
	})
}

// forgetDeeper drops what looking deeper found: the branches moved since, some of it may be on one now.
func (a *app) forgetDeeper(repo string) {
	if a.dangling.Peek()[repo].data == nil {
		return
	}
	m := maps.Clone(a.dangling.Peek())
	delete(m, repo)
	a.dangling.Set(m)
}

// refsKey changes whenever HEAD or a branch moves.
func refsKey(refs shared.RefsResult) string {
	key := ""
	if refs.Head.SHA != nil {
		key = *refs.Head.SHA
	}
	for _, b := range refs.Branches {
		key += "\n" + b.Name + "@" + b.SHA
	}
	return key
}

// reflogKindLabels name what left a group behind.
var reflogKindLabels = map[shared.LostGroupKind]string{
	shared.LostGroupKindReset:     "Reset",
	shared.LostGroupKindDeleted:   "Branch deleted",
	shared.LostGroupKindDetached:  "No branch",
	shared.LostGroupKindRewritten: "Rewritten",
	shared.LostGroupKindOther:     "Left behind",
}

// reflogKindColor is the colour of what left a group behind, and its ink: resets in ember, deleted branches in
// heather, detached HEADs in sun, the rest muted.
func reflogKindColor(kind shared.LostGroupKind) (s.Color, s.Color) {
	switch kind {
	case shared.LostGroupKindReset:
		return tk.Lane5, tk.Lane5Ink
	case shared.LostGroupKindDeleted:
		return tk.Lane4, tk.Lane4Ink
	case shared.LostGroupKindDetached:
		return tk.Lane6, tk.Lane6Ink
	}
	return tk.Text3, tk.Text2
}

// reflogMoveColor is the colour of a move's kind: commits in moss, resets in ember, checkouts in sea, merges and
// pulls in heather, rewrites in sun.
func reflogMoveColor(kind shared.ReflogKind) (s.Color, s.Color) {
	switch kind {
	case "commit":
		return tk.Lane2, tk.Lane2Ink
	case "reset":
		return tk.Lane5, tk.Lane5Ink
	case "checkout":
		return tk.Lane3, tk.Lane3Ink
	case "merge", "pull":
		return tk.Lane4, tk.Lane4Ink
	case "rebase", "amend":
		return tk.Lane6, tk.Lane6Ink
	}
	return tk.Text3, tk.Text2
}

// chip is a small label tinted by a colour.
func chip(label string, color, ink s.Color) {
	ui.Row().Style(s.NoShrink(true), s.Height(20), s.Padding(0, 7), s.Radius(6), s.Align(s.Center), s.Background(color.Alpha(0.14)), s.BorderWidth(1), s.BorderColor(color.Alpha(0.4))).Children(func() {
		ui.Text(label).Style(s.FontSize(fsXS), s.FontWeight(s.Semibold), s.TextColor(ink), s.MaxLines(1))
	})
}

// smallButton is a small button, primary or not.
func smallButton(label, tooltip string, primary bool, onClick func()) {
	var b ui.Element
	if primary {
		b = ui.PrimaryButton(label)
	} else {
		b = ui.Button(label)
	}
	b.Style(s.Height(26), s.Padding(0, 10), s.FontSize(fsSM), s.NoShrink(true)).Tooltip(tooltip).OnClick(onClick)
}

// reflogView is the reflog of a repository in place of the graph.
func (a *app) reflogView(repo string, mode reflogMode) {
	ref := ui.NewSignal("")
	moves := ui.NewSignalFunc(loadable[[]shared.ReflogEntry]{}, func(x, y loadable[[]shared.ReflogEntry]) bool { return false })
	loadMoves := func() {
		r := ref.Peek()
		moves.Set(loadable[[]shared.ReflogEntry]{data: moves.Peek().data, loading: true})
		var list []shared.ReflogEntry
		var err error
		a.run(func() { list, err = a.b.Reflog(repo, r) }, func() {
			if ref.Peek() != r {
				return
			}
			l := loadable[[]shared.ReflogEntry]{err: err}
			if err == nil {
				l.data = &list
			}
			moves.Set(l)
		})
	}
	// Read again whenever HEAD or a branch moves: a restore, a reset, a commit in a terminal.
	ui.Watch(func() string { return refsKey(a.refs.Get()[repo]) }, func(string, string) {
		a.loadLostCommits(repo)
		a.forgetDeeper(repo)
		if mode == reflogMoves {
			loadMoves()
		}
	})
	if mode == reflogMoves {
		ui.Watch(ref.Get, func(_, _ string) { loadMoves() })
	}
	ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Background(tk.Bg0)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(10), s.MinHeight(44), s.NoShrink(true), s.Width(s.Fill), s.Padding(0, 10, 0, 14), s.Background(tk.Bg1), s.BorderWidth(0, 0, 1, 0), s.BorderColor(tk.Border)).Children(func() {
			ui.Icon(icon("history")).Style(s.Width(15), s.Height(15), s.NoShrink(true), s.TextColor(tk.Accent))
			ui.Text("Reflog").Style(s.FontSize(fsMD), s.FontWeight(s.Semibold), s.TextColor(tk.Text0), s.NoShrink(true))
			ui.Row().Style(s.NoShrink(true), s.Height(26), s.Radius(radius), s.BorderWidth(1), s.BorderColor(tk.BorderStrong), s.Background(tk.BgInput), s.Overflow(s.Clip)).Children(func() {
				for i, m := range []reflogMode{reflogLost, reflogMoves} {
					label := "Lost commits"
					if m == reflogMoves {
						label = "Every move"
					}
					look := s.Of(s.Align(s.Center), s.Height(s.Fill), s.Padding(0, 10), s.FontSize(fsSM), s.TextColor(tk.Text1), s.Cursor(s.CursorPointer), s.Hover(s.Background(tk.Bg3), s.TextColor(tk.Text0)))
					if i == 0 {
						look = s.Of(look, s.BorderWidth(0, 1, 0, 0), s.BorderColor(tk.Border))
					}
					if m == mode {
						look = s.Of(look, s.Background(tk.AccentSoft), s.TextColor(tk.Accent), s.FontWeight(s.Semibold), s.Hover(s.Background(tk.AccentSoft), s.TextColor(tk.Accent)))
					}
					ui.ButtonBase().Style(look).Label(label).OnClick(func() { a.openReflog(repo, m) }).Children(func() { ui.Text(label) })
				}
			})
			if mode == reflogMoves {
				ui.ButtonBase().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.NoShrink(true), s.Height(26), s.MaxWidth(220), s.Padding(0, 8), s.Radius(radius), s.BorderWidth(1), s.BorderColor(tk.BorderStrong), s.Background(tk.BgInput), s.Font(fontMono), s.FontSize(fsSM), s.FontWeight(s.Medium), s.Cursor(s.CursorPointer)).
					Label("Whose moves").Menu(func(m *ui.Menu) {
					items := []menuItem{{Label: "HEAD", Checked: ref.Peek() == "", OnClick: func() { ref.Set("") }}}
					for _, b := range a.refs.Peek()[repo].Branches {
						items = append(items, menuItem{Label: b.Name, Checked: ref.Peek() == b.Name, OnClick: func() { ref.Set(b.Name) }})
					}
					fillMenu(m, items)
				}).Children(func() {
					ui.Text(func() string {
						if r := ref.Get(); r != "" {
							return r
						}
						return "HEAD"
					}).Style(s.MaxLines(1), s.Shrink(1))
					ui.Icon(icon("chevron-down")).Style(s.Width(12), s.Height(12), s.NoShrink(true), s.TextColor(tk.Text3))
				})
			}
			if mode == reflogLost {
				ui.Text(func() string {
					data := a.lostCommits.Get()[repo].data
					if data == nil {
						return ""
					}
					shown, rewritten := splitGroups(data.Groups)
					text := pluralize(commitCount(shown), "commit", "commits") + " in " + pluralize(len(shown), "group", "groups")
					if len(rewritten) > 0 {
						text += " · " + strconv.Itoa(commitCount(rewritten)) + " rewritten"
					}
					return text
				}).Style(s.FontSize(fsSM), s.TextColor(tk.Text3), s.MaxLines(1), s.Shrink(1), s.MinWidth(0))
			}
			ui.Box().Style(s.Grow(1))
			searchButton("refresh-cw", "Read the reflog again", func() {
				if mode == reflogLost {
					a.loadLostCommits(repo)
				} else {
					loadMoves()
				}
			})
			searchButton("x", "Close (Esc)", func() { a.closeReflog(repo) })
			ui.Shortcut(0, ui.KeyEscape, func() { a.closeReflog(repo) })
		})
		if mode == reflogLost {
			a.lostList(repo)
		} else {
			a.moveList(repo, moves)
		}
	})
}

// commitCount is how many commits groups hold.
func commitCount(groups []shared.LostGroup) int {
	n := 0
	for _, g := range groups {
		n += len(g.Commits)
	}
	return n
}

// reflogMenu is the menu of a commit of the reflog view.
func (a *app) reflogMenu(repo, sha, subject string, lost, moves bool) []menuItem {
	onto := a.currentBranch(repo)
	ontoLabel := cmpOr(onto, "HEAD")
	items := []menuItem{
		{Kind: menuHeader, Label: shortRev(sha) + " · " + subject},
		{Label: "Create branch here…", Icon: "git-branch-plus", OnClick: func() { a.branchFromLost(repo, sha, subject) }},
		{Label: "Check out (detached)", Icon: "git-commit-horizontal", OnClick: func() { a.Checkout(repo, sha) }},
		{Label: "Cherry-pick onto " + ontoLabel, Icon: "rotate-ccw", Disabled: onto == "", OnClick: func() { a.CherryPick(repo, []string{sha}) }},
	}
	if moves && lost {
		items = append(items, menuItem{Label: "Show in Lost commits", Icon: "history", OnClick: func() { a.openReflog(repo, reflogLost) }})
	}
	if moves {
		items = append(items, sep, menuItem{Label: "Reset " + ontoLabel + " to here", Icon: "undo-2", Danger: true, Submenu: []menuItem{
			{Label: "Soft — keep all changes staged", OnClick: func() { a.Reset(repo, sha, "soft") }},
			{Label: "Mixed — keep changes unstaged", OnClick: func() { a.Reset(repo, sha, "mixed") }},
			{Label: "Hard — discard all changes", Danger: true, OnClick: func() { a.Reset(repo, sha, "hard") }},
		}})
	}
	return append(items, sep, menuItem{Label: "Copy commit SHA", Icon: "copy", OnClick: func() { a.CopyText(sha, "Commit SHA copied") }})
}

// currentBranch is the branch checked out in repo, "" when HEAD is detached.
func (a *app) currentBranch(repo string) string {
	if b := a.refs.Get()[repo].Head.Branch; b != nil {
		return *b
	}
	return ""
}

// selectCommitIn chooses a commit of the reflog view: the right panel shows it.
func (a *app) selectCommitIn(repo, sha string) {
	a.selectRow(repo, selection{Kind: selectCommit, SHA: sha})
}

// lostList is the lost commits, grouped, with what looking deeper found under them.
func (a *app) lostList(repo string) {
	showRewritten := ui.NewSignal(false)
	ui.Dynamic(func() {
		lost := a.lostCommits.Get()[repo]
		switch {
		case lost.data == nil && lost.err == nil:
			ui.Row().Style(s.Grow(1), s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(10), s.TextColor(tk.Text2)).Children(func() {
				ui.Spinner()
				ui.Text("Reading the reflog…")
			})
			return
		case lost.data == nil:
			viewMessage("triangle-alert", "Could not read the reflog", shared.DescribeError(lost.err), nil)
			return
		}
		data := *lost.data
		shown, rewritten := splitGroups(data.Groups)
		ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
			ui.Column().Style(s.Gap(12), s.Padding(14, 16), s.Width(s.Fill)).Children(func() {
				if len(shown) == 0 && len(rewritten) == 0 {
					viewMessage("sparkle", "Nothing lost", "Every commit in the reflog is on a branch or tag.", nil)
				}
				for _, g := range shown {
					a.groupCard(repo, g)
				}
				if len(rewritten) > 0 {
					reflogCard(func() {
						ui.ButtonBase().Style(reflogFold).Label("Rewritten commits").OnClick(func() { showRewritten.Set(!showRewritten.Peek()) }).Children(func() {
							ui.Icon(func() *ui.SVG {
								if showRewritten.Get() {
									return icon("chevron-down")
								}
								return icon("chevron-right")
							}).Style(s.Width(13), s.Height(13), s.TextColor(tk.Text3))
							chip(reflogKindLabels[shared.LostGroupKindRewritten], tk.Text3, tk.Text2)
							ui.Text(rewrittenText(commitCount(rewritten)) + " · their changes live on in the new commits")
						})
					})
					ui.Show(showRewritten.Get, func() {
						for _, g := range rewritten {
							a.groupCard(repo, g)
						}
					})
				}
				a.deeperCard(repo, data)
			})
		})
		ui.Row().Style(s.Align(s.Center), s.Gap(8), s.NoShrink(true), s.Width(s.Fill), s.Padding(9, 16), s.BorderWidth(1, 0, 0, 0), s.BorderColor(tk.Border), s.Background(tk.Bg1), s.FontSize(fsXS), s.TextColor(tk.Text3)).Children(func() {
			note := "From the reflogs of HEAD and every branch."
			if data.ExpireDays != nil {
				note += " Git forgets a lost commit about " + strconv.Itoa(*data.ExpireDays) + " days after it was left behind."
			}
			ui.Text(note).Style(s.Shrink(1), s.MinWidth(0))
			ui.Box().Style(s.Grow(1))
			ui.Dynamic(func() {
				d := a.dangling.Get()[repo]
				if d.loading {
					ui.Row().Style(s.Align(s.Center), s.Gap(6), s.NoShrink(true)).Children(func() {
						ui.Spinner().Style(s.Width(12), s.Height(12))
						ui.Text("Looking through every object…")
					})
					return
				}
				label := "Look deeper…"
				if d.data != nil {
					label = "Look deeper again"
				}
				ui.ButtonBase().Style(s.NoShrink(true), s.TextColor(tk.Link), s.Cursor(s.CursorPointer), s.Hover(s.Underline(true))).Label(label).
					Tooltip("Also find commits no reflog remembers: dropped stashes, branches deleted without being checked out (git fsck)").
					OnClick(func() { a.lookDeeper(repo) }).Children(func() { ui.Text(label) })
			})
		})
	})
}

var reflogFold = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(10), s.Width(s.Fill), s.Padding(9, 12), s.FontSize(fsSM), s.TextColor(tk.Text2), s.Cursor(s.CursorPointer), s.Hover(s.TextColor(tk.Text0)))

// reflogCard is a group's card.
func reflogCard(children func()) {
	ui.Column().Style(s.Width(s.Fill), s.NoShrink(true), s.Radius(10), s.Background(tk.Bg1), s.BorderWidth(1), s.BorderColor(tk.Border), s.Overflow(s.Clip)).Children(children)
}

// groupCard is a group of lost commits: what left them behind, how long git keeps them, the way back.
func (a *app) groupCard(repo string, g shared.LostGroup) {
	open := ui.NewSignal(false)
	reflogCard(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(10), s.Padding(10, 12), s.Width(s.Fill), s.BorderWidth(0, 0, 1, 0), s.BorderColor(tk.Border)).Children(func() {
			color, ink := reflogKindColor(g.Kind)
			chip(reflogKindLabels[g.Kind], color, ink)
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				ui.Text(func() string { return groupTitle(g) + " · " + relativeTime(g.Date, a.now.Get().Unix()) }).Style(s.FontSize(fsMD), s.FontWeight(s.Medium), s.TextColor(tk.Text0)).Tooltip(absoluteTime(g.Date))
				ui.Text(groupDetail(g)).Style(s.FontSize(fsXS), s.TextColor(tk.Text3), s.MaxLines(1))
			})
			if kept := keptText(g.DaysLeft); kept != "" {
				ui.Text(kept).Style(s.FontSize(fsXS), s.TextColor(tk.Text3), s.NoShrink(true))
			}
			branch := ""
			if g.Branch != nil {
				branch = *g.Branch
			}
			if g.Kind == shared.LostGroupKindReset && g.CanMoveBack && branch != "" {
				smallButton("Move "+branch+" back", "Put "+branch+" back where it was before the reset", false, func() { a.moveBranchBack(repo, g) })
			}
			if g.Kind == shared.LostGroupKindDeleted && g.CanRestore && branch != "" {
				smallButton("Restore "+branch, "", true, func() { a.restoreLostBranch(repo, g) })
			} else {
				first := g.Commits[0]
				smallButton("Create branch…", "", g.Kind != shared.LostGroupKindRewritten, func() { a.branchFromLost(repo, first.SHA, first.Subject) })
			}
		})
		ui.Dynamic(func() {
			rows := g.Commits
			if !open.Get() && len(rows) > reflogFolded {
				rows = rows[:reflogFolded]
			}
			for _, c := range rows {
				a.lostRow(repo, string(g.Kind), c.SHA, c.Subject, c.Author, c.Email, c.Date, "")
			}
		})
		if len(g.Commits) > reflogFolded {
			ui.ButtonBase().Style(reflogFold).Label("More commits").OnClick(func() { open.Set(!open.Peek()) }).Children(func() {
				ui.Icon(func() *ui.SVG {
					if open.Get() {
						return icon("chevron-down")
					}
					return icon("chevron-right")
				}).Style(s.Width(13), s.Height(13), s.TextColor(tk.Text3))
				ui.Text(func() string {
					if open.Get() {
						return "Show fewer"
					}
					return strconv.Itoa(len(g.Commits)-reflogFolded) + " more commits"
				})
			})
		}
	})
}

// lostRow is a lost commit: a click chooses it, its menu brings it back.
func (a *app) lostRow(repo, kind, sha, subject, author, email string, date shared.UnixSeconds, note string) {
	selected := func() bool {
		sel := a.selected.Get()[repo]
		return sel.Kind == selectCommit && sel.SHA == sha
	}
	ui.Row().Style(s.Align(s.Center), s.Gap(10), s.Height(34), s.Width(s.Fill), s.Grow(1), s.MinWidth(0), s.Padding(0, 12), s.BorderWidth(0, 0, 1, 0), s.BorderColor(tk.Border), s.FontSize(fsMD), s.TextColor(tk.Text1), s.Cursor(s.CursorPointer), s.Dynamic(func() s.Attr {
		if selected() {
			return s.Of(s.Background(tk.AccentSoft), s.Shadow(s.BoxShadow{X: 2, Color: tk.Accent, Inset: true}))
		}
		return s.Hover(s.Background(tk.Bg3))
	})).OnClick(func() { a.selectCommitIn(repo, sha) }).
		ContextMenu(func(m *ui.Menu) {
			a.selectCommitIn(repo, sha)
			fillMenu(m, a.reflogMenu(repo, sha, subject, true, false))
		}).Children(func() {
		dot, _ := reflogKindColor(shared.LostGroupKind(kind))
		ui.Box().Style(s.Width(9), s.Height(9), s.Radius(5), s.NoShrink(true), s.MarginX(2), s.Background(tk.Bg1), s.BorderWidth(2), s.BorderColor(dot))
		ui.Text(cmpOr(subject, "(no message)")).Style(s.Grow(1), s.MinWidth(0), s.TextColor(tk.Text0), s.MaxLines(1))
		if note != "" {
			ui.Text(note).Style(s.FontSize(fsXS), s.TextColor(tk.Text3), s.NoShrink(true))
		}
		ui.Row().Style(s.Align(s.Center), s.Gap(6), s.NoShrink(true), s.FontSize(fsXS), s.TextColor(tk.Text2)).Children(func() {
			avatar(author, email, 18)
			ui.Text(author).Style(s.MaxLines(1))
		})
		ui.Text(func() string { return relativeTime(date, a.now.Get().Unix()) }).Style(s.Width(76), s.NoShrink(true), s.TextAlign(s.End), s.FontSize(fsXS), s.TextColor(tk.Text3), s.MaxLines(1)).Tooltip(absoluteTime(date))
		ui.Text(shortRev(sha)).Style(s.Width(64), s.NoShrink(true), s.TextAlign(s.End), s.Font(fontMono), s.FontSize(fsXS), s.FontWeight(s.Medium), s.TextColor(tk.Text3))
	})
}

// deeperCard is what looking deeper found that the groups do not show already.
func (a *app) deeperCard(repo string, lost shared.LostCommits) {
	ui.Dynamic(func() {
		d := a.dangling.Get()[repo]
		if d.data == nil {
			return
		}
		known := map[string]bool{}
		for _, g := range lost.Groups {
			for _, c := range g.Commits {
				known[c.SHA] = true
			}
		}
		commits := slices.DeleteFunc(slices.Clone(*d.data), func(c shared.DanglingCommit) bool { return known[c.SHA] })
		reflogCard(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(10), s.Padding(10, 12), s.Width(s.Fill), s.BorderWidth(0, 0, 1, 0), s.BorderColor(tk.Border)).Children(func() {
				chip("Deeper", tk.Text3, tk.Text2)
				title, detail := "Nothing more found", "Every other commit is on a branch, a tag or in a reflog"
				if len(commits) > 0 {
					title = pluralize(len(commits), "more commit", "more commits") + " that no reflog remembers"
					detail = "Dropped stashes, and branches deleted without ever being checked out"
				}
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
					ui.Text(title).Style(s.FontSize(fsMD), s.FontWeight(s.Medium), s.TextColor(tk.Text0), s.MaxLines(1))
					ui.Text(detail).Style(s.FontSize(fsXS), s.TextColor(tk.Text3), s.MaxLines(1))
				})
			})
			for _, c := range commits {
				ui.Row().Style(s.Align(s.Center), s.Width(s.Fill), s.BorderWidth(0, 0, 1, 0), s.BorderColor(tk.Border)).Children(func() {
					note := ""
					if c.Stash {
						note = "dropped stash"
					}
					a.lostRow(repo, "deeper", c.SHA, c.Subject, c.Author, "", c.Date, note)
					ui.Box().Style(s.MarginEnd(10)).Children(func() {
						smallButton("Create branch…", "", false, func() { a.branchFromLost(repo, c.SHA, c.Subject) })
					})
				})
			}
		})
	})
}

// moveList is every move of HEAD or of a branch.
func (a *app) moveList(repo string, moves ui.Reader[loadable[[]shared.ReflogEntry]]) {
	ui.Dynamic(func() {
		l := moves.Get()
		switch {
		case l.data == nil && l.err == nil:
			ui.Row().Style(s.Grow(1), s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(10), s.TextColor(tk.Text2)).Children(func() {
				ui.Spinner()
				ui.Text("Reading the reflog…")
			})
			return
		case l.data == nil:
			viewMessage("triangle-alert", "Could not read the reflog", shared.DescribeError(l.err), nil)
			return
		case len(*l.data) == 0:
			viewMessage("history", "No moves recorded", "git keeps no reflog for this branch.", nil)
			return
		}
		list := *l.data
		lostN := 0
		for _, m := range list {
			if m.Lost {
				lostN++
			}
		}
		grid := func(when, act, what, commit, sha, last func()) {
			cell := func(w float64, grow float64, f func()) {
				look := s.Of(s.Align(s.Center), s.MinWidth(0), s.Height(s.Fill))
				if w > 0 {
					look = s.Of(look, s.Width(w), s.NoShrink(true))
				} else {
					look = s.Of(look, s.Grow(grow), s.Basis(0))
				}
				ui.Row().Style(look).Children(f)
			}
			cell(104, 0, when)
			cell(96, 0, act)
			cell(0, 1.1, what)
			cell(0, 1.3, commit)
			cell(64, 0, sha)
			cell(56, 0, last)
		}
		ui.Row().Style(s.Align(s.Center), s.Gap(14), s.Height(30), s.NoShrink(true), s.Width(s.Fill), s.Padding(0, 16), s.BorderWidth(0, 0, 1, 0), s.BorderColor(tk.Border), s.FontSize(fsXS), s.FontWeight(s.Semibold), s.LetterSpacing(0.7), s.TextColor(tk.Text3)).Children(func() {
			head := func(t string) func() { return func() { ui.Text(t).Style(s.MaxLines(1)) } }
			count := pluralize(len(list), "move", "moves")
			if lostN > 0 {
				count += " · " + strconv.Itoa(lostN) + " lost"
			}
			grid(head("WHEN"), head("ACTION"), head("WHAT HAPPENED"), func() {
				ui.Text("COMMIT").Style(s.MaxLines(1), s.Grow(1))
				ui.Text(count).Style(s.NoShrink(true), s.FontWeight(s.Medium), s.LetterSpacing(0), s.MaxLines(1))
			}, func() {}, func() {})
		})
		chosen := ui.NewSignal(-1)
		ui.Watch(chosen.Get, func(i, _ int) {
			if i >= 0 && i < len(list) {
				a.selectCommitIn(repo, list[i].SHA)
			}
		})
		type move struct {
			i int
			m shared.ReflogEntry
		}
		rows := make([]move, len(list))
		for i, m := range list {
			rows[i] = move{i, m}
		}
		ui.List(rows, func(r move) int { return r.i }, func(r move, _ ui.ListRow) {
			m := r.m
			ui.Row().Style(s.Align(s.Center), s.Gap(14), s.Height(36), s.Width(s.Fill), s.Padding(0, 16), s.BorderWidth(0, 0, 1, 0), s.BorderColor(tk.Border), s.FontSize(fsMD), s.TextColor(tk.Text1), s.Dynamic(func() s.Attr {
				if chosen.Get() == r.i {
					return s.Shadow(s.BoxShadow{X: 2, Color: tk.Accent, Inset: true})
				}
				return s.Of()
			})).ContextMenu(func(menu *ui.Menu) {
				chosen.Set(r.i)
				fillMenu(menu, a.reflogMenu(repo, m.SHA, m.Subject, m.Lost, true))
			}).Children(func() {
				grid(func() {
					ui.Text(relativeTime(m.Date, a.now.Get().Unix())).Style(s.FontSize(fsXS), s.TextColor(tk.Text3), s.MaxLines(1)).Tooltip(absoluteTime(m.Date))
				}, func() {
					color, ink := reflogMoveColor(m.Kind)
					chip(string(m.Kind), color, ink)
				}, func() {
					ui.Text(moveDetail(m)).Style(s.TextColor(tk.Text2), s.MaxLines(1)).Tooltip(m.Detail)
				}, func() {
					ui.Text(m.Subject).Style(s.TextColor(tk.Text0), s.MaxLines(1))
				}, func() {
					ui.Text(shortRev(m.SHA)).Style(s.Font(fontMono), s.FontSize(fsXS), s.FontWeight(s.Medium), s.TextColor(tk.Text3))
				}, func() {
					if m.Lost {
						ui.Row().Style(s.Height(18), s.Padding(0, 6), s.Radius(5), s.Align(s.Center), s.Background(tk.Lane5.Alpha(0.12))).Children(func() {
							ui.Text("lost").Style(s.FontSize(10.5), s.FontWeight(s.Semibold), s.TextColor(tk.Lane5Ink))
						})
					}
				})
			})
		}).Select(chosen).SelectionColor(tk.AccentSoft).SelectionTextColor(tk.Text0).RowHeight(36).Label("Moves").Style(s.Grow(1), s.Width(s.Fill))
	})
}

// lostNote is the note of the right panel on a commit the reflog view shows as lost: what left it behind, how
// long git keeps it, and the way back.
func (a *app) lostNote(repo, sha, subject string) {
	ui.Dynamic(func() {
		if _, open := a.reflogOpen.Get()[repo]; !open {
			return
		}
		var why string
		if lost := a.lostCommits.Get()[repo].data; lost != nil {
			if g := reflogGroupOf(lost.Groups, sha); g != nil {
				why = lostWhy(*g, a.now.Get().Unix()) + lostKept(g.DaysLeft)
			}
		}
		if why == "" {
			if d := a.dangling.Get()[repo].data; d != nil {
				if i := slices.IndexFunc(*d, func(c shared.DanglingCommit) bool { return c.SHA == sha }); i >= 0 {
					why = "No reflog remembers it."
					if (*d)[i].Stash {
						why = "A dropped stash that no reflog remembers."
					}
				}
			}
		}
		if why == "" {
			return
		}
		ui.Column().Style(s.Gap(10), s.Padding(10, 12), s.Radius(radius), s.Background(tk.Lane5.Alpha(0.09)), s.BorderWidth(1), s.BorderColor(tk.Lane5.Alpha(0.35)), s.FontSize(fsSM), s.TextColor(tk.Text1)).Children(func() {
			ui.Row().Style(s.Gap(8)).Children(func() {
				ui.Icon(icon("triangle-alert")).Style(s.Width(14), s.Height(14), s.NoShrink(true), s.MarginTop(2), s.TextColor(tk.Lane5Ink))
				ui.Text("On no branch. "+why).Style(s.Shrink(1), s.MinWidth(0))
			})
			ui.Row().Style(s.Wrap(true), s.Gap(6)).Children(func() {
				smallButton("Create branch here…", "", true, func() { a.branchFromLost(repo, sha, subject) })
				if onto := a.currentBranch(repo); onto != "" {
					smallButton("Cherry-pick onto "+onto, "", false, func() { a.CherryPick(repo, []string{sha}) })
				}
				smallButton("Check out", "", false, func() { a.Checkout(repo, sha) })
			})
		})
	})
}

// lostWhy says what left a lost commit's group behind, and when.
func lostWhy(g shared.LostGroup, now int64) string {
	when := relativeTime(g.Date, now)
	branch := "HEAD"
	if g.Branch != nil {
		branch = *g.Branch
	}
	switch g.Kind {
	case shared.LostGroupKindReset:
		return "Left behind when " + branch + " was reset " + when + "."
	case shared.LostGroupKindDeleted:
		return "It was on " + branch + ", which is deleted; you left it " + when + "."
	case shared.LostGroupKindDetached:
		return "Made on a detached HEAD, left " + when + "."
	case shared.LostGroupKindRewritten:
		how := "rebased"
		if reflogAmend.MatchString(g.Move) {
			how = "amended"
		}
		return "An old version, " + how + " " + when + "."
	}
	return "Left behind " + when + "."
}

// lostKept says how long git keeps a lost commit.
func lostKept(days *int) string {
	switch {
	case days == nil:
		return ""
	case *days <= 0:
		return " Git may forget it at its next cleanup."
	}
	return " Git keeps it " + pluralize(*days, "more day", "more days") + "."
}
