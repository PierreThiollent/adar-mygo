package main

// The pull requests of every open repository, in place of the graph (src/renderer/src/components/pulls/InboxView.tsx):
// what waits for the user's review, what they follow and theirs, each with the one thing to know and the next step.
// The blue dot marks what changed since they looked.

import (
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/PierreThiollent/adar-mygo/internal/shared"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	ibGroup = s.Of(s.NoShrink(true), s.Width(s.Fill), s.Radius(10), s.Background(tk.Bg1), s.BorderWidth(1), s.BorderColor(tk.Border), s.Overflow(s.Clip))
	ibHead  = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.Padding(9, 12), s.Width(s.Fill), s.BorderWidth(0, 0, 1, 0), s.BorderColor(tk.Border), s.FontSize(fsXS), s.FontWeight(s.Semibold), s.LetterSpacing(0.9), s.TextColor(tk.Text3))
	ibRow   = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(12), s.Height(44), s.Padding(0, 12), s.Width(s.Fill), s.BorderWidth(0, 0, 1, 0), s.BorderColor(tk.Border), s.FontSize(fsSM), s.Hover(s.Background(tk.Bg3)))
)

// inboxTones are the colours of the inbox's pills: their wash and their ink.
var inboxTones = map[inboxTone][2]s.Color{
	inboxToneNew:  {laneColor(2), laneInk(2)},
	inboxToneOk:   {tk.FileAdded, tk.FileAdded},
	inboxToneBad:  {tk.FileDeleted, tk.FileDeleted},
	inboxToneWait: {tk.Warning, laneInk(5)},
	inboxToneMut:  {tk.Text3, tk.Text2},
}

// openInbox shows the pull requests of every open repository in the active tab, in place of the graph.
func (a *app) openInbox(repo string) {
	a.closeFiles(repo)
	m := maps.Clone(a.inboxFor.Peek())
	m[repo] = true
	a.inboxFor.Set(m)
	for _, t := range a.tabs.Peek() {
		a.loadPulls(t.Path, false)
	}
}

// closeInbox shows the graph again.
func (a *app) closeInbox(repo string) {
	m := maps.Clone(a.inboxFor.Peek())
	delete(m, repo)
	a.inboxFor.Set(m)
}

// inbox is what the inbox shows: the pull requests of the open repositories whose pull requests were read.
func (a *app) inbox() pullInbox {
	var sources []inboxSource
	for _, t := range a.tabs.Get() {
		if d := a.pulls.Get()[t.Path].Data; d != nil {
			sources = append(sources, inboxSource{repo: t.Path, name: t.Info.Name, data: *d})
		}
	}
	return buildInbox(sources, a.settings.Get(), time.Now().Unix())
}

// repoColour is a repository's colour in the inbox: a lane by its name.
func repoColour(name string) s.Color {
	h := uint32(0)
	for _, r := range name {
		h = h*31 + uint32(r)
	}
	return laneColor(int(h % 6))
}

// inboxView is the inbox, in the active repository's tab.
func (a *app) inboxView(repo string) {
	onlyUpdated := ui.NewSignal(false)
	filter := ui.NewSignal("")
	showMerged := ui.NewSignal(false)
	mode := ui.NewSignal(0)
	history := newInboxHistory()
	ui.Shortcut(0, ui.KeyEscape, func() { a.closeInbox(repo) })
	box := ui.NewMemoFunc(a.inbox, func(x, y pullInbox) bool { return false })
	// inGroup keeps the pull requests of the tab's group alone.
	inGroup := ui.NewSignal(false)
	group := groupOf(a.groupsPeek(), repo)
	inScope := func(r inboxRow) bool { return group == nil || !inGroup.Get() || slices.Contains(group.Repos, r.repo) }
	matches := func(r inboxRow) bool {
		if !inScope(r) {
			return false
		}
		if onlyUpdated.Get() && !r.news.updated && r.news.relation != relationRequested {
			return false
		}
		q := strings.ToLower(strings.TrimSpace(filter.Get()))
		if q == "" {
			return true
		}
		return slices.ContainsFunc([]string{r.pr.Title, r.pr.Author, orStr(r.pr.AuthorName, ""), r.pr.HeadRef, r.name, strconv.Itoa(r.pr.Number)}, func(x string) bool {
			return strings.Contains(strings.ToLower(x), q)
		})
	}
	all := func() []inboxRow {
		b := box.Get()
		return slices.Concat(b.requested, b.following, b.yours)
	}
	ui.Column().Style(s.Grow(1), s.MinHeight(0), s.MinWidth(0), s.Width(s.Fill), s.Background(tk.Bg0)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(10), s.MinHeight(48), s.Padding(6, 12, 6, 10), s.Background(tk.Bg1), s.BorderWidth(0, 0, 1, 0), s.BorderColor(tk.Border), s.Width(s.Fill)).Children(func() {
			ui.ButtonBase().Label("Back to the graph (Esc)").Tooltip("Back to the graph (Esc)").Style(toolIcon).OnClick(func() { a.closeInbox(repo) }).
				Children(func() { ui.Icon(icon("arrow-left")).Style(s.Width(16), s.Height(16)) })
			ui.Row().Style(s.Gap(6), s.Align(s.Center), s.FontWeight(s.Semibold), s.NoShrink(true)).Children(func() {
				ui.Icon(icon("inbox")).Style(s.Width(15), s.Height(15))
				ui.Text("Pull requests")
			})
			if group != nil {
				ui.Row().Style(rvSeg).Children(func() {
					always := func() bool { return true }
					count := func(keep func(inboxRow) bool) string {
						n := 0
						for _, r := range all() {
							if keep(r) {
								n++
							}
						}
						return strconv.Itoa(n)
					}
					segButton(func() string { return "Every open repository " + count(func(inboxRow) bool { return true }) }, func() bool { return !inGroup.Get() }, always, func() { inGroup.Set(false) })
					segButton(func() string {
						return tabGroupName(*group) + " " + count(func(r inboxRow) bool { return slices.Contains(group.Repos, r.repo) })
					}, inGroup.Get, always, func() { inGroup.Set(true) })
				})
			}
			ui.Text(func() string { return "Every open repository · " + strconv.Itoa(len(all())) }).Hidden(func() bool { return group != nil }).Style(s.FontSize(fsSM), s.TextColor(tk.Text2), s.Padding(3, 8), s.Radius(radiusSM), s.Background(tk.Bg3), s.NoShrink(true), s.MaxLines(1))
			ui.ButtonBase().Label("Pull request state").Tooltip("Filter by pull request state").Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(5), s.Height(26), s.Padding(0, 8), s.NoShrink(true), s.BorderWidth(1), s.BorderColor(tk.BorderStrong), s.Radius(radiusSM)).Menu(func(m *ui.Menu) {
				items := make([]menuItem, 0, len(pullHistoryFilters))
				for i, option := range pullHistoryFilters {
					items = append(items, menuItem{Label: option.label, Checked: mode.Peek() == i, OnClick: func() {
						if mode.Peek() == i {
							return
						}
						mode.Set(i)
						if i != 0 {
							a.startInboxHistory(history, repo, option)
						} else {
							history.generation++
						}
					}})
				}
				fillMenu(m, items)
			}).Children(func() {
				ui.Text(func() string { return pullHistoryFilters[mode.Get()].label }).Style(s.FontSize(fsSM))
				ui.Icon(icon("chevron-down")).Style(s.Width(12), s.Height(12))
			})
			ui.Show(func() bool { return mode.Get() == 0 }, func() {
				ui.ButtonBase().Label("Updated").Tooltip("Only what waits for you or changed since you looked").
					Style(s.Dynamic(func() s.Attr {
						look := s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.Height(26), s.Padding(0, 10), s.Radius(999), s.BorderWidth(1), s.BorderColor(tk.BorderStrong), s.FontSize(fsSM), s.TextColor(tk.Text1))
						if onlyUpdated.Get() {
							look = s.Of(look, s.BorderColor(laneColor(2).Alpha(0.5)), s.Background(laneColor(2).Alpha(0.12)), s.TextColor(laneInk(2)))
						}
						return look
					})).OnClick(func() { onlyUpdated.Set(!onlyUpdated.Peek()) }).Children(func() {
					ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.Background(laneColor(2)))
					ui.Text("Updated")
					ui.Text(func() string {
						n := 0
						for _, r := range all() {
							if inScope(r) && (r.news.updated || r.news.relation == relationRequested) {
								n++
							}
						}
						return strconv.Itoa(n)
					}).Style(s.TextColor(tk.Text3))
				})
			})
			ui.Box().Style(s.Grow(1))
			ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Width(260), s.Height(28), s.Padding(0, 8), s.Radius(radius), s.BorderWidth(1), s.BorderColor(tk.BorderStrong), s.Background(tk.BgInput), s.TextColor(tk.Text3)).Children(func() {
				ui.Icon(icon("search")).Style(s.Width(13), s.Height(13))
				ui.TextInput(filter).Placeholder("Filter by title, author or branch").Label("Filter pull requests").Style(s.Grow(1), s.BorderWidth(0), s.Background(s.Transparent), s.Padding(0), s.FontSize(fsSM))
			})
			ui.Text(func() string {
				var last time.Time
				for _, p := range a.pulls.Get() {
					if p.At.After(last) {
						last = p.At
					}
				}
				if last.IsZero() {
					return ""
				}
				return "Updated " + relativeTime(last.Unix(), a.now.Get().Unix())
			}).Style(s.FontSize(fsXS), s.TextColor(tk.Text3), s.NoShrink(true), s.MaxLines(1))
			ui.ButtonBase().Label("Refresh").Tooltip("Refresh").Style(toolIcon).OnClick(func() {
				if i := mode.Peek(); i != 0 {
					a.startInboxHistory(history, repo, pullHistoryFilters[i])
					return
				}
				for _, t := range a.tabs.Peek() {
					a.loadPulls(t.Path, true)
				}
			}).Children(func() { ui.Icon(icon("refresh-cw")).Style(s.Width(15), s.Height(15)) })
		})
		ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
			ui.Column().Style(s.Gap(12), s.Padding(14, 16, 24, 16), s.Width(s.Fill)).Children(func() {
				ui.Dynamic(func() {
					if i := mode.Get(); i != 0 {
						a.inboxHistoryBody(repo, history, pullHistoryFilters[i], filter.Get())
						return
					}
					if !anyPullsOn(a.conns.Get()) {
						inboxEmpty("inbox", "Pull requests are off", "Turn them on for GitHub, GitLab, Bitbucket or Azure DevOps in Settings → Integrations.")
						return
					}
					b := box.Get()
					b.merged = slices.DeleteFunc(slices.Clone(b.merged), func(r inboxRow) bool { return !inScope(r) })
					sections := []struct {
						title, hint string
						rows        []inboxRow
					}{
						{"WAITING FOR YOUR REVIEW", "", slices.DeleteFunc(slices.Clone(b.requested), func(r inboxRow) bool { return !matches(r) })},
						{"FOLLOWING", "you reviewed or commented on them, or follow them with the bell", slices.DeleteFunc(slices.Clone(b.following), func(r inboxRow) bool { return !matches(r) })},
						{"YOURS", "", slices.DeleteFunc(slices.Clone(b.yours), func(r inboxRow) bool { return !matches(r) })},
					}
					shown := 0
					for _, sec := range sections {
						if len(sec.rows) == 0 {
							continue
						}
						shown++
						ui.Column().Style(ibGroup).Children(func() {
							ui.Row().Style(ibHead).Children(func() {
								ui.Text(sec.title + " · ")
								ui.Text(strconv.Itoa(len(sec.rows))).Style(s.TextColor(tk.Text0))
								if sec.hint != "" {
									ui.Text(sec.hint).Style(s.LetterSpacing(0), s.FontWeight(s.Regular))
								}
							})
							for _, r := range sec.rows {
								a.inboxRow(repo, r)
							}
						})
					}
					if shown == 0 {
						if strings.TrimSpace(ui.Untrack(filter.Get)) != "" || ui.Untrack(onlyUpdated.Get) {
							inboxEmpty("circle-check", "Nothing matches", "Clear the filter to see every pull request.")
						} else {
							inboxEmpty("circle-check", "Nothing waits for you", "No reviews asked of you, and nothing you follow changed.")
						}
					}
					if len(b.merged) > 0 || b.others > 0 {
						ui.Column().Style(ibGroup).Children(func() {
							ui.ButtonBase().Label("Merged this week").Disabled(len(b.merged) == 0).Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.Padding(10, 12), s.Width(s.Fill), s.FontSize(fsSM), s.TextColor(tk.Text2)).
								OnClick(func() { showMerged.Set(!showMerged.Peek()) }).Children(func() {
								ui.Icon(func() *ui.SVG {
									if showMerged.Get() {
										return icon("chevron-down")
									}
									return icon("chevron-right")
								}).Style(s.Width(13), s.Height(13))
								ui.Text("Merged this week · " + strconv.Itoa(len(b.merged))).Style(s.FontWeight(s.Semibold))
								if b.others > 0 {
									ui.Text("and " + pluralize(b.others, "more open pull request", "more open pull requests") + " in these repositories, by others, not waiting for you").Style(s.TextColor(tk.Text3))
								}
							})
							ui.Show(showMerged.Get, func() {
								for _, r := range b.merged {
									a.inboxRow(repo, r)
								}
							})
						})
					}
				})
			})
		})
	})
}

// inboxEmpty is what the inbox says when it has nothing to list.
func inboxEmpty(iconName, title, text string) {
	ui.Column().Style(s.Align(s.Center), s.Gap(8), s.Padding(48, 24), s.Width(s.Fill), s.TextColor(tk.Text3), s.FontSize(fsSM)).Children(func() {
		ui.Icon(icon(iconName)).Style(s.Width(28), s.Height(28))
		ui.Text(title).Style(s.FontSize(fsMD), s.FontWeight(s.Semibold), s.TextColor(tk.Text1))
		ui.Text(text).Style(s.TextAlign(s.Center))
	})
}

// inboxRow is a pull request of the inbox: its repository, title, author, where it stands and the next step.
func (a *app) inboxRow(active string, r inboxRow) {
	pr := r.pr
	pill := inboxPill{text: "Merged", tone: inboxToneOk}
	action := "open"
	if pr.State != shared.PullStateMerged {
		pill, action = rowPill(r), rowAction(r, r.data.CanMerge)
	}
	show := func() {
		a.showInboxPull(active, r.repo, pr.Number)
		a.markSeen(r.repo, pr)
	}
	run := show
	if action == "review" {
		run = func() {
			a.active.Set(r.repo)
			a.closeInbox(active)
			a.openReview(r.repo, pr.Number)
		}
	}
	following := isFollowing(pr, marksOf(ui.Untrack(a.settings.Get), r.key))
	ui.ButtonBase().Label(pullRef(pr) + " " + pr.Title).Tooltip(pr.Title + "\n" + pr.HeadRef + " → " + pr.BaseRef).Style(ibRow).OnClick(run).
		ContextMenu(func(m *ui.Menu) {
			items := []menuItem{
				{Kind: menuHeader, Label: pullRef(pr) + " · " + pr.Title},
				{Label: "Review", Icon: "eye", OnClick: func() { a.active.Set(r.repo); a.closeInbox(active); a.openReview(r.repo, pr.Number) }},
				{Label: "Show in its repository", Icon: "chevron-right", OnClick: show},
				{Label: "Mark as seen", Icon: "circle-check", Disabled: !r.news.updated, OnClick: func() { a.markSeen(r.repo, pr) }},
			}
			if !pr.ViewerIsAuthor && pr.State != shared.PullStateMerged {
				label, ic := "Follow", "bell"
				if following {
					label, ic = "Stop following", "bell-off"
				}
				items = append(items, menuItem{Label: label, Icon: ic, OnClick: func() { a.setFollowing(r.repo, pr, !following) }})
			}
			items = append(items, menuItem{Kind: menuSeparator},
				menuItem{Label: "Open on " + providerName(pr), Icon: "external-link", OnClick: func() { a.OpenURL(pr.URL) }},
				menuItem{Label: "Copy link to the " + pullNoun(pr.Provider, false), Icon: "copy", OnClick: func() { a.CopyText(pr.URL, "Copied the link to "+pullRef(pr)) }})
			fillMenu(m, items)
		}).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(7), s.Width(150), s.NoShrink(true), s.TextColor(tk.Text2)).Children(func() {
			ui.Box().Style(s.Width(8), s.Height(8), s.Radius(3), s.NoShrink(true), s.Background(repoColour(r.name)))
			ui.Text(r.name).Style(s.MaxLines(1))
		})
		ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(7)).Children(func() {
			dot := s.Of(s.Width(6), s.Height(6), s.Radius(3), s.NoShrink(true))
			if r.news.updated {
				dot = s.Of(dot, s.Background(laneColor(2)))
			}
			ui.Box().Style(dot)
			ui.Text(pullRef(pr)).Style(s.Font(fontMono), s.FontSize(11.5), s.FontWeight(s.Medium), s.TextColor(tk.Text3), s.NoShrink(true))
			weight := s.Medium
			if r.news.updated {
				weight = s.Semibold
			}
			ui.Text(pr.Title).Style(s.FontWeight(weight), s.TextColor(tk.Text0), s.MaxLines(1), s.MinWidth(0))
		})
		ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Width(150), s.NoShrink(true), s.TextColor(tk.Text2)).Children(func() {
			name := orStr(pr.AuthorName, pr.Author)
			avatar(name, pr.Author, 18)
			if pr.ViewerIsAuthor {
				name = "You"
			}
			ui.Text(name).Style(s.MaxLines(1))
		})
		tone := inboxTones[pill.tone]
		ui.Row().Style(s.Width(200), s.NoShrink(true)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(5), s.Height(21), s.Padding(0, 8), s.Radius(6), s.FontSize(fsXS), s.FontWeight(s.Medium), s.TextColor(tone[1]), s.Background(tone[0].Alpha(0.12)), s.BorderWidth(1), s.BorderColor(tone[0].Alpha(0.32)), s.MinWidth(0)).Children(func() {
				if pr.State != shared.PullStateMerged {
					ui.Icon(icon(pullStateIcons[pr.State])).Style(s.Width(11), s.Height(11), s.NoShrink(true))
				}
				ui.Text(pill.text).Style(s.MaxLines(1))
			})
		})
		ui.Row().Style(s.Width(18), s.NoShrink(true), s.Justify(s.Center)).Children(func() {
			switch pr.Checks {
			case shared.ChecksStatePassed:
				statusIcon("circle-check", tk.FileAdded, 14)
			case shared.ChecksStateFailed:
				statusIcon("circle-x", tk.FileDeleted, 14)
			case shared.ChecksStateRunning:
				statusIcon("clock", tk.Warning, 14)
			}
		})
		when := pr.UpdatedAt
		if pr.State == shared.PullStateMerged && pr.ClosedAt != nil {
			when = *pr.ClosedAt
		}
		ui.Text(isoAgo(when)).Style(s.Width(74), s.NoShrink(true), s.TextAlign(s.End), s.FontSize(fsXS), s.TextColor(tk.Text3), s.MaxLines(1))
		label := map[string]string{"review": "Review", "merge": "Merge…"}[action]
		if label == "" {
			label = "Open"
		}
		primary := action == "merge" || action == "review" && (r.news.updated || r.news.relation == relationRequested)
		ui.Row().Style(s.Width(84), s.NoShrink(true), s.Justify(s.End)).Children(func() {
			if action == "merge" {
				ui.PrimaryButton(label).Style(mergeActionLook).OnClick(run)
			} else if primary {
				ui.PrimaryButton(label).OnClick(run)
			} else {
				ui.Button(label).OnClick(run)
			}
		})
	})
}
