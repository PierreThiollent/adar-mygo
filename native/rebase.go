package main

// The interactive rebase editor's model (src/renderer/src/components/rebase/rebaseModel.ts). Entries are kept in
// todo order (oldest first, as git rebase -i has them); the view shows them newest first and converts indices with
// toDisplayIndex. A reword entry's message is its commit's new full message; a squash group's custom message sits
// on one of its squash entries (the last one wins).

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// rebaseEntry holds a commit and its optional replacement message.
type rebaseEntry struct {
	commit  shared.Commit
	action  shared.RebaseAction
	message *string
}

// squashGroup lists the commits folded into one retained commit.
type squashGroup struct {
	head                   int
	members, squashMembers []int
}

// rebaseGroups maps each todo index to its target and group.
type rebaseGroups struct {
	groups   []squashGroup
	targetOf []*int
	groupOf  []int
}

// rebaseIssue names a problem with one entry or the entire todo.
type rebaseIssue struct {
	index   *int
	message string
}

// rebaseActionInfo is an action of the editor with its shortcut and description.
type rebaseActionInfo struct {
	action             shared.RebaseAction
	label, key, detail string
}

// rebaseActionList are the actions in the order the editor shows them.
var rebaseActionList = []rebaseActionInfo{
	{shared.RebasePick, "Pick", "p", "Keep the commit as is"},
	{shared.RebaseReword, "Reword", "r", "Keep the commit, edit its message"},
	{shared.RebaseEdit, "Edit", "e", "Stop at this commit to amend it"},
	{shared.RebaseSquash, "Squash", "s", "Meld into the previous commit, combining messages"},
	{shared.RebaseFixup, "Fixup", "f", "Meld into the previous commit, discarding this message"},
	{shared.RebaseDrop, "Drop", "d", "Remove the commit"},
}

// rebaseActionOf is the editor's information on an action.
func rebaseActionOf(a shared.RebaseAction) rebaseActionInfo {
	for _, info := range rebaseActionList {
		if info.action == a {
			return info
		}
	}
	return rebaseActionInfo{action: a, label: string(a)}
}

// isMeld reports whether an action melds a commit into the one before it.
func isMeld(a shared.RebaseAction) bool { return a == shared.RebaseSquash || a == shared.RebaseFixup }

// initialEntries starts with all commits picked.
func initialEntries(commits []shared.Commit) []rebaseEntry {
	out := make([]rebaseEntry, len(commits))
	for i, c := range commits {
		out[i] = rebaseEntry{commit: c, action: shared.RebasePick}
	}
	return out
}

// actionForKey maps a keyboard shortcut to its action ("" for none).
func actionForKey(key string) shared.RebaseAction {
	k := strings.ToLower(key)
	for _, a := range rebaseActionList {
		if a.key == k {
			return a.action
		}
	}
	return ""
}

var leadingBlankLineRe = regexp.MustCompile(`^\s*\n`)

// fullMessage joins subject and body (its blank lines around trimmed).
func fullMessage(c shared.Commit) string {
	body := strings.TrimRight(leadingBlankLineRe.ReplaceAllString(c.Body, ""), " \t\r\n")
	if body == "" {
		return c.Subject
	}
	return c.Subject + "\n\n" + body
}

// isModified checks for edits and reordering.
func isModified(entries []rebaseEntry, original []shared.Commit) bool {
	if len(entries) != len(original) {
		return true
	}
	for i, e := range entries {
		if e.commit.SHA != original[i].SHA || e.action != shared.RebasePick {
			return true
		}
	}
	return false
}

// computeGroups finds what squash and fixup meld into. Dropped commits do not count (git takes them out of the
// todo first), so pick A, drop B, squash C melds C into A.
func computeGroups(entries []rebaseEntry) rebaseGroups {
	info := rebaseGroups{targetOf: make([]*int, len(entries)), groupOf: make([]int, len(entries))}
	for i := range info.groupOf {
		info.groupOf[i] = -1
	}
	head, current := -1, -1
	for i, e := range entries {
		switch {
		case e.action == shared.RebaseDrop:
		case isMeld(e.action):
			if head < 0 {
				continue
			}
			h := head
			info.targetOf[i] = &h
			if current < 0 {
				current = len(info.groups)
				info.groups = append(info.groups, squashGroup{head: head})
				info.groupOf[head] = current
			}
			g := &info.groups[current]
			g.members = append(g.members, i)
			if e.action == shared.RebaseSquash {
				g.squashMembers = append(g.squashMembers, i)
			}
			info.groupOf[i] = current
		default:
			head, current = i, -1
		}
	}
	return info
}

// defaultGroupMessage is the message git would propose: the head's, then each squash member's (fixups left out).
func defaultGroupMessage(entries []rebaseEntry, g squashGroup) string {
	head := entries[g.head]
	msg := fullMessage(head.commit)
	if head.action == shared.RebaseReword && head.message != nil && strings.TrimSpace(*head.message) != "" {
		msg = strings.TrimSpace(*head.message)
	}
	parts := []string{msg}
	for _, i := range g.squashMembers {
		parts = append(parts, fullMessage(entries[i].commit))
	}
	return strings.Join(parts, "\n\n")
}

// customGroupMessage looks up the latest explicit message.
func customGroupMessage(entries []rebaseEntry, g squashGroup) *string {
	var msg *string
	for _, i := range g.squashMembers {
		if entries[i].message != nil {
			msg = entries[i].message
		}
	}
	return msg
}

// groupMessage returns the effective combined message.
func groupMessage(entries []rebaseEntry, g squashGroup) string {
	if m := customGroupMessage(entries, g); m != nil {
		return *m
	}
	return defaultGroupMessage(entries, g)
}

// setGroupMessage stores a combined message on the group's first squash member, clearing the others; nil goes back
// to the default.
func setGroupMessage(entries []rebaseEntry, g squashGroup, message *string) []rebaseEntry {
	if len(g.squashMembers) == 0 {
		return entries
	}
	next := append([]rebaseEntry(nil), entries...)
	for k, i := range g.squashMembers {
		next[i].message = nil
		if k == 0 && message != nil {
			m := *message
			next[i].message = &m
		}
	}
	return next
}

// setAction changes an entry's action; reword starts from the commit's message, and a squash leaving its group
// hands the group's custom message to another squash member.
func setAction(entries []rebaseEntry, index int, action shared.RebaseAction) []rebaseEntry {
	if index < 0 || index >= len(entries) || entries[index].action == action {
		return entries
	}
	e := entries[index]
	next := append([]rebaseEntry(nil), entries...)
	next[index].action, next[index].message = action, nil
	if action == shared.RebaseReword {
		m := fullMessage(e.commit)
		next[index].message = &m
	}
	if e.action == shared.RebaseSquash && e.message != nil {
		old := computeGroups(entries)
		if gi := old.groupOf[index]; gi >= 0 {
			var heirs []int
			for _, i := range old.groups[gi].squashMembers {
				if i != index && next[i].action == shared.RebaseSquash {
					heirs = append(heirs, i)
				}
			}
			free := true
			for _, i := range heirs {
				free = free && next[i].message == nil
			}
			if len(heirs) > 0 && free {
				m := *e.message
				next[heirs[0]].message = &m
			}
		}
	}
	return next
}

// setMessage edits one message.
func setMessage(entries []rebaseEntry, index int, message string) []rebaseEntry {
	next := append([]rebaseEntry(nil), entries...)
	next[index].message = &message
	return next
}

// moveEntry moves the entry at from so that it ends at to (clamped).
func moveEntry[T any](list []T, from, to int) []T {
	n := len(list)
	if from < 0 || from >= n {
		return list
	}
	target := max(0, min(n-1, to))
	if target == from {
		return list
	}
	next := append([]T(nil), list...)
	item := next[from]
	next = append(next[:from], next[from+1:]...)
	next = append(next[:target], append([]T{item}, next[target:]...)...)
	return next
}

// toDisplayIndex converts between display (newest first) and todo order; it is its own inverse.
func toDisplayIndex(count, index int) int { return count - 1 - index }

// dropTargetTodoIndex is the todo index of the row at fromTodo dropped before display row insertBefore
// (count: after the last row).
func dropTargetTodoIndex(count, fromTodo, insertBefore int) int {
	fromDisplay := toDisplayIndex(count, fromTodo)
	final := insertBefore
	if insertBefore > fromDisplay {
		final--
	}
	return toDisplayIndex(count, max(0, min(count-1, final)))
}

// validateRebase reports invalid actions and messages.
func validateRebase(entries []rebaseEntry) []rebaseIssue {
	var issues []rebaseIssue
	if len(entries) == 0 {
		return []rebaseIssue{{message: "There are no commits to rebase."}}
	}
	allDropped := true
	for _, e := range entries {
		allDropped = allDropped && e.action == shared.RebaseDrop
	}
	if allDropped {
		issues = append(issues, rebaseIssue{message: "At least one commit must be kept."})
	}
	groups := computeGroups(entries)
	for i, e := range entries {
		at := i
		if isMeld(e.action) && groups.targetOf[i] == nil {
			issues = append(issues, rebaseIssue{index: &at, message: fmt.Sprintf("Cannot %s the oldest commit: there is no earlier commit to combine it with.", e.action)})
		}
		if e.action == shared.RebaseReword && e.message != nil && strings.TrimSpace(*e.message) == "" {
			issues = append(issues, rebaseIssue{index: &at, message: "The commit message cannot be empty."})
		}
	}
	for _, g := range groups.groups {
		if m := customGroupMessage(entries, g); m != nil && strings.TrimSpace(*m) == "" {
			at := g.squashMembers[0]
			issues = append(issues, rebaseIssue{index: &at, message: "The combined commit message cannot be empty."})
		}
	}
	return issues
}

// buildTodo builds the todo sent to git, oldest first: a reword always carries its message, and each squash group
// carries its combined message (custom, or the default the editor shows) on its first squash item.
func buildTodo(entries []rebaseEntry) []shared.RebaseTodoItem {
	groupMessageAt := map[int]string{}
	for _, g := range computeGroups(entries).groups {
		if len(g.squashMembers) > 0 {
			groupMessageAt[g.squashMembers[0]] = strings.TrimSpace(groupMessage(entries, g))
		}
	}
	todo := make([]shared.RebaseTodoItem, len(entries))
	for i, e := range entries {
		item := shared.RebaseTodoItem{Action: e.action, SHA: e.commit.SHA, Subject: e.commit.Subject}
		switch {
		case e.action == shared.RebaseReword:
			m := fullMessage(e.commit)
			if e.message != nil {
				m = *e.message
			}
			item.Message = strings.TrimSpace(m)
		case e.action == shared.RebaseSquash:
			if m, ok := groupMessageAt[i]; ok {
				item.Message = m
			}
		}
		todo[i] = item
	}
	return todo
}

// summarizeRebase counts actions in stable order: "5 commits: 3 pick, 1 squash, 1 drop".
func summarizeRebase(entries []rebaseEntry) string {
	counts := map[shared.RebaseAction]int{}
	for _, e := range entries {
		counts[e.action]++
	}
	var parts []string
	for _, a := range rebaseActionList {
		if n := counts[a.action]; n > 0 {
			parts = append(parts, strconv.Itoa(n)+" "+string(a.action))
		}
	}
	head := strconv.Itoa(len(entries)) + " commits"
	if len(entries) == 1 {
		head = "1 commit"
	}
	if len(parts) == 0 {
		return head
	}
	return head + ": " + strings.Join(parts, ", ")
}

// resultCount counts the commits the rewritten range will have.
func resultCount(entries []rebaseEntry) int {
	n := 0
	for _, e := range entries {
		if e.action != shared.RebaseDrop && !isMeld(e.action) {
			n++
		}
	}
	return n
}
