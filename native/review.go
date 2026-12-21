package main

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

var (
	generatedFile  = regexp.MustCompile(`(\.(min\.(js|css)|map|snap|pb\.go|g\.dart|generated\.\w+)|_pb2\.py)$`)
	generatedDir   = regexp.MustCompile(`(^|/)(dist|build|vendor|node_modules|__generated__|generated)/`)
	backtickRun    = regexp.MustCompile("`+")
	noteSuggestion = regexp.MustCompile("(?ms)^```suggestion[^\n]*\n(.*?)^```[ \t]*$")
)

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
	switch path[strings.LastIndexByte(path, '/')+1:] {
	case "package-lock.json", "npm-shrinkwrap.json", "yarn.lock", "pnpm-lock.yaml",
		"bun.lockb", "bun.lock", "Cargo.lock", "go.sum", "poetry.lock", "Pipfile.lock",
		"uv.lock", "Gemfile.lock", "composer.lock", "Podfile.lock", "pubspec.lock",
		"mix.lock", "flake.lock", "packages.lock.json":
		return true
	}
	return generatedFile.MatchString(path) || generatedDir.MatchString(path)
}

// fileGroups groups files relative to the last review.
func fileGroups(all, since []shared.FileChange) reviewFileGroups {
	var groups reviewFileGroups
	touched := make(map[string]bool)
	for _, f := range since {
		touched[f.Path] = true
		if !isGenerated(f.Path) {
			groups.changed = append(groups.changed, f)
		}
	}
	for _, f := range all {
		switch {
		case isGenerated(f.Path):
			groups.generated = append(groups.generated, f)
		case since == nil:
			groups.changed = append(groups.changed, f)
		case !touched[f.Path]:
			groups.reviewed = append(groups.reviewed, f)
		}
	}
	for _, files := range [][]shared.FileChange{groups.changed, groups.reviewed, groups.generated} {
		slices.SortFunc(files, func(a, b shared.FileChange) int { return cmp.Compare(a.Path, b.Path) })
	}
	return groups
}

// threadsOf places discussions on the visible diff.
func threadsOf(threads []shared.ReviewThread, path string, againstBase bool) reviewThreads {
	out := reviewThreads{byLine: make(map[string][]shared.ReviewThread)}
	for _, thread := range threads {
		if thread.Path != path {
			continue
		}
		left := thread.Side == shared.DiffSideLeft
		if thread.Outdated || thread.Line == nil || left && !againstBase {
			out.elsewhere = append(out.elsewhere, thread)
			continue
		}
		side := "R"
		if left {
			side = "L"
		}
		slot := fmt.Sprintf("%s:%d", side, *thread.Line)
		if _, ok := out.byLine[slot]; !ok {
			out.lineOrder = append(out.lineOrder, slot)
		}
		out.byLine[slot] = append(out.byLine[slot], thread)
	}
	return out
}

// threadCounts counts unresolved discussions by path.
func threadCounts(threads []shared.ReviewThread) map[string]int {
	counts := make(map[string]int)
	for _, thread := range threads {
		if !thread.Resolved {
			counts[thread.Path]++
		}
	}
	return counts
}

// sinceBanner describes changes to a pull request.
func sinceBanner(r shared.ReviewRange, how newsSource, when, base string) reviewBanner {
	since := "you last looked"
	switch how {
	case newsReview:
		since = "your review"
	case newsComment:
		since = "your comment"
	}
	if when != "" {
		since += " " + when
	}
	switch r.SinceState {
	case "ancestor":
		if r.OnlyMerges {
			return reviewBanner{"Only " + base + " was merged in since " + since + ": the pull request’s own changes are the same.", "calm"}
		}
		if r.SinceCommits == 0 {
			return reviewBanner{"Nothing new since " + since + ".", "calm"}
		}
		return reviewBanner{pluralize(r.SinceCommits, "commit", "commits") + " since " + since + ".", "new"}
	case "same-changes":
		return reviewBanner{"Rebased since " + since + ", with the same changes commit by commit.", "calm"}
	case "rewritten":
		return reviewBanner{"Rewritten since " + since + " (a force push): this compares the version you saw with this one.", "new"}
	case "missing":
		return reviewBanner{"The commit of " + since + " is gone from the repository and the service: showing all the changes.", "calm"}
	}
	return reviewBanner{tone: "calm"}
}

// conversation orders the visible timeline.
func conversation(data shared.PullReviewData, createdAt string) []conversationEntry {
	out := []conversationEntry{{kind: conversationDescription, at: createdAt, author: data.Author, body: data.Body}}
	for i := range data.Reviews {
		r := &data.Reviews[i]
		if r.Verdict != "commented" || strings.TrimSpace(r.Body) != "" {
			out = append(out, conversationEntry{kind: conversationReview, at: r.SubmittedAt, review: r})
		}
	}
	for i := range data.Comments {
		c := &data.Comments[i]
		out = append(out, conversationEntry{kind: conversationComment, at: c.CreatedAt, comment: c})
	}
	for i := range data.Timeline {
		event := &data.Timeline[i]
		out = append(out, conversationEntry{kind: conversationEvent, at: event.At, event: event})
	}
	slices.SortStableFunc(out[1:], func(a, b conversationEntry) int { return cmp.Compare(a.at, b.at) })
	return out
}

// settleReview updates viewed marks and outdated threads at head.
func settleReview(data *shared.PullReviewData, head string, marks map[string]string, changedSince func(string) map[string]bool) *shared.PullReviewData {
	cache := make(map[string]map[string]bool)
	changed := func(sha, path string) bool {
		if strings.HasPrefix(head, sha) {
			return false
		}
		files, ok := cache[sha]
		if !ok {
			files = changedSince(sha)
			cache[sha] = files
		}
		return files == nil || files[path]
	}

	out := *data
	local := data.Features.Viewed == "adar"
	if local {
		out.Viewed = make(map[string]shared.FileViewed)
		for path, sha := range marks {
			out.Viewed[path] = "viewed"
			if changed(sha, path) {
				out.Viewed[path] = "changed"
			}
		}
	}
	copied := false
	for i, thread := range data.Threads {
		if thread.Outdated || thread.WrittenOn == nil || !changed(*thread.WrittenOn, thread.Path) {
			continue
		}
		if !copied {
			out.Threads = slices.Clone(data.Threads)
			copied = true
		}
		thread.Outdated = true
		thread.Line, thread.StartLine = nil, nil
		out.Threads[i] = thread
	}
	if !local && !copied {
		return data
	}
	return &out
}

// workSinceBanner describes changes to an agent's work.
func workSinceBanner(r shared.WorkReviewRange, changed int, when, base string) reviewBanner {
	since := strings.TrimSpace("your review " + when)
	switch r.SinceState {
	case "missing":
		return reviewBanner{"What you reviewed " + cmp.Or(when, "last") + " is no longer in the repository: showing all the changes.", "calm"}
	case "rewritten":
		text := "The branch was rewritten since " + since + " (rebased or amended): " +
			"this compares the files as you saw them with the files now."
		return reviewBanner{text, "new"}
	case "ancestor":
		if changed == 0 {
			return reviewBanner{"Nothing changed since " + since + ".", "calm"}
		}
		if r.OnlyMerges {
			return reviewBanner{"Only " + base + " was merged in since " + since + ".", "calm"}
		}
		text := pluralize(changed, "file", "files") + " changed since " + since
		if r.SinceCommits > 0 {
			text += " in " + pluralize(r.SinceCommits, "commit", "commits")
			if r.Uncommitted > 0 {
				text += " and changes not committed"
			}
		} else if r.Uncommitted > 0 {
			text += ", not committed yet"
		}
		return reviewBanner{text + ".", "new"}
	}
	return reviewBanner{tone: "calm"}
}

// workSinceFiles excludes changes brought in from the base.
func workSinceFiles(since, work []shared.FileChange) []shared.FileChange {
	mine := make(map[string]bool)
	for _, f := range work {
		mine[f.Path] = true
		if f.OldPath != "" {
			mine[f.OldPath] = true
		}
	}
	var files []shared.FileChange
	for _, f := range since {
		if mine[f.Path] || mine[f.OldPath] {
			files = append(files, f)
		}
	}
	return files
}

// noteQuote limits the quoted context in a note.
func noteQuote(lines []string) []string {
	const limit = 8
	if len(lines) > limit {
		return append(slices.Clone(lines[:limit]), "…")
	}
	return slices.Clone(lines)
}

// agentPrompt formats one message for the agent.
func agentPrompt(branch, baseRef string, notes []shared.DraftComment, summary string) string {
	what := "your changes"
	if branch != "" {
		what = "your work on " + branch
	}
	if baseRef != "" {
		what += " (compared with " + strings.TrimPrefix(baseRef, "origin/") + ")"
	}
	out := []string{"I reviewed " + what + "."}
	if summary = strings.TrimSpace(summary); summary != "" {
		out = append(out, "", summary)
	}
	if len(notes) == 1 {
		out = append(out, "", "Please address this note:")
	} else if len(notes) > 1 {
		out = append(out, "", "Please address these notes:")
	}
	notes = slices.Clone(notes)
	slices.SortStableFunc(notes, func(a, b shared.DraftComment) int {
		return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.Line, b.Line))
	})
	for i, note := range notes {
		out = append(out, "", formatReviewNote(i+1, note))
	}
	return strings.Join(out, "\n") + "\n"
}

func noteFence(text string) string {
	longest := 2
	for _, run := range backtickRun.FindAllString(text, -1) {
		longest = max(longest, len(run))
	}
	return strings.Repeat("`", longest+1)
}

func formatReviewNote(index int, note shared.DraftComment) string {
	where := fmt.Sprintf("line %d", note.Line)
	if note.StartLine > 0 && note.StartLine < note.Line {
		where = fmt.Sprintf("lines %d–%d", note.StartLine, note.Line)
	}
	if note.Side == shared.DiffSideLeft {
		where = "removed " + where + " (numbered as before your changes)"
	}
	prefix := fmt.Sprintf("%d. ", index)
	pad := strings.Repeat(" ", len(prefix))
	lines := []string{prefix + note.Path + ", " + where + ":"}
	if len(note.Quote) > 0 {
		fence := noteFence(strings.Join(note.Quote, "\n"))
		lines = append(lines, pad+fence)
		for _, line := range note.Quote {
			lines = append(lines, pad+line)
		}
		lines = append(lines, pad+fence)
	}
	body := noteSuggestion.ReplaceAllStringFunc(strings.TrimSpace(note.Body), func(match string) string {
		code := noteSuggestion.FindStringSubmatch(match)[1]
		fence := noteFence(code)
		return "Replace those lines with:\n" + fence + "\n" + code + fence
	})
	for line := range strings.SplitSeq(body, "\n") {
		if line != "" {
			line = pad + line
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}
