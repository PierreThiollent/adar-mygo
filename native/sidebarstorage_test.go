package main

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"testing"
)

// sidebarMemory models working storage or, when nil, a denied store.
type sidebarMemory map[string]string

// get simulates a read that may be denied.
func (s sidebarMemory) get(key string) (string, error) {
	if s == nil {
		return "", errors.New("SecurityError")
	}
	return s[key], nil
}

// set simulates quota exhaustion.
func (s sidebarMemory) set(key, value string) error {
	if s == nil {
		return errors.New("QuotaExceededError")
	}
	s[key] = value
	return nil
}

// remove deletes one preference when allowed.
func (s sidebarMemory) remove(key string) error {
	if s == nil {
		return errors.New("SecurityError")
	}
	delete(s, key)
	return nil
}

// TestCollapsedSections covers collapsed sections.
func TestCollapsedSections(t *testing.T) {
	t.Run("round-trips per section", func(t *testing.T) {
		s := sidebarMemory{}
		saveCollapsedSections(map[sectionID]bool{"tags": true, "stashes": true}, s)
		eq(t, "tags", s[sectionStorageKey("tags")], "1")
		_, ok := s[sectionStorageKey("local")]
		eq(t, "local", ok, false)
		eq(t, "collapsed", slices.Sorted(maps.Keys(loadCollapsedSections(s))), []sectionID{"stashes", "tags"})
		saveCollapsedSections(nil, s)
		eq(t, "cleared", len(loadCollapsedSections(s)), 0)
	})
	t.Run("survives broken or missing storage", func(t *testing.T) {
		var broken sidebarMemory
		eq(t, "broken", len(loadCollapsedSections(broken)), 0)
		saveCollapsedSections(map[sectionID]bool{"local": true}, broken)
		eq(t, "missing", len(loadCollapsedSections(nil)), 0)
		saveCollapsedSections(nil, nil)
	})
}

// TestOpenedAndClosedFolders covers opened and closed folders.
func TestOpenedAndClosedFolders(t *testing.T) {
	t.Run("round-trips per repo, and drops the old format", func(t *testing.T) {
		const legacy = "adar.sb.tree./repo/a"
		s := sidebarMemory{legacy: `["f:local:feature"]`}
		choices := folderChoices{{"f:local:feature", true}, {"r:origin", false}}
		saveFolders("/repo/a", choices, s)
		eq(t, "choices", loadFolders("/repo/a", s), choices)
		_, old := s[legacy]
		eq(t, "legacy", old, false)
		eq(t, "other", len(loadFolders("/repo/b", s)), 0)
		saveFolders("/repo/a", nil, s)
		_, ok := s[folderStorageKey("/repo/a")]
		eq(t, "empty", ok, false)
	})
	t.Run("caps the number of remembered folders", func(t *testing.T) {
		s := sidebarMemory{}
		var many folderChoices
		for i := range maxFolderChoices + 50 {
			many = append(many, folderChoice{fmt.Sprintf("f:local:x%d", i), true})
		}
		saveFolders("/r", many, s)
		got := loadFolders("/r", s)
		eq(t, "size", len(got), maxFolderChoices)
		keys := map[string]bool{}
		for _, c := range got {
			keys[c.key] = true
		}
		eq(t, "latest", keys[fmt.Sprintf("f:local:x%d", maxFolderChoices+49)], true)
		eq(t, "oldest", keys["f:local:x0"], false)
	})
	t.Run("ignores corrupt data and broken storage", func(t *testing.T) {
		key := folderStorageKey("/r")
		s := sidebarMemory{key: "{not json"}
		eq(t, "syntax", len(loadFolders("/r", s)), 0)
		s[key] = `[["ok",true],["no","yes"],[3,false],"x",null]`
		eq(t, "valid", loadFolders("/r", s), folderChoices{{"ok", true}})
		s[key] = `{"a":1}`
		eq(t, "object", len(loadFolders("/r", s)), 0)
		var broken sidebarMemory
		eq(t, "broken", len(loadFolders("/r", broken)), 0)
		saveFolders("/r", folderChoices{{"a", true}}, broken)
	})
}
