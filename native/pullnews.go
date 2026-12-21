package main

// What changed in a pull request since the user looked (src/renderer/src/components/pulls/PullNews.tsx), following
// one with the bell and marking it seen (actions/review.tsx), and the system notifications of what changed while
// Adar was not in front (pulls/notices.ts).

import (
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// newsOf is what changed in pr, a pull request of repo, since the user looked; ok is false before its list loads.
func (a *app) newsOf(repo string, pr shared.PullRequest) (pullUpdate, bool) {
	data := a.pulls.Get()[repo].Data
	if data == nil {
		return pullUpdate{}, false
	}
	return pullNews(pr, marksOf(a.settings.Get(), pullKey(*data, pr.Number))), true
}

// newsCount is the number a pull request's blue segment shows: its new commits, else the replies, else none.
func newsCount(news pullUpdate) int {
	switch {
	case news.newCommits != nil && *news.newCommits > 0:
		return *news.newCommits
	case news.talk != nil:
		return news.talk.count
	}
	return 0
}

// newsDot is the blue dot of a changed pull request, with what is new counted.
func newsDot(news pullUpdate) {
	label := news.label
	if label == "" {
		label = "Changed since you looked"
	}
	ui.Row().Style(s.Align(s.Center), s.Gap(4), s.NoShrink(true), s.TextColor(laneInk(2))).Tooltip(label).Label(label).Children(func() {
		ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.Background(laneColor(2)))
		if n := newsCount(news); n > 0 {
			ui.Text(strconv.Itoa(n)).Style(s.Font(fontMono), s.FontSize(10.5), s.FontWeight(s.Semibold))
		}
	})
}

// markSeen remembers that the user looked at a pull request at its head.
func (a *app) markSeen(repo string, pr shared.PullRequest) {
	data := a.pulls.Peek()[repo].Data
	if data == nil || pr.HeadSha == "" {
		return
	}
	seen := maps.Clone(a.settings.Peek().PullsSeen)
	if seen == nil {
		seen = map[string]shared.PullSeen{}
	}
	seen[pullKey(*data, pr.Number)] = shared.PullSeen{Head: pr.HeadSha, At: time.Now().UTC().Format(time.RFC3339)}
	if extra := len(seen) - shared.MaxPullsSeen; extra > 0 {
		keys := slices.SortedFunc(maps.Keys(seen), func(x, y string) int {
			switch {
			case seen[x].At < seen[y].At:
				return -1
			case seen[x].At > seen[y].At:
				return 1
			}
			return 0
		})
		for _, k := range keys[:extra] {
			delete(seen, k)
		}
	}
	a.update(map[string]any{"pullsSeen": seen})
}

// setFollowing follows a pull request with the bell (its dot and notifications), or stops following it.
func (a *app) setFollowing(repo string, pr shared.PullRequest, follow bool) {
	data := a.pulls.Peek()[repo].Data
	if data == nil {
		return
	}
	key := pullKey(*data, pr.Number)
	st := a.settings.Peek()
	without := func(list []string) []string {
		return slices.DeleteFunc(slices.Clone(list), func(k string) bool { return k == key })
	}
	if follow {
		a.update(map[string]any{"pullsFollowed": append(without(st.PullsFollowed), key), "pullsUnfollowed": without(st.PullsUnfollowed)})
		a.toast("Following " + pullNoun(pr.Provider, false) + " #" + strconv.Itoa(pr.Number))
		return
	}
	a.update(map[string]any{"pullsFollowed": without(st.PullsFollowed), "pullsUnfollowed": append(without(st.PullsUnfollowed), key)})
	a.toast("No more dots or notifications for #" + strconv.Itoa(pr.Number))
}

// noticePulls notifies, while Adar is not in front, what changed in a repository's pull requests since the last
// reading of this run; the first reading only records.
func (a *app) noticePulls(repo string, data shared.RepoPullRequests, first bool) {
	name := data.Name
	if t := a.repoTab(repo); t != nil {
		name = t.Name
	}
	found := a.notices.noticesFor(repo, name, data, first, a.settings.Peek())
	if len(found) == 0 || a.window == nil || ui.Untrack(a.window.WindowActive().Get) {
		return
	}
	for _, n := range bundlePullNotices(found) {
		a.run(func() { _ = a.b.NotifyPullRequest(n.repo, n.notice) }, func() {})
	}
}

// showPullNotice shows a pull request notification (the backend's Notify); a click brings its repository up.
func showPullNotice(repo string, n shared.PullNotice) {
	mygo.NewNotification(mygo.NotificationOptions{
		ID:       "pull:" + repo + "#" + strconv.Itoa(n.Number) + ":" + string(n.Open),
		Title:    n.Title,
		Subtitle: n.Subtitle,
		Body:     n.Body,
		Group:    "pulls:" + repo,
	}).Show()
}

// parsePullNoticeID reads the repository and the number out of a pull request notification's ID
// ("pull:<repo>#<n>:<open>").
func parsePullNoticeID(id string) (repo string, number int, ok bool) {
	rest, ok := strings.CutPrefix(id, "pull:")
	if !ok {
		return "", 0, false
	}
	i := strings.LastIndex(rest, "#")
	if i < 0 {
		return "", 0, false
	}
	num, _, _ := strings.Cut(rest[i+1:], ":")
	n, err := strconv.Atoi(num)
	if err != nil {
		return "", 0, false
	}
	return rest[:i], n, true
}

// openFromNotice shows a pull request of an open repository a notification was about.
func (a *app) openFromNotice(repo string, number int) {
	if a.repoTab(repo) == nil {
		return
	}
	a.active.Set(repo)
	a.selectPull(repo, number)
}
