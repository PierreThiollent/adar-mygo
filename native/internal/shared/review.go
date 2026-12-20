package shared

import (
	"encoding/json"
	"regexp"
)

// Reviewing a pull request in Adar: what the review view shows (files viewed, line comment threads, reviews, the
// conversation and its timeline) whatever the service, what each service lets it do (ReviewFeatures), what it can
// do on the service, GitHub's GraphQL query and the pure mapping of its answer (GitLab's is in gitlab.go). The diff
// itself comes from the local repository. Also what the pull request list says about the signed-in user's part in
// each one (PullActivity), for the dots and notifications of what changed since they looked.

// ReviewVerdict is a review's verdict as the service records it.
type ReviewVerdict string

// The review verdicts.
const (
	ReviewVerdictApproved         ReviewVerdict = "approved"
	ReviewVerdictChangesRequested ReviewVerdict = "changes-requested"
	ReviewVerdictCommented        ReviewVerdict = "commented"
	ReviewVerdictDismissed        ReviewVerdict = "dismissed"
)

// ReviewEvent is what submitting a review says.
type ReviewEvent string

// The review events.
const (
	ReviewEventApprove        ReviewEvent = "approve"
	ReviewEventRequestChanges ReviewEvent = "request-changes"
	ReviewEventComment        ReviewEvent = "comment"
)

// DiffSide is a diff side: the old file (LEFT) or the new one (RIGHT), as GitHub calls them.
type DiffSide string

// The diff sides.
const (
	DiffSideLeft  DiffSide = "LEFT"
	DiffSideRight DiffSide = "RIGHT"
)

// FileViewed is GitHub's per-file "Viewed" mark; FileViewedChanged when the file changed after it was marked.
type FileViewed string

// The Viewed marks.
const (
	FileViewedViewed   FileViewed = "viewed"
	FileViewedUnviewed FileViewed = "unviewed"
	FileViewedChanged  FileViewed = "changed"
)

// ReviewComment is a comment in a line comment thread.
type ReviewComment struct {
	// ID is the service's number for the comment (replies point at it).
	ID              int    `json:"id"`
	Author          string `json:"author"`
	Body            string `json:"body"`
	CreatedAt       string `json:"createdAt"`
	ViewerDidAuthor bool   `json:"viewerDidAuthor"`
}

// ReviewThread is a set of comments on some lines of a file, with their replies.
type ReviewThread struct {
	ID   string   `json:"id"`
	Path string   `json:"path"`
	Side DiffSide `json:"side"`
	// Line is the line in the pull request's current diff (nil when the lines it was on changed: outdated).
	Line *int `json:"line"`
	// StartLine is the first line of a comment on several lines, else nil.
	StartLine *int `json:"startLine"`
	// OriginalLine is the line it was written on, in the diff of its time.
	OriginalLine *int            `json:"originalLine"`
	Resolved     bool            `json:"resolved"`
	Outdated     bool            `json:"outdated"`
	CanResolve   bool            `json:"canResolve"`
	CanReply     bool            `json:"canReply"`
	Comments     []ReviewComment `json:"comments"`
	// WrittenOn is the commit it was written on, when the service keeps its line as of that version (Bitbucket
	// Cloud): once its file changed since, the line may be another one, and the review view shows the thread as
	// outdated.
	WrittenOn *string `json:"writtenOn,omitempty"`
}

// ReviewSummary is a submitted review.
type ReviewSummary struct {
	ID          string        `json:"id"`
	Author      string        `json:"author"`
	Verdict     ReviewVerdict `json:"verdict"`
	Body        string        `json:"body"`
	SubmittedAt string        `json:"submittedAt"`
	// Commit is the commit it reviewed.
	Commit *string `json:"commit"`
	// Comments counts the line comments it made.
	Comments int `json:"comments"`
}

// ConversationComment is a comment on the conversation, not on a line.
type ConversationComment struct {
	ID              int    `json:"id"`
	Author          string `json:"author"`
	Body            string `json:"body"`
	CreatedAt       string `json:"createdAt"`
	ViewerDidAuthor bool   `json:"viewerDidAuthor"`
}

// TimelineEventKind tells the kinds of TimelineEvent apart.
type TimelineEventKind string

// The kinds of timeline events.
const (
	TimelineEventKindCommits         TimelineEventKind = "commits"
	TimelineEventKindForcePush       TimelineEventKind = "force-push"
	TimelineEventKindReviewRequested TimelineEventKind = "review-requested"
	TimelineEventKindReady           TimelineEventKind = "ready"
	TimelineEventKindMerged          TimelineEventKind = "merged"
	TimelineEventKindClosed          TimelineEventKind = "closed"
	TimelineEventKindReopened        TimelineEventKind = "reopened"
)

// TimelineCommit is one commit of a TimelineEventKindCommits event.
type TimelineCommit struct {
	SHA     string `json:"sha"`
	Subject string `json:"subject"`
}

// TimelineEvent is what happened on the pull request besides reviews and comments. The TS discriminated union is
// one struct: Kind says which fields are set — commits: At, Author, Commits; force-push: At, Actor, Before, After;
// review-requested: At, Actor, Reviewer; ready, merged, closed, reopened: At, Actor.
type TimelineEvent struct {
	Kind TimelineEventKind `json:"kind"`
	At   string            `json:"at"`
	// Author is who made the commits (commits).
	Author string `json:"author,omitempty"`
	// Commits are the commits pushed together (commits).
	Commits []TimelineCommit `json:"commits,omitempty"`
	// Actor is who did it (every kind but commits).
	Actor string `json:"actor,omitempty"`
	// Before is the head before a force push, nil when unknown.
	Before *string `json:"before,omitempty"`
	// After is the head after a force push, nil when unknown.
	After *string `json:"after,omitempty"`
	// Reviewer is who was asked to review (review-requested).
	Reviewer string `json:"reviewer,omitempty"`
}

// ReviewFeaturesViewed says who keeps the Viewed marks (TS: ReviewFeatures['viewed']).
type ReviewFeaturesViewed string

// Who keeps the Viewed marks.
const (
	// ReviewFeaturesViewedService: the service (GitHub's).
	ReviewFeaturesViewedService ReviewFeaturesViewed = "service"
	// ReviewFeaturesViewedAdar: Adar, on this computer, for services that keep none.
	ReviewFeaturesViewedAdar ReviewFeaturesViewed = "adar"
)

// ReviewFeaturesSuggestions is how a service writes a suggested change (TS: ReviewFeatures['suggestions']).
type ReviewFeaturesSuggestions string

// The suggested-change syntaxes.
const (
	// ReviewFeaturesSuggestionsGithub is GitHub's ```suggestion.
	ReviewFeaturesSuggestionsGithub ReviewFeaturesSuggestions = "github"
	// ReviewFeaturesSuggestionsGitlab is GitLab's ```suggestion:-N+0.
	ReviewFeaturesSuggestionsGitlab ReviewFeaturesSuggestions = "gitlab"
)

// ReviewFeatures is what a service lets a review in Adar do.
type ReviewFeatures struct {
	// Viewed says who keeps the Viewed marks.
	Viewed ReviewFeaturesViewed `json:"viewed"`
	// MultiLine says a comment may cover several lines.
	MultiLine bool `json:"multiLine"`
	// Suggestions is how the service writes a suggested change; nil: none.
	Suggestions *ReviewFeaturesSuggestions `json:"suggestions"`
	// Events are the verdicts a review can be submitted with.
	Events []ReviewEvent `json:"events"`
}

// GithubFeatures is what a review on GitHub can do.
var GithubFeatures = ReviewFeatures{
	Viewed:      ReviewFeaturesViewedService,
	MultiLine:   true,
	Suggestions: func() *ReviewFeaturesSuggestions { s := ReviewFeaturesSuggestionsGithub; return &s }(),
	Events:      []ReviewEvent{ReviewEventComment, ReviewEventApprove, ReviewEventRequestChanges},
}

// PullReviewer is who reviewed last, and what (each reviewer once), or who is asked to (TS: an entry of
// PullReviewData['reviewers']).
type PullReviewer struct {
	Login string `json:"login"`
	// Verdict is the reviewer's verdict, or PullReviewerRequested.
	Verdict ReviewVerdict `json:"verdict"`
}

// PullReviewerRequested is a PullReviewer's verdict when they are asked to review.
const PullReviewerRequested ReviewVerdict = "requested"

// PullReviewPending is a review the signed-in user started on the service's website and has not submitted yet.
type PullReviewPending struct {
	ID       string `json:"id"`
	Comments int    `json:"comments"`
}

// PullReviewData is what the review view shows of a pull request.
type PullReviewData struct {
	Number int `json:"number"`
	// NodeID is the service's id of the pull request (GitHub: for its GraphQL changes).
	NodeID   string         `json:"nodeId"`
	Features ReviewFeatures `json:"features"`
	Viewer   string         `json:"viewer"`
	Title    string         `json:"title"`
	Body     string         `json:"body"`
	Author   string         `json:"author"`
	HeadSha  string         `json:"headSha"`
	BaseSha  string         `json:"baseSha"`
	// Viewed is GitHub's Viewed mark of each file, by path.
	Viewed  map[string]FileViewed `json:"viewed"`
	Threads []ReviewThread        `json:"threads"`
	// Reviews are the submitted reviews, oldest first.
	Reviews  []ReviewSummary       `json:"reviews"`
	Comments []ConversationComment `json:"comments"`
	Timeline []TimelineEvent       `json:"timeline"`
	// Reviewers are who reviewed last, and what (each reviewer once), and who is asked to.
	Reviewers []PullReviewer `json:"reviewers"`
	// PendingOnService is the signed-in user's review started on the service's website and not submitted yet, or nil.
	PendingOnService *PullReviewPending `json:"pendingOnService"`
}

// DraftComment is a line comment written in Adar, kept until the review is submitted.
type DraftComment struct {
	Path      string   `json:"path"`
	Side      DiffSide `json:"side"`
	Line      int      `json:"line"`
	StartLine int      `json:"startLine,omitempty"`
	Body      string   `json:"body"`
	// Quote is the lines it is on, as the diff showed them (a note for an agent quotes them).
	Quote []string `json:"quote,omitempty"`
}

// ReviewActionKind tells the kinds of ReviewAction apart.
type ReviewActionKind string

// The kinds of review actions.
const (
	// ReviewActionKindComment is a line comment posted at once ("Comment now").
	ReviewActionKindComment ReviewActionKind = "comment"
	// ReviewActionKindReply is a reply in a thread, after its comment CommentID (GitHub answers the comment,
	// GitLab the thread).
	ReviewActionKindReply   ReviewActionKind = "reply"
	ReviewActionKindResolve ReviewActionKind = "resolve"
	ReviewActionKindViewed  ReviewActionKind = "viewed"
	// ReviewActionKindSubmit is the review: its verdict, summary and the comments kept for it (added to a review
	// started on the website).
	ReviewActionKindSubmit ReviewActionKind = "submit"
	// ReviewActionKindConversation is a comment on the conversation.
	ReviewActionKindConversation ReviewActionKind = "conversation"
)

// ReviewAction is something done to a pull request from the review view. The TS discriminated union is one struct:
// Kind says which fields count — comment: Commit, Comment; reply: ThreadID, CommentID, Body; resolve: ThreadID,
// Resolved; viewed: Path, Viewed; submit: Commit, Event, Body, Comments; conversation: Body. Body, Resolved and
// Viewed are always written to JSON (an empty body and false are meaningful).
type ReviewAction struct {
	Kind      ReviewActionKind `json:"kind"`
	Commit    string           `json:"commit,omitempty"`
	Comment   *DraftComment    `json:"comment,omitempty"`
	ThreadID  string           `json:"threadId,omitempty"`
	CommentID int              `json:"commentId,omitempty"`
	Body      string           `json:"body"`
	Resolved  bool             `json:"resolved"`
	Path      string           `json:"path,omitempty"`
	Viewed    bool             `json:"viewed"`
	Event     ReviewEvent      `json:"event,omitempty"`
	Comments  []DraftComment   `json:"comments,omitempty"`
}

// ReviewRangeSinceState is how ReviewRange.Since relates to its head.
type ReviewRangeSinceState string

// How "since" relates to head.
const (
	ReviewRangeSinceStateNone ReviewRangeSinceState = "none"
	// ReviewRangeSinceStateAncestor: one of its ancestors.
	ReviewRangeSinceStateAncestor ReviewRangeSinceState = "ancestor"
	// ReviewRangeSinceStateSameChanges: rewritten with the same changes.
	ReviewRangeSinceStateSameChanges ReviewRangeSinceState = "same-changes"
	// ReviewRangeSinceStateRewritten: rewritten.
	ReviewRangeSinceStateRewritten ReviewRangeSinceState = "rewritten"
	// ReviewRangeSinceStateMissing: missing.
	ReviewRangeSinceStateMissing ReviewRangeSinceState = "missing"
)

// ReviewRange is where the local repository has what the review view shows.
type ReviewRange struct {
	// Base is where the pull request's changes start: the merge base of its head and its base branch.
	Base string `json:"base"`
	Head string `json:"head"`
	// Since is the commit "since" was asked about, when the repository has it (it may be fetched for this), else nil.
	Since *string `json:"since"`
	// SinceState is how Since relates to Head.
	SinceState ReviewRangeSinceState `json:"sinceState"`
	// SinceCommits counts commits on the pull request's branch after Since (first parents only).
	SinceCommits int `json:"sinceCommits"`
	// OnlyMerges says every one of them is a merge (the base branch brought in), so the pull request's own changes
	// did not change.
	OnlyMerges bool `json:"onlyMerges"`
}

// WorkReviewRange is an agent's work in a worktree before its pull request: the commits its branch has that the
// base branch lacks and the changes not committed yet, as one comparison Base..Head. With changes not committed,
// Head is a snapshot tree of the working tree (the same files give the same tree). "Since" is the version last
// reviewed in Adar; it is compared as it was (a tree), so SinceState is only ancestor (the branch went on from it),
// rewritten (rebased, amended) or missing.
type WorkReviewRange struct {
	ReviewRange
	// Branch is the checked-out branch; nil on a detached HEAD.
	Branch *string `json:"branch"`
	// BaseRef is what the work is compared with ("origin/main"); nil when the repository has no base branch (only
	// the changes not committed then).
	BaseRef *string `json:"baseRef"`
	// Tip is the last commit (HEAD).
	Tip string `json:"tip"`
	// Uncommitted counts files with changes not committed (in Head).
	Uncommitted int `json:"uncommitted"`
	// UncommittedLeftOut counts files not committed left out because there are too many of them, else 0.
	UncommittedLeftOut int `json:"uncommittedLeftOut"`
}

// WorkReviewMark is the version of an agent's work last reviewed in Adar: what it looked like (Head) and its last
// commit then.
type WorkReviewMark struct {
	Head string `json:"head"`
	Tip  string `json:"tip"`
	At   string `json:"at"`
}

// WorkFeatures is what a review of an agent's work can do: notes kept in Adar for the agent, Adar's own Viewed marks.
var WorkFeatures = ReviewFeatures{
	Viewed:      ReviewFeaturesViewedAdar,
	MultiLine:   true,
	Suggestions: func() *ReviewFeaturesSuggestions { s := ReviewFeaturesSuggestionsGithub; return &s }(),
	Events:      []ReviewEvent{},
}

// Limits on review texts.
const (
	// MaxComment is the longest comment Adar sends.
	MaxComment = 65_000
	// MaxText is the longest text kept from the service (descriptions, comments).
	MaxText = 20_000
	// MaxDrafts is the most line comments a review submits.
	MaxDrafts = 200
)

// ── GraphQL ──────────────────────────────────────────────────────────────────

// ReviewQuery is GitHub's GraphQL query for what the review view shows.
const ReviewQuery = `query AdarReview($owner: String!, $name: String!, $number: Int!) {
  viewer { login }
  repository(owner: $owner, name: $name) {
    pullRequest(number: $number) {
      id number title body headRefOid baseRefOid
      author { login }
      files(first: 100) { nodes { path viewerViewedState } }
      reviewThreads(first: 100) { nodes {
        id path line startLine originalLine diffSide isResolved isOutdated viewerCanResolve viewerCanUnresolve viewerCanReply
        comments(first: 50) { nodes { databaseId author { login } body createdAt viewerDidAuthor state } }
      } }
      reviews(last: 50) { nodes { id author { login } state body submittedAt commit { oid } comments { totalCount } } }
      reviewRequests(first: 20) { nodes { requestedReviewer { __typename ... on User { login } ... on Team { name } ... on Bot { login } } } }
      comments(last: 100) { nodes { databaseId author { login } body createdAt viewerDidAuthor } }
      timelineItems(last: 100, itemTypes: [PULL_REQUEST_COMMIT, HEAD_REF_FORCE_PUSHED_EVENT, REVIEW_REQUESTED_EVENT, READY_FOR_REVIEW_EVENT, MERGED_EVENT, CLOSED_EVENT, REOPENED_EVENT]) {
        nodes {
          __typename
          ... on PullRequestCommit { commit { oid messageHeadline committedDate author { name user { login } } } }
          ... on HeadRefForcePushedEvent { createdAt actor { login } beforeCommit { oid } afterCommit { oid } }
          ... on ReviewRequestedEvent { createdAt actor { login } requestedReviewer { __typename ... on User { login } ... on Team { name } ... on Bot { login } } }
          ... on ReadyForReviewEvent { createdAt actor { login } }
          ... on MergedEvent { createdAt actor { login } }
          ... on ClosedEvent { createdAt actor { login } }
          ... on ReopenedEvent { createdAt actor { login } }
        }
      }
    }
  }
}`

// AddReviewMutation starts a review on GitHub.
const AddReviewMutation = `mutation AdarAddReview($input: AddPullRequestReviewInput!) {
  addPullRequestReview(input: $input) { pullRequestReview { id } }
}`

// AddThreadMutation adds a line comment thread on GitHub.
const AddThreadMutation = `mutation AdarAddThread($input: AddPullRequestReviewThreadInput!) {
  addPullRequestReviewThread(input: $input) { thread { id } }
}`

// SubmitReviewMutation submits a review on GitHub.
const SubmitReviewMutation = `mutation AdarSubmitReview($input: SubmitPullRequestReviewInput!) {
  submitPullRequestReview(input: $input) { pullRequestReview { id } }
}`

// ResolveMutation resolves a thread on GitHub.
const ResolveMutation = `mutation AdarResolve($input: ResolveReviewThreadInput!) { resolveReviewThread(input: $input) { thread { id } } }`

// UnresolveMutation reopens a resolved thread on GitHub.
const UnresolveMutation = `mutation AdarUnresolve($input: UnresolveReviewThreadInput!) { unresolveReviewThread(input: $input) { thread { id } } }`

// ViewedMutation marks a file as viewed on GitHub.
const ViewedMutation = `mutation AdarViewed($input: MarkFileAsViewedInput!) { markFileAsViewed(input: $input) { clientMutationId } }`

// UnviewedMutation takes a file's Viewed mark back on GitHub.
const UnviewedMutation = `mutation AdarUnviewed($input: UnmarkFileAsViewedInput!) { unmarkFileAsViewed(input: $input) { clientMutationId } }`

// ReviewEvents maps each ReviewEvent to GitHub's PullRequestReviewEvent.
var ReviewEvents = map[ReviewEvent]string{
	ReviewEventApprove:        "APPROVE",
	ReviewEventRequestChanges: "REQUEST_CHANGES",
	ReviewEventComment:        "COMMENT",
}

// ── Mapping (pure; the answer is untrusted data) ─────────────────────────────

// reviewObj is an untrusted JSON object (TS: Obj).
type reviewObj = map[string]any

// reviewPushGapMS: commits further apart than this (ms) are shown as separate pushes.
const reviewPushGapMS = 2 * 3600_000

// ── What the list says about the signed-in user's part (dots and notifications) ──

// MaxActivityCommits is how many commits of each pull request the dots look at (as many as GitHub's list gives).
const MaxActivityCommits = 30

// ActivityFields are the fields added to each open pull request of the list query.
const ActivityFields = `
        viewerLatestReview { state submittedAt commit { oid } }
        recent: commits(last: 30) { totalCount nodes { commit { oid committedDate messageHeadline parents { totalCount } } } }
        talk: comments(last: 10) { nodes { author { login } createdAt } }
        said: reviews(last: 10) { nodes { author { login } state submittedAt } }`

// PullActivityReview is the signed-in user's last submitted review: the commit it was on, when, and its verdict.
type PullActivityReview struct {
	Commit  *string       `json:"commit"`
	At      string        `json:"at"`
	Verdict ReviewVerdict `json:"verdict"`
}

// PullActivityCommit is one of a pull request's last commits.
type PullActivityCommit struct {
	SHA string `json:"sha"`
	At  string `json:"at"`
	// BaseMerge says it is a merge that only brings the base branch in.
	BaseMerge bool `json:"baseMerge"`
}

// PullActivityOtherKind says whether another user's activity is a comment or a review.
type PullActivityOtherKind string

// The kinds of other users' activity.
const (
	PullActivityOtherKindComment PullActivityOtherKind = "comment"
	PullActivityOtherKindReview  PullActivityOtherKind = "review"
)

// PullActivityOther is a comment or review by someone other than the signed-in user.
type PullActivityOther struct {
	Who  string                `json:"who"`
	At   string                `json:"at"`
	Kind PullActivityOtherKind `json:"kind"`
	// Verdict is a review's verdict; empty for a comment.
	Verdict ReviewVerdict `json:"verdict,omitempty"`
}

// PullActivity is the signed-in user's part in a pull request and what others did, as the pull request list
// reports it.
type PullActivity struct {
	// ViewerReview is their last submitted review, or nil.
	ViewerReview *PullActivityReview `json:"viewerReview"`
	// ViewerCommentAt is when they last commented on the conversation (not on a line), or nil.
	ViewerCommentAt *string `json:"viewerCommentAt"`
	// Commits are the last commits (at most 30), oldest first.
	Commits []PullActivityCommit `json:"commits"`
	// MoreCommits says the pull request has more commits than Commits lists.
	MoreCommits bool `json:"moreCommits"`
	// Others are comments and reviews by others, oldest first.
	Others []PullActivityOther `json:"others"`
}

// ── Checking what the UI asks for (the backend trusts nothing it sends) ──

// PullNoticeOpen is what a click on a PullNotice opens.
type PullNoticeOpen string

// What a pull request notification opens.
const (
	PullNoticeOpenReview       PullNoticeOpen = "review"
	PullNoticeOpenConversation PullNoticeOpen = "conversation"
	// PullNoticeOpenInbox opens the pull requests of every open repository.
	PullNoticeOpenInbox PullNoticeOpen = "inbox"
)

// PullNotice is a system notification about a pull request.
type PullNotice struct {
	Number int `json:"number"`
	// Title reads "#42 · 2 new commits".
	Title string `json:"title"`
	// Subtitle is the repository and the pull request's title.
	Subtitle string `json:"subtitle"`
	Body     string `json:"body"`
	// Open is what a click opens: the review, its conversation, or the pull requests of every open repository.
	Open PullNoticeOpen `json:"open"`
}

// reviewSHA matches a full commit id (TS: SHA).
var reviewSHA = regexp.MustCompile(`(?i)^[0-9a-f]{40}$`)

// SuggestionBlock writes a suggested change as the service reads it: lines that replace the commented ones.
func SuggestionBlock(kind ReviewFeaturesSuggestions, lines []string) string {
	// not ported
	return ""
}

// DraftThread is a comment Adar wrote, as a thread of GitHub's addPullRequestReview input.
func DraftThread(c DraftComment) map[string]any {
	// not ported
	return nil
}

// VerdictOf reads a review's state as GitHub names it ("APPROVED"…); ok is false for one that is no verdict.
func VerdictOf(state string) (ReviewVerdict, bool) {
	// not ported
	return "", false
}

// IsSafePath reports whether p is a path inside the repository: relative, no "..", no control characters.
func IsSafePath(p string) bool {
	// not ported
	return false
}

// CommitAt is a commit of a pull request, for its timeline.
type CommitAt struct {
	SHA, Subject, Author, At string
}

// CommitsTimeline groups commits pushed close together by the same author into one event each.
func CommitsTimeline(commits []CommitAt) []TimelineEvent {
	// not ported
	return nil
}

// ReviewFromQuery maps GitHub's answer to the review query; ok is false when it holds no pull request.
func ReviewFromQuery(data json.RawMessage) (PullReviewData, bool) {
	// not ported
	return PullReviewData{}, false
}

// IsBaseMerge reports whether a commit's subject says it merged the base branch in.
func IsBaseMerge(subject, base string) bool {
	// not ported
	return false
}

// ActivityOf reads the signed-in user's part in a pull request, and what others did, from a node of the list query.
func ActivityOf(node json.RawMessage, viewer, baseRef string) PullActivity {
	// not ported
	return PullActivity{}
}

// ParseReviewAction checks what the UI asks a review to do; ok is false for anything malformed.
func ParseReviewAction(raw json.RawMessage) (ReviewAction, bool) {
	// not ported
	return ReviewAction{}, false
}

// ParsePullNotice cleans a notification the UI asks for; ok is false for a malformed one.
func ParsePullNotice(raw json.RawMessage) (PullNotice, bool) {
	// not ported
	return PullNotice{}, false
}

// RangeDiffSame reports whether git range-diff output says every commit is the same.
func RangeDiffSame(output string) bool {
	// not ported
	return false
}

// RangeDiffChanged counts the commits git range-diff output says changed, were added or removed.
func RangeDiffChanged(output string) int {
	// not ported
	return 0
}
