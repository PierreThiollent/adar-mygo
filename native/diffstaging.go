package main

import (
	"fmt"
	"path/filepath"
)

import "github.com/PierreThiollent/adar-mygo/native/internal/shared"

// partialUnit distinguishes a whole hunk, a change block and selected lines.
type partialUnit string

const (
	partialHunk  partialUnit = "hunk"
	partialBlock partialUnit = "block"
	partialLines partialUnit = "lines"
)

// discardQuestion supplies the confirmation dialog's text.
type discardQuestion struct{ title, message, confirmLabel string }

// countSelected counts only change lines in the selection.
func countSelected(diff shared.FileDiff, selection []shared.HunkSelection) int {
	n := 0
	for _, s := range selection {
		if s.HunkIndex < 0 || s.HunkIndex >= len(diff.Hunks) {
			continue
		}
		lines := diff.Hunks[s.HunkIndex].Lines
		if s.LineIndexes == nil {
			for _, l := range lines {
				if shared.IsChange(l) {
					n++
				}
			}
			continue
		}
		for _, i := range s.LineIndexes {
			if i >= 0 && i < len(lines) && shared.IsChange(lines[i]) {
				n++
			}
		}
	}
	return n
}

// discardPrompt describes a proposed discard without applying it.
func discardPrompt(unit partialUnit, n int, path string) discardQuestion {
	msg := "The selected changes to " + path + " are removed from your working directory."
	switch unit {
	case partialHunk:
		return discardQuestion{"Discard this hunk?", msg, "Discard Hunk"}
	case partialBlock:
		title := fmt.Sprintf("Discard these %d changed lines?", n)
		if n == 1 {
			title = "Discard this changed line?"
		}
		return discardQuestion{title, msg, "Discard Changes"}
	}
	word := "lines"
	if n == 1 {
		word = "line"
	}
	return discardQuestion{fmt.Sprintf("Discard %d selected %s?", n, word), msg, "Discard Lines"}
}

// historyLabel labels an undo entry for a partial change.
func historyLabel(mode shared.PatchMode, unit partialUnit, n int, path string) string {
	what := fmt.Sprintf("%d lines", n)
	switch {
	case unit == partialHunk:
		what = "hunk"
	case unit == partialBlock:
		what = "change"
	case n == 1:
		what = "line"
	}
	verb := map[shared.PatchMode]string{"stage": "Stage", "unstage": "Unstage", "discard": "Discard"}[mode]
	return verb + " " + what + " in " + filepath.Base(path)
}
