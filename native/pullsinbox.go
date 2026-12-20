package main

import "github.com/PierreThiollent/adar-mygo/native/internal/shared"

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
	// not ported
	return pullInbox{}
}

// needsYou counts requests that need attention.
func needsYou(box pullInbox) int {
	// not ported
	return 0
}

// rowPill selects the most relevant status.
func rowPill(row inboxRow) inboxPill {
	// not ported
	return inboxPill{}
}

// rowAction selects a review, merge or open action.
func rowAction(row inboxRow, canMerge bool) string {
	// not ported
	return ""
}

// resetNotices forgets all previous snapshots.
func (tracker *pullNoticeTracker) resetNotices() {
	// not ported

}

// noticesFor compares a refresh with the previous snapshot.
func (tracker *pullNoticeTracker) noticesFor(repo, name string, data shared.RepoPullRequests, front bool, s shared.AppSettings) []pendingPullNotice {
	// not ported
	return nil
}

// bundlePullNotices combines more than three notices.
func bundlePullNotices(list []pendingPullNotice) []pendingPullNotice {
	// not ported
	return nil
}
