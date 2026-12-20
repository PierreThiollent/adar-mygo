package main

// mergeMessageReader supplies the prepared message without touching the index.
type mergeMessageReader interface {
	MergeMessage(repo string) (string, error)
}

// commitDraft keeps the composer's text and amend choice.
type commitDraft struct {
	messageParts
	amend bool
}

// mergeTab adds the draft and latest refresh error to a repository tab.
type mergeTab struct {
	repoTab
	draft   commitDraft
	readErr error
}

// mergeDrafts tracks prefills independently of the mounted composer.
// MyGo tab signals will trigger tabsChanged and apply read results via c.Post.
type mergeDrafts struct {
	reader   mergeMessageReader
	tabs     map[string]*mergeTab
	prefills map[string]messageParts
}

// prefillMergeMessage loads MERGE_MSG once into an empty draft.
func (s *mergeDrafts) prefillMergeMessage(repo string) {
	// not ported

}

// hasMergePrefill reports a pending prefill.
func (s *mergeDrafts) hasMergePrefill(repo string) bool {
	// not ported
	return false
}

// dropMergePrefill forgets a merge and clears untouched text.
func (s *mergeDrafts) dropMergePrefill(repo string) {
	// not ported

}

// tabsChanged observes merge completion and tab closure.
func (s *mergeDrafts) tabsChanged() {
	// not ported

}
