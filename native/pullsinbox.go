package main

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// inboxSource supplies requests for one open repository.
type inboxSource struct {
	repo, name string
	data       shared.RepoPullRequests
}

// inboxRow combines a request with its stable key and viewer-specific news.
type inboxRow struct {
	inboxSource
	pr   shared.PullRequest
	key  string
	news pullUpdate
}

// pullInbox partitions requests by the viewer's relationship.
type pullInbox struct {
	requested, following, yours, merged []inboxRow
	others                              int
}

// inboxTone selects the status colour of a request.
type inboxTone string

const (
	inboxToneNew  inboxTone = "new"
	inboxToneOk   inboxTone = "ok"
	inboxToneBad  inboxTone = "bad"
	inboxToneWait inboxTone = "wait"
	inboxToneMut  inboxTone = "mut"
)

// inboxPill describes the key status shown on a row.
type inboxPill struct {
	text string
	tone inboxTone
}

// pendingPullNotice associates a notification with its repository.
type pendingPullNotice struct {
	repo   string
	notice shared.PullNotice
}

// pullSnapshot records the notification-relevant state of one request.
type pullSnapshot struct {
	head          string
	requested     bool
	talk          int
	failed, ready bool
}

// pullNoticeTracker retains snapshots only for the current session.
type pullNoticeTracker struct{ last map[string]pullSnapshot }

// buildInbox deduplicates requests and orders each section.
func buildInbox(sources []inboxSource, marks shared.AppSettings, now int64) pullInbox {
	var box pullInbox
	done := make(map[string]bool)
	for _, source := range sources {
		// Different worktrees can point to the same hosted repository.
		id := pullKey(source.data, 0)
		if done[id] {
			continue
		}
		done[id] = true
		for _, pr := range source.data.Pulls {
			key := pullKey(source.data, pr.Number)
			m := marksOf(marks, key)
			row := inboxRow{source, pr, key, pullNews(pr, m)}
			switch pr.State {
			case "closed":
				continue
			case "merged":
				closed, err := time.Parse(time.RFC3339, derefString(pr.ClosedAt))
				if err == nil && time.UnixMilli(now).Sub(closed) < 7*24*time.Hour && (pr.ViewerIsAuthor || m.followed || m.seen != nil) {
					box.merged = append(box.merged, row)
				}
				continue
			}
			switch row.news.relation {
			case relationRequested:
				box.requested = append(box.requested, row)
			case relationFollowing:
				box.following = append(box.following, row)
			case relationYours:
				box.yours = append(box.yours, row)
			default:
				box.others++
			}
		}
	}
	for _, rows := range [][]inboxRow{box.requested, box.following, box.yours} {
		slices.SortStableFunc(rows, inboxOrder)
	}
	slices.SortStableFunc(box.merged, func(a, b inboxRow) int {
		return cmp.Compare(derefString(b.pr.ClosedAt), derefString(a.pr.ClosedAt))
	})
	return box
}

func inboxOrder(a, b inboxRow) int {
	if a.news.updated == b.news.updated {
		return cmp.Compare(b.pr.UpdatedAt, a.pr.UpdatedAt)
	}
	if a.news.updated {
		return -1
	}
	return 1
}

// needsYou counts requests that need attention.
func needsYou(box pullInbox) int {
	n := len(box.requested)
	for _, rows := range [][]inboxRow{box.following, box.yours} {
		for _, row := range rows {
			if row.news.updated {
				n++
			}
		}
	}
	return n
}

// rowPill selects the most relevant status.
func rowPill(row inboxRow) inboxPill {
	pr, news := row.pr, row.news
	if news.label != "" {
		tone := inboxToneMut
		if news.updated {
			tone = inboxToneNew
		}
		return inboxPill{news.label, tone}
	}
	if pr.State == "draft" {
		return inboxPill{"Draft", inboxToneMut}
	}
	switch news.relation {
	case relationRequested:
		size := fmt.Sprintf("+%d −%d", pr.Additions, pr.Deletions)
		if pr.CommitCount > 0 {
			size = pluralize(pr.CommitCount, "commit", "commits")
		}
		return inboxPill{"New · " + size, inboxToneMut}
	case relationFollowing:
		if pr.Activity != nil && pr.Activity.ViewerReview != nil {
			switch pr.Activity.ViewerReview.Verdict {
			case "approved":
				return inboxPill{"You approved · nothing new", inboxToneMut}
			case "changes-requested":
				return inboxPill{"You requested changes · nothing new", inboxToneMut}
			}
		}
		return inboxPill{"Nothing new", inboxToneMut}
	}
	return ownPullPill(pr)
}

func failedCheck(pr shared.PullRequest, fallback string) string {
	for _, run := range pr.CheckRuns {
		if run.State == "failed" {
			return run.Name
		}
	}
	return fallback
}

func ownPullPill(pr shared.PullRequest) inboxPill {
	switch {
	case pr.Checks == "failed":
		return inboxPill{failedCheck(pr, "A check") + " failed", inboxToneBad}
	case pr.Mergeable == "conflicts":
		return inboxPill{"Conflicts with " + pr.BaseRef, inboxToneWait}
	case len(pr.ChangesRequestedBy) > 0:
		return inboxPill{reviewLabel(pr), inboxToneWait}
	case readyToMerge(pr):
		return inboxPill{"Approved · ready to merge", inboxToneOk}
	case len(pr.ReviewRequests) == 1:
		return inboxPill{"Waiting for " + pr.ReviewRequests[0], inboxToneMut}
	case len(pr.ReviewRequests) > 1:
		return inboxPill{"Waiting for " + pluralize(len(pr.ReviewRequests), "reviewer", "reviewers"), inboxToneMut}
	default:
		return inboxPill{cmp.Or(reviewLabel(pr), "Open"), inboxToneMut}
	}
}

func readyToMerge(pr shared.PullRequest) bool {
	return pr.Review == "approved" && pr.Checks != "failed" && pr.Checks != "running" &&
		pr.Mergeable != "conflicts" && !pr.MergeBlocked
}

// rowAction selects a review, merge or open action.
func rowAction(row inboxRow, canMerge bool) string {
	if row.news.relation == relationRequested || row.news.relation == relationFollowing {
		return "review"
	}
	if canMerge && rowPill(row).tone == inboxToneOk {
		return "merge"
	}
	return "open"
}

// resetNotices forgets all previous snapshots.
func (tracker *pullNoticeTracker) resetNotices() {
	clear(tracker.last)
}

// noticesFor compares a refresh with the previous snapshot.
func (tracker *pullNoticeTracker) noticesFor(repo, name string, data shared.RepoPullRequests, front bool, s shared.AppSettings) []pendingPullNotice {
	if tracker.last == nil {
		tracker.last = make(map[string]pullSnapshot)
	}
	out := []pendingPullNotice{}
	for _, pr := range data.Pulls {
		if !openPull(pr) {
			continue
		}
		key := pullKey(data, pr.Number)
		news := pullNews(pr, marksOf(s, key))
		now := pullSnapshot{
			head:      pr.HeadSha,
			requested: pr.ReviewRequested,
			failed:    pr.Checks == "failed",
			ready:     readyToMerge(pr),
		}
		if news.talk != nil {
			now.talk = news.talk.count
		}
		before, known := tracker.last[key]
		tracker.last[key] = now
		if front || !known {
			continue
		}
		if notice, ok := pullChange(pr, news, before, now, s); ok {
			notice.Subtitle = name + " · " + pr.Title
			out = append(out, pendingPullNotice{repo, notice})
		}
	}
	return out
}

func pullChange(pr shared.PullRequest, news pullUpdate, before, now pullSnapshot, s shared.AppSettings) (shared.PullNotice, bool) {
	notice := shared.PullNotice{Number: pr.Number, Open: "review"}
	who := cmp.Or(derefString(pr.AuthorName), pr.Author)
	switch {
	case news.relation == relationRequested && !before.requested && s.NotifyReviewRequests:
		notice.Title = "review requested"
		if news.anchor != nil {
			notice.Title = "your review asked again"
		}
		notice.Body = who + " asked for your review"
		if news.label != "" {
			notice.Body += " · " + news.label
		}
	case news.relation == relationFollowing && s.NotifyFollowedPulls && news.updated:
		if now.head == before.head {
			if now.talk <= before.talk {
				return notice, false
			}
			notice.Open = "conversation"
		}
		notice.Title = cmp.Or(news.label, "changed since you looked")
		notice.Body = who + " · " + pr.HeadRef
	case news.relation == relationYours && s.NotifyOwnPulls:
		notice.Body = "On " + pr.HeadRef
		switch {
		case now.talk > before.talk && news.label != "":
			notice.Title = news.label
			notice.Open = "conversation"
		case now.failed && !before.failed:
			notice.Title = failedCheck(pr, "a check") + " failed"
		case now.ready && !before.ready:
			notice.Title = "ready to merge"
			notice.Body = "Approved, checks passed · " + pr.HeadRef + " → " + pr.BaseRef
		default:
			return notice, false
		}
	default:
		return notice, false
	}
	notice.Title = pullRef(pr) + " · " + notice.Title
	return notice, true
}

// bundlePullNotices combines more than three notices.
func bundlePullNotices(list []pendingPullNotice) []pendingPullNotice {
	if len(list) <= 3 {
		return list
	}
	var names []string
	for _, item := range list[:3] {
		name, _, _ := strings.Cut(item.notice.Subtitle, " · ")
		ref, _, _ := strings.Cut(item.notice.Title, " · ")
		names = append(names, name+" "+ref)
	}
	notice := shared.PullNotice{
		Number:   list[0].notice.Number,
		Title:    fmt.Sprintf("%d pull requests changed", len(list)),
		Subtitle: "Pull requests you follow, and yours",
		Body:     fmt.Sprintf("%s and %d more", strings.Join(names, ", "), len(list)-3),
		Open:     "inbox",
	}
	return []pendingPullNotice{{list[0].repo, notice}}
}
