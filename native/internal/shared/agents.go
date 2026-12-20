package shared

import (
	"regexp"
	"strings"
)

// AgentCommit is a commit Adar did not make itself.
type AgentCommit struct {
	SHA     string `json:"sha"`
	Subject string `json:"subject"`
	// At is the committer time (ms).
	At int64 `json:"at"`
}

// AgentEventKind says whether an AgentEvent is about commits or a push.
type AgentEventKind string

// The kinds of agent events.
const (
	AgentEventCommit AgentEventKind = "commit"
	AgentEventPush   AgentEventKind = "push"
)

// AgentEvent is what happened in a repository's folder or worktree that Adar did not do itself; Own when Adar did it
// (no notification then). It is a discriminated union in TS: one struct here, Kind says which fields count.
type AgentEvent struct {
	Kind   AgentEventKind `json:"kind"`
	Path   string         `json:"path"`
	Repo   string         `json:"repo"`
	Branch *string        `json:"branch"`
	IsMain bool           `json:"isMain"`
	// Commits and Files are for AgentEventCommit.
	Commits []AgentCommit `json:"commits,omitempty"`
	Files   int           `json:"files,omitempty"`
	// Count, Upstream and Subject are for AgentEventPush.
	Count    int     `json:"count,omitempty"`
	Upstream string  `json:"upstream,omitempty"`
	Subject  string  `json:"subject,omitempty"`
	Agent    *string `json:"agent"`
	Own      bool    `json:"own"`
}

// AgentNotice is a notification the UI asks the main process to show; a click sends an 'open-agent' event with Open.
type AgentNotice struct {
	Title    string    `json:"title"`
	Subtitle string    `json:"subtitle"`
	Body     string    `json:"body"`
	Open     AgentOpen `json:"open"`
}

// AgentView is what a click on an agent's notification shows: its changes, or one commit.
type AgentView string

// The views an agent notification opens.
const (
	AgentViewChanges AgentView = "changes"
	AgentViewCommit  AgentView = "commit"
)

// AgentOpen is what a click on an agent's notification opens.
type AgentOpen struct {
	// Path is the folder or worktree (its tab opens).
	Path string    `json:"path"`
	Repo string    `json:"repo"`
	View AgentView `json:"view"`
	SHA  string    `json:"sha,omitempty"`
}

// AgentPrefix is a branch prefix that names the agent working on a branch.
type AgentPrefix struct {
	Prefix string `json:"prefix"`
	Name   string `json:"name"`
}

// AgentPrefixes are the branch prefixes that name the agent working on a branch ("claude/" → Claude), after
// Co-Authored-By trailers.
var AgentPrefixes = []AgentPrefix{
	{Prefix: "claude/", Name: "Claude"},
	{Prefix: "codex/", Name: "Codex"},
	{Prefix: "copilot/", Name: "Copilot"},
	{Prefix: "cursor/", Name: "Cursor"},
}

// agentPattern names an agent when its pattern matches.
type agentPattern struct {
	re   *regexp.Regexp
	name string
}

// agentNames are the coding agents named in Co-Authored-By trailers (the name before the address).
var agentNames = []agentPattern{
	{regexp.MustCompile(`(?i)\bclaude\b`), "Claude"},
	{regexp.MustCompile(`(?i)\bcopilot\b`), "Copilot"},
	{regexp.MustCompile(`(?i)\bcodex\b|\bchatgpt\b|\bopenai\b`), "Codex"},
	{regexp.MustCompile(`(?i)\bcursor\b`), "Cursor"},
	{regexp.MustCompile(`(?i)\bgemini\b|\bjules\b`), "Gemini"},
	{regexp.MustCompile(`(?i)\bdevin\b`), "Devin"},
	{regexp.MustCompile(`(?i)\baider\b`), "Aider"},
	{regexp.MustCompile(`(?i)\bamp\b`), "Amp"},
}

// agentFolders are the folders agents make their worktrees in (Claude Code's .claude/worktrees, Codex's
// ~/.codex/worktrees…).
var agentFolders = []agentPattern{
	{regexp.MustCompile(`[\\/]\.claude[\\/]`), "Claude"},
	{regexp.MustCompile(`[\\/]\.codex[\\/]`), "Codex"},
	{regexp.MustCompile(`[\\/]\.cursor[\\/]`), "Cursor"},
}

// AgentsNamed returns the agents named in a list of trailer values or whole messages, in the order first seen.
func AgentsNamed(values []string) []string {
	var names []string
	for _, v := range values {
		for _, p := range agentNames {
			if p.re.MatchString(v) {
				names = append(names, p.name)
			}
		}
	}
	return uniqueNames(names)
}

var agentSHA = regexp.MustCompile(`(?i)^[0-9a-f]{7,64}$`)

// noticeFields requires all three text fields, even when empty.
func noticeFields(r object) bool {
	for _, k := range []string{"title", "subtitle", "body"} {
		if _, ok := r[k].(string); !ok {
			return false
		}
	}
	return true
}

// CoAuthorAgents returns the coding agents named in the Co-Authored-By trailers of commit messages, in the order
// first seen.
func CoAuthorAgents(messages []string) []string {
	var names []string
	for _, message := range messages {
		for line := range strings.SplitSeq(message, "\n") {
			key, value, ok := strings.Cut(strings.TrimSpace(line), ":")
			if ok && strings.EqualFold(key, "co-authored-by") {
				names = append(names, strings.TrimSpace(value))
			}
		}
	}
	return AgentsNamed(names)
}

// AgentOf says which agent made some commits: their trailers, else the branch prefix, else the folder they were made
// in. It returns "" when none is known; branch is "" for a detached HEAD.
func AgentOf(coAuthors []string, branch, folder string) string {
	if len(coAuthors) > 0 {
		return coAuthors[0]
	}
	for _, p := range AgentPrefixes {
		if strings.HasPrefix(branch, p.Prefix) {
			return p.Name
		}
	}
	for _, p := range agentFolders {
		if p.re.MatchString(folder) {
			return p.name
		}
	}
	return ""
}

// ParseAgentNotice validates a notice the UI sends (decoded JSON: it reaches a system notification and, when
// clicked, the UI again). Texts are cut to their limits, a SHA that is not one is dropped.
func ParseAgentNotice(v any) (AgentNotice, bool) {
	r := obj(v)
	o := r.o("open")
	view := AgentView(o.s("view"))
	if !noticeFields(r) || view != "changes" && view != "commit" || o.s("repo") == "" || o.s("path") == "" {
		return AgentNotice{}, false
	}
	a := AgentOpen{Path: shortText(o.s("path"), 4096), Repo: shortText(o.s("repo"), 4096), View: view}
	if sha := o.s("sha"); agentSHA.MatchString(sha) {
		a.SHA = sha
	}
	return AgentNotice{Title: shortText(r.s("title"), 200), Subtitle: shortText(r.s("subtitle"), 200), Body: shortText(r.s("body"), 500), Open: a}, true
}
