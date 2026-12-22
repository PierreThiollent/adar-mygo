package main

// The right panel for a pull request (src/renderer/src/components/pulls/PullPanel.tsx): what it is, where it
// stands (checks, review, conflicts) and the next step that fits: merge it, check it out, or open it on its service.

import (
	"fmt"
	"maps"
	"strconv"
	"strings"
	"time"

	"github.com/PierreThiollent/adar-mygo/internal/shared"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

// pullCommitsShown is how many of a pull request's commits the panel lists; the rest are on the service.
const pullCommitsShown = 20

var (
	prBody       = s.Of(s.Grow(1), s.MinHeight(0), s.Gap(12), s.Padding(12, 14, 16, 14), s.Width(s.Fill))
	prBranch     = s.Of(s.Height(20), s.Padding(0, 7), s.Radius(radiusSM), s.Background(tk.Bg2), s.BorderWidth(1), s.BorderColor(tk.BorderStrong), s.TextColor(tk.Text1), s.Font(fontMono), s.FontSize(11.5), s.FontWeight(s.Medium), s.MaxLines(1), s.Shrink(1), s.MinWidth(0))
	prStatus     = s.Of(s.Width(s.Fill), s.Radius(radiusLG), s.Background(tk.Bg2), s.BorderWidth(1), s.BorderColor(tk.Border), s.Overflow(s.Clip))
	prStatusRow  = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(10), s.MinHeight(36), s.Padding(0, 12), s.Width(s.Fill), s.FontSize(fsMD), s.TextColor(tk.Text0))
	prSection    = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.Height(28), s.FontSize(fsXS), s.FontWeight(s.Semibold), s.LetterSpacing(0.9), s.TextColor(tk.Text3), s.Width(s.Fill))
	prCommitRow  = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(10), s.Height(28), s.Padding(0, 6), s.Margin(0, -6), s.Radius(radiusSM), s.FontSize(fsMD), s.TextColor(tk.Text1), s.Hover(s.Background(tk.Bg3), s.TextColor(tk.Text0)))
	prActions    = s.Of(s.NoShrink(true), s.Gap(10), s.Padding(12, 14), s.BorderWidth(1, 0, 0, 0), s.BorderColor(tk.Border), s.Width(s.Fill))
	prSecondary  = s.Of(s.Direction(s.Horizontal), s.Gap(6), s.Wrap(true), s.Align(s.Center))
	prQuietTextL = s.Of(s.FontSize(fsSM), s.TextColor(tk.Text2))
)

// mergeLabel is what a way of merging is called on the merge button, and what it does.
type mergeLabel struct{ button, menu string }

var mergeLabels = map[shared.MergeMethod]mergeLabel{
	shared.MergeMethodSquash:      {"Squash and merge", "Squash and merge"},
	shared.MergeMethodMerge:       {"Merge", "Merge commit"},
	shared.MergeMethodRebase:      {"Rebase and merge", "Rebase and merge"},
	shared.MergeMethodFastForward: {"Fast-forward", "Fast-forward"},
}

// mergeHint says what a way of merging puts on the base branch.
func mergeHint(m shared.MergeMethod, pr shared.PullRequest) string {
	commits := "commits"
	if pr.CommitCount > 0 {
		commits = pluralize(pr.CommitCount, "commit", "commits")
	}
	switch m {
	case shared.MergeMethodSquash:
		return "One commit on " + pr.BaseRef
	case shared.MergeMethodRebase:
		return "The " + commits + ", rebased onto " + pr.BaseRef
	case shared.MergeMethodFastForward:
		return "The " + commits + " as they are, only if " + pr.BaseRef + " has not moved"
	}
	return "The " + commits + " plus a merge commit"
}

// mergeMenuLabel is a way of merging as each service calls it.
func mergeMenuLabel(m shared.MergeMethod, provider shared.HostingProvider) string {
	switch provider {
	case shared.HostingProviderGithub:
		return mergeLabels[m].menu
	case shared.HostingProviderGitlab:
		return map[shared.MergeMethod]string{shared.MergeMethodMerge: "Merge commit", shared.MergeMethodSquash: "Squash commits", shared.MergeMethodRebase: "Rebase", shared.MergeMethodFastForward: "Fast-forward merge"}[m]
	}
	return map[shared.MergeMethod]string{shared.MergeMethodMerge: "Merge commit", shared.MergeMethodSquash: "Squash", shared.MergeMethodRebase: "Rebase", shared.MergeMethodFastForward: "Fast-forward"}[m]
}

// lastMergeMethods are the ways of merging used last with each service, this session.
var lastMergeMethods = map[shared.HostingProvider]shared.MergeMethod{}

// preferredMergeMethod is the way of merging used last with the service when the repository allows it, else its
// first (default) one.
func preferredMergeMethod(data shared.RepoPullRequests) shared.MergeMethod {
	for _, m := range data.MergeMethods {
		if m == lastMergeMethods[data.Provider] {
			return m
		}
	}
	if len(data.MergeMethods) > 0 {
		return data.MergeMethods[0]
	}
	return shared.MergeMethodMerge
}

// providerName is the service a pull request is on.
func providerName(pr shared.PullRequest) string { return shared.ProviderNames[pr.Provider] }

// isoAgo is how long ago an ISO date was, "" for none.
func isoAgo(iso string) string {
	t, err := time.Parse(time.RFC3339, iso)
	if err != nil {
		return ""
	}
	return relativeTime(t.Unix(), time.Now().Unix())
}

// pullPanel shows a pull request of an open repository.
func (a *app) pullPanel(repo string, number int) {
	type key struct {
		found   bool
		loading bool
		err     string
		sig     string
	}
	find := func() (shared.PullRequest, *shared.RepoPullRequests, bool) {
		st := a.pulls.Get()[repo]
		data := st.Data
		if data == nil {
			data = st.HistoryData
		}
		pr, ok := findRepoPull(st, number)
		return pr, data, ok && data != nil
	}
	ui.DynamicOn(func() key {
		pr, _, ok := find()
		st := a.pulls.Get()[repo]
		// The panel is made again when what it shows of the pull request changes.
		sig := pr.HeadSha + "\x00" + pr.UpdatedAt + "\x00" + string(pr.State) + "\x00" + string(pr.Checks) + "\x00" + string(pr.Mergeable)
		return key{ok, st.Loading, st.Error, sig}
	}, func(k key) {
		if !k.found {
			a.pullMissing(repo, number, k.loading, k.err)
			return
		}
		var (
			pr   shared.PullRequest
			data *shared.RepoPullRequests
		)
		ui.Untrack(func() bool { pr, data, _ = find(); return true })
		a.pullDetails(repo, pr, *data)
	})
}

// pullMissing is the panel of a pull request not among those read: loading, or why it is not there.
func (a *app) pullMissing(repo string, number int, loading bool, errText string) {
	provider := shared.HostingProviderGithub
	if d := ui.Untrack(func() *shared.RepoPullRequests { return a.pulls.Get()[repo].Data }); d != nil {
		provider = d.Provider
	}
	ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(10), s.Padding(24), s.FontSize(fsSM), s.TextColor(tk.Text2)).Children(func() {
		if loading {
			ui.Spinner().Style(s.Width(18), s.Height(18))
			ui.Text("Loading " + pullNoun(provider, false) + "…")
			return
		}
		msg := errText
		if msg == "" {
			msg = capitalPullNoun(provider, false) + " " + pullRef(shared.PullRequest{Provider: provider, Number: number}) + " is not among this repository's recent " + pullNoun(provider, true) + "."
		}
		ui.Text(msg).Style(s.TextAlign(s.Center))
		ui.Button("Retry").OnClick(func() { a.loadPulls(repo, true) })
	})
}

// pullDetails is the panel of a pull request that was read.
func (a *app) pullDetails(repo string, pr shared.PullRequest, data shared.RepoPullRequests) {
	open := pr.State == shared.PullStateOpen || pr.State == shared.PullStateDraft
	ui.Row().Style(detHeader).Children(func() {
		pullStateIcon(pr.State, 14)
		ui.Text(capitalPullNoun(pr.Provider, false)).Style(detLabel, s.NoShrink(true), s.MaxLines(1))
		ui.Text(pullRef(pr)).Style(s.Font(fontMono), s.FontSize(fsSM), s.TextColor(tk.Text1))
		ui.ButtonBase().Label("Copy link to the "+pullNoun(pr.Provider, false)).Tooltip("Copy link to the "+pullNoun(pr.Provider, false)).
			Style(s.Width(22), s.Height(22), s.Align(s.Center), s.Justify(s.Center), s.Radius(radiusSM), s.TextColor(tk.Text2), s.Hover(s.Background(tk.Bg3))).
			OnClick(func() { a.CopyText(pr.URL, "Copied the link to "+pullRef(pr)) }).
			Children(func() { ui.Icon(icon("copy")).Style(s.Width(13), s.Height(13)) })
		ui.Box().Style(s.Grow(1))
		if open && !pr.ViewerIsAuthor {
			a.followButton(repo, pr)
		}
		ui.ButtonBase().Label("Open on "+providerName(pr)).Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.FontSize(fsSM), s.TextColor(tk.Text2), s.Hover(s.TextColor(tk.Text0))).
			OnClick(func() { a.OpenURL(pr.URL) }).Children(func() {
			ui.Text("Open on " + providerName(pr))
			ui.Icon(icon("external-link")).Style(s.Width(12), s.Height(12))
		})
	})
	ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
		ui.Column().Style(prBody).Children(func() {
			ui.Text(pr.Title).Style(s.FontSize(fsLG), s.FontWeight(s.Semibold), s.LineHeight(1.35), s.TextColor(tk.Text0))
			pullBranches(pr)
			pullAuthor(pr)
			if news, ok := ui.Untrack(func() pullUpdate { n, _ := a.newsOf(repo, pr); return n }), true; ok && open && news.updated && news.label != "" {
				ui.Row().Style(s.Align(s.Center), s.Gap(10), s.Padding(8, 12), s.Radius(radius), s.Background(laneColor(2).Alpha(0.12)), s.BorderWidth(1), s.BorderColor(laneColor(2).Alpha(0.35)), s.FontSize(fsSM), s.TextColor(laneInk(2)), s.Width(s.Fill)).Children(func() {
					ui.Text(news.label).Style(s.Grow(1), s.MinWidth(0))
					ui.ButtonBase().Label("Mark as seen").Style(s.TextColor(tk.Accent), s.FontSize(fsSM)).OnClick(func() { a.markSeen(repo, pr) }).Children(func() { ui.Text("Mark as seen") })
				})
			}
			if open {
				pullStatus(pr, data)
			} else {
				ui.Text(pullClosedNote(pr)).Style(prQuietTextL)
			}
			if body := pr.Body; body != "" {
				markdown.View(body, &markdown.Options{}).Style(s.Width(s.Fill), s.FontSize(fsMD), s.TextColor(tk.Text2))
			}
			a.pullCommits(repo, pr)
		})
	})
	if open {
		a.pullActions(repo, pr, data)
	}
}

// pullBranches are a pull request's state, its branch and the one it goes into.
func pullBranches(pr shared.PullRequest) {
	ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Wrap(true), s.MinWidth(0), s.Width(s.Fill)).Children(func() {
		look := s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(5), s.Height(22), s.Padding(0, 8), s.Radius(999), s.FontSize(11.5), s.FontWeight(s.Semibold), s.BorderWidth(1))
		switch pr.State {
		case shared.PullStateOpen:
			look = s.Of(look, s.Background(tk.Bg3), s.BorderColor(tk.BorderStrong), s.TextColor(tk.Text1))
		case shared.PullStateMerged:
			look = s.Of(look, s.Background(tk.Success.Alpha(0.14)), s.BorderColor(tk.Success.Alpha(0.4)), s.TextColor(tk.Success))
		default:
			look = s.Of(look, s.BorderColor(tk.BorderStrong), s.TextColor(tk.Text2))
		}
		ui.Row().Style(look).Children(func() {
			ui.Icon(icon(pullStateIcons[pr.State])).Style(s.Width(11), s.Height(11))
			ui.Text(stateLabel(pr))
		})
		head := pr.HeadRef
		if pr.HeadFork != nil {
			if owner, _, ok := strings.Cut(*pr.HeadFork, "/"); ok {
				head = owner + ":" + head
			}
		}
		ui.Text(head).Style(prBranch).Tooltip(head)
		ui.Icon(icon("arrow-right")).Style(s.Width(13), s.Height(13), s.NoShrink(true), s.TextColor(tk.Text3)).Label("into")
		ui.Text(pr.BaseRef).Style(prBranch)
	})
}

// pullAuthor is who opened a pull request, and when.
func pullAuthor(pr shared.PullRequest) {
	name := pr.Author
	if pr.AuthorName != nil && *pr.AuthorName != "" {
		name = *pr.AuthorName
	}
	ui.Row().Style(s.Align(s.Center), s.Gap(10), s.Width(s.Fill)).Children(func() {
		avatar(name, pr.Author, 28)
		ui.Column().Style(s.Gap(2), s.MinWidth(0), s.Grow(1)).Children(func() {
			ui.Row().Style(s.Gap(6), s.Align(s.Baseline)).Children(func() {
				ui.Text(name).Style(s.FontSize(fsMD), s.FontWeight(s.Semibold), s.TextColor(tk.Text0), s.MaxLines(1))
				if name != pr.Author {
					ui.Text(pr.Author).Style(s.FontSize(fsSM), s.TextColor(tk.Text3), s.MaxLines(1))
				}
			})
			meta := "opened " + isoAgo(pr.CreatedAt)
			if pr.UpdatedAt != "" && pr.UpdatedAt != pr.CreatedAt {
				meta += " · updated " + isoAgo(pr.UpdatedAt)
			}
			ui.Text(meta).Style(s.FontSize(fsSM), s.TextColor(tk.Text3))
		})
	})
}

// pullClosedNote says when a pull request that is no longer open was merged or closed.
func pullClosedNote(pr shared.PullRequest) string {
	when := ""
	if pr.ClosedAt != nil {
		when = isoAgo(*pr.ClosedAt)
	}
	switch {
	case pr.State == shared.PullStateMerged:
		return "Merged into " + pr.BaseRef + " " + when
	case stateLabel(pr) == "Declined":
		return "Declined " + when
	}
	return "Closed without merging " + when
}

// statusIcon is an icon of the status box in its colour.
func statusIcon(name string, color s.Color, size float64) {
	ui.Icon(icon(name)).Style(s.Width(size), s.Height(size), s.NoShrink(true), s.TextColor(color))
}

// pullStatus is where an open pull request stands: its checks (which open), its review, its tasks and conflicts.
func pullStatus(pr shared.PullRequest, data shared.RepoPullRequests) {
	showChecks := ui.NewSignal(pr.Checks == shared.ChecksStateFailed)
	ui.Column().Style(prStatus).Children(func() {
		first := true
		row := func(look s.Attr) s.Attr {
			if first {
				first = false
				return look
			}
			return s.Of(look, s.BorderWidth(1, 0, 0, 0), s.BorderColor(tk.Border))
		}
		if checks := checksLabel(pr); checks != "" {
			ui.ButtonBase().Label(checks).Style(row(prStatusRow), s.Hover(s.Background(tk.Bg3))).OnClick(func() { showChecks.Set(!showChecks.Peek()) }).Children(func() {
				switch pr.Checks {
				case shared.ChecksStatePassed:
					statusIcon("circle-check", tk.FileAdded, 16)
				case shared.ChecksStateFailed:
					statusIcon("circle-x", tk.FileDeleted, 16)
				default:
					statusIcon("clock", tk.Warning, 16)
				}
				ui.Text(checks).Style(s.Grow(1), s.MinWidth(0))
				ui.Icon(func() *ui.SVG {
					if showChecks.Get() {
						return icon("chevron-down")
					}
					return icon("chevron-right")
				}).Style(s.Width(13), s.Height(13), s.TextColor(tk.Text3))
			})
			ui.Show(showChecks.Get, func() {
				ui.Column().Style(s.Gap(4), s.Padding(2, 12, 8, 38), s.FontSize(fsSM), s.TextColor(tk.Text1), s.Width(s.Fill)).Children(func() {
					for _, c := range pr.CheckRuns {
						ui.Row().Style(s.Align(s.Center), s.Gap(7), s.MinWidth(0)).Children(func() {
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
						})
					}
				})
			})
		}
		review := reviewLabel(pr)
		if pr.ReviewRequested {
			review = "Your review is requested"
		}
		if review != "" {
			ui.Row().Style(row(prStatusRow)).Children(func() {
				switch {
				case pr.ReviewRequested:
					statusIcon("eye", tk.Warning, 16)
				case len(pr.ChangesRequestedBy) > 0:
					statusIcon("message-square-warning", tk.FileDeleted, 16)
				case pr.Review == shared.ReviewStateApproved:
					statusIcon("user-check", tk.FileAdded, 16)
				default:
					statusIcon("clock", tk.Warning, 16)
				}
				ui.Text(review).Style(s.Grow(1), s.MinWidth(0))
			})
		}
		if pr.OpenTasks > 0 {
			ui.Row().Style(row(prStatusRow)).Children(func() {
				statusIcon("list-todo", tk.Warning, 16)
				ui.Text(pluralize(pr.OpenTasks, "open task", "open tasks"))
			})
		}
		// Bitbucket Cloud does not say whether a pull request conflicts.
		if data.ReportsConflicts {
			ui.Row().Style(row(prStatusRow)).Children(func() {
				switch pr.Mergeable {
				case shared.PullRequestMergeableConflicts:
					statusIcon("triangle-alert", tk.Warning, 16)
					ui.Text("Conflicts with " + pr.BaseRef)
				case shared.PullRequestMergeableClean:
					statusIcon("git-merge", tk.FileAdded, 16)
					ui.Text("No conflicts with " + pr.BaseRef)
				default:
					statusIcon("circle-dashed", tk.Text3, 16)
					ui.Text("Checking for conflicts…")
				}
			})
		}
	})
}

// pullCommitList is a pull request's commits as read, by repository, number and head.
type pullCommitList struct {
	commits []shared.PullCommit
	failed  bool
}

// pullCommits lists a pull request's commits, read from its service once per head.
func (a *app) pullCommits(repo string, pr shared.PullRequest) {
	key := repo + "\x00" + strconv.Itoa(pr.Number) + "\x00" + pr.HeadSha
	if _, ok := a.pullCommitCache.Peek()[key]; !ok {
		var (
			list []shared.PullCommit
			err  error
		)
		a.run(func() { list, err = a.b.PullRequestCommits(repo, pr.Number) }, func() {
			m := maps.Clone(a.pullCommitCache.Peek())
			m[key] = pullCommitList{commits: list, failed: err != nil}
			a.pullCommitCache.Set(m)
		})
	}
	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		ui.Row().Style(prSection).Children(func() {
			ui.Text(func() string {
				n := pr.CommitCount
				if n == 0 {
					n = len(a.pullCommitCache.Get()[key].commits)
				}
				if n == 0 {
					return "COMMITS"
				}
				return strings.ToUpper(pluralize(n, "commit", "commits"))
			})
			ui.Box().Style(s.Grow(1))
			if pr.Additions > 0 || pr.Deletions > 0 {
				ui.Row().Style(s.Gap(4), s.Font(fontMono), s.FontSize(11.5), s.FontWeight(s.Medium), s.LetterSpacing(0)).Children(func() {
					ui.Text("+" + strconv.Itoa(pr.Additions)).Style(s.TextColor(tk.FileAdded))
					ui.Text("−" + strconv.Itoa(pr.Deletions)).Style(s.TextColor(tk.FileDeleted))
				})
			}
		})
		ui.DynamicOn(func() int {
			l, ok := a.pullCommitCache.Get()[key]
			switch {
			case !ok:
				return -1
			case l.failed:
				return -2
			}
			return len(l.commits)
		}, func(n int) {
			switch n {
			case -1:
				ui.Text("Loading commits…").Style(prQuietTextL)
				return
			case -2:
				ui.Text("The commits could not be read.").Style(prQuietTextL)
				return
			}
			list := ui.Untrack(func() []shared.PullCommit { return a.pullCommitCache.Get()[key].commits })
			for i, c := range list {
				if i == pullCommitsShown {
					more := pluralize(len(list)-pullCommitsShown, "more commit", "more commits") + " on " + providerName(pr)
					ui.ButtonBase().Label(more).Style(s.FontSize(fsSM), s.TextColor(tk.Accent), s.Padding(4, 0)).OnClick(func() { a.OpenURL(pr.URL + "/commits") }).Children(func() { ui.Text(more) })
					break
				}
				ui.ButtonBase().Label(c.Subject).Tooltip(c.Subject + "\nOpen it on " + providerName(pr)).Style(prCommitRow).OnClick(func() { a.OpenURL(pr.URL + "/commits/" + c.SHA) }).Children(func() {
					ui.Text(c.SHA[:min(7, len(c.SHA))]).Style(s.Font(fontMono), s.FontSize(11.5), s.TextColor(tk.Text3), s.NoShrink(true))
					ui.Text(c.Subject).Style(s.Grow(1), s.MinWidth(0), s.MaxLines(1))
				})
			}
		})
	})
}

// mergeActionLook keeps the merge action recognizably green, regardless of the window accent.
var mergeActionLook = s.Of(
	s.Background(s.LightDark(s.Hex("#206546"), s.Hex("#76dba7"))),
	s.TextColor(s.LightDark(s.Hex("#ffffff"), s.Hex("#10241a"))),
	s.Hover(s.Background(s.LightDark(s.Hex("#174f36"), s.Hex("#91ebbb")))),
	s.Pressed(s.Background(s.LightDark(s.Hex("#123f2a"), s.Hex("#a8f3c9")))),
)

// pullActions are an open pull request's next steps: merge it (in the way chosen), check it out, open it.
func (a *app) pullActions(repo string, pr shared.PullRequest, data shared.RepoPullRequests) {
	method := ui.NewSignal(preferredMergeMethod(data))
	refs := ui.Untrack(func() shared.RefsResult { return a.refs.Get()[repo] })
	local := localBranchFor(pr, &refs, data.Remote)
	cleanUp := ui.NewSignal(true)
	merging := func() bool { return a.isBusy("merge-pr", repo) }
	var checks *shared.MergeChecks
	blocker := mergeBlocker(pr, data)
	ui.Column().Style(prActions).Children(func() {
		reviewFirst := !pr.ViewerIsAuthor && (pr.ReviewRequested || ui.Untrack(func() bool { n, _ := a.newsOf(repo, pr); return n.updated }))
		review := func() { a.openReview(repo, pr.Number) }
		if reviewFirst {
			ui.PrimaryButton("Review changes").Tooltip("Review its changes here: comment on lines, approve or request changes").Style(s.Width(s.Fill)).OnClick(review)
		} else {
			ui.Button("Review changes").Tooltip("Review its changes here: comment on lines, approve or request changes").Style(s.Width(s.Fill)).OnClick(review)
		}
		if data.CanMerge && pr.State == shared.PullStateOpen {
			if data.MergeChecks {
				// Bitbucket Data Center's own merge checks say it best (permission, approvals, tasks, conflicts).
				a.run(func() { checks, _ = a.b.PullRequestMergeChecks(repo, pr.Number) }, func() {})
				if checks != nil && checks.Blocked {
					blocker = mergeChecksText(checks.Reasons, providerName(pr))
				}
			}
			ui.Row().Style(s.Gap(1), s.Width(s.Fill)).Children(func() {
				ui.PrimaryButton(func() string { return mergeLabels[method.Get()].button }).Style(s.Grow(1), mergeActionLook).
					Disabled(func() bool { return blocker != "" || merging() }).
					OnClick(func() { a.mergePull(repo, pr, data, method.Peek(), cleanUp.Peek() && local != nil) })
				if len(data.MergeMethods) > 1 {
					ui.PrimaryButton("").Label("Other ways to merge").Style(mergeActionLook).Disabled(func() bool { return blocker != "" || merging() }).
						Menu(func(m *ui.Menu) {
							var items []menuItem
							for i, mm := range data.MergeMethods {
								label := mergeMenuLabel(mm, pr.Provider)
								if i == 0 && pr.Provider != shared.HostingProviderGithub {
									label += " (default)"
								}
								items = append(items, menuItem{Label: label + " · " + mergeHint(mm, pr), Checked: mm == method.Peek(), OnClick: func() { method.Set(mm) }})
							}
							fillMenu(m, items)
						}).Children(func() { ui.Icon(icon("chevron-down")).Style(s.Width(14), s.Height(14)) })
				}
			})
			switch {
			case blocker != "":
				ui.Text(blocker).Style(prQuietTextL)
			case local != nil:
				ui.Checkbox(cleanUp, "Then switch to "+pr.BaseRef+", pull, and delete "+local.Name)
			}
		}
		ui.Row().Style(prSecondary).Children(func() {
			switch {
			case local != nil && local.Worktree != "":
				ui.Button("Open " + folderName(local.Worktree)).Tooltip("Its branch is checked out in this worktree").OnClick(func() { a.OpenWorktree(repo, local.Worktree) })
			case local == nil || !local.IsHead:
				ui.Button("Check out").OnClick(func() { a.checkoutPull(repo, pr) })
				ui.Button("In a worktree").Tooltip("Check it out in a new folder next to this one, and open it").OnClick(func() { a.worktreeForPull(repo, pr) })
			}
			if pr.Mergeable == shared.PullRequestMergeableConflicts {
				ui.Button("Bring " + pr.BaseRef + " in…").Tooltip("Merge " + pr.BaseRef + " into " + pr.HeadRef + " here and resolve the conflicts, then Push").
					OnClick(func() { a.bringBaseIn(repo, pr, data) })
			}
		})
	})
}

// checkoutPull checks a pull request out: its branch, tracking the remote, or pr/<n> (GitLab: mr/<n>) for a fork's.
func (a *app) checkoutPull(repo string, pr shared.PullRequest) {
	var (
		branch string
		err    error
	)
	a.runBusy("checkout", repo, "Getting "+pullRef(pr)+"…", func() { branch, err = a.b.PullRequestBranch(repo, pr.Number) }, func() {
		if err != nil {
			a.toastError(err)
			return
		}
		a.Checkout(repo, branch)
	})
}

// worktreeForPull checks a pull request out in a worktree of its own beside the main folder, and opens it.
func (a *app) worktreeForPull(repo string, pr shared.PullRequest) {
	main := a.mainWorktreeOf(repo)
	var path string
	var err error
	a.runBusy("checkout", repo, "Getting "+pullRef(pr)+"…", func() {
		var branch string
		if branch, err = a.b.PullRequestBranch(repo, pr.Number); err != nil {
			return
		}
		// A folder of that name may be there already: another one is tried.
		for attempt := 1; attempt <= 5; attempt++ {
			path, err = a.b.AddWorktree(repo, shared.AddWorktreeOptions{Branch: branch, Path: worktreeFolder(main, branch, attempt)})
			if err == nil || !strings.Contains(shared.DescribeError(err), "already exists") {
				return
			}
		}
	}, func() {
		if err != nil {
			a.toastError(err)
			return
		}
		a.notify(toastSuccess, "Created worktree "+folderName(path), toastOpts{detail: pullRef(pr) + " · opened in a new tab"})
		a.loadRefs(repo)
		a.reloadWorktrees(main)
		a.OpenWorktree(repo, path)
	})
}

// bringBaseIn merges a pull request's base branch into its branch here (conflicts open in the conflict tool).
func (a *app) bringBaseIn(repo string, pr shared.PullRequest, data shared.RepoPullRequests) {
	refs := a.refs.Peek()[repo]
	local := localBranchFor(pr, &refs, data.Remote)
	if local == nil || !local.IsHead {
		a.toastWarning("Check out " + pr.HeadRef + " first, then bring " + pr.BaseRef + " in")
		return
	}
	var err error
	a.runBusy("fetch", repo, "Fetching "+data.Remote+"…", func() {
		err = a.b.Fetch(repo, shared.FetchOptions{Remote: data.Remote, OpID: a.newOpID("fetch")})
	}, func() {
		if err != nil {
			a.toastError(err)
			return
		}
		a.Merge(repo, data.Remote+"/"+pr.BaseRef)
	})
}

// mergePull merges a pull request on its service once confirmed, then (cleanUp) goes back to its base branch.
func (a *app) mergePull(repo string, pr shared.PullRequest, data shared.RepoPullRequests, method shared.MergeMethod, cleanUp bool) {
	commits := "commits"
	if pr.CommitCount > 0 {
		commits = pluralize(pr.CommitCount, "commit", "commits")
	}
	what := map[shared.MergeMethod]string{
		shared.MergeMethodSquash:      pr.BaseRef + " gets one commit with the changes of the " + commits + ".",
		shared.MergeMethodRebase:      "The " + commits + " are added to " + pr.BaseRef + " one by one.",
		shared.MergeMethodMerge:       pr.BaseRef + " gets the " + commits + " and a merge commit.",
		shared.MergeMethodFastForward: pr.BaseRef + " moves forward to the " + commits + " as they are.",
	}[method]
	if method == shared.MergeMethodSquash && pr.Provider == shared.HostingProviderGithub {
		what = pr.BaseRef + " gets one commit, “" + pr.Title + " (#" + strconv.Itoa(pr.Number) + ")”."
	}
	refs := a.refs.Peek()[repo]
	local := localBranchFor(pr, &refs, data.Remote)
	if cleanUp && local != nil {
		what += " Then Adar switches to " + pr.BaseRef + ", pulls, and deletes " + local.Name + "."
	}
	label := mergeLabels[method].button
	a.confirmAction(label+" "+pullRef(pr)+" into "+pr.BaseRef+"?", what, label, false, func() {
		var err error
		a.runBusy("merge-pr", repo, "Merging "+pullRef(pr)+"…", func() {
			err = a.b.MergePullRequest(repo, pr.Number, shared.MergePullOptions{Method: method, HeadSHA: pr.HeadSha})
		}, func() {
			defer a.loadPulls(repo, true)
			if err != nil {
				a.toastError(err)
				return
			}
			lastMergeMethods[data.Provider] = method
			a.toastSuccess("Merged " + pullRef(pr) + " into " + pr.BaseRef)
			if cleanUp && local != nil {
				a.cleanUpAfterMerge(repo, pr, data)
				return
			}
			a.fetch(repo, shared.FetchOptions{Remote: data.Remote, Prune: true, OpID: a.newOpID("fetch")}, "", true)
		})
	})
}

// cleanUpAfterMerge fetches, goes from a merged pull request's branch to its base branch and pulls it, then deletes
// the branch here (and on the remote unless its service did).
func (a *app) cleanUpAfterMerge(repo string, pr shared.PullRequest, data shared.RepoPullRequests) {
	remote := data.Remote
	var err error
	a.runBusy("cleanup", repo, "Cleaning up…", func() {
		_ = a.b.Fetch(repo, shared.FetchOptions{Remote: remote, Prune: true, OpID: a.newOpID("fetch")})
		refs, rerr := a.b.Refs(repo)
		if rerr != nil {
			err = rerr
			return
		}
		local := localBranchFor(pr, &refs, remote)
		if local != nil && local.IsHead {
			base := ""
			for _, b := range refs.Branches {
				if b.Upstream == remote+"/"+pr.BaseRef || base == "" && b.Name == pr.BaseRef {
					base = b.Name
				}
			}
			if base == "" {
				err = fmt.Errorf("no local branch for %s: check it out, then delete %s", pr.BaseRef, local.Name)
				return
			}
			if err = a.b.Checkout(repo, base, shared.ForceOptions{}); err != nil {
				return
			}
			if _, err = a.b.Pull(repo, shared.PullOptions{Mode: a.settings.Peek().DefaultPullMode, OpID: a.newOpID("pull")}); err != nil {
				return
			}
		}
		if local != nil {
			// What the service merged (a squash or rebase leaves it unmerged for git): safe to delete.
			force := shared.SameCommit(local.SHA, pr.HeadSha)
			if err = a.b.DeleteBranch(repo, local.Name, shared.ForceOptions{Force: force}); err != nil {
				return
			}
		}
		if pr.HeadFork == nil && !data.DeleteBranchOnMerge {
			for _, r := range refs.Remotes {
				if r.Name == remote+"/"+pr.HeadRef {
					_ = a.b.DeleteRemoteBranch(repo, remote, pr.HeadRef)
				}
			}
		}
	}, func() {
		a.refresh(repo)
		a.loadRefs(repo)
		if err != nil {
			a.toastError(err)
			return
		}
		a.toastSuccess("Cleaned up after " + pullRef(pr))
	})
}

// followButton is the bell of a pull request someone else opened: follow it, or stop.
func (a *app) followButton(repo string, pr shared.PullRequest) {
	following := func() bool {
		data := a.pulls.Get()[repo].Data
		return data != nil && isFollowing(pr, marksOf(a.settings.Get(), pullKey(*data, pr.Number)))
	}
	ui.ButtonBase().Label(func() string {
		if following() {
			return "Following"
		}
		return "Follow"
	}).Tooltip(func() string {
		if following() {
			return "Following: a dot and a notification when it changes after your review or comment. Click to stop."
		}
		return "Follow it: a dot and a notification when it changes"
	}).Style(s.Dynamic(func() s.Attr {
		look := s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.Height(22), s.Padding(0, 8), s.Radius(999), s.FontSize(fsSM), s.BorderWidth(1), s.BorderColor(tk.BorderStrong), s.TextColor(tk.Text2), s.Hover(s.Background(tk.Bg3)))
		if following() {
			look = s.Of(look, s.BorderColor(tk.AccentLine), s.Background(tk.AccentSoft), s.TextColor(tk.Accent))
		}
		return look
	})).OnClick(func() { a.setFollowing(repo, pr, !ui.Untrack(following)) }).Children(func() {
		ui.Icon(func() *ui.SVG {
			if following() {
				return icon("bell")
			}
			return icon("bell-off")
		}).Style(s.Width(12), s.Height(12))
		ui.Text(func() string {
			if following() {
				return "Following"
			}
			return "Follow"
		})
	})
}
