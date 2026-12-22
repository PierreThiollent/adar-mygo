package main

// The operations that rewrite history or stop on conflicts, from the menus and the toolbar (actions/git.tsx):
// merge, rebase, cherry-pick, revert, the stash, continuing, aborting or skipping what is in progress, editing a
// commit's message, and the undo history of each repository.

import (
	"errors"
	"fmt"
	"maps"
	"strings"

	"github.com/PierreThiollent/adar-mygo/internal/shared"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// operationTitles name what is in progress, for the banner.
var operationTitles = map[shared.RepoOperationState]string{
	shared.RepoOperationStateMerge:             "Merge in progress",
	shared.RepoOperationStateRebase:            "Rebase in progress",
	shared.RepoOperationStateRebaseInteractive: "Interactive rebase in progress",
	shared.RepoOperationStateCherryPick:        "Cherry-pick in progress",
	shared.RepoOperationStateRevert:            "Revert in progress",
	shared.RepoOperationStateBisect:            "Bisect in progress",
	shared.RepoOperationStateAm:                "Applying patches in progress",
}

// operationNouns are the operations in buttons and messages.
var operationNouns = map[shared.RepoOperationState]string{
	shared.RepoOperationStateMerge:             "merge",
	shared.RepoOperationStateRebase:            "rebase",
	shared.RepoOperationStateRebaseInteractive: "rebase",
	shared.RepoOperationStateCherryPick:        "cherry-pick",
	shared.RepoOperationStateRevert:            "revert",
	shared.RepoOperationStateBisect:            "bisect",
	shared.RepoOperationStateAm:                "patch series",
}

// history is a repository's undo history.
func (a *app) history(repo string) *repoHistory {
	if h, ok := a.histories[repo]; ok {
		return h
	}
	h := &repoHistory{path: repo, currentHead: func(p string) (shared.HeadInfo, error) {
		info, err := a.b.RepoInfo(p)
		return info.Head, err
	}}
	a.histories[repo] = h
	return h
}

// pushHistory records an action the user can undo; undo and redo run off the window's thread.
func (a *app) pushHistory(repo, label string, undo, redo func() error) {
	h := a.history(repo)
	var head shared.HeadInfo
	var err error
	a.run(func() { head, err = h.currentHead(repo) }, func() {
		entry := historyEntry{label: label, undo: undo, redo: redo}
		if err == nil {
			entry.head = &head
		}
		h.pushHistory(entry)
		a.historyRev.Set(a.historyRev.Peek() + 1)
	})
}

// lastLabel is what Undo (or Redo) would do, "" when nothing.
func (a *app) lastLabel(repo string, redo bool) string {
	a.historyRev.Get()
	h, ok := a.histories[repo]
	if !ok {
		return ""
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	stack := h.undoStack
	if redo {
		stack = h.redoStack
	}
	if len(stack) == 0 {
		return ""
	}
	return stack[len(stack)-1].label
}

// Undo undoes the repository's last action, when HEAD is still where the action left it.
func (a *app) Undo(repo string) { a.stepHistory(repo, false) }

// Redo does again what Undo undid.
func (a *app) Redo(repo string) { a.stepHistory(repo, true) }

func (a *app) stepHistory(repo string, redo bool) {
	label := a.lastLabel(repo, redo)
	if label == "" {
		if redo {
			a.toast("Nothing to redo")
		} else {
			a.toast("Nothing to undo")
		}
		return
	}
	h := a.history(repo)
	var (
		ok  bool
		err error
	)
	a.run(func() {
		if redo {
			ok, err = h.redo()
		} else {
			ok, err = h.undo()
		}
	}, func() {
		a.historyRev.Set(a.historyRev.Peek() + 1)
		a.refresh(repo)
		switch {
		case errors.Is(err, errStaleHistory):
			// Running an old inverse on a changed repository could destroy newer work: the history goes instead.
			h.mu.Lock()
			h.undoStack, h.redoStack = nil, nil
			h.mu.Unlock()
			a.toastWarning("The repository changed since " + label + ", so it can no longer be undone safely. Undo history cleared.")
		case err != nil:
			if codeOfErr(err) != shared.CodeCancelled {
				a.toastError(err)
			}
		case ok && redo:
			a.toastSuccess("Redid: " + label)
		case ok:
			a.toastSuccess("Undid: " + label)
		}
	})
}

// codeOfErr is an error's Adar code, "" for another error.
func codeOfErr(err error) shared.AdarErrorCode {
	var e *shared.AdarError
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

// runOperation runs an operation that can stop on conflicts, then says how it ended and reads the repository
// again; then runs when it went through.
func (a *app) runOperation(repo, success string, op func() (shared.OperationResult, error), then ...func()) {
	a.busyOperation(repo, "", "", success, op, then...)
}

// busyOperation is runOperation marked busy as kind with label while it runs; kind "" marks nothing.
func (a *app) busyOperation(repo, kind, label, success string, op func() (shared.OperationResult, error), then ...func()) {
	var (
		res shared.OperationResult
		err error
	)
	run := a.run
	if kind != "" {
		run = func(work, done func()) { a.runBusy(kind, repo, label, work, done) }
	}
	run(func() { res, err = op() }, func() {
		a.refresh(repo)
		if err != nil {
			if codeOfErr(err) != shared.CodeCancelled {
				a.toastError(err)
			}
			return
		}
		if a.operationDone(repo, res, success) {
			for _, f := range then {
				f()
			}
		}
	})
}

// Merge merges a branch into the checked-out one.
func (a *app) Merge(repo, name string) {
	into := a.headLabel(repo)
	a.busyOperation(repo, "merge", "Merging "+name+"…", "Merged "+name+" into "+into, func() (shared.OperationResult, error) {
		return a.b.Merge(repo, name, shared.MergeOptions{})
	})
}

// Rebase rebases the checked-out branch onto another.
func (a *app) Rebase(repo, onto string) {
	name := a.headLabel(repo)
	a.busyOperation(repo, "rebase", "Rebasing onto "+onto+"…", "Rebased "+name+" onto "+onto, func() (shared.OperationResult, error) { return a.b.Rebase(repo, onto) })
}

// CherryPick applies commits on the checked-out branch, oldest first.
func (a *app) CherryPick(repo string, shas []string) {
	if len(shas) == 0 {
		return
	}
	success := fmt.Sprintf("Cherry-picked %d commits", len(shas))
	if len(shas) == 1 {
		success = "Cherry-picked " + short(shas[0])
	}
	a.busyOperation(repo, "cherry-pick", "Cherry-picking…", success, func() (shared.OperationResult, error) {
		return a.b.CherryPick(repo, shas, shared.CherryPickOptions{})
	})
}

// commitParents are the parents of a commit the graph has loaded.
func (a *app) commitParents(repo, sha string) []string {
	for _, c := range a.logs.Peek()[repo] {
		if c.SHA == sha {
			return c.Parents
		}
	}
	return nil
}

// Revert makes commits undoing each one; a merge commit asks which parent is the mainline.
func (a *app) Revert(repo string, shas []string) {
	for _, sha := range shas {
		if len(a.commitParents(repo, sha)) < 2 {
			a.busyOperation(repo, "revert", "Reverting…", "Reverted "+short(sha), func() (shared.OperationResult, error) {
				return a.b.Revert(repo, sha, shared.RevertOptions{})
			})
			continue
		}
		const first, second = "Parent 1 (the branch merged into): the usual choice", "Parent 2 (the merged branch)"
		q := &question{title: "Revert merge commit", message: "Which parent should be considered the mainline?", choices: []string{first, second}, choiceLabel: "Mainline", confirm: "Revert"}
		q.onConfirm = func(choice string) {
			mainline := 1
			if choice == second {
				mainline = 2
			}
			a.busyOperation(repo, "revert", "Reverting…", "Reverted "+short(sha), func() (shared.OperationResult, error) {
				return a.b.Revert(repo, sha, shared.RevertOptions{Mainline: &mainline})
			})
		}
		a.ask(q)
	}
}

// Stash stashes the local changes, untracked files included; ask asks a message first.
func (a *app) Stash(repo string, ask bool) {
	if !ask {
		a.stash(repo, "")
		return
	}
	q := &question{title: "Stash changes", confirm: "Stash"}
	q.field.label, q.field.placeholder = "Message (optional)", "WIP"
	q.onConfirm = func(m string) { a.stash(repo, strings.TrimSpace(m)) }
	a.ask(q)
}

// stash stashes the changes to paths, or every one.
func (a *app) stash(repo, message string, paths ...string) {
	opts := shared.StashSaveOptions{Message: message, IncludeUntracked: true, Paths: paths}
	var (
		err      error
		stashSHA string
	)
	a.runBusy("stash", repo, "Stashing…", func() {
		if err = a.b.StashSave(repo, opts); err == nil {
			if refs, rerr := a.b.Refs(repo); rerr == nil && len(refs.Stashes) > 0 {
				stashSHA = refs.Stashes[0].SHA
			}
		}
	}, func() {
		a.refresh(repo)
		if err != nil {
			a.toastError(err)
			return
		}
		a.toastSuccess("Changes stashed")
		// Undo pops the stash this made, even when others were added since.
		a.pushHistory(repo, "Stash", func() error {
			refs, err := a.b.Refs(repo)
			if err != nil {
				return err
			}
			for _, st := range refs.Stashes {
				if st.SHA == stashSHA {
					_, err := a.b.StashApply(repo, st.Index, shared.StashApplyOptions{Pop: true, RestoreIndex: true})
					return err
				}
			}
			return fmt.Errorf("%w: Stash", errStaleHistory)
		}, func() error {
			if err := a.b.StashSave(repo, opts); err != nil {
				return err
			}
			if refs, err := a.b.Refs(repo); err == nil && len(refs.Stashes) > 0 {
				stashSHA = refs.Stashes[0].SHA
			}
			return nil
		})
	})
}

// PopStash applies a stash and deletes it, putting back what was staged.
func (a *app) PopStash(repo string, index int) {
	if len(a.refs.Peek()[repo].Stashes) == 0 {
		a.toastWarning("No stashes to pop")
		return
	}
	a.busyOperation(repo, "stash", "Popping stash…", fmt.Sprintf("Popped stash@{%d}", index), func() (shared.OperationResult, error) {
		return a.b.StashApply(repo, index, shared.StashApplyOptions{Pop: true, RestoreIndex: true})
	})
}

// ApplyStash applies a stash and keeps it.
func (a *app) ApplyStash(repo string, index int) {
	a.busyOperation(repo, "stash", "Applying stash…", fmt.Sprintf("Applied stash@{%d}", index), func() (shared.OperationResult, error) {
		return a.b.StashApply(repo, index, shared.StashApplyOptions{RestoreIndex: true})
	})
}

// DropStash deletes a stash once confirmed.
func (a *app) DropStash(repo string, index int) {
	ref := fmt.Sprintf("stash@{%d}", index)
	a.confirmAction("Delete "+ref+"?", "The stashed changes will be lost.", "Delete stash", true, func() {
		a.act(repo, "Deleted "+ref, func() error { return a.b.StashDrop(repo, index) })
	})
}

// repoStateOf is the operation in progress in an open repository.
func (a *app) repoStateOf(repo string) shared.RepoOperationState {
	for _, t := range a.tabs.Get() {
		if t.Path == repo {
			return t.Info.State
		}
	}
	return shared.RepoOperationStateNone
}

// ContinueOperation goes on with the operation in progress; a merge commits with the composer's message.
func (a *app) ContinueOperation(repo string) {
	a.dismissContinue(repo)
	state := a.repoStateOf(repo)
	if state == shared.RepoOperationStateNone {
		a.toast("There is no merge, rebase or cherry-pick in progress")
		return
	}
	message := ""
	if state == shared.RepoOperationStateMerge {
		d := a.drafts.Peek()[repo]
		message = joinMessage(d.summary, d.description)
	}
	label := operationLabels[state]
	a.runOperation(repo, label+" completed", func() (shared.OperationResult, error) {
		return a.b.ContinueOperation(repo, shared.ContinueOptions{Message: message})
	}, func() {
		if state == shared.RepoOperationStateMerge {
			m := maps.Clone(a.drafts.Peek())
			delete(m, repo)
			a.drafts.Set(m)
		}
		a.closeDiff(repo)
	})
}

// AbortOperation puts the repository back as it was before the operation in progress, once confirmed.
func (a *app) AbortOperation(repo string) {
	noun := operationNouns[a.repoStateOf(repo)]
	if noun == "" {
		noun = "operation"
	}
	a.confirmAction("Abort "+noun+"?", "The repository returns to the state before the operation started.", "Abort "+noun, true, func() {
		a.act(repo, strings.ToUpper(noun[:1])+noun[1:]+" aborted", func() error { return a.b.AbortOperation(repo) })
	})
}

// SkipOperation drops the commit a rebase, cherry-pick or revert stopped at; git rebase --skip resets the working
// tree, so work done during the pause is confirmed first.
func (a *app) SkipOperation(repo string) {
	skip := func() {
		a.runOperation(repo, "Skipped commit", func() (shared.OperationResult, error) { return a.b.SkipOperation(repo) })
	}
	state := a.repoStateOf(repo)
	st, ok := a.status.Peek()[repo]
	if ok && (state == shared.RepoOperationStateRebase || state == shared.RepoOperationStateRebaseInteractive) {
		conflicts := len(st.Conflicted) > 0
		dirty := conflicts || len(st.Staged) > 0
		for _, f := range st.Unstaged {
			dirty = dirty || f.Status != shared.FileStatusUntracked
		}
		if dirty {
			title, message, label := "Discard your changes and continue?", "The commit stays, but all staged and unstaged changes to tracked files are discarded. This cannot be undone.", "Skip and discard"
			if conflicts {
				title, message = "Skip this commit?", "Skipping drops this commit and discards your conflict resolutions and all other uncommitted changes to tracked files. This cannot be undone."
			}
			a.confirmAction(title, message, label, true, skip)
			return
		}
	}
	skip()
}

// operationBanner is the bar above the graph while an operation is in progress: what it is, its conflicts, and
// Skip, Abort and Continue.
func (a *app) operationBanner(repo string) {
	state := func() shared.RepoOperationState { return a.repoStateOf(repo) }
	ui.Show(func() bool { return state() != shared.RepoOperationStateNone }, func() {
		conflicted := func() []shared.ConflictFile { return a.status.Get()[repo].Conflicted }
		ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.MinHeight(34), s.Padding(4, 12), s.Width(s.Fill), s.NoShrink(true),
			s.Background(tk.WarningSoft), s.BorderWidth(0, 0, 1, 0), s.BorderColor(tk.Warning.Alpha(0.4)), s.FontSize(fsSM)).Children(func() {
			ui.Icon(func() *ui.SVG {
				switch state() {
				case shared.RepoOperationStateMerge:
					return icon("git-merge")
				case shared.RepoOperationStateCherryPick:
					return icon("cherry")
				case shared.RepoOperationStateRevert:
					return icon("undo-2")
				}
				return icon("git-branch")
			}).Style(s.Width(15), s.Height(15), s.NoShrink(true), s.TextColor(tk.Warning))
			ui.Text(func() string { return operationTitles[state()] }).Style(s.FontWeight(s.Semibold), s.NoShrink(true))
			ui.Box().Style(s.Width(1), s.Height(16), s.Background(tk.Warning.Alpha(0.4)), s.NoShrink(true))
			ui.Show(func() bool { return len(conflicted()) > 0 }, func() {
				ui.Row().Style(s.Gap(6), s.Align(s.Center), s.TextColor(tk.FileConflict), s.FontWeight(s.Semibold)).Children(func() {
					ui.Icon(icon("triangle-alert")).Style(s.Width(13), s.Height(13))
					ui.Text(func() string { return pluralize(len(conflicted()), "conflicted file", "conflicted files") })
					ui.Button("Resolve").OnClick(func() {
						if c := conflicted(); len(c) > 0 {
							a.OpenConflict(repo, c[0].Path)
						}
					})
				})
			}, func() {
				ui.Row().Style(s.Gap(6), s.Align(s.Center), s.TextColor(tk.Success), s.FontWeight(s.Semibold)).Children(func() {
					ui.Icon(icon("circle-check")).Style(s.Width(13), s.Height(13))
					ui.Text(func() string {
						switch state() {
						case shared.RepoOperationStateMerge, shared.RepoOperationStateCherryPick, shared.RepoOperationStateRevert:
							return "All conflicts resolved"
						}
						return "Ready to continue"
					})
				})
			})
			ui.Box().Style(s.Grow(1))
			canSkip := func() bool {
				st := state()
				return st != shared.RepoOperationStateMerge && st != shared.RepoOperationStateBisect
			}
			ui.Show(canSkip, func() {
				ui.Button("Skip").Tooltip("Skip the current commit").OnClick(func() { a.SkipOperation(repo) })
			})
			ui.Button("Abort").Tooltip("Abort and restore the previous state").OnClick(func() { a.AbortOperation(repo) })
			ui.Show(func() bool { return state() != shared.RepoOperationStateBisect }, func() {
				label := func() string {
					if state() == shared.RepoOperationStateMerge {
						return "Commit merge"
					}
					return "Continue"
				}
				ui.PrimaryButton(label).Disabled(func() bool { return len(conflicted()) > 0 }).OnClick(func() { a.ContinueOperation(repo) })
			})
		})
	})
}

// rewordTarget is the commit whose message the message dialog edits.
type rewordTarget struct{ repo, sha string }

// EditMessage opens the dialog that edits a commit's message.
func (a *app) EditMessage(repo, sha string) { a.rewordFor.Set(&rewordTarget{repo, sha}) }

// rewordDialog edits the message of a commit on the checked-out branch; a commit already pushed is confirmed
// first, as the branch will need a force push.
func (a *app) rewordDialog() {
	ui.DialogFor(a.rewordFor, func(t *rewordTarget, panel ui.Element) {
		info := ui.NewSignal[*shared.RewordInfo](nil)
		summary, description := ui.NewSignal(""), ui.NewSignal("")
		busy := ui.NewSignal(false)
		var loaded shared.RewordInfo
		var err error
		a.run(func() { loaded, err = a.b.RewordInfo(t.repo, t.sha) }, func() {
			if err != nil {
				a.toastError(err)
				a.rewordFor.Set(nil)
				return
			}
			if !loaded.Editable {
				a.toastWarning(cmpOr(derefString(loaded.Reason), "This commit cannot be edited"))
				a.rewordFor.Set(nil)
				return
			}
			parts := splitMessage(loaded.Message)
			summary.Set(parts.summary)
			description.Set(parts.description)
			info.Set(&loaded)
		})
		save := func() {
			i := info.Peek()
			msg := joinMessage(summary.Peek(), description.Peek())
			if i == nil || busy.Peek() || strings.TrimSpace(summary.Peek()) == "" {
				return
			}
			if msg == strings.TrimRight(i.Message, "\n") {
				a.rewordFor.Set(nil)
				return
			}
			run := func() { busy.Set(true); a.rewordFor.Set(nil); a.reword(t.repo, t.sha, msg, *i) }
			if i.Upstream == nil && len(i.RemoteBranches) == 0 {
				run()
				return
			}
			branch := cmpOr(derefString(i.Branch), "this branch")
			var parts []string
			if i.Upstream != nil {
				after := ""
				if i.Rewritten > 1 {
					after = " (and the " + pluralize(i.Rewritten-1, "commit", "commits") + " after it)"
				}
				parts = append(parts, "This commit"+after+" is already on "+*i.Upstream+". Changing its message rewrites history: you will need to force push "+branch+" (with lease), and anyone who already pulled it will have to reset their copy.")
			}
			if n := len(i.RemoteBranches); n > 0 {
				verb, them := "also have", "them"
				if n == 1 {
					verb, them = "also has", "it"
				}
				parts = append(parts, summarizeList(i.RemoteBranches, 3)+" "+verb+" it and will keep the original commit, so "+branch+" will diverge from "+them+".")
			}
			a.confirmAction("Change the message of a pushed commit?", strings.Join(parts, "\n\n"), "Change message", true, run)
		}
		panel.Label("Edit commit message").Style(s.Width(520), s.Gap(12))
		ui.Text(func() string { return "Edit message of " + short(t.sha) }).Style(s.FontSize(fsLG), s.FontWeight(s.Semibold))
		ui.Show(func() bool { return info.Get() == nil }, func() { ui.Spinner().Style(s.Width(16), s.Height(16)) }, func() {
			in := ui.TextInput(summary).Placeholder("Summary").OnSubmit(save)
			in.Label("Commit summary").Style(wipInput, s.Width(s.Fill))
			in.Focus()
			ui.TextArea(description).Placeholder("Description").Label("Commit description").Style(wipInput, s.Width(s.Fill), s.MinHeight(120), s.MaxHeight(320))
			ui.Text(func() string {
				if n := info.Get().Rewritten; n > 1 {
					return "The " + pluralize(n-1, "commit", "commits") + " after it are recreated too, with the same changes. Nothing is checked out."
				}
				return ""
			}).Style(s.FontSize(fsSM), s.TextColor(tk.Text2))
		})
		ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
			ui.Button("Cancel").OnClick(func() { a.rewordFor.Set(nil) })
			ui.PrimaryButton("Save message").OnClick(save).Disabled(func() bool { return info.Get() == nil || strings.TrimSpace(summary.Get()) == "" })
		})
	})
}

// reword gives a commit its new message, and records how to undo it: only messages changed (same trees), so a
// soft reset to the old HEAD brings the old history back without touching the index or the working tree.
func (a *app) reword(repo, sha, msg string, info shared.RewordInfo) {
	var (
		res shared.RewordResult
		err error
	)
	a.run(func() { res, err = a.b.RewordCommit(repo, sha, msg) }, func() {
		a.refresh(repo)
		switch {
		case err != nil:
			a.toastError(err)
			return
		case !res.OK || res.NewSHA == nil:
			a.operationDone(repo, res.OperationResult, "")
			return
		case *res.NewSHA == sha:
			a.toast(cmpOr(res.Message, "The message did not change"))
			return
		}
		newSHA := *res.NewSHA
		a.selectRow(repo, selection{Kind: selectCommit, SHA: newSHA})
		if info.Upstream != nil && info.Branch != nil {
			branch := *info.Branch
			a.notify(toastSuccess, "Message updated. "+branch+" now differs from "+*info.Upstream+".", toastOpts{sticky: true, action: "Force push " + branch, onAction: func() { a.forcePush(repo, branch) }})
		} else {
			a.toastSuccess("Commit message updated")
		}
		if res.PreviousHead == nil {
			return
		}
		previous := *res.PreviousHead
		a.pushHistory(repo, "Edit message of "+short(sha), func() error {
			return a.b.Reset(repo, previous, shared.ResetSoft)
		}, func() error {
			_, err := a.b.RewordCommit(repo, sha, msg)
			return err
		})
	})
}

// derefString is *p, "" for nil.
func derefString(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// headSHA is the commit HEAD is at in an open repository, "" before the first commit.
func (a *app) headSHA(repo string) string {
	return derefString(a.refs.Peek()[repo].Head.SHA)
}

// recordCommit lets Undo take back a commit: a soft reset keeps its changes staged, and its message goes back to
// the composer.
func (a *app) recordCommit(repo, sha string, opts shared.CommitOptions, before string) {
	verb := "Commit"
	if opts.Amend {
		verb = "Amend"
	}
	first, _, _ := strings.Cut(opts.Message, "\n")
	if len(first) > 40 {
		first = first[:40] + "…"
	}
	a.pushHistory(repo, verb+" \""+first+"\"", func() error {
		to := sha + "~1"
		if opts.Amend {
			to = before
		}
		if to == "" || to == "~1" {
			return fmt.Errorf("%w: the first commit", errStaleHistory)
		}
		if err := a.b.Reset(repo, to, shared.ResetSoft); err != nil {
			return err
		}
		a.window.Post(func() {
			m := maps.Clone(a.drafts.Peek())
			m[repo] = commitDraft{messageParts: splitMessage(opts.Message), amend: opts.Amend}
			a.drafts.Set(m)
		})
		return nil
	}, func() error {
		_, err := a.b.Commit(repo, opts)
		return err
	})
}

// watchMergeMessage prefills the composer with git's prepared merge message (MERGE_MSG) once per merge, and takes
// it away again when the merge ends some other way while the draft still holds it untouched.
func (a *app) watchMergeMessage(repo string) {
	ui.Watch(func() shared.RepoOperationState { return a.repoStateOf(repo) }, func(state, _ shared.RepoOperationState) {
		prefill, had := a.mergePrefills[repo]
		draft := a.drafts.Peek()[repo]
		if state != shared.RepoOperationStateMerge {
			if had {
				delete(a.mergePrefills, repo)
				if draft.messageParts == prefill {
					m := maps.Clone(a.drafts.Peek())
					delete(m, repo)
					a.drafts.Set(m)
				}
			}
			return
		}
		if had || strings.TrimSpace(draft.summary+draft.description) != "" {
			return
		}
		var msg string
		var err error
		a.run(func() { msg, err = a.b.MergeMessage(repo) }, func() {
			d := a.drafts.Peek()[repo]
			if err != nil || msg == "" || strings.TrimSpace(d.summary+d.description) != "" {
				return
			}
			parts := splitMessage(msg)
			a.mergePrefills[repo] = parts
			m := maps.Clone(a.drafts.Peek())
			m[repo] = commitDraft{messageParts: parts}
			a.drafts.Set(m)
		})
	})
}

// forcePush force pushes a branch to its upstream, refused when someone else pushed meanwhile (with lease).
func (a *app) forcePush(repo, branch string) {
	upstream := ""
	for _, b := range a.refs.Peek()[repo].Branches {
		if b.Name == branch {
			upstream = b.Upstream
		}
	}
	dest := cmpOr(upstream, branch)
	a.confirmAction("Force push "+branch+"?", "Force pushing replaces "+dest+" with your local "+branch+" and may remove commits from the remote for everyone.", "Force push", true, func() {
		a.push(repo, branch, shared.PushOptions{Branch: branch, Force: shared.ForcePushWithLease}, dest)
	})
}
