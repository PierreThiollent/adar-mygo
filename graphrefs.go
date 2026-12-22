package main

import (
	"math"
	"strconv"
	"strings"

	"github.com/PierreThiollent/adar-mygo/internal/shared"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	refLabelFont    = s.Of(s.FontSize(11.5), s.FontWeight(s.Medium))
	refOverflowFont = s.Of(s.FontSize(10), s.FontWeight(s.Bold))
)

// fittedRefs keeps the leading refs in order, leaving room for the overflow count.
// Keep the first label at narrow widths, where it may shrink instead.
func fittedRefs(count int, available float64, badgeWidth, overflowWidth func(int) float64) int {
	used, visible := 0.0, 0
	for i := range count {
		used += badgeWidth(i) + 4
		remaining := count - i - 1
		need := used
		if remaining > 0 {
			need += overflowWidth(remaining) + 4
		}
		if need <= available {
			visible = i + 1
		}
		if used > available {
			break
		}
	}
	if count > 0 {
		return max(1, visible)
	}
	return 0
}

// graphRefLabels lays out the badges using the width measured in the window's font.
func (a *app) graphRefLabels(repo string, pills []pill, lane int, width func() float64) {
	if len(pills) == 0 {
		return
	}
	c := ui.Current()
	measure := func(label string, font s.Attr) float64 {
		return math.Ceil(float64(c.ShapeText(label, font, 0).Width))
	}
	refWidth := func(i int) float64 {
		p := pills[i]
		w := measure(pillText(p), refLabelFont) + 32 // Padding, border, icon and gap.
		if len(p.Remotes) > 0 {
			w += 16
		}
		return w
	}
	moreWidth := func(n int) float64 { return max(22, measure("+"+strconv.Itoa(n), refOverflowFont)+12) }
	find := func() *shared.PullRequest {
		index, _ := a.pullIndexFor(repo)
		return pullForPills(index, pills)
	}
	type labelsKey struct {
		shown int
		chip  pullChipKey
	}
	ui.DynamicOn(func() labelsKey {
		chip := a.chipKey(repo, find())
		available := width() - 10 // Left padding and the connector; each item's trailing gap is counted separately.
		if chip.Number != 0 {
			available -= pullChipWidth(chip, measure) + 4
		}
		return labelsKey{fittedRefs(len(pills), available, refWidth, moreWidth), chip}
	}, func(k labelsKey) {
		for _, p := range pills[:k.shown] {
			a.refDragging(refPill(p, lane), repo, p.Ref)
		}
		if hidden := pills[k.shown:]; len(hidden) > 0 {
			refOverflow(hidden, lane)
		}
		if pr := ui.Untrack(find); pr != nil {
			news, _ := ui.Untrack(func() pullUpdate { n, _ := a.newsOf(repo, *pr); return n }), false
			pullChip(*pr, false, news, func() { a.selectPull(repo, pr.Number) })
		}
		ui.Box().Style(s.Grow(1), s.MinWidth(4), s.Height(1), s.Background(laneColor(lane).Alpha(0.8)))
	})
}

func pullChipWidth(k pullChipKey, measure func(string, s.Attr) float64) float64 {
	w := 29 + measure(strconv.Itoa(k.Number), s.Of(s.Font(fontMono), s.FontSize(11), s.FontWeight(s.Medium)))
	if k.State == shared.PullStateOpen || k.State == shared.PullStateDraft {
		switch k.Checks {
		case shared.ChecksStatePassed, shared.ChecksStateFailed:
			w += 14
		case shared.ChecksStateRunning:
			w += 10
		}
	}
	if k.Updated {
		w += 10
		if k.News > 0 {
			w += 4 + measure(strconv.Itoa(k.News), s.Of(s.Font(fontMono), s.FontSize(10.5), s.FontWeight(s.Semibold)))
		}
	}
	return w
}

func refOverflow(hidden []pill, lane int) {
	count := "+" + strconv.Itoa(len(hidden))
	names := make([]string, len(hidden))
	for i, p := range hidden {
		names[i] = pillText(p)
	}
	open := ui.NewSignal(false)
	button := ui.ButtonBase().Label(count+" more refs").Tooltip(strings.Join(names, "\n")).Style(
		s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true), s.MinWidth(22), s.Height(18), s.Padding(0, 5),
		s.Radius(9), s.BorderWidth(1), s.BorderColor(tk.BorderStrong), s.Background(tk.Bg3), s.TextColor(tk.Text1),
		refOverflowFont, s.Hover(s.Background(tk.Bg4)),
	).OnClick(func() { open.Set(!open.Peek()) })
	button.Children(func() { ui.Text(count) })
	ui.Popover(button, open, func(panel ui.Element) {
		panel.Label("Other refs on this commit").Style(s.MinWidth(160), s.MaxWidth(420), s.Padding(8))
		ui.ScrollView().Style(s.MaxHeight(260), s.Width(s.Fill)).Children(func() {
			ui.Column().Style(s.Align(s.Start), s.Gap(5), s.Width(s.Fill)).Children(func() {
				for _, p := range hidden {
					refPill(p, lane)
				}
			})
		})
	})
}
