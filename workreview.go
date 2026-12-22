package main

// Reviewing an agent's work before its pull request, in its worktree's tab (src/renderer/src/actions/workReview.tsx and
// components/review/WorkReviewPanel.tsx): everything the worktree has that its base branch lacks, commits and changes
// not committed, in the review view, with notes on lines. Finishing copies the notes as one message for the agent,
// which the user pastes into its chat, and keeps the version reviewed: the next review shows only what changed after it.

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/PierreThiollent/adar-mygo/internal/shared"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ownWork stands for a pull request's number in the review of a tab's own work.
const ownWork = -1

// workKey is where the notes, the Viewed marks and the last review of a worktree's branch are kept.
func workKey(path string, branch *string) string { return "work:" + path + "#" + orStr(branch, "") }

// workBranch is the branch whose work a tab's review shows: the one it looked at, else the one checked out.
func (a *app) workBranch(repo string) *string {
	if w := a.reviews.Peek()[reviewKey(repo, ownWork)].work; w != nil {
		return w.Branch
	}
	if t := a.repoTab(repo); t != nil && t.Info != nil {
		return t.Info.Head.Branch
	}
	return nil
}

// openWorkReview reviews the work of a worktree, in its tab, opened when it has none: only what changed since the last
// review when there was one.
func (a *app) openWorkReview(from, path string) {
	show := func(repo string) {
		a.closeFiles(repo)
		a.closeInbox(repo)
		t := reviewTarget{Number: ownWork, Mode: "all", Tab: "files"}
		if _, ok := a.workReviewed.Peek()[workKey(repo, a.workBranch(repo))]; ok {
			t.Mode = "since"
		}
		a.setReviewTarget(repo, t)
		a.rightHidden.Set(false)
		a.loadWorkReview(repo)
	}
	if a.repoTab(path) != nil {
		a.active.Set(path)
		show(path)
		return
	}
	a.openWorktreeThen(from, path, show)
}

// loadWorkReview looks at the worktree now, with a snapshot of what is not committed, against its base branch and the
// version last reviewed.
func (a *app) loadWorkReview(repo string) {
	key := reviewKey(repo, ownWork)
	if a.reviews.Peek()[key].loading {
		return
	}
	a.patchReview(key, func(e *reviewEntry) { e.loading, e.err = true, "" })
	reviewed, viewed := a.workReviewed.Peek(), a.viewedMarks.Peek()
	branch := a.workBranch(repo)
	var next reviewEntry
	a.run(func() { next = a.readWork(repo, branch, reviewed, viewed) }, func() {
		a.patchReview(key, func(e *reviewEntry) {
			if next.err != "" {
				e.loading, e.err, e.at = false, next.err, next.at
				return
			}
			*e = next
		})
	})
}

// readWork reads what the review of a worktree shows. branch is the one it is thought to be on.
func (a *app) readWork(repo string, branch *string, reviewed map[string]shared.WorkReviewMark, viewed map[string]viewedFiles) reviewEntry {
	next := reviewEntry{at: time.Now()}
	fail := func(err error) reviewEntry { return reviewEntry{at: next.at, err: shared.DescribeError(err)} }
	prepare := func(key string) (shared.WorkReviewRange, error) {
		var opts shared.WorkReviewOptions
		if m, ok := reviewed[key]; ok {
			opts.Since = &shared.WorkReviewSince{Head: m.Head, Tip: m.Tip}
		}
		return a.b.PrepareWorkReview(repo, opts)
	}
	key := workKey(repo, branch)
	work, err := prepare(key)
	if err != nil {
		return fail(err)
	}
	// Another branch is checked out than the tab last showed: its own last review counts.
	if now := workKey(repo, work.Branch); now != key {
		key = now
		if work, err = prepare(key); err != nil {
			return fail(err)
		}
	}
	if next.files, err = a.b.CompareFiles(repo, work.Base, work.Head); err != nil {
		return fail(err)
	}
	if work.Since != nil && work.SinceState != shared.ReviewRangeSinceStateMissing && *work.Since != work.Head {
		since, err := a.b.CompareFiles(repo, *work.Since, work.Head)
		if err != nil {
			return fail(err)
		}
		next.sinceFiles = workSinceFiles(since, next.files)
	}
	if work.Base != work.Tip {
		page, err := a.b.Log(repo, shared.LogOptions{Revisions: []string{work.Tip, "^" + work.Base}, MaxCount: 250})
		if err != nil {
			return fail(err)
		}
		next.commits = page.Commits
	}
	if m, ok := reviewed[key]; ok {
		next.since = &newsAnchor{sha: m.Head, at: m.At, how: newsReview}
	}
	next.work, next.rng = &work, &work.ReviewRange
	data := shared.PullReviewData{Features: shared.WorkFeatures, Title: orStr(work.Branch, "Work in progress"), HeadSha: work.Head, BaseSha: work.Base}
	next.data = settleReview(&data, work.Head, viewed[key].Files, a.changedSince(repo, work.Head))
	return next
}

// finishWorkReview copies the notes and the summary for the agent, when there are any, and keeps this version as the one
// reviewed.
func (a *app) finishWorkReview(repo, summary string) {
	work := a.reviews.Peek()[reviewKey(repo, ownWork)].work
	if work == nil {
		return
	}
	key := workKey(repo, work.Branch)
	notes := a.reviewDrafts.Peek()[key]
	switch {
	case len(notes) > 0:
		them := "them"
		if len(notes) == 1 {
			them = "it"
		}
		a.CopyText(agentPrompt(orStr(work.Branch, ""), orStr(work.BaseRef, ""), notes, summary), "Copied "+pluralize(len(notes), "note", "notes")+" for the agent: paste "+them+" into its chat")
		a.setDrafts(key, nil)
	case strings.TrimSpace(summary) != "":
		a.CopyText(agentPrompt(orStr(work.Branch, ""), orStr(work.BaseRef, ""), nil, summary), "Copied for the agent: paste it into its chat")
	default:
		a.notify(toastSuccess, "Marked as reviewed", toastOpts{detail: "Next time you see only what changes after this version."})
	}
	a.setWorkReviewed(key, shared.WorkReviewMark{Head: work.Head, Tip: work.Tip, At: time.Now().UTC().Format(time.RFC3339)})
	a.loadWorkReview(repo)
}

// workTitle is the review's title for a tab's own work: its branch, what it is compared with, its commits and what is
// not committed.
func (a *app) workTitle(repo string, entry func() reviewEntry) {
	ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
		ui.Row().Style(s.Gap(6), s.Align(s.Center), s.MinWidth(0)).Children(func() {
			ui.Icon(icon("bot")).Style(s.Width(14), s.Height(14), s.NoShrink(true), s.TextColor(tk.Text2))
			ui.Text(func() string {
				if w := entry().work; w != nil {
					return orStr(w.Branch, "Detached HEAD")
				}
				return folderName(repo)
			}).Style(s.FontWeight(s.Semibold), s.MaxLines(1), s.MinWidth(0))
			ui.Text(folderName(repo)).Style(s.Font(fontMono), s.FontSize(fsSM), s.TextColor(tk.Text3), s.NoShrink(true))
		})
		ui.Text(func() string {
			e := entry()
			if e.work == nil {
				return "Its commits and its changes not committed"
			}
			text := pluralize(len(e.commits), "commit", "commits")
			if e.work.BaseRef != nil {
				text = "against " + shortBase(*e.work.BaseRef) + " · " + text
			}
			if n := e.work.Uncommitted; n > 0 {
				text += " · " + pluralize(n, "file", "files") + " not committed"
			}
			return text
		}).Style(s.FontSize(fsXS), s.TextColor(tk.Text3), s.MaxLines(1))
	})
}

// shortBase is a base branch without its remote: "origin/main" → "main".
func shortBase(ref string) string { return strings.TrimPrefix(ref, "origin/") }

// workReviewPanel is the right panel while a tab's own work is reviewed: the notes for the agent, a summary, finishing
// the review, then the pull request of the branch.
func (a *app) workReviewPanel(repo string) {
	entry := func() reviewEntry { return a.reviews.Get()[reviewKey(repo, ownWork)] }
	key := func() string {
		if w := entry().work; w != nil {
			return workKey(repo, w.Branch)
		}
		return workKey(repo, a.workBranch(repo))
	}
	notes := func() []shared.DraftComment { return a.reviewDraftsOf(key()) }
	summary := ui.NewSignal("")
	copies := func() bool { return len(notes()) > 0 || strings.TrimSpace(summary.Get()) != "" }
	hint := s.Of(s.FontSize(fsSM), s.LineHeight(1.45), s.TextColor(tk.Text2))
	ui.Row().Style(detHeader).Children(func() {
		ui.Text("REVIEW").Style(detLabel)
		ui.Text(func() string {
			if w := entry().work; w != nil {
				return orStr(w.Branch, "Detached HEAD")
			}
			return folderName(repo)
		}).Style(s.Font(fontMono), s.FontSize(fsSM), s.TextColor(tk.Text1), s.MaxLines(1), s.MinWidth(0))
	})
	ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
		ui.Column().Style(s.Gap(18), s.Padding(14), s.Width(s.Fill)).Children(func() {
			ui.Column().Style(s.Gap(10), s.Width(s.Fill)).Children(func() {
				ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
					ui.Text("NOTES FOR THE AGENT").Style(detLabel)
					ui.Text(func() string { return countText(len(notes())) }).Style(s.FontSize(fsXS), s.TextColor(tk.Accent))
				})
				ui.Dynamic(func() {
					list := notes()
					if len(list) == 0 {
						ui.Text("Click + next to a line to leave a note for the agent. Notes stay on this computer until you copy them.").Style(hint)
						return
					}
					ui.Column().Style(s.Gap(6), s.Width(s.Fill)).Children(func() {
						for i, n := range list {
							a.workNote(repo, key, i, n)
						}
					})
				})
				ui.TextArea(summary).Placeholder("Anything else to tell the agent (optional)").Label("Summary for the agent").Style(s.Width(s.Fill), s.MinHeight(70), s.FontSize(fsSM))
				ui.PrimaryButton(func() string {
					n := len(notes())
					switch {
					case n > 0:
						return "Copy for the agent · " + strconv.Itoa(n)
					case copies():
						return "Copy for the agent"
					}
					return "Mark as reviewed"
				}).Disabled(func() bool { e := entry(); return e.work == nil || e.loading }).OnClick(func() {
					a.finishWorkReview(repo, summary.Peek())
					summary.Set("")
				})
				ui.Text(func() string {
					text := "This version then counts as reviewed, and next time you see only what changed after it."
					if copies() {
						text = "Paste it into the agent’s chat: Adar does not talk to agents. " + text
					}
					return text
				}).Style(hint)
				ui.Text(func() string {
					m, ok := a.workReviewed.Get()[key()]
					if !ok {
						return ""
					}
					text := "Last reviewed " + isoAgo(m.At)
					if w := entry().work; w != nil && w.Head == m.Head {
						text += ", nothing changed since"
					}
					return text + "."
				}).Style(hint)
			})
			ui.Dynamic(func() { a.workPull(repo, entry()) })
		})
	})
}

// workNote is a note in the panel: a click shows its file.
func (a *app) workNote(repo string, key func() string, index int, n shared.DraftComment) {
	text, _, _ := strings.Cut(n.Body, "\n")
	if strings.HasPrefix(n.Body, "```suggestion") {
		text = "Suggested change"
	}
	where := "line " + strconv.Itoa(n.Line)
	if n.StartLine > 0 && n.StartLine < n.Line {
		where = "lines " + strconv.Itoa(n.StartLine) + "–" + strconv.Itoa(n.Line)
	}
	ui.Row().Style(rvCard, s.Direction(s.Horizontal), s.Align(s.Center)).Children(func() {
		ui.ButtonBase().Label("Show the note on "+n.Path).Tooltip("Show it in the diff").Style(s.Grow(1), s.MinWidth(0), s.Direction(s.Vertical), s.Align(s.Start), s.Gap(3)).
			OnClick(func() { a.setReview(repo, func(t *reviewTarget) { t.Tab, t.Path = "files", n.Path }) }).Children(func() {
			ui.Text(folderName(n.Path)+" · "+where).Style(s.FontSize(fsXS), s.TextColor(tk.Text3), s.MaxLines(1))
			ui.Text(text).Style(s.FontSize(fsSM), s.TextColor(tk.Text1), s.MaxLines(1))
		})
		searchButton("trash-2", "Delete the note", func() {
			k := ui.Untrack(key)
			if l := slices.Clone(a.reviewDrafts.Peek()[k]); index < len(l) {
				a.setDrafts(k, slices.Delete(l, index, index+1))
			}
		})
	})
}

// workPull is the pull request of the work's branch, or how to make one once there are commits.
func (a *app) workPull(repo string, e reviewEntry) {
	t := a.tabOf(repo)
	hosting, ok := repoHosting(t.Info, knownServersOf(a.settings.Get()))
	if !ok || e.work == nil || e.work.Branch == nil || len(e.commits) == 0 {
		return
	}
	branch := *e.work.Branch
	noun := pullNoun(hosting.Provider, false)
	index, _ := a.pullIndexFor(repo)
	pr, found := index.byLocal[branch]
	open := found && (pr.State == shared.PullStateOpen || pr.State == shared.PullStateDraft)
	hint := s.Of(s.FontSize(fsSM), s.LineHeight(1.45), s.TextColor(tk.Text2))
	ui.Column().Style(s.Gap(10), s.Width(s.Fill)).Children(func() {
		ui.Text(strings.ToUpper(noun)).Style(detLabel)
		switch {
		case open:
			ui.Text(branch + " has " + pullRef(pr) + ": " + pr.Title).Style(hint)
			ui.Button("Show " + pullRef(pr)).OnClick(func() {
				a.closeReview(repo)
				a.selectPull(repo, pr.Number)
			})
		default:
			text := "When the work is ready: Adar pushes " + branch + " and opens the " + noun + "."
			if n := e.work.Uncommitted; n > 0 {
				text = pluralize(n, "file", "files") + " not committed yet would not be in it."
			}
			ui.Text(text).Style(hint)
			ui.Button("Create " + noun).OnClick(func() { a.StartPullRequest(repo, branch, "") })
		}
	})
}
