package main

// The merge message (MERGE_MSG) the composer prefills during a merge (src/renderer/src/components/details/
// mergeDraft.ts): once per merge, so that clearing it sticks, and taken away again when the merge ends some other
// way (aborted, committed from a terminal…) instead of leaking into the next commit.

// commitDraft keeps the composer's text and amend choice.
type commitDraft struct {
	messageParts
	amend bool
}
