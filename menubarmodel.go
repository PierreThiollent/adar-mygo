package main

import (
	"github.com/PierreThiollent/adar-mygo/internal/shared"
)

// menuGroup describes the current project's group.
type menuGroup struct {
	name  string
	color shared.GroupColor
}

// projectBadges holds the branch and working tree counts.
type projectBadges struct{ behind, ahead, changes, conflicts int }

// menuGroupOf looks up a saved repository group for the panel.
func menuGroupOf(settings shared.AppSettings, repo string) *menuGroup {
	if g := settingsGroupOf(settings.TabGroups, repo); g != nil {
		return &menuGroup{name: g.Name, color: g.Color}
	}
	return nil
}

// badgesOf summarises the working tree for the project row.
func badgesOf(status shared.WorkingStatus) projectBadges {
	return projectBadges{
		behind:    status.Behind,
		ahead:     status.Ahead,
		changes:   len(status.Staged) + len(status.Unstaged),
		conflicts: len(status.Conflicted),
	}
}
