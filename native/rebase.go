package main

import "github.com/PierreThiollent/adar-mygo/native/internal/shared"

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

// initialEntries starts with all commits picked.
func initialEntries(commits []shared.Commit) []rebaseEntry {
	// not ported
	return nil
}

// actionForKey maps a keyboard shortcut to its action.
func actionForKey(key string) shared.RebaseAction {
	// not ported
	return ""
}

// fullMessage joins subject and body.
func fullMessage(c shared.Commit) string {
	// not ported
	return ""
}

// isModified checks for edits and reordering.
func isModified(entries []rebaseEntry, original []shared.Commit) bool {
	// not ported
	return false
}

// setAction changes an action while preserving group messages.
func setAction(entries []rebaseEntry, index int, action shared.RebaseAction) []rebaseEntry {
	// not ported
	return nil
}

// setMessage edits one message.
func setMessage(entries []rebaseEntry, index int, message string) []rebaseEntry {
	// not ported
	return nil
}

// moveEntry moves an entry within the list.
func moveEntry[T any](list []T, from, to int) []T {
	// not ported
	return nil
}

// toDisplayIndex converts between display and todo order.
func toDisplayIndex(count, index int) int {
	// not ported
	return 0
}

// dropTargetTodoIndex translates a drop into a todo destination.
func dropTargetTodoIndex(count, fromTodo, insertBefore int) int {
	// not ported
	return 0
}

// computeGroups finds the target of squash and fixup actions.
func computeGroups(entries []rebaseEntry) rebaseGroups {
	// not ported
	return rebaseGroups{}
}

// defaultGroupMessage combines the messages retained by a group.
func defaultGroupMessage(entries []rebaseEntry, g squashGroup) string {
	// not ported
	return ""
}

// customGroupMessage looks up the latest explicit message.
func customGroupMessage(entries []rebaseEntry, g squashGroup) *string {
	// not ported
	return nil
}

// groupMessage returns the effective combined message.
func groupMessage(entries []rebaseEntry, g squashGroup) string {
	// not ported
	return ""
}

// setGroupMessage stores or clears a combined message.
func setGroupMessage(entries []rebaseEntry, g squashGroup, message *string) []rebaseEntry {
	// not ported
	return nil
}

// validateRebase reports invalid actions and messages.
func validateRebase(entries []rebaseEntry) []rebaseIssue {
	// not ported
	return nil
}

// buildTodo builds the ordered operations sent to Git.
func buildTodo(entries []rebaseEntry) []shared.RebaseTodoItem {
	// not ported
	return nil
}

// summarizeRebase counts actions in stable order.
func summarizeRebase(entries []rebaseEntry) string {
	// not ported
	return ""
}

// resultCount counts retained commits.
func resultCount(entries []rebaseEntry) int {
	// not ported
	return 0
}
