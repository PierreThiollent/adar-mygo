package main

// The interactive rebase editor in place of the graph (src/renderer/src/components/rebase/RebaseView.tsx): the
// commits from the base to HEAD, newest at the top, each with its action (pick, reword, edit, squash, fixup, drop),
// moved up or down (also with Alt+↑ and Alt+↓), and the messages of rewords and squash groups edited in place.

import (
	"fmt"
	"maps"
	"regexp"
	"strings"

	"github.com/PierreThiollent/adar-mygo/internal/shared"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// rebaseActionColors are the colors of the actions, as the editor's dots.
var rebaseActionColors = map[shared.RebaseAction]s.Color{
	shared.RebasePick:   tk.Success,
	shared.RebaseReword: tk.Info,
	shared.RebaseEdit:   tk.RefStash,
	shared.RebaseSquash: tk.Warning,
	shared.RebaseFixup:  tk.FileConflict,
	shared.RebaseDrop:   tk.Danger,
}

var shaLikeRe = regexp.MustCompile(`^[0-9a-fA-F]{7,40}$`)

// StartInteractiveRebase opens the interactive rebase editor from base ("ROOT" for every commit).
func (a *app) StartInteractiveRebase(repo, base string) {
	if a.isDirty(repo) {
		a.toastWarning("Commit or stash your changes before an interactive rebase.")
		return
	}
	m := maps.Clone(a.rebaseOpen.Peek())
	m[repo] = base
	a.rebaseOpen.Set(m)
}

// closeRebase puts the graph back.
func (a *app) closeRebase(repo string) {
	m := maps.Clone(a.rebaseOpen.Peek())
	delete(m, repo)
	a.rebaseOpen.Set(m)
}

// isDirty reports whether a repository has changes to tracked files, or conflicts.
func (a *app) isDirty(repo string) bool {
	st := a.status.Peek()[repo]
	if len(st.Staged) > 0 || len(st.Conflicted) > 0 {
		return true
	}
	for _, f := range st.Unstaged {
		if f.Status != shared.FileStatusUntracked {
			return true
		}
	}
	return false
}

// rebaseLoad is what the editor read: the commits to rebase, oldest first, and the merges the range holds.
type rebaseLoad struct {
	commits []shared.Commit
	merges  int
}

// rebaseView is the interactive rebase editor of repo from base.
func (a *app) rebaseView(repo, base string) {
	loaded := ui.NewSignal[*rebaseLoad](nil)
	failure := ui.NewSignal("")
	var l rebaseLoad
	var err error
	a.run(func() {
		if l.commits, err = a.b.RebaseCommits(repo, base); err == nil {
			l.merges, err = a.b.RebaseMergeCount(repo, base)
		}
	}, func() {
		if err != nil {
			failure.Set(shared.DescribeError(err))
			return
		}
		loaded.Set(&l)
	})
	ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
		ui.Row().Style(cfHeader).Children(func() {
			ui.Icon(icon("list-ordered")).Style(s.Width(15), s.Height(15), s.NoShrink(true))
			ui.Text("Interactive Rebase:").Style(s.FontWeight(s.Semibold))
			ui.Text(func() string {
				if b := derefString(a.refs.Get()[repo].Head.Branch); b != "" {
					return b
				}
				return "detached HEAD"
			}).Style(credTag, s.Height(20), s.FontSize(fsSM))
			if base == "ROOT" {
				ui.Text("from root").Style(s.TextColor(tk.Text2))
			} else {
				ui.Text("onto").Style(s.TextColor(tk.Text2))
				label := base
				if shaLikeRe.MatchString(base) {
					label = short(base)
				}
				ui.Text(label).Style(s.Font(fontMono), s.FontSize(fsSM), s.TextColor(tk.Text0))
				for _, c := range a.logs.Peek()[repo] {
					if strings.HasPrefix(c.SHA, strings.ToLower(base)) {
						ui.Text(c.Subject).Style(s.TextColor(tk.Text2), s.MaxLines(1), s.Shrink(1))
						break
					}
				}
			}
			ui.Box().Style(s.Grow(1))
			ui.ButtonBase().Label("Close").Tooltip("Close").Style(remotesAction).OnClick(func() { a.closeRebase(repo) }).Children(func() { ui.Icon(icon("x")).Style(s.Width(15), s.Height(15)) })
		})
		ui.Dynamic(func() {
			switch l := loaded.Get(); {
			case failure.Get() != "":
				ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
					ui.Text("Could not load the commits to rebase").Style(s.FontWeight(s.Semibold))
					ui.Text(failure.Peek()).Style(s.TextColor(tk.Text2))
					ui.Button("Back to graph").OnClick(func() { a.closeRebase(repo) })
				})
			case l == nil:
				ui.Box().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() { ui.Spinner() })
			case len(l.commits) == 0:
				ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
					ui.Text("Nothing to rebase").Style(s.FontWeight(s.Semibold))
					ui.Text("There are no commits between the base and HEAD.").Style(s.TextColor(tk.Text2))
					ui.Button("Back to graph").OnClick(func() { a.closeRebase(repo) })
				})
			default:
				a.rebaseEditor(repo, base, *l)
			}
		})
	})
}

// rebaseEditor is the editable todo of a loaded range.
func (a *app) rebaseEditor(repo, base string, l rebaseLoad) {
	entries := ui.NewSignalFunc(initialEntries(l.commits), deepEqual[[]rebaseEntry])
	selected := ui.NewSignal(l.commits[len(l.commits)-1].SHA)
	running := ui.NewSignal(false)
	indexOf := func(sha string) int {
		for i, e := range entries.Peek() {
			if e.commit.SHA == sha {
				return i
			}
		}
		return -1
	}
	move := func(sha string, by int) {
		// The list shows newest first: up on screen is later in the todo.
		if i := indexOf(sha); i >= 0 {
			entries.Set(moveEntry(entries.Peek(), i, i+by))
		}
	}
	drop := func(sha, over string, below bool) {
		from, to := indexOf(sha), indexOf(over)
		if from < 0 || to < 0 || from == to {
			return
		}
		list := entries.Peek()
		before := toDisplayIndex(len(list), to)
		if below {
			before++
		}
		entries.Set(moveEntry(list, from, dropTargetTodoIndex(len(list), from, before)))
		selected.Set(sha)
	}
	issues := func() []rebaseIssue { return validateRebase(entries.Get()) }
	blocked := func() string {
		switch {
		case a.repoStateOf(repo) != shared.RepoOperationStateNone:
			return "Another operation is in progress. Finish or abort it first."
		case a.isDirty(repo):
			return "Commit or stash your changes before starting the rebase."
		case len(issues()) > 0:
			return "Fix the problems above first."
		}
		return ""
	}
	pushed := func() int {
		cur := currentBranch(ui.Untrack(func() *shared.RefsResult { r := a.refs.Get()[repo]; return &r }))
		if cur == nil || cur.Upstream == "" || cur.UpstreamGone || cur.Ahead == nil {
			return 0
		}
		return max(0, len(l.commits)-*cur.Ahead)
	}
	start := func() {
		if running.Peek() {
			return
		}
		if why := blocked(); why != "" {
			a.toastWarning(why)
			return
		}
		todo := buildTodo(entries.Peek())
		before := a.headSHA(repo)
		run := func(flatten bool) {
			running.Set(true)
			a.runOperation(repo, "Rebase completed", func() (shared.OperationResult, error) {
				return a.b.InteractiveRebase(repo, base, todo, shared.InteractiveRebaseOptions{FlattenMerges: flatten})
			}, func() {
				a.recordRebase(repo, before)
			})
			a.closeRebase(repo)
		}
		if l.merges == 0 {
			run(false)
			return
		}
		a.confirmAction(fmt.Sprintf("Flatten %s?", pluralize(l.merges, "merge commit", "merge commits")), rebaseMergeMessage(l.merges), "Flatten and rebase", true, func() { run(true) })
	}
	cancel := func() {
		if !isModified(entries.Peek(), l.commits) {
			a.closeRebase(repo)
			return
		}
		a.confirmAction("Discard rebase plan?", "Your changes to the commit list are lost. The branch is not modified.", "Discard", true, func() { a.closeRebase(repo) })
	}
	ui.Shortcut(ui.Alt, ui.KeyUp, func() { move(selected.Peek(), 1) })
	ui.Shortcut(ui.Alt, ui.KeyDown, func() { move(selected.Peek(), -1) })
	ui.Shortcut(ui.Cmd, ui.KeyEnter, start)

	ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
		notice := func(text func() string, warn bool) {
			color := tk.Danger
			if warn {
				color = tk.Warning
			}
			ui.Row().Style(s.Gap(8), s.Align(s.Start), s.Padding(8, 12), s.Width(s.Fill), s.Background(color.Alpha(0.1)), s.BorderWidth(0, 0, 1, 0), s.BorderColor(color.Alpha(0.3)), s.FontSize(fsSM)).Children(func() {
				ui.Icon(icon("triangle-alert")).Style(s.Width(14), s.Height(14), s.TextColor(color), s.NoShrink(true))
				ui.Text(text).Style(s.Shrink(1), s.LineHeight(1.45))
			})
		}
		if l.merges > 0 {
			notice(func() string {
				return "Merge commits will be flattened. " + rebaseMergeMessage(l.merges) + " The merges are not listed below."
			}, false)
		}
		ui.Show(func() bool { return a.repoStateOf(repo) != shared.RepoOperationStateNone }, func() {
			notice(func() string {
				return "Another operation is in progress. Finish or abort it before starting an interactive rebase."
			}, false)
		})
		ui.Show(func() bool { return a.repoStateOf(repo) == shared.RepoOperationStateNone && a.isDirty(repo) }, func() {
			notice(func() string { return "You have uncommitted changes. Commit or stash them before starting the rebase." }, false)
		})
		ui.Show(func() bool { return pushed() > 0 }, func() {
			notice(func() string {
				n := pushed()
				verb := "were"
				if n == 1 {
					verb = "was"
				}
				return pluralize(n, "commit", "commits") + " in this range " + verb + " already pushed. Rewriting them will require a force push."
			}, true)
		})
		ui.Row().Style(grHeader, s.Gap(8), s.Padding(0, 12)).Children(func() {
			ui.Text("ACTION").Style(s.Width(118), s.NoShrink(true))
			ui.Text("COMMIT").Style(s.Width(70), s.NoShrink(true))
			ui.Text("MESSAGE").Style(s.Grow(1))
			ui.Text("AUTHOR").Style(s.Width(140), s.NoShrink(true))
		})
		ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
			ui.Column().Style(s.Width(s.Fill)).Children(func() {
				// Newest first: the reverse of the todo.
				order := ui.NewMemoFunc(func() []string {
					list := entries.Get()
					out := make([]string, len(list))
					for i, e := range list {
						out[toDisplayIndex(len(list), i)] = e.commit.SHA
					}
					return out
				}, func(x, y []string) bool { return strings.Join(x, " ") == strings.Join(y, " ") })
				ui.For(order, func(sha string) string { return sha }, func(sha string) {
					a.rebaseRow(sha, entries, selected, move, drop)
				})
			})
		})
		ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.Padding(8, 12), s.Width(s.Fill), s.NoShrink(true), s.BorderWidth(1, 0, 0, 0), s.BorderColor(tk.Border), s.Background(tk.Bg1), s.FontSize(fsSM)).Children(func() {
			ui.Column().Style(s.Gap(2), s.Shrink(1)).Children(func() {
				ui.Row().Style(s.Gap(8)).Children(func() {
					ui.Text(func() string { return summarizeRebase(entries.Get()) }).Style(s.FontWeight(s.Semibold))
					ui.Text(func() string {
						return "→ " + pluralize(resultCount(entries.Get()), "commit", "commits") + " after rebase"
					}).Style(s.TextColor(tk.Text2))
				})
				ui.Text(func() string {
					var global []string
					for _, i := range issues() {
						if i.index == nil {
							global = append(global, i.message)
						}
					}
					return strings.Join(global, " ")
				}).Style(s.TextColor(tk.Danger))
			})
			ui.Box().Style(s.Grow(1))
			ui.Button("Reset").Disabled(func() bool { return running.Get() || !isModified(entries.Get(), l.commits) }).OnClick(func() { entries.Set(initialEntries(l.commits)) })
			ui.Button("Cancel").Disabled(running.Get).OnClick(cancel)
			ui.PrimaryButton("Start Rebase").Tooltip("Start the rebase (⌘Enter)").Disabled(func() bool { return running.Get() || blocked() != "" }).OnClick(start)
		})
	})
}

// rebaseMergeMessage says what flattening merges loses.
func rebaseMergeMessage(n int) string {
	these := fmt.Sprintf("This range contains %d merge commits", n)
	if n == 1 {
		these = "This range contains a merge commit"
	}
	return these + ". An interactive rebase replays only the regular commits listed here: the history becomes linear and any change made in the merge itself (conflict resolutions, fixes added while merging) is lost."
}

// draggedRebaseRow is a commit dragged in the editor.
type draggedRebaseRow struct{ sha string }

// rebaseRow is a commit of the editor: its action, its commit, its message (edited in place for a reword, or for
// a squash group on its head), and its author. It is dragged above or below another one.
func (a *app) rebaseRow(sha string, entries *ui.Signal[[]rebaseEntry], selected *ui.Signal[string], move func(string, int), drop func(sha, over string, below bool)) {
	index := func() int {
		for i, e := range entries.Get() {
			if e.commit.SHA == sha {
				return i
			}
		}
		return -1
	}
	entry := func() rebaseEntry { return entries.Get()[index()] }
	c := ui.Untrack(entry).commit
	issue := func() string {
		i := index()
		for _, is := range validateRebase(entries.Get()) {
			if is.index != nil && *is.index == i {
				return is.message
			}
		}
		return ""
	}
	setAct := func(act shared.RebaseAction) {
		if i := index(); i >= 0 {
			entries.Set(setAction(entries.Peek(), i, act))
		}
	}
	var row ui.Element
	// edge is the side a dragged commit would land on: above (-1), below (1), or 0 for none.
	edge := ui.NewSignal(0)
	sideOf := func(at ui.Point) int {
		_, y, ok := row.WindowToLocal(at.X, at.Y)
		switch {
		case !ok:
			return 0
		case y > row.Bounds().H/2:
			return 1
		}
		return -1
	}
	ui.Column().Ref(&row).Style(s.Width(s.Fill), s.BorderWidth(0, 0, 1, 0), s.BorderColor(tk.Border), s.Dynamic(func() s.Attr {
		if selected.Get() == sha {
			return s.Background(tk.AccentSoft)
		}
		return s.Of()
	})).OnClick(func() { selected.Set(sha) }).
		Drag(draggedRebaseRow{sha}).
		OnDragOver(func(_ draggedRebaseRow, over bool) {
			if !over {
				edge.Set(0)
			}
		}).
		OnDragMove(func(from draggedRebaseRow, at ui.Point) {
			if from.sha != sha {
				edge.Set(sideOf(at))
			}
		}).
		OnDrop(func(from draggedRebaseRow, at ui.Point) {
			edge.Set(0)
			if side := sideOf(at); side != 0 {
				drop(from.sha, sha, side > 0)
			}
		}).Children(func() {
		ui.Show(func() bool { return edge.Get() != 0 }, func() {
			ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Height(2), s.Background(tk.Accent), s.Dynamic(func() s.Attr {
				if edge.Get() < 0 {
					return s.Top(0)
				}
				return s.Bottom(0)
			}))
		})
		ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.Height(34), s.Padding(0, 12), s.Width(s.Fill), s.FontSize(fsSM)).Children(func() {
			ui.Column().Style(s.NoShrink(true)).Children(func() {
				for _, d := range []struct {
					name, label string
					by          int
				}{{"chevron-up", "Move up", 1}, {"chevron-down", "Move down", -1}} {
					ui.ButtonBase().Label(d.label+" "+short(sha)).Tooltip(d.label+" (Alt+"+map[int]string{1: "↑", -1: "↓"}[d.by]+")").Style(s.Width(16), s.Height(14), s.Align(s.Center), s.Justify(s.Center), s.TextColor(tk.Text3), s.Hover(s.TextColor(tk.Text0))).
						OnClick(func() { move(sha, d.by) }).Children(func() { ui.Icon(icon(d.name)).Style(s.Width(12), s.Height(12)) })
				}
			})
			ui.ButtonBase().Label(func() string { return "Action of " + short(sha) }).Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.Width(92), s.Height(24), s.Padding(0, 8), s.Radius(radius), s.NoShrink(true), s.Dynamic(func() s.Attr {
				col := rebaseActionColors[entry().action]
				return s.Of(s.Background(col.Alpha(0.16)), s.BorderWidth(1), s.BorderColor(col.Alpha(0.55)), s.TextColor(col))
			})).Menu(func(m *ui.Menu) {
				list, i := entries.Peek(), index()
				olderKept := false
				for _, e := range list[:max(0, i)] {
					olderKept = olderKept || e.action != shared.RebaseDrop
				}
				for _, info := range rebaseActionList {
					act := info.action
					it := m.Item(info.label + " — " + info.detail).OnClick(func() { setAct(act) }).Checked(list[i].action == act)
					if isMeld(act) && !olderKept {
						it.Disabled(true)
					}
				}
			}).Children(func() {
				ui.Text(func() string { return rebaseActionOf(entry().action).label }).Style(s.FontWeight(s.Semibold), s.Grow(1))
				ui.Icon(icon("chevron-down")).Style(s.Width(12), s.Height(12))
			})
			ui.Text(short(sha)).Style(s.Width(70), s.NoShrink(true), s.Font(fontMono), s.FontSize(fsXS), s.TextColor(tk.Text2))
			ui.Text(func() string {
				e := entry()
				subject := e.commit.Subject
				if e.action == shared.RebaseReword && e.message != nil {
					subject, _, _ = strings.Cut(*e.message, "\n")
				}
				if g := computeGroups(entries.Get()); isMeld(e.action) && g.targetOf[index()] != nil {
					return "↳ " + subject
				}
				return subject
			}).Style(s.Grow(1), s.Shrink(1), s.MaxLines(1), s.Dynamic(func() s.Attr {
				switch entry().action {
				case shared.RebaseDrop:
					return s.Of(s.TextColor(tk.Text3), s.Strikethrough(true))
				case shared.RebaseSquash, shared.RebaseFixup:
					return s.TextColor(tk.Text2)
				}
				return s.TextColor(tk.Text0)
			}))
			ui.Text(c.AuthorName).Style(s.Width(140), s.NoShrink(true), s.MaxLines(1), s.TextColor(tk.Text2))
		})
		// A reword's new message.
		ui.Show(func() bool { return entry().action == shared.RebaseReword }, func() {
			msg := ui.NewSignal(derefString(ui.Untrack(entry).message))
			ui.Watch(msg.Get, func(m, _ string) {
				if i := index(); i >= 0 && derefString(entries.Peek()[i].message) != m {
					entries.Set(setMessage(entries.Peek(), i, m))
				}
			})
			a.rebaseMessageField("New commit message", msg)
		})
		// A squash group's combined message, on the commit the others meld into.
		groupAt := func() *squashGroup {
			g := computeGroups(entries.Get())
			if i := index(); i >= 0 {
				if gi := g.groupOf[i]; gi >= 0 && g.groups[gi].head == i && len(g.groups[gi].squashMembers) > 0 {
					return &g.groups[gi]
				}
			}
			return nil
		}
		ui.Show(func() bool { return groupAt() != nil }, func() {
			msg := ui.NewSignal(groupMessage(ui.Untrack(entries.Get), *ui.Untrack(groupAt)))
			ui.Watch(msg.Get, func(m, _ string) {
				g := groupAt()
				if g != nil && groupMessage(entries.Peek(), *g) != m {
					entries.Set(setGroupMessage(entries.Peek(), *g, &m))
				}
			})
			a.rebaseMessageField(fmt.Sprintf("Combined message for %d commits", len(ui.Untrack(groupAt).members)+1), msg)
		})
		ui.Show(func() bool { return issue() != "" }, func() {
			ui.Text(issue).Style(s.Padding(0, 12, 8, 46), s.FontSize(fsSM), s.TextColor(tk.Danger))
		})
	})
}

// rebaseMessageField edits a message of the rebase in place.
func (a *app) rebaseMessageField(label string, msg *ui.Signal[string]) {
	ui.Column().Style(s.Gap(4), s.Padding(0, 12, 10, 46), s.Width(s.Fill)).Children(func() {
		ui.Text(label).Style(s.FontSize(fsXS), s.FontWeight(s.Semibold), s.TextColor(tk.Text2))
		ui.TextArea(msg).Label("Edit "+strings.ToLower(label)).Style(wipInput, s.Width(s.Fill), s.MinHeight(54), s.MaxHeight(200))
	})
}

// recordRebase lets Undo take back an interactive rebase, by a hard reset to where HEAD was; refused while there
// are changes it would discard.
func (a *app) recordRebase(repo, before string) {
	if before == "" {
		return
	}
	after := ""
	a.pushHistory(repo, "Interactive rebase", func() error {
		st, err := a.b.Status(repo)
		if err != nil {
			return err
		}
		dirty := len(st.Staged) > 0 || len(st.Conflicted) > 0
		for _, f := range st.Unstaged {
			dirty = dirty || f.Status != shared.FileStatusUntracked
		}
		if dirty {
			return &shared.AdarError{AdarErrorPayload: shared.AdarErrorPayload{Message: "Commit or stash your changes first: undoing the rebase resets the working tree.", Code: shared.CodeDirtyWorktree}}
		}
		if info, err := a.b.RepoInfo(repo); err == nil {
			after = derefString(info.Head.SHA)
		}
		return a.b.Reset(repo, before, shared.ResetHard)
	}, func() error {
		if after == "" {
			return fmt.Errorf("%w: Interactive rebase", errStaleHistory)
		}
		return a.b.Reset(repo, after, shared.ResetHard)
	})
}
