package main

import "github.com/PierreThiollent/adar-mygo/native/internal/shared"

// reviewFileGroups partitions changed files for the review sidebar.
type reviewFileGroups struct{ changed, reviewed, generated []shared.FileChange }

// reviewThreads keeps insertion order separately from the line lookup.
type reviewThreads struct {
	byLine    map[string][]shared.ReviewThread
	lineOrder []string
	elsewhere []shared.ReviewThread
}

// reviewBanner describes changes since an earlier review.
type reviewBanner struct{ text, tone string }

// conversationKind identifies a timeline item's payload.
type conversationKind string

const (
	conversationDescription conversationKind = "description"
	conversationReview      conversationKind = "review"
	conversationComment     conversationKind = "comment"
	conversationEvent       conversationKind = "event"
)

// conversationEntry represents one ordered description, review, comment or event.
type conversationEntry struct {
	kind             conversationKind
	at, author, body string
	review           *shared.ReviewSummary
	comment          *shared.ConversationComment
	event            *shared.TimelineEvent
}

// isGenerated identifies generated files.
func isGenerated(path string) bool {
	// not ported
	return false
}

// fileGroups groups files relative to the last review.
func fileGroups(all, since []shared.FileChange) reviewFileGroups {
	// not ported
	return reviewFileGroups{}
}

// threadsOf places discussions on the visible diff.
func threadsOf(threads []shared.ReviewThread, path string, againstBase bool) reviewThreads {
	// not ported
	return reviewThreads{}
}

// threadCounts counts unresolved discussions by path.
func threadCounts(threads []shared.ReviewThread) map[string]int {
	// not ported
	return nil
}

// sinceBanner describes changes to a pull request.
func sinceBanner(r shared.ReviewRange, how newsSource, when, base string) reviewBanner {
	// not ported
	return reviewBanner{}
}

// conversation orders the visible timeline.
func conversation(data shared.PullReviewData, createdAt string) []conversationEntry {
	// not ported
	return nil
}

// settleReview updates viewed marks and outdated threads at head.
func settleReview(data *shared.PullReviewData, head string, marks map[string]string, changedSince func(string) map[string]bool) *shared.PullReviewData {
	// not ported
	return nil
}

// workSinceBanner describes changes to an agent's work.
func workSinceBanner(r shared.WorkReviewRange, changed int, when, base string) reviewBanner {
	// not ported
	return reviewBanner{}
}

// workSinceFiles excludes changes brought in from the base.
func workSinceFiles(since, work []shared.FileChange) []shared.FileChange {
	// not ported
	return nil
}

// noteQuote limits the quoted context in a note.
func noteQuote(lines []string) []string {
	// not ported
	return nil
}

// agentPrompt formats one message for the agent.
func agentPrompt(branch, baseRef string, notes []shared.DraftComment, summary string) string {
	// not ported
	return ""
}
