package main

// The small pull request label next to a branch (graph, toolbar) and the state icon used everywhere else
// (src/renderer/src/components/pulls/PullChip.tsx).

import (
	"strconv"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// pullStateIcons are the lucide icons of the pull request states.
var pullStateIcons = map[shared.PullState]string{
	shared.PullStateOpen:   "git-pull-request",
	shared.PullStateDraft:  "git-pull-request-draft",
	shared.PullStateMerged: "git-merge",
	shared.PullStateClosed: "git-pull-request-closed",
}

// pullStateColor is a state's icon colour: open in the accent, merged in the fourth lane's ink, the rest quiet.
func pullStateColor(state shared.PullState) s.Color {
	switch state {
	case shared.PullStateOpen:
		return tk.Accent
	case shared.PullStateMerged:
		return laneInk(3)
	}
	return tk.Text3
}

// pullStateIcon is a pull request state's icon.
func pullStateIcon(state shared.PullState, size float64) {
	name, ok := pullStateIcons[state]
	if !ok {
		name = pullStateIcons[shared.PullStateOpen]
	}
	ui.Icon(icon(name)).Style(s.Width(size), s.Height(size), s.NoShrink(true), s.TextColor(pullStateColor(state)))
}

// checksGlyph is how a pull request's checks went: a tick, a cross, a dot while they run, nothing without any.
func checksGlyph(pr shared.PullRequest) {
	switch pr.Checks {
	case shared.ChecksStatePassed:
		ui.Icon(icon("check")).Style(s.Width(10), s.Height(10), s.NoShrink(true), s.TextColor(tk.FileAdded)).Label("checks passed")
	case shared.ChecksStateFailed:
		ui.Icon(icon("x")).Style(s.Width(10), s.Height(10), s.NoShrink(true), s.TextColor(tk.FileDeleted)).Label("a check failed")
	case shared.ChecksStateRunning:
		ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.NoShrink(true), s.Background(tk.Warning)).Label("checks running")
	}
}

// pullChipLook is the chip's look by state.
func pullChipLook(state shared.PullState) s.Attr {
	look := s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.Height(20), s.Padding(0, 6), s.NoShrink(true),
		s.Radius(radiusSM), s.BorderWidth(1), s.BorderColor(tk.BorderStrong), s.Background(tk.Bg2), s.TextColor(tk.Text1),
		s.Font(fontMono), s.FontSize(11), s.FontWeight(s.Medium), s.Hover(s.Background(tk.Bg3), s.TextColor(tk.Text0)))
	switch state {
	case shared.PullStateDraft, shared.PullStateClosed:
		look = s.Of(look, s.Background(s.Transparent), s.TextColor(tk.Text2))
	case shared.PullStateMerged:
		look = s.Of(look, s.BorderColor(laneColor(3).Alpha(0.4)), s.Background(laneColor(3).Alpha(0.14)), s.TextColor(laneInk(3)))
	}
	return look
}

// pullChip is a pull request's number with its state's icon and its checks; a click selects it.
func pullChip(pr shared.PullRequest, hash bool, news pullUpdate, onClick func()) {
	num := strconv.Itoa(pr.Number)
	if hash {
		num = "#" + num
	}
	ui.ButtonBase().Style(pullChipLook(pr.State)).Label("Pull request " + num).Tooltip(pullTitle(pr)).OnClick(onClick).Children(func() {
		pullStateIcon(pr.State, 11)
		look := s.Of()
		if pr.State == shared.PullStateClosed {
			look = s.Strikethrough(true)
		}
		ui.Text(num).Style(look)
		if pr.State == shared.PullStateOpen || pr.State == shared.PullStateDraft {
			checksGlyph(pr)
		}
		if news.updated {
			newsDot(news)
		}
	})
}

// pullChipKey is what a chip shows of a pull request, to draw it again when that changes.
type pullChipKey struct {
	Number  int
	State   shared.PullState
	Checks  shared.ChecksState
	Title   string
	Updated bool
	News    int
	Label   string
}

// chipKey is what a chip shows of pr, a pull request of repo.
func (a *app) chipKey(repo string, pr *shared.PullRequest) pullChipKey {
	if pr == nil {
		return pullChipKey{}
	}
	news, _ := a.newsOf(repo, *pr)
	return pullChipKey{pr.Number, pr.State, pr.Checks, pr.Title, news.updated, newsCount(news), news.label}
}

// rowPullChip is the chip of the pull request of a graph row's branches, while there is one.
func (a *app) rowPullChip(repo string, pills []pill) {
	find := func() *shared.PullRequest {
		index, _ := a.pullIndexFor(repo)
		return pullForPills(index, pills)
	}
	ui.DynamicOn(func() pullChipKey { return a.chipKey(repo, find()) }, func(k pullChipKey) {
		if k.Number == 0 {
			return
		}
		pr := ui.Untrack(find)
		if pr == nil {
			return
		}
		news, _ := ui.Untrack(func() pullUpdate { n, _ := a.newsOf(repo, *pr); return n }), false
		pullChip(*pr, false, news, func() { a.selectPull(repo, pr.Number) })
	})
}

// selectPull shows a pull request in the right panel.
func (a *app) selectPull(repo string, number int) {
	a.selectRow(repo, selection{Kind: selectPull, Number: number})
}
