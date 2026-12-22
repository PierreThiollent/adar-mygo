package main

// A pull request's review, in place of the graph (src/renderer/src/components/review/ReviewView.tsx, ReviewDiff.tsx,
// parts.tsx, actions/review.tsx), or a tab's own work before its pull request (workreview.go): its files (all of them, or what changed since the user's last review) with Viewed
// marks, one file's diff with its comment threads, the conversation and the commits. The review itself (verdict,
// summary, the comments kept for it) is in the right panel (reviewPanel).

import (
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/PierreThiollent/adar-mygo/internal/shared"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"
)

// reviewTarget is what a repository tab's review view shows.
type reviewTarget struct {
	// Number is the pull request's, or ownWork.
	Number int
	// Mode is "all" or "since" (what changed since the user's last review); Tab "files", "conversation" or
	// "commits"; Path the file shown.
	Mode, Tab, Path string
}

// reviewEntry is what a review view read of a pull request.
type reviewEntry struct {
	data *shared.PullReviewData
	rng  *shared.ReviewRange
	// work is the range of a tab's own work, nil for a pull request.
	work              *shared.WorkReviewRange
	files, sinceFiles []shared.FileChange
	commits           []shared.Commit
	since             *newsAnchor
	loading           bool
	err               string
	at                time.Time
}

// reviewKey names a pull request's review among the entries.
func reviewKey(repo string, number int) string { return repo + "\x00" + strconv.Itoa(number) }

var (
	rvBar    = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(10), s.MinHeight(48), s.Padding(6, 12, 6, 10), s.Background(tk.Bg1), s.BorderWidth(0, 0, 1, 0), s.BorderColor(tk.Border), s.Width(s.Fill))
	rvSeg    = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Padding(2), s.Gap(2), s.Radius(radius), s.Background(tk.Bg3), s.NoShrink(true))
	rvSegBtn = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(5), s.Height(24), s.Padding(0, 10), s.Radius(radiusSM), s.FontSize(fsSM), s.TextColor(tk.Text2), s.Hover(s.TextColor(tk.Text0)), s.Disabled(s.Opacity(0.45)))
	rvSegOn  = s.Of(rvSegBtn, s.Background(tk.Bg1), s.TextColor(tk.Text0), s.FontWeight(s.Medium))
	rvCard   = s.Of(s.Width(s.Fill), s.Gap(8), s.Padding(10, 12), s.Radius(radius), s.Background(tk.Bg1), s.BorderWidth(1), s.BorderColor(tk.Border))
)

// openReview shows a pull request's review in its repository's tab.
func (a *app) openReview(repo string, number int) {
	a.closeFiles(repo)
	a.closeInbox(repo)
	a.setReviewTarget(repo, reviewTarget{Number: number, Mode: "all", Tab: "files"})
	a.loadReview(repo, number, false)
}

// setReviewTarget puts a review in a repository's tab.
func (a *app) setReviewTarget(repo string, t reviewTarget) {
	m := maps.Clone(a.reviewFor.Peek())
	m[repo] = &t
	a.reviewFor.Set(m)
}

// closeReview shows the graph again.
func (a *app) closeReview(repo string) {
	m := maps.Clone(a.reviewFor.Peek())
	delete(m, repo)
	a.reviewFor.Set(m)
}

// setReview changes what the review view shows.
func (a *app) setReview(repo string, change func(*reviewTarget)) {
	t := a.reviewFor.Peek()[repo]
	if t == nil {
		return
	}
	next := *t
	change(&next)
	a.setReviewTarget(repo, next)
}

// patchReview changes what is known of a review.
func (a *app) patchReview(key string, change func(*reviewEntry)) {
	m := maps.Clone(a.reviews.Peek())
	e := m[key]
	change(&e)
	m[key] = e
	a.reviews.Set(m)
}

// pullOf is an open repository's pull request by its number.
func (a *app) pullOf(repo string, number int) (shared.PullRequest, bool) {
	return findRepoPull(a.pulls.Peek()[repo], number)
}

// pullKeyOf is "github.com/acme/widgets#42" for a pull request of an open repository, "" before its list loads; for the
// tab's own work, its workKey.
func (a *app) pullKeyOf(repo string, number int) string {
	if number == ownWork {
		return workKey(repo, a.workBranch(repo))
	}
	st := a.pulls.Peek()[repo]
	if st.Data != nil {
		return pullKey(*st.Data, number)
	}
	if st.HistoryData != nil {
		return pullKey(*st.HistoryData, number)
	}
	return ""
}

// loadReview reads (or reads again) what a review view shows: the review, the range to compare, the files, the
// commits. The changes since the user's last review, comment or look are compared from that point.
func (a *app) loadReview(repo string, number int, force bool) {
	if number == ownWork {
		a.loadWorkReview(repo)
		return
	}
	key := reviewKey(repo, number)
	prev := a.reviews.Peek()[key]
	if prev.loading || !force && prev.data != nil && time.Since(prev.at) < time.Minute {
		return
	}
	pr, ok := a.pullOf(repo, number)
	if !ok {
		a.patchReview(key, func(e *reviewEntry) {
			e.err = "Pull request #" + strconv.Itoa(number) + " is not among this repository’s recent pull requests"
		})
		return
	}
	since := prev.since
	if since == nil {
		var seen *shared.PullSeen
		if k := a.pullKeyOf(repo, number); k != "" {
			if m, ok := a.settings.Peek().PullsSeen[k]; ok {
				seen = &m
			}
		}
		since = lastInteraction(pr.Activity, seen)
	}
	marks := a.viewedMarks.Peek()[a.pullKeyOf(repo, number)].Files
	a.patchReview(key, func(e *reviewEntry) { e.loading, e.err, e.since = true, "", since })
	var next reviewEntry
	a.run(func() {
		next = reviewEntry{since: since, at: time.Now()}
		fetched, err := a.b.PullReview(repo, number)
		if err != nil {
			next.err = shared.DescribeError(err)
			return
		}
		head := cmpOr(fetched.HeadSha, pr.HeadSha)
		opts := shared.PreparePullReviewOptions{Head: head, BaseRef: pr.BaseRef}
		if fetched.BaseSha != "" {
			opts.BaseSHA = &fetched.BaseSha
		}
		if since != nil && since.sha != "" {
			opts.Since = &since.sha
		}
		rng, err := a.b.PreparePullReview(repo, number, opts)
		if err != nil {
			next.err = shared.DescribeError(err)
			return
		}
		if next.files, err = a.b.CompareFiles(repo, rng.Base, rng.Head); err != nil {
			next.err = shared.DescribeError(err)
			return
		}
		if rng.Since != nil && rng.SinceState != "missing" && *rng.Since != rng.Head {
			next.sinceFiles, _ = a.b.CompareFiles(repo, *rng.Since, rng.Head)
		}
		if page, err := a.b.Log(repo, shared.LogOptions{Revisions: []string{rng.Head, "^" + rng.Base}, MaxCount: 250}); err == nil {
			next.commits = page.Commits
		}
		next.rng = &rng
		next.data = settleReview(&fetched, rng.Head, marks, a.changedSince(repo, rng.Head))
	}, func() {
		a.patchReview(key, func(e *reviewEntry) {
			if next.err != "" {
				e.loading, e.err, e.at = false, next.err, next.at
				return
			}
			*e = next
		})
	})
}

// changedSince tells which files changed between a commit and head, nil when it cannot be told.
func (a *app) changedSince(repo, head string) func(sha string) map[string]bool {
	return func(sha string) map[string]bool {
		files, err := a.b.CompareFiles(repo, sha, head)
		if err != nil {
			return nil
		}
		out := map[string]bool{}
		for _, f := range files {
			out[f.Path] = true
			if f.OldPath != "" {
				out[f.OldPath] = true
			}
		}
		return out
	}
}

// reloadReviewData asks the service again for the threads, reviews and Viewed marks, after a change made here.
func (a *app) reloadReviewData(repo string, number int) {
	key := reviewKey(repo, number)
	e := a.reviews.Peek()[key]
	if e.rng == nil {
		a.loadReview(repo, number, true)
		return
	}
	head := e.rng.Head
	marks := a.viewedMarks.Peek()[a.pullKeyOf(repo, number)].Files
	var (
		data *shared.PullReviewData
		err  error
	)
	a.run(func() {
		var fetched shared.PullReviewData
		if fetched, err = a.b.PullReview(repo, number); err == nil {
			data = settleReview(&fetched, head, marks, func(string) map[string]bool { return nil })
		}
	}, func() {
		if err != nil {
			a.toastError(err)
			return
		}
		a.patchReview(key, func(e *reviewEntry) { e.data = data })
	})
}

// reviewAction does something to a pull request from the review view, then reads its review again.
func (a *app) reviewAction(repo string, number int, action shared.ReviewAction, done func(ok bool)) {
	var err error
	a.run(func() { err = a.b.PullReviewAction(repo, number, action) }, func() {
		if err != nil {
			a.toastError(err)
		} else {
			a.reloadReviewData(repo, number)
		}
		if done != nil {
			done(err == nil)
		}
	})
}

// setViewed marks a file viewed (or not) on the service, or in Adar where the service keeps no marks.
func (a *app) setViewed(repo string, number int, file string, viewed bool) {
	key := reviewKey(repo, number)
	e := a.reviews.Peek()[key]
	if e.data == nil {
		return
	}
	put := func(v shared.FileViewed) {
		a.patchReview(key, func(e *reviewEntry) {
			d := *e.data
			d.Viewed = maps.Clone(d.Viewed)
			if d.Viewed == nil {
				d.Viewed = map[string]shared.FileViewed{}
			}
			d.Viewed[file] = v
			e.data = &d
		})
	}
	before := e.data.Viewed[file]
	if viewed {
		put(shared.FileViewedViewed)
	} else {
		put(shared.FileViewedUnviewed)
	}
	if e.data.Features.Viewed == "adar" {
		pull := a.pullKeyOf(repo, number)
		if pull == "" || e.rng == nil {
			return
		}
		head := ""
		if viewed {
			head = e.rng.Head
		}
		a.markViewed(pull, file, head)
		return
	}
	var err error
	a.run(func() {
		err = a.b.PullReviewAction(repo, number, shared.ReviewAction{Kind: shared.ReviewActionKindViewed, Path: file, Viewed: viewed})
	}, func() {
		if err != nil {
			put(before)
			a.toastError(err)
		}
	})
}

// reviewDraftsOf are the comments kept for a pull request's review.
func (a *app) reviewDraftsOf(pull string) []shared.DraftComment { return a.reviewDrafts.Get()[pull] }

func (a *app) setDrafts(pull string, list []shared.DraftComment) {
	m := maps.Clone(a.reviewDrafts.Peek())
	if len(list) == 0 {
		delete(m, pull)
	} else {
		m[pull] = list
	}
	a.reviewDrafts.Set(m)
}

// submitReview submits the review with its verdict, summary and the comments kept for it.
func (a *app) submitReview(repo string, number int, event shared.ReviewEvent, body string, done func(bool)) {
	pull := a.pullKeyOf(repo, number)
	pr, ok := a.pullOf(repo, number)
	e := a.reviews.Peek()[reviewKey(repo, number)]
	head := pr.HeadSha
	if e.rng != nil {
		head = e.rng.Head
	}
	if pull == "" || !ok || head == "" {
		done(false)
		return
	}
	drafts := a.reviewDrafts.Peek()[pull]
	var err error
	a.run(func() {
		err = a.b.PullReviewAction(repo, number, shared.ReviewAction{Kind: shared.ReviewActionKindSubmit, Commit: head, Event: event, Body: body, Comments: drafts})
	}, func() {
		if err != nil {
			a.toastError(err)
			done(false)
			return
		}
		a.setDrafts(pull, nil)
		what := map[shared.ReviewEvent]string{shared.ReviewEventApprove: "Approved", shared.ReviewEventRequestChanges: "Changes requested", shared.ReviewEventComment: "Review submitted"}[event]
		detail := ""
		if n := len(drafts); n > 0 {
			detail = "With " + pluralize(n, "comment", "comments") + " on " + providerName(pr)
		}
		a.notify(toastSuccess, what+" · "+pr.Title, toastOpts{detail: detail})
		a.reloadReviewData(repo, number)
		a.loadPulls(repo, true)
		a.markSeen(repo, pr)
		done(true)
	})
}

// reviewTitle is the review's title for a pull request: its state, title and number, its branches and its author.
func (a *app) reviewTitle(number int, pr func() (shared.PullRequest, bool), entry func() reviewEntry) {
	ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
		ui.Row().Style(s.Gap(6), s.Align(s.Center), s.MinWidth(0)).Children(func() {
			pullStateIcon(ui.Untrack(func() shared.PullRequest { p, _ := pr(); return p }).State, 14)
			ui.Text(func() string {
				if p, ok := pr(); ok {
					return p.Title
				}
				if d := entry().data; d != nil {
					return d.Title
				}
				return "Pull request #" + strconv.Itoa(number)
			}).Style(s.FontWeight(s.Semibold), s.MaxLines(1), s.MinWidth(0))
			ui.Text(func() string {
				if p, ok := pr(); ok {
					return pullRef(p)
				}
				return "#" + strconv.Itoa(number)
			}).Style(s.Font(fontMono), s.FontSize(fsSM), s.TextColor(tk.Text3), s.NoShrink(true))
		})
		ui.Text(func() string {
			p, ok := pr()
			if !ok {
				return ""
			}
			head := p.HeadRef
			if p.HeadFork != nil {
				if owner, _, ok := strings.Cut(*p.HeadFork, "/"); ok {
					head = owner + ":" + head
				}
			}
			return head + " → " + p.BaseRef + " · " + orStr(p.AuthorName, p.Author)
		}).Style(s.FontSize(fsXS), s.TextColor(tk.Text3), s.MaxLines(1))
	})
}

// reviewView is a pull request's review, or that of the tab's own work, in repo's tab.
func (a *app) reviewView(repo string, number int) {
	key := reviewKey(repo, number)
	target := func() reviewTarget {
		if t := a.reviewFor.Get()[repo]; t != nil {
			return *t
		}
		return reviewTarget{Number: number, Mode: "all", Tab: "files"}
	}
	entry := func() reviewEntry { return a.reviews.Get()[key] }
	work := number == ownWork
	prOnly := func() shared.PullRequest {
		if work {
			// Notes can be left on it, as comments on an open pull request.
			base := "the base branch"
			if w := entry().work; w != nil && w.BaseRef != nil {
				base = shortBase(*w.BaseRef)
			}
			return shared.PullRequest{State: shared.PullStateOpen, BaseRef: base}
		}
		p, _ := a.pullOfTracked(repo, number)
		return p
	}
	pr := func() (shared.PullRequest, bool) { return a.pullOfTracked(repo, number) }
	canSince := func() bool {
		e := entry()
		return e.since != nil && e.rng != nil && e.rng.Since != nil && e.rng.SinceState != "missing"
	}
	mode := func() string {
		if target().Mode == "since" && canSince() {
			return "since"
		}
		return "all"
	}
	ui.Shortcut(0, ui.KeyEscape, func() { a.closeReview(repo) })
	ui.Column().Style(s.Grow(1), s.MinHeight(0), s.MinWidth(0), s.Width(s.Fill), s.Background(tk.Bg0)).Children(func() {
		ui.Row().Style(rvBar).Children(func() {
			ui.ButtonBase().Label("Back to the graph (Esc)").Tooltip("Back to the graph (Esc)").Style(toolIcon).OnClick(func() { a.closeReview(repo) }).
				Children(func() { ui.Icon(icon("arrow-left")).Style(s.Width(16), s.Height(16)) })
			if work {
				a.workTitle(repo, entry)
			} else {
				a.reviewTitle(number, pr, entry)
			}
			ui.Show(func() bool {
				e := entry()
				return work && !e.loading && !e.at.IsZero() && a.workChanged.Get()[repo].After(e.at)
			}, func() {
				ui.Button("Changed since: look again").Tooltip("The worktree changed after this review looked at it").OnClick(func() { a.loadReview(repo, number, true) })
			})
			ui.Show(func() bool { return target().Tab == "files" }, func() {
				ui.Row().Style(rvSeg).Children(func() {
					segButton(func() string { return "All changes " + countText(len(entry().files)) }, func() bool { return mode() == "all" }, func() bool { return true },
						func() { a.setReview(repo, func(t *reviewTarget) { t.Mode = "all" }) })
					segButton(func() string {
						label := "Since your review"
						if e := entry(); e.since != nil {
							switch e.since.how {
							case newsComment:
								label = "Since your comment"
							case newsSeen:
								label = "Since you looked"
							}
						}
						if canSince() {
							label += " " + countText(len(entry().sinceFiles))
						}
						return label
					}, func() bool { return mode() == "since" }, canSince, func() { a.setReview(repo, func(t *reviewTarget) { t.Mode = "since" }) })
				})
			})
			ui.Row().Style(rvSeg).Children(func() {
				tab := func(id, label string, count func() string) {
					segButton(func() string { return label + " " + count() }, func() bool { return target().Tab == id }, func() bool { return true },
						func() { a.setReview(repo, func(t *reviewTarget) { t.Tab = id }) })
				}
				tab("files", "Files", func() string { return "" })
				if !work {
					tab("conversation", "Conversation", func() string {
						if d := entry().data; d != nil {
							return strconv.Itoa(len(d.Comments) + len(d.Reviews))
						}
						return ""
					})
				}
				tab("commits", "Commits", func() string { return countText(len(entry().commits)) })
			})
			ui.ButtonBase().Label("Refresh").Tooltip("Refresh").Style(toolIcon).Disabled(func() bool { return entry().loading }).OnClick(func() { a.loadReview(repo, number, true) }).
				Children(func() { ui.Icon(icon("refresh-cw")).Style(s.Width(15), s.Height(15)) })
			ui.Show(func() bool { _, ok := pr(); return ok }, func() {
				p := ui.Untrack(prOnly)
				label := "Open on " + providerName(p)
				ui.ButtonBase().Label(label).Tooltip(label).Style(toolIcon).OnClick(func() { a.OpenURL(p.URL + reviewPage[p.Provider]) }).
					Children(func() { ui.Icon(icon("external-link")).Style(s.Width(15), s.Height(15)) })
			})
		})
		type state struct {
			kind string
			at   time.Time
			tab  string
			mode string
			path string
		}
		ui.DynamicOn(func() state {
			e := entry()
			st := state{at: e.at, tab: target().Tab, mode: mode(), path: target().Path}
			switch {
			case e.err != "" && e.data == nil:
				st.kind = "error"
			case e.data == nil || e.rng == nil:
				st.kind = "loading"
			default:
				st.kind = "ready"
			}
			return st
		}, func(st state) {
			e := ui.Untrack(entry)
			switch st.kind {
			case "error":
				ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(10), s.TextColor(tk.Text2)).Children(func() {
					ui.Text("The review could not be loaded").Style(s.FontWeight(s.Semibold), s.TextColor(tk.Text1))
					ui.Text(e.err).Style(s.FontSize(fsSM), s.TextAlign(s.Center), s.MaxWidth(480))
					ui.Button("Try again").OnClick(func() { a.loadReview(repo, number, true) })
				})
			case "loading":
				ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(10), s.TextColor(tk.Text3)).Children(func() {
					ui.Spinner().Style(s.Width(22), s.Height(22))
					what := "Getting the pull request’s commits…"
					if work {
						what = "Looking at the worktree…"
					}
					ui.Text(what).Style(s.FontSize(fsSM))
				})
			default:
				p := ui.Untrack(prOnly)
				switch st.tab {
				case "conversation":
					a.reviewConversation(repo, number, *e.data, p)
				case "commits":
					a.reviewCommits(repo, e)
				default:
					a.reviewFiles(repo, number, st.mode, st.path, e, p)
				}
			}
		})
	})
}

// reviewPage is the page of a pull request's changes on each service.
var reviewPage = map[shared.HostingProvider]string{
	shared.HostingProviderGithub: "/files", shared.HostingProviderGitlab: "/diffs", shared.HostingProviderBitbucketCloud: "/diff",
	shared.HostingProviderBitbucketServer: "/diff", shared.HostingProviderAzure: "?_a=files",
}

// countText is n as a segment's count, "" for none.
func countText(n int) string {
	if n == 0 {
		return ""
	}
	return strconv.Itoa(n)
}

// segButton is a button of a segmented control.
func segButton(label func() string, on, enabled func() bool, click func()) {
	ui.ButtonBase().Label(label).Disabled(func() bool { return !enabled() }).Style(s.Dynamic(func() s.Attr {
		if on() {
			return rvSegOn
		}
		return rvSegBtn
	})).OnClick(click).Children(func() { ui.Text(label).Style(s.MaxLines(1)) })
}

// reviewFiles is the Files tab: the list of files with their Viewed marks, and one file's diff with its threads.
func (a *app) reviewFiles(repo string, number int, mode, chosen string, e reviewEntry, pr shared.PullRequest) {
	data := *e.data
	var since []shared.FileChange
	if mode == "since" {
		since = e.sinceFiles
		if since == nil {
			since = []shared.FileChange{}
		}
	}
	groups := fileGroups(e.files, since)
	showGenerated := ui.NewSignal(false)
	filter := ui.NewSignal("")
	order := func() []shared.FileChange {
		out := slices.Concat(groups.changed, groups.reviewed)
		if showGenerated.Get() {
			out = append(out, groups.generated...)
		}
		return out
	}
	all := slices.Concat(groups.changed, groups.reviewed, groups.generated)
	current := chosen
	if !slices.ContainsFunc(all, func(f shared.FileChange) bool { return f.Path == chosen }) {
		current = ""
		if o := ui.Untrack(order); len(o) > 0 {
			current = o[0].Path
		}
	}
	counts := threadCounts(data.Threads)
	viewed := func(p string) bool {
		d := a.reviews.Get()[reviewKey(repo, number)].data
		return d != nil && d.Viewed[p] == shared.FileViewedViewed
	}
	selectFile := func(p string) { a.setReview(repo, func(t *reviewTarget) { t.Path = p }) }
	// V marks the file viewed; N and P (J and K) go to the next and the previous one.
	step := func(by int) {
		o := ui.Untrack(order)
		if i := slices.IndexFunc(o, func(f shared.FileChange) bool { return f.Path == current }); i+by >= 0 && i+by < len(o) {
			selectFile(o[i+by].Path)
		}
	}
	ui.Shortcut(0, ui.KeyV, func() {
		if current != "" {
			a.setViewed(repo, number, current, !ui.Untrack(func() bool { return viewed(current) }))
		}
	})
	for _, k := range []struct {
		key ui.Key
		by  int
	}{{ui.KeyN, 1}, {ui.KeyJ, 1}, {ui.KeyP, -1}, {ui.KeyK, -1}} {
		ui.Shortcut(0, k.key, func() { step(k.by) })
	}
	from := e.rng.Base
	if mode == "since" && e.rng.Since != nil {
		from = *e.rng.Since
	}
	ui.Row().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Align(s.Stretch)).Children(func() {
		ui.Column().Style(s.Width(280), s.NoShrink(true), s.BorderWidth(0, 1, 0, 0), s.BorderColor(tk.Border), s.Background(tk.Bg1)).Children(func() {
			ui.Column().Style(s.Gap(8), s.Padding(10, 10, 8, 10), s.BorderWidth(0, 0, 1, 0), s.BorderColor(tk.Border), s.Width(s.Fill)).Children(func() {
				ui.Text(func() string {
					n := 0
					for _, f := range e.files {
						if viewed(f.Path) {
							n++
						}
					}
					return strconv.Itoa(n) + " of " + strconv.Itoa(len(e.files)) + " viewed"
				}).Style(s.FontSize(fsXS), s.TextColor(tk.Text2))
				ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Width(s.Fill), s.Height(26), s.Padding(0, 8), s.Radius(radius), s.BorderWidth(1), s.BorderColor(tk.BorderStrong), s.Background(tk.BgInput), s.TextColor(tk.Text3)).Children(func() {
					ui.Icon(icon("search")).Style(s.Width(13), s.Height(13))
					ui.TextInput(filter).Placeholder("Filter files").Label("Filter files").Style(s.Grow(1), s.BorderWidth(0), s.Background(s.Transparent), s.Padding(0), s.FontSize(fsSM))
				})
			})
			ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Padding(4, 0)).Children(func() {
					list := func(files []shared.FileChange, dim, fresh bool) {
						ui.Dynamic(func() {
							q := strings.ToLower(strings.TrimSpace(filter.Get()))
							lastDir := ""
							for _, f := range files {
								if q != "" && !strings.Contains(strings.ToLower(f.Path), q) {
									continue
								}
								if dir := path.Dir(f.Path); dir != "." && dir != lastDir {
									ui.Text(dir).Style(s.Padding(6, 10, 2, 10), s.FontSize(fsXS), s.TextColor(tk.Text3), s.MaxLines(1))
									lastDir = dir
								}
								a.reviewFileRow(repo, number, f, f.Path == current, dim, fresh, counts[f.Path], viewed, selectFile)
							}
						})
					}
					if mode == "since" {
						ui.Text("CHANGED SINCE · "+strconv.Itoa(len(groups.changed))).Style(detLabel, s.Padding(6, 10))
					}
					list(groups.changed, false, mode == "since")
					if mode == "since" && len(groups.reviewed) > 0 {
						ui.Text("ALREADY REVIEWED · "+strconv.Itoa(len(groups.reviewed))).Style(detLabel, s.Padding(10, 10, 6, 10))
						list(groups.reviewed, true, false)
					}
					if len(groups.generated) > 0 {
						ui.ButtonBase().Label("Generated files").Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.Padding(8, 10), s.Width(s.Fill), s.FontSize(fsSM), s.TextColor(tk.Text2)).
							OnClick(func() { showGenerated.Set(!showGenerated.Peek()) }).Children(func() {
							ui.Icon(func() *ui.SVG {
								if showGenerated.Get() {
									return icon("chevron-down")
								}
								return icon("chevron-right")
							}).Style(s.Width(13), s.Height(13))
							ui.Text(pluralize(len(groups.generated), "generated file", "generated files"))
							ui.Text("lockfiles, builds").Style(s.TextColor(tk.Text3))
						})
						ui.Show(showGenerated.Get, func() { list(groups.generated, true, false) })
					}
					if len(all) == 0 {
						text := "No files changed."
						if mode == "since" {
							text = "No files changed since."
						}
						ui.Text(text).Style(s.Padding(12), s.FontSize(fsSM), s.TextColor(tk.Text3))
					}
				})
			})
		})
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill)).Children(func() {
			if mode == "since" && e.since != nil {
				when := ""
				if t, err := time.Parse(time.RFC3339, e.since.at); err == nil {
					when = relativeTime(t.Unix(), time.Now().Unix())
				}
				b := sinceBanner(*e.rng, e.since.how, when, cmpOr(pr.BaseRef, "the base branch"))
				if e.work != nil {
					b = workSinceBanner(*e.work, len(e.sinceFiles), when, pr.BaseRef)
				}
				if b.text != "" {
					look := s.Of(s.Padding(8, 14), s.FontSize(fsSM), s.Width(s.Fill), s.BorderWidth(0, 0, 1, 0), s.BorderColor(tk.Border), s.TextColor(tk.Text1))
					if b.tone == "new" {
						look = s.Of(look, s.Background(laneColor(2).Alpha(0.1)), s.TextColor(laneInk(2)))
					}
					ui.Text(b.text).Style(look)
				}
			}
			if e.work != nil && e.work.UncommittedLeftOut > 0 {
				ui.Text(pluralize(e.work.UncommittedLeftOut, "file", "files")+" not committed are too many to review here: these are its commits only.").
					Style(s.Padding(8, 14), s.FontSize(fsSM), s.Width(s.Fill), s.BorderWidth(0, 0, 1, 0), s.BorderColor(tk.Border), s.TextColor(tk.Text1))
			}
			if p := data.PendingOnService; p != nil {
				ui.Text("You started a review on "+providerName(pr)+" with "+pluralize(p.Comments, "comment", "comments")+": submitting from Adar adds yours to it and sends them all.").
					Style(s.Padding(8, 14), s.FontSize(fsSM), s.Width(s.Fill), s.BorderWidth(0, 0, 1, 0), s.BorderColor(tk.Border), s.TextColor(tk.Text1))
			}
			var file *shared.FileChange
			for i := range all {
				if all[i].Path == current {
					file = &all[i]
				}
			}
			if file == nil {
				ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8), s.TextColor(tk.Text3)).Children(func() {
					ui.Icon(icon("file-code-corner")).Style(s.Width(26), s.Height(26))
					ui.Text("No file to show").Style(s.FontWeight(s.Semibold), s.TextColor(tk.Text1))
				})
				return
			}
			o := ui.Untrack(order)
			next := ""
			if i := slices.IndexFunc(o, func(f shared.FileChange) bool { return f.Path == file.Path }); i >= 0 && i+1 < len(o) {
				next = o[i+1].Path
			}
			canComment := pr.State == shared.PullStateOpen || pr.State == shared.PullStateDraft
			a.reviewFileBody(repo, number, *file, from, e.rng.Head, data, mode == "all", canComment, next, selectFile)
		})
	})
}

// reviewFileRow is a file of the review's list.
func (a *app) reviewFileRow(repo string, number int, f shared.FileChange, selected, dim, fresh bool, threads int, viewed func(string) bool, choose func(string)) {
	look := s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(7), s.Height(26), s.Padding(0, 10), s.Width(s.Fill), s.FontSize(fsSM), s.TextColor(tk.Text1), s.Hover(s.Background(tk.Bg3)))
	if selected {
		look = s.Of(look, s.Background(tk.AccentSoft), s.TextColor(tk.Text0))
	}
	if dim {
		look = s.Of(look, s.Opacity(0.6))
	}
	title := f.Path
	if f.OldPath != "" {
		title = f.OldPath + " → " + f.Path
	}
	ui.ButtonBase().Label(f.Path).Tooltip(title).Style(look).OnClick(func() { choose(f.Path) }).Children(func() {
		ui.Text(statusLetters[f.Status]).Style(s.Font(fontMono), s.FontSize(10.5), s.FontWeight(s.Bold), s.TextColor(statusColor(f.Status)), s.Width(10), s.NoShrink(true))
		ui.Text(path.Base(f.Path)).Style(s.Grow(1), s.MinWidth(0), s.MaxLines(1))
		if threads > 0 {
			ui.Row().Style(s.Gap(3), s.Align(s.Center), s.FontSize(fsXS), s.TextColor(tk.Text2), s.NoShrink(true)).Tooltip("Open comment threads").Children(func() {
				ui.Icon(icon("message-square")).Style(s.Width(11), s.Height(11))
				ui.Text(strconv.Itoa(threads))
			})
		}
		if f.Binary {
			ui.Text("bin").Style(s.FontSize(fsXS), s.TextColor(tk.Text3))
		} else {
			ui.Row().Style(s.Gap(4), s.Font(fontMono), s.FontSize(10.5), s.NoShrink(true)).Children(func() {
				ui.Text("+" + strconv.Itoa(derefInt(f.Additions))).Style(s.TextColor(tk.FileAdded))
				ui.Text("−" + strconv.Itoa(derefInt(f.Deletions))).Style(s.TextColor(tk.FileDeleted))
			})
		}
		ui.Row().Style(s.Width(13), s.NoShrink(true), s.Justify(s.Center)).Children(func() {
			ui.Dynamic(func() {
				d := a.reviews.Get()[reviewKey(repo, number)].data
				v := shared.FileViewed("")
				if d != nil {
					v = d.Viewed[f.Path]
				}
				switch {
				case v == shared.FileViewedViewed:
					ui.Icon(icon("check")).Style(s.Width(13), s.Height(13), s.TextColor(tk.Accent)).Label("Viewed")
				case v == shared.FileViewedChanged || fresh:
					ui.Box().Style(s.Width(7), s.Height(7), s.Radius(4), s.Background(laneColor(2))).Label("Changed since you viewed it")
				}
			})
		})
	})
}

// derefInt is *p, 0 for nil.
func derefInt(p *int) int {
	if p == nil {
		return 0
	}
	return *p
}

// composing is a new line comment being written: its side and lines (from 1).
type composing struct {
	side       shared.DiffSide
	start, end int
}

// reviewFileBody is one file of the review: its header, the threads on lines no longer in the diff, and its diff with
// the threads and the comments kept for the review under their lines.
func (a *app) reviewFileBody(repo string, number int, f shared.FileChange, from, to string, data shared.PullReviewData, againstBase, canComment bool, next string, onNext func(string)) {
	pull := a.pullKeyOf(repo, number)
	threads := threadsOf(data.Threads, f.Path, againstBase)
	viewedSig := ui.NewSignal(data.Viewed[f.Path] == shared.FileViewedViewed)
	isViewed := func() bool {
		d := a.reviews.Get()[reviewKey(repo, number)].data
		return d != nil && d.Viewed[f.Path] == shared.FileViewedViewed
	}
	ui.Watch(isViewed, func(v, _ bool) { viewedSig.Set(v) })
	ui.Watch(viewedSig.Get, func(v, _ bool) {
		if v != ui.Untrack(isViewed) {
			a.setViewed(repo, number, f.Path, v)
		}
	})
	ui.Row().Style(diffBar).Children(func() {
		ui.Text(statusLetters[f.Status]).Style(s.Font(fontMono), s.FontSize(10.5), s.FontWeight(s.Bold), s.TextColor(statusColor(f.Status)))
		name := f.Path
		if f.OldPath != "" {
			name = f.OldPath + " → " + f.Path
		}
		ui.Text(name).Style(s.Font(fontMono), s.FontSize(fsSM), s.MaxLines(1), s.Shrink(1), s.MinWidth(0))
		if !f.Binary {
			ui.Row().Style(s.Gap(4), s.Font(fontMono), s.FontSize(11), s.NoShrink(true)).Children(func() {
				ui.Text("+" + strconv.Itoa(derefInt(f.Additions))).Style(s.TextColor(tk.FileAdded))
				ui.Text("−" + strconv.Itoa(derefInt(f.Deletions))).Style(s.TextColor(tk.FileDeleted))
			})
		}
		ui.Box().Style(s.Grow(1))
		if data.Viewed[f.Path] == shared.FileViewedChanged {
			ui.Text("Changed since you viewed it").Style(s.FontSize(fsSM), s.TextColor(tk.Text3))
		}
		if number == ownWork && f.Status != shared.FileStatusDeleted {
			// The file on disk is the one reviewed: a small fix can be made by hand.
			ui.ButtonBase().Label("Edit").Tooltip("Edit the file").Style(diffTool).OnClick(func() { a.editFile(repo, f.Path) }).Children(func() { ui.Text("Edit") })
		}
		ui.Checkbox(viewedSig, "Viewed")
		if next != "" {
			ui.ButtonBase().Label("Next file").Tooltip("Next file (N)").Style(diffTool).OnClick(func() { onNext(next) }).Children(func() { ui.Text("Next file") })
		}
	})
	if len(threads.elsewhere) > 0 {
		open := ui.NewSignal(false)
		ui.Column().Style(s.Width(s.Fill), s.Padding(6, 12), s.Gap(6), s.BorderWidth(0, 0, 1, 0), s.BorderColor(tk.Border), s.Background(tk.Bg1)).Children(func() {
			ui.ButtonBase().Label("Threads elsewhere").Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.FontSize(fsSM), s.TextColor(tk.Text2)).
				OnClick(func() { open.Set(!open.Peek()) }).Children(func() {
				ui.Icon(func() *ui.SVG {
					if open.Get() {
						return icon("chevron-down")
					}
					return icon("chevron-right")
				}).Style(s.Width(13), s.Height(13))
				ui.Text(pluralize(len(threads.elsewhere), "comment thread", "comment threads") + " on lines that changed or are not in this comparison")
			})
			ui.Show(open.Get, func() {
				for _, t := range threads.elsewhere {
					where := "Old side"
					if t.Outdated {
						where = "Outdated"
					}
					line := "?"
					if t.OriginalLine != nil {
						line = strconv.Itoa(*t.OriginalLine)
					} else if t.Line != nil {
						line = strconv.Itoa(*t.Line)
					}
					ui.Text(where+" · line "+line).Style(s.FontSize(fsXS), s.TextColor(tk.Text3))
					a.reviewThread(repo, number, t, canComment, data.Viewer)
				}
			})
		})
	}
	loaded := ui.NewSignalFunc[*loadedDiff](nil, func(x, y *loadedDiff) bool { return x == y })
	target := shared.DiffTarget{Kind: shared.DiffCompare, From: from, To: to, Path: f.Path, OldPath: f.OldPath}
	var d loadedDiff
	a.run(func() { d = a.readDiff(repo, target) }, func() { loaded.Set(&d) })
	writing := ui.NewSignal[*composing](nil)
	state := &editor.DiffState{Old: editor.NewBuffer(""), New: editor.NewBuffer(""), Font: editor.Font{Family: fontMono, Size: 12.5}}
	a.bindLongLineWrap(func(value bool) { state.Wrap = value; state.Refresh() })
	if canComment {
		state.OnGutterButton = func(r editor.DiffLineRange) {
			side := shared.DiffSideRight
			if r.Side == editor.DiffOld {
				side = shared.DiffSideLeft
			}
			writing.Set(&composing{side: side, start: r.Start + 1, end: r.End + 1})
		}
	}
	// The annotations: threads, then the comments kept, then the one being written, under their lines.
	type note struct {
		threads []shared.ReviewThread
		draft   int
		new     bool
	}
	notes := map[string]note{}
	place := func() {
		var list []editor.DiffAnnotation
		clear(notes)
		add := func(side shared.DiffSide, line int, key string, n note, height float32) {
			es := editor.DiffNew
			if side == shared.DiffSideLeft {
				es = editor.DiffOld
			}
			notes[key] = n
			list = append(list, editor.DiffAnnotation{Side: es, Line: line - 1, Height: height, Key: key})
		}
		for _, slot := range threads.lineOrder {
			ts := threads.byLine[slot]
			side, num, _ := strings.Cut(slot, ":")
			line, _ := strconv.Atoi(num)
			sd := shared.DiffSideRight
			if side == "L" {
				sd = shared.DiffSideLeft
			}
			add(sd, line, "t:"+slot, note{threads: ts}, threadsHeight(ts, canComment))
		}
		for i, dr := range a.reviewDrafts.Peek()[pull] {
			if dr.Path == f.Path {
				add(dr.Side, dr.Line, "d:"+strconv.Itoa(i), note{draft: i}, textHeight(dr.Body)+74)
			}
		}
		if w := writing.Peek(); w != nil {
			add(w.side, w.end, "new", note{new: true}, 178)
		}
		state.Annotations = list
	}
	state.RenderAnnotation = func(an editor.DiffAnnotation) {
		key, _ := an.Key.(string)
		n := notes[key]
		ui.Column().Style(s.Width(s.Fill), s.Padding(6, 12), s.Gap(6), s.Background(tk.Bg0)).Children(func() {
			switch {
			case n.new:
				a.reviewComposer(repo, number, pull, f.Path, writing, commentedLines(state), data.Features.Suggestions)
			case n.threads != nil:
				for _, t := range n.threads {
					a.reviewThread(repo, number, t, canComment, data.Viewer)
				}
			default:
				a.reviewDraftCard(pull, n.draft)
			}
		})
	}
	ui.Effect(func() {
		_ = writing.Get()
		_ = a.reviewDrafts.Get()
		ui.Untrack(func() struct{} { place(); state.Refresh(); return struct{}{} })
	})
	mode := ui.NewMemo(func() shared.DiffViewMode { return a.settings.Get().DiffViewMode })
	ui.Dynamic(func() {
		d := loaded.Get()
		switch {
		case d == nil:
			ui.Box().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() { ui.Spinner() })
		case d.err != nil:
			diffNote("triangle-alert", "Could not load the diff", shared.DescribeError(d.err))
		case d.diff.Binary:
			diffNote("file", "Binary file", "Its changes cannot be shown as text.")
		default:
			lang := editor.LanguageFor(f.Path)
			state.Old.SetLanguage(lang)
			state.New.SetLanguage(lang)
			state.Old.Reset(d.old)
			state.New.Reset(d.new)
			state.Layout = editor.DiffUnified
			if mode.Get() == shared.DiffViewSplit {
				state.Layout = editor.DiffSplit
			}
			editor.DiffView(state).Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0))
		}
	})
}

// textHeight is about how high a comment's text shows in an annotation.
func textHeight(text string) float32 {
	lines := 0
	for _, l := range strings.Split(strings.TrimSpace(text), "\n") {
		lines += 1 + len([]rune(l))/96
	}
	return float32(max(1, lines)) * 19
}

// threadsHeight is about how high threads show under their line.
func threadsHeight(threads []shared.ReviewThread, canReply bool) float32 {
	h := float32(12)
	for _, t := range threads {
		h += 22
		for _, c := range t.Comments {
			h += 30 + textHeight(c.Body)
		}
		if canReply && t.CanReply {
			h += 34
		}
	}
	return h
}

// reviewThread is a comment thread: its comments, a reply and resolving it.
func (a *app) reviewThread(repo string, number int, t shared.ReviewThread, canAct bool, viewer string) {
	replying := ui.NewSignal(false)
	reply := ui.NewSignal("")
	busy := ui.NewSignal(false)
	look := s.Of(rvCard)
	if t.Resolved {
		look = s.Of(look, s.Opacity(0.7))
	}
	ui.Column().Style(look).Children(func() {
		if t.Resolved || t.Outdated {
			words := []string{}
			if t.Resolved {
				words = append(words, "Resolved")
			}
			if t.Outdated {
				words = append(words, "Outdated")
			}
			ui.Text(strings.Join(words, " · ")).Style(s.FontSize(fsXS), s.FontWeight(s.Semibold), s.TextColor(tk.Text3))
		}
		for _, c := range t.Comments {
			reviewComment(c.Author, c.Body, c.CreatedAt, viewer)
		}
		if !canAct {
			return
		}
		ui.Show(replying.Get, func() {
			ui.TextArea(reply).Placeholder("Reply…").Label("Reply").Style(s.Width(s.Fill), s.MinHeight(60), s.FontSize(fsSM)).Focus()
			ui.Row().Style(s.Gap(6), s.Justify(s.End), s.Width(s.Fill)).Children(func() {
				ui.Button("Cancel").OnClick(func() { replying.Set(false) })
				ui.PrimaryButton("Reply").Disabled(func() bool { return busy.Get() || strings.TrimSpace(reply.Get()) == "" }).OnClick(func() {
					last := t.Comments[len(t.Comments)-1].ID
					busy.Set(true)
					a.reviewAction(repo, number, shared.ReviewAction{Kind: shared.ReviewActionKindReply, ThreadID: t.ID, CommentID: last, Body: reply.Peek()}, func(ok bool) {
						busy.Set(false)
						if ok {
							reply.Set("")
							replying.Set(false)
						}
					})
				})
			})
		}, func() {
			ui.Row().Style(s.Gap(6)).Children(func() {
				if t.CanReply && len(t.Comments) > 0 {
					ui.Button("Reply…").OnClick(func() { replying.Set(true) })
				}
				if t.CanResolve {
					label := "Resolve"
					if t.Resolved {
						label = "Unresolve"
					}
					ui.Button(label).OnClick(func() {
						a.reviewAction(repo, number, shared.ReviewAction{Kind: shared.ReviewActionKindResolve, ThreadID: t.ID, Resolved: !t.Resolved}, nil)
					})
				}
			})
		})
	})
}

// reviewComment is a comment: who wrote it, when, and its text.
func reviewComment(author, body, at, viewer string) {
	name := author
	if strings.EqualFold(author, viewer) {
		name = "You"
	}
	ui.Column().Style(s.Gap(4), s.Width(s.Fill)).Children(func() {
		ui.Row().Style(s.Gap(7), s.Align(s.Center)).Children(func() {
			avatar(author, author, 18)
			ui.Text(name).Style(s.FontSize(fsSM), s.FontWeight(s.Semibold), s.TextColor(tk.Text0))
			ui.Text(isoAgo(at)).Style(s.FontSize(fsXS), s.TextColor(tk.Text3))
		})
		markdown.View(body, &markdown.Options{}).Style(s.Width(s.Fill), s.FontSize(fsSM), s.TextColor(tk.Text1))
	})
}

// commentedLines reads the lines a comment is on from the diff.
func commentedLines(state *editor.DiffState) func(composing) []string {
	return func(c composing) []string {
		text := state.New
		if c.side == shared.DiffSideLeft {
			text = state.Old
		}
		var lines []string
		for i := c.start - 1; i < min(c.end, text.LineCount()); i++ {
			lines = append(lines, text.Line(i))
		}
		return lines
	}
}

// suggestionBlock writes a suggested change as the service reads it: lines that replace the commented ones.
func suggestionBlock(kind shared.ReviewFeaturesSuggestions, lines []string) string {
	open := "```suggestion"
	if kind == shared.ReviewFeaturesSuggestionsGitlab {
		open += ":-" + strconv.Itoa(max(0, len(lines)-1)) + "+0"
	}
	return open + "\n" + strings.Join(lines, "\n") + "\n```"
}

// reviewComposer writes a new line comment: kept for the review, or posted at once; on the tab's own work, a note for
// the agent. linesOf reads the lines it is on; suggestions is how a change is suggested, nil where it cannot be.
func (a *app) reviewComposer(repo string, number int, pull, file string, writing *ui.Signal[*composing], linesOf func(composing) []string, suggestions *shared.ReviewFeaturesSuggestions) {
	body := ui.NewSignal("")
	busy := ui.NewSignal(false)
	w := ui.Untrack(writing.Get)
	if w == nil {
		return
	}
	draft := func() shared.DraftComment {
		d := shared.DraftComment{Path: file, Side: w.side, Line: w.end, Body: strings.TrimSpace(body.Peek())}
		if w.start != w.end {
			d.StartLine = w.start
		}
		if number == ownWork {
			d.Quote = noteQuote(linesOf(*w))
		}
		return d
	}
	lines := "line " + strconv.Itoa(w.end)
	if w.start != w.end {
		lines = "lines " + strconv.Itoa(w.start) + "–" + strconv.Itoa(w.end)
	}
	ui.Column().Style(rvCard).Children(func() {
		title, hint, add := "Comment on "+lines, "Leave a comment", "Add to review"
		if number == ownWork {
			title, hint, add = "Note on "+lines, "What should the agent change?", "Add note"
		}
		ui.Text(title).Style(s.FontSize(fsXS), s.FontWeight(s.Semibold), s.TextColor(tk.Text3))
		ui.TextArea(body).Placeholder(hint).Label("Comment").Style(s.Width(s.Fill), s.MinHeight(56), s.FontSize(fsSM)).Focus()
		ui.Row().Style(s.Gap(6), s.Justify(s.End), s.Width(s.Fill)).Children(func() {
			if suggestions != nil && w.side == shared.DiffSideRight {
				ui.Button("Suggest a change").Tooltip("Write the lines as they should be").OnClick(func() {
					text := strings.TrimRight(body.Peek(), "\n")
					if text != "" {
						text += "\n"
					}
					body.Set(text + suggestionBlock(*suggestions, linesOf(*w)))
				})
				ui.Box().Style(s.Grow(1))
			}
			ui.Button("Cancel").OnClick(func() { writing.Set(nil) })
			if number != ownWork {
				ui.Button("Comment now").Disabled(func() bool { return busy.Get() || strings.TrimSpace(body.Get()) == "" }).OnClick(func() {
					e := a.reviews.Peek()[reviewKey(repo, number)]
					if e.rng == nil {
						return
					}
					d := draft()
					busy.Set(true)
					a.reviewAction(repo, number, shared.ReviewAction{Kind: shared.ReviewActionKindComment, Commit: e.rng.Head, Comment: &d}, func(ok bool) {
						busy.Set(false)
						if ok {
							writing.Set(nil)
						}
					})
				})
			}
			ui.PrimaryButton(add).Disabled(func() bool { return strings.TrimSpace(body.Get()) == "" || pull == "" }).OnClick(func() {
				a.setDrafts(pull, append(slices.Clone(a.reviewDrafts.Peek()[pull]), draft()))
				writing.Set(nil)
			})
		})
	})
}

// reviewDraftCard is a comment kept for the review, under its line.
func (a *app) reviewDraftCard(pull string, index int) {
	list := a.reviewDrafts.Peek()[pull]
	if index >= len(list) {
		return
	}
	d := list[index]
	ui.Column().Style(rvCard, s.BorderColor(tk.AccentLine)).Children(func() {
		ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Width(s.Fill)).Children(func() {
			title := "PENDING"
			if strings.HasPrefix(pull, "work:") {
				title = "NOTE"
			}
			ui.Text(title).Style(s.FontSize(fsXS), s.FontWeight(s.Bold), s.TextColor(tk.Accent))
			ui.Box().Style(s.Grow(1))
			ui.Button("Delete").OnClick(func() {
				l := slices.Clone(a.reviewDrafts.Peek()[pull])
				if index < len(l) {
					a.setDrafts(pull, slices.Delete(l, index, index+1))
				}
			})
		})
		markdown.View(d.Body, &markdown.Options{}).Style(s.Width(s.Fill), s.FontSize(fsSM), s.TextColor(tk.Text1))
	})
}

// reviewConversation is the Conversation tab: the description, reviews, comments and events in order, and a box to
// comment.
func (a *app) reviewConversation(repo string, number int, data shared.PullReviewData, pr shared.PullRequest) {
	body := ui.NewSignal("")
	busy := ui.NewSignal(false)
	name := func(who string) string {
		if strings.EqualFold(who, data.Viewer) {
			return "You"
		}
		return who
	}
	ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
		ui.Column().Style(s.Gap(14), s.Padding(18, 24), s.MaxWidth(820), s.Width(s.Fill)).Children(func() {
			for _, e := range conversation(data, pr.CreatedAt) {
				ui.Row().Style(s.Gap(10), s.Align(s.Start), s.Width(s.Fill)).Children(func() {
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(6)).Children(func() {
						line := func(who, what, at string) {
							ui.Row().Style(s.Gap(6), s.Align(s.Center), s.FontSize(fsSM)).Children(func() {
								avatar(who, who, 20)
								ui.Text(name(who)).Style(s.FontWeight(s.Semibold), s.TextColor(tk.Text0))
								ui.Text(what).Style(s.TextColor(tk.Text2))
								ui.Text(isoAgo(at)).Style(s.TextColor(tk.Text3))
							})
						}
						switch e.kind {
						case conversationDescription:
							line(e.author, "opened it", e.at)
							if strings.TrimSpace(e.body) != "" {
								ui.Column().Style(rvCard).Children(func() { markdown.View(e.body, &markdown.Options{}).Style(s.Width(s.Fill), s.FontSize(fsSM)) })
							}
						case conversationReview:
							r := e.review
							what := map[shared.ReviewVerdict]string{"approved": "approved", "changes-requested": "requested changes", "commented": "reviewed", "dismissed": "reviewed (dismissed)"}[r.Verdict]
							if r.Comments > 0 {
								what += ", with " + pluralize(r.Comments, "comment", "comments") + " on lines"
							}
							line(r.Author, what, e.at)
							if strings.TrimSpace(r.Body) != "" {
								ui.Column().Style(rvCard).Children(func() { markdown.View(r.Body, &markdown.Options{}).Style(s.Width(s.Fill), s.FontSize(fsSM)) })
							}
						case conversationComment:
							line(e.comment.Author, "commented", e.at)
							ui.Column().Style(rvCard).Children(func() { markdown.View(e.comment.Body, &markdown.Options{}).Style(s.Width(s.Fill), s.FontSize(fsSM)) })
						default:
							who, what := timelineText(*e.event, name)
							line(who, what, e.at)
						}
					})
				})
			}
			ui.Column().Style(rvCard).Children(func() {
				ui.TextArea(body).Placeholder("Comment on the conversation").Label("Comment").Style(s.Width(s.Fill), s.MinHeight(70), s.FontSize(fsSM))
				ui.Row().Style(s.Justify(s.End), s.Width(s.Fill)).Children(func() {
					ui.PrimaryButton("Comment").Disabled(func() bool { return busy.Get() || strings.TrimSpace(body.Get()) == "" }).OnClick(func() {
						busy.Set(true)
						a.reviewAction(repo, number, shared.ReviewAction{Kind: shared.ReviewActionKindConversation, Body: body.Peek()}, func(ok bool) {
							busy.Set(false)
							if ok {
								body.Set("")
							}
						})
					})
				})
			})
		})
	})
}

// timelineText is who did an event of the conversation, and what.
func timelineText(e shared.TimelineEvent, name func(string) string) (who, what string) {
	switch e.Kind {
	case "commits":
		return e.Author, "pushed " + pluralize(len(e.Commits), "commit", "commits")
	case "force-push":
		what = "force-pushed"
		if e.Before != nil && e.After != nil {
			what += " " + short(*e.Before) + " → " + short(*e.After)
		}
		return e.Actor, what
	case "review-requested":
		r := e.Reviewer
		if name(r) == "You" {
			r = "you"
		}
		return e.Actor, "asked " + r + " for a review"
	case "ready":
		return e.Actor, "marked it ready for review"
	case "merged":
		return e.Actor, "merged it"
	case "closed":
		return e.Actor, "closed it"
	case "reopened":
		return e.Actor, "reopened it"
	}
	return e.Actor, string(e.Kind)
}

// reviewCommits is the Commits tab, what is not committed first: a click selects the commit in the graph.
func (a *app) reviewCommits(repo string, e reviewEntry) {
	uncommitted := 0
	if e.work != nil {
		uncommitted = e.work.Uncommitted
	}
	ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
		ui.Column().Style(s.Padding(10, 16), s.Width(s.Fill)).Children(func() {
			if uncommitted > 0 {
				ui.Row().Style(prCommitRow, s.Width(s.Fill)).Children(func() {
					ui.Icon(icon("pencil-line")).Style(s.Width(14), s.Height(14), s.NoShrink(true), s.TextColor(tk.Accent))
					ui.Text("Not committed yet").Style(s.Grow(1), s.MinWidth(0))
					ui.Text(pluralize(uncommitted, "file", "files")).Style(s.FontSize(fsSM), s.TextColor(tk.Text3))
				})
			}
			if len(e.commits) == 0 {
				text := "No commits."
				if uncommitted > 0 {
					text = "No commits yet: only changes not committed."
				}
				ui.Text(text).Style(s.FontSize(fsSM), s.TextColor(tk.Text3))
			}
			for _, c := range e.commits {
				ui.ButtonBase().Label(c.Subject).Tooltip(c.Subject+"\nSelect it in the graph").Style(prCommitRow, s.Width(s.Fill)).OnClick(func() {
					a.closeReview(repo)
					a.selectRow(repo, selection{Kind: selectCommit, SHA: c.SHA})
				}).Children(func() {
					ui.Text(c.ShortSHA).Style(s.Font(fontMono), s.FontSize(11.5), s.TextColor(tk.Text3), s.NoShrink(true))
					ui.Text(c.Subject).Style(s.Grow(1), s.MinWidth(0), s.MaxLines(1))
					ui.Text(c.AuthorName).Style(s.FontSize(fsSM), s.TextColor(tk.Text2), s.NoShrink(true))
					ui.Text(relativeTime(c.AuthorDate, time.Now().Unix())).Style(s.FontSize(fsSM), s.TextColor(tk.Text3), s.NoShrink(true))
				})
			}
		})
	})
}

// verdicts are the ways a review can end, as the panel offers them.
var verdicts = []struct {
	event       shared.ReviewEvent
	label, hint string
}{
	{shared.ReviewEventComment, "Comment", "Feedback without a verdict"},
	{shared.ReviewEventApprove, "Approve", "Ready to merge as far as you are concerned"},
	{shared.ReviewEventRequestChanges, "Request changes", "Must be addressed before merging"},
}

// reviewPanel is the right panel while a review shows: the user's review (comments kept, verdict, summary), the
// reviewers and the checks.
func (a *app) reviewPanel(repo string, number int) {
	pr, _ := a.pullOf(repo, number)
	pull := a.pullKeyOf(repo, number)
	event := ui.NewSignal(shared.ReviewEventComment)
	body := ui.NewSignal("")
	busy := ui.NewSignal(false)
	open := pr.State == shared.PullStateOpen || pr.State == shared.PullStateDraft
	ui.Row().Style(detHeader).Children(func() {
		ui.Text("REVIEW").Style(detLabel)
		ui.Text(pullRef(pr)).Style(s.Font(fontMono), s.FontSize(fsSM), s.TextColor(tk.Text1))
		ui.Box().Style(s.Grow(1))
		ui.ButtonBase().Label("Open on "+providerName(pr)).Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.FontSize(fsSM), s.TextColor(tk.Text2), s.Hover(s.TextColor(tk.Text0))).
			OnClick(func() { a.OpenURL(pr.URL) }).Children(func() {
			ui.Text("Open on " + providerName(pr))
			ui.Icon(icon("external-link")).Style(s.Width(12), s.Height(12))
		})
	})
	ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
		ui.Column().Style(s.Gap(18), s.Padding(14), s.Width(s.Fill)).Children(func() {
			if open {
				ui.Column().Style(s.Gap(10), s.Width(s.Fill)).Children(func() {
					ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
						ui.Text("YOUR REVIEW").Style(detLabel)
						ui.Text(func() string {
							if n := len(a.reviewDraftsOf(pull)); n > 0 {
								return strconv.Itoa(n) + " pending"
							}
							return ""
						}).Style(s.FontSize(fsXS), s.TextColor(tk.Accent))
					})
					ui.Dynamic(func() {
						list := a.reviewDraftsOf(pull)
						if len(list) == 0 {
							ui.Text("Click + next to a line to comment on it. Comments added to the review are sent together when you submit it.").Style(s.FontSize(fsSM), s.TextColor(tk.Text3), s.LineHeight(1.4))
							return
						}
						for i, d := range list {
							ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Width(s.Fill), s.Padding(6, 8), s.Radius(radiusSM), s.Background(tk.Bg2)).Children(func() {
								ui.ButtonBase().Label("Show it in the diff").Style(s.Direction(s.Vertical), s.Gap(2), s.Grow(1), s.MinWidth(0)).OnClick(func() {
									a.setReview(repo, func(t *reviewTarget) { t.Tab, t.Path = "files", d.Path })
								}).Children(func() {
									where := path.Base(d.Path) + " · line " + strconv.Itoa(d.Line)
									if d.StartLine > 0 {
										where = path.Base(d.Path) + " · lines " + strconv.Itoa(d.StartLine) + "–" + strconv.Itoa(d.Line)
									}
									ui.Text(where).Style(s.FontSize(fsXS), s.TextColor(tk.Text3), s.MaxLines(1))
									first, _, _ := strings.Cut(d.Body, "\n")
									if strings.HasPrefix(d.Body, "```suggestion") {
										first = "Suggested change"
									}
									ui.Text(first).Style(s.FontSize(fsSM), s.MaxLines(1))
								})
								ui.ButtonBase().Label("Delete").Tooltip("Delete").Style(toolIcon, s.Width(24), s.Height(24)).OnClick(func() {
									l := slices.Clone(a.reviewDrafts.Peek()[pull])
									if i < len(l) {
										a.setDrafts(pull, slices.Delete(l, i, i+1))
									}
								}).Children(func() { ui.Icon(icon("trash-2")).Style(s.Width(13), s.Height(13)) })
							})
						}
					})
					events := []shared.ReviewEvent{shared.ReviewEventComment, shared.ReviewEventApprove, shared.ReviewEventRequestChanges}
					if d := a.reviews.Peek()[reviewKey(repo, number)].data; d != nil && len(d.Features.Events) > 0 {
						events = d.Features.Events
					}
					for _, v := range verdicts {
						if !slices.Contains(events, v.event) {
							continue
						}
						disabled := pr.ViewerIsAuthor && v.event != shared.ReviewEventComment
						hint := v.hint
						if pr.Provider == shared.HostingProviderAzure && v.event != shared.ReviewEventComment {
							hint = "Votes “Waiting for author”"
							if v.event == shared.ReviewEventApprove {
								hint = "Votes “Approved”"
							}
						}
						if disabled {
							hint = "Not on your own pull request"
						}
						connectChoice(func() bool { return event.Get() == v.event }, func() bool { return !disabled }, map[shared.ReviewEvent]string{
							shared.ReviewEventComment: "message-square", shared.ReviewEventApprove: "user-check", shared.ReviewEventRequestChanges: "message-square-warning",
						}[v.event], v.label, func() string { return hint }, nil, func() { event.Set(v.event) })
					}
					ui.TextArea(body).Placeholder("Leave a summary (optional)").Label("Summary").Style(s.Width(s.Fill), s.MinHeight(80), s.FontSize(fsSM))
					needsWords := func() bool {
						return event.Get() != shared.ReviewEventApprove && strings.TrimSpace(body.Get()) == "" && len(a.reviewDraftsOf(pull)) == 0
					}
					ui.PrimaryButton(func() string {
						if n := len(a.reviewDraftsOf(pull)); n > 0 {
							return "Submit review · " + strconv.Itoa(n)
						}
						return "Submit review"
					}).Tooltip(func() string {
						if needsWords() {
							return "Write a summary or add a comment first"
						}
						return ""
					}).Disabled(func() bool { return busy.Get() || needsWords() || a.reviews.Get()[reviewKey(repo, number)].rng == nil }).Style(s.Width(s.Fill)).OnClick(func() {
						busy.Set(true)
						a.submitReview(repo, number, event.Peek(), body.Peek(), func(ok bool) {
							busy.Set(false)
							if ok {
								body.Set("")
								event.Set(shared.ReviewEventComment)
							}
						})
					})
				})
			}
			ui.Dynamic(func() {
				d := a.reviews.Get()[reviewKey(repo, number)].data
				if d == nil || len(d.Reviewers) == 0 {
					return
				}
				ui.Column().Style(s.Gap(8), s.Width(s.Fill)).Children(func() {
					ui.Text("REVIEWERS").Style(detLabel)
					for _, r := range d.Reviewers {
						ui.Row().Style(s.Gap(8), s.Align(s.Center), s.FontSize(fsSM), s.Width(s.Fill)).Children(func() {
							avatar(r.Login, r.Login, 20)
							who := r.Login
							if strings.EqualFold(who, d.Viewer) {
								who = "You"
							}
							ui.Text(who).Style(s.Grow(1), s.MinWidth(0), s.MaxLines(1))
							switch r.Verdict {
							case "approved":
								statusIcon("user-check", tk.FileAdded, 13)
								ui.Text("Approved").Style(s.TextColor(tk.Text2))
							case "changes-requested":
								statusIcon("message-square-warning", tk.FileDeleted, 13)
								ui.Text("Changes requested").Style(s.TextColor(tk.Text2))
							case "requested":
								statusIcon("clock", tk.Warning, 13)
								ui.Text("Waiting").Style(s.TextColor(tk.Text2))
							default:
								ui.Text("Commented").Style(s.TextColor(tk.Text3))
							}
						})
					}
				})
			})
			if len(pr.CheckRuns) > 0 {
				ui.Column().Style(s.Gap(8), s.Width(s.Fill)).Children(func() {
					ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
						ui.Text("CHECKS").Style(detLabel)
						ui.Text(checksLabel(pr)).Style(s.FontSize(fsXS), s.TextColor(tk.Text3))
					})
					for _, c := range pr.CheckRuns {
						ui.Row().Style(s.Gap(8), s.Align(s.Center), s.FontSize(fsSM), s.Width(s.Fill)).Children(func() {
							switch c.State {
							case shared.PullCheckStatePassed:
								statusIcon("circle-check", tk.FileAdded, 13)
							case shared.PullCheckStateFailed:
								statusIcon("circle-x", tk.FileDeleted, 13)
							case shared.PullCheckStateRunning:
								statusIcon("clock", tk.Warning, 13)
							default:
								statusIcon("circle-dashed", tk.Text3, 13)
							}
							ui.Text(c.Name).Style(s.Grow(1), s.MinWidth(0), s.MaxLines(1)).Tooltip(c.Name)
							if c.URL != nil {
								u := *c.URL
								ui.ButtonBase().Label("Details").Style(s.TextColor(tk.Accent), s.FontSize(fsSM)).OnClick(func() { a.OpenURL(u) }).Children(func() { ui.Text("Details") })
							}
						})
					}
				})
			}
		})
	})
}

// pullOfTracked is pullOf, read in a binding that follows the pull requests.
func (a *app) pullOfTracked(repo string, number int) (shared.PullRequest, bool) {
	return findRepoPull(a.pulls.Get()[repo], number)
}
