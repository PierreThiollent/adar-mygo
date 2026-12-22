package main

// Dropping a branch, a remote branch or a tag on another (src/renderer/src/lib/refDrop.ts and actions/git.tsx,
// handleRefDrop), in the graph or the left panel: a menu of what that can mean shows where it was dropped.

import (
	"strings"

	"github.com/PierreThiollent/adar-mygo/internal/shared"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// refDropKind distinguishes menu commands and separators.
type refDropKind string

const (
	dropFastForward refDropKind = "fast-forward"
	dropMerge       refDropKind = "merge"
	dropRebase      refDropKind = "rebase"
	dropReset       refDropKind = "reset"
	dropPush        refDropKind = "push"
	dropSeparator   refDropKind = "separator"
)

// refDropAction holds a label and the arguments of the selected Git operation.
type refDropAction struct {
	kind                                                             refDropKind
	label, branch, to, source, into, onto, sha, remote, remoteBranch string
}

// refDropActions lists commands for a drop, using short names when rev is nil.
func refDropActions(source, target shared.Ref, current string, rev func(shared.Ref) string) []refDropAction {
	s, t := source.Name, target.Name
	if s == t && source.Type == target.Type {
		return nil
	}
	if rev == nil {
		rev = func(r shared.Ref) string { return r.Name }
	}
	var actions []refDropAction
	add := func(a refDropAction) { actions = append(actions, a) }
	rebase := func(a, b shared.Ref) {
		add(refDropAction{kind: dropRebase, label: "Rebase " + a.Name + " onto " + b.Name, branch: a.Name, onto: rev(b)})
	}
	if target.Type == "branch" {
		if source.SHA != target.SHA {
			add(refDropAction{kind: dropFastForward, label: "Fast-forward " + t + " to " + s, branch: t, to: rev(source)})
		}
		add(refDropAction{kind: dropMerge, label: "Merge " + s + " into " + t, source: rev(source), into: t})
		if t == current {
			rebase(target, source)
			add(refDropAction{kind: dropSeparator})
			add(refDropAction{kind: dropReset, label: "Reset " + t + " to " + s + "…", sha: source.SHA})
		} else if source.Type == "branch" {
			rebase(source, target)
		}
		return actions
	}
	if source.Type == "branch" && s == current {
		rebase(source, target)
	}
	if current != "" {
		add(refDropAction{kind: dropMerge, label: "Merge " + t + " into " + current, source: rev(target)})
	}
	if target.Type == "remote" && source.Type == "branch" {
		remote := target.Remote
		if remote == "" || !strings.HasPrefix(t, remote+"/") {
			remote, _, _ = strings.Cut(t, "/")
		}
		add(refDropAction{kind: dropSeparator})
		add(refDropAction{kind: dropPush, label: "Push " + s + " to " + t, branch: s, remote: remote, remoteBranch: strings.TrimPrefix(t, remote+"/")})
	}
	return actions
}

// draggedRef is a ref dragged from the graph or the left panel.
type draggedRef struct {
	repo string
	ref  shared.Ref
}

// refDropMenu is the menu of a drop, at a point of the window.
type refDropMenu struct {
	title string
	at    ui.Point
	items []menuItem
}

// refDragging makes an element showing ref one to drag, and one to drop another ref on.
func (a *app) refDragging(el ui.Element, repo string, ref shared.Ref) {
	if ref.Type == "" {
		return
	}
	over := ui.NewSignal(false)
	el.Drag(draggedRef{repo: repo, ref: ref}).
		OnDragOver(func(from draggedRef, in bool) {
			over.Set(in && from.repo == repo && from.ref.FullName != ref.FullName)
		}).
		OnDrop(func(from draggedRef, at ui.Point) {
			over.Set(false)
			if from.repo == repo {
				a.dropRef(repo, from.ref, ref, at)
			}
		}).
		Style(s.Dynamic(func() s.Attr {
			if over.Get() {
				return s.Of(s.BorderWidth(1), s.BorderColor(tk.Accent), s.Background(tk.Accent.Alpha(0.2)))
			}
			return s.Of()
		}))
}

// dropRef offers what dropping source on target can do.
func (a *app) dropRef(repo string, source, target shared.Ref, at ui.Point) {
	if source.FullName == target.FullName {
		return
	}
	refs := a.refs.Peek()[repo]
	names := map[string]int{}
	for _, list := range [][]shared.Ref{refs.Branches, refs.Remotes, refs.Tags} {
		for _, r := range list {
			names[r.Name]++
		}
	}
	// Its full name when a branch, a remote branch or a tag shares the short one.
	rev := func(r shared.Ref) string {
		if r.FullName != "" && names[r.Name] > 1 {
			return r.FullName
		}
		return r.Name
	}
	var items []menuItem
	for _, act := range refDropActions(source, target, a.currentBranch(repo), rev) {
		run := func() {}
		switch act.kind {
		case dropSeparator:
			items = append(items, sep)
			continue
		case dropFastForward:
			run = func() { a.FastForward(repo, act.branch, act.to) }
		case dropMerge:
			run = func() { a.mergeInto(repo, act.source, act.into) }
		case dropRebase:
			run = func() { a.rebaseBranch(repo, act.branch, act.onto) }
		case dropReset:
			run = func() { a.askReset(repo, act.sha) }
		case dropPush:
			run = func() {
				a.push(repo, act.branch, shared.PushOptions{Branch: act.branch, Remote: act.remote, RemoteBranch: act.remoteBranch}, act.remote+"/"+act.remoteBranch)
			}
		}
		items = append(items, menuItem{Label: act.label, OnClick: run})
	}
	if len(items) > 0 {
		a.refDrop.Set(&refDropMenu{title: source.Name + " → " + target.Name, at: at, items: items})
	}
}

// mergeInto merges source into a branch, checked out first once confirmed when another is; into "" is the checked-out
// one.
func (a *app) mergeInto(repo, source, into string) {
	if into == "" || into == a.currentBranch(repo) {
		a.Merge(repo, source)
		return
	}
	a.confirmAction("Merge "+source+" into "+into, into+" will be checked out first.", "Checkout and merge", false, func() {
		a.busyOperation(repo, "merge", "Merging "+source+"…", "Merged "+source+" into "+into, func() (shared.OperationResult, error) {
			if err := a.b.Checkout(repo, into, shared.ForceOptions{}); err != nil {
				return shared.OperationResult{}, err
			}
			return a.b.Merge(repo, source, shared.MergeOptions{})
		})
	})
}

// rebaseBranch rebases a branch onto another, checked out first once confirmed when it is not.
func (a *app) rebaseBranch(repo, branch, onto string) {
	if branch == a.currentBranch(repo) {
		a.Rebase(repo, onto)
		return
	}
	a.confirmAction("Rebase "+branch+" onto "+onto, branch+" will be checked out first.", "Checkout and rebase", false, func() {
		a.busyOperation(repo, "rebase", "Rebasing onto "+onto+"…", "Rebased "+branch+" onto "+onto, func() (shared.OperationResult, error) {
			if err := a.b.Checkout(repo, branch, shared.ForceOptions{}); err != nil {
				return shared.OperationResult{}, err
			}
			return a.b.Rebase(repo, onto)
		})
	})
}

// resetModes are the ways to reset a branch, by what askReset calls them.
var resetModes = []struct{ label, mode string }{
	{"Mixed: keep the changes, unstaged", "mixed"},
	{"Soft: keep the changes, staged", "soft"},
	{"Hard: discard the changes", "hard"},
}

// askReset asks how to move the checked-out branch to a commit.
func (a *app) askReset(repo, sha string) {
	q := &question{title: "Reset " + a.headLabel(repo) + " to " + short(sha), confirm: "Reset", choiceLabel: "Mode"}
	for _, m := range resetModes {
		q.choices = append(q.choices, m.label)
	}
	q.onConfirm = func(answer string) {
		for _, m := range resetModes {
			if m.label == answer {
				a.Reset(repo, sha, m.mode)
			}
		}
	}
	a.ask(q)
}

// refDropPopover shows the menu of the last drop, where it was.
func (a *app) refDropPopover() {
	ui.DynamicOn(a.refDrop.Get, func(m *refDropMenu) {
		if m == nil {
			return
		}
		open := ui.NewSignal(true)
		ui.Watch(open.Get, func(shown, _ bool) {
			if !shown {
				a.refDrop.Set(nil)
			}
		})
		anchor := ui.Box().Style(s.Position(s.Absolute), s.Left(m.at.X), s.Top(m.at.Y), s.Width(1), s.Height(1))
		ui.Popover(anchor, open, func(panel ui.Element) {
			panel.Label(m.title).Style(s.MinWidth(220), s.MaxWidth(460), s.Padding(5), s.Gap(1))
			ui.Text(m.title).Style(s.Padding(4, 8), s.FontSize(fsXS), s.TextColor(tk.Text2), s.MaxLines(1))
			for _, item := range m.items {
				if item.Kind == menuSeparator {
					ui.Box().Style(s.Height(1), s.Width(s.Fill), s.Margin(4, 0), s.Background(tk.Border))
					continue
				}
				ui.ButtonBase().Label(item.Label).Style(s.Direction(s.Horizontal), s.Justify(s.Start), s.Align(s.Center), s.Width(s.Fill), s.Height(28), s.Padding(0, 8), s.Radius(radiusSM), s.TextColor(tk.Text0), s.Hover(s.Background(tk.Bg4))).
					OnClick(func() {
						open.Set(false)
						item.OnClick()
					}).Children(func() { ui.Text(item.Label).Style(s.MaxLines(1)) })
			}
		})
	})
}
