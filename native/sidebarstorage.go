package main

// What a viewer chose in the left panel (src/renderer/src/components/sidebar/storage.ts): the sections collapsed, and
// each repository's folders opened or closed. The store may fail (missing or full): every access is guarded and
// falls back to the defaults.

import "encoding/json"

// sectionOrder are the left panel's sections, in order.
var sectionOrder = []sectionID{sectionLocal, sectionWorktrees, sectionRemote, sectionPulls, sectionTags, sectionStashes, sectionSubmodules}

const maxFolderChoices = 500

// sidebarStorage is the fallible key-value store used by the sidebar.
type sidebarStorage interface {
	get(key string) (string, error)
	set(key, value string) error
	remove(key string) error
}

// folderChoice records an explicit expansion choice.
type folderChoice struct {
	key      string
	expanded bool
}

// folderChoices preserves insertion order so the oldest choices can expire.
type folderChoices []folderChoice

// sectionStorageKey names a section's collapse preference.
func sectionStorageKey(id sectionID) string { return "adar.sb.section." + string(id) + ".collapsed" }

// folderStorageKey names a repository's saved folders.
func folderStorageKey(repo string) string { return "adar.sb.folders." + repo }

// legacyTreeStorageKey is where the folders were before 0.14.3 (those whose state differed from their default).
func legacyTreeStorageKey(repo string) string { return "adar.sb.tree." + repo }

// loadCollapsedSections reads global section choices.
func loadCollapsedSections(store sidebarStorage) map[sectionID]bool {
	out := map[sectionID]bool{}
	if store == nil {
		return out
	}
	for _, id := range sectionOrder {
		if v, err := store.get(sectionStorageKey(id)); err == nil && v == "1" {
			out[id] = true
		}
	}
	return out
}

// saveCollapsedSections writes global section choices.
func saveCollapsedSections(collapsed map[sectionID]bool, store sidebarStorage) {
	if store == nil {
		return
	}
	for _, id := range sectionOrder {
		if collapsed[id] {
			_ = store.set(sectionStorageKey(id), "1")
		} else {
			_ = store.remove(sectionStorageKey(id))
		}
	}
}

// loadFolders reads valid folder choices in order.
func loadFolders(repo string, store sidebarStorage) folderChoices {
	if store == nil {
		return nil
	}
	raw, err := store.get(folderStorageKey(repo))
	if err != nil || raw == "" {
		return nil
	}
	var entries []json.RawMessage
	if json.Unmarshal([]byte(raw), &entries) != nil {
		return nil
	}
	var out folderChoices
	for _, e := range entries {
		var pair []json.RawMessage
		if json.Unmarshal(e, &pair) != nil || len(pair) < 2 {
			continue
		}
		var c folderChoice
		if json.Unmarshal(pair[0], &c.key) != nil || json.Unmarshal(pair[1], &c.expanded) != nil || string(pair[0])[0] != '"' {
			continue
		}
		out = append(out, c)
	}
	return out
}

// saveFolders saves the most recent folder choices.
func saveFolders(repo string, folders folderChoices, store sidebarStorage) {
	if store == nil {
		return
	}
	_ = store.remove(legacyTreeStorageKey(repo))
	if len(folders) == 0 {
		_ = store.remove(folderStorageKey(repo))
		return
	}
	folders = folders[max(0, len(folders)-maxFolderChoices):]
	list := make([][2]any, len(folders))
	for i, c := range folders {
		list[i] = [2]any{c.key, c.expanded}
	}
	if b, err := json.Marshal(list); err == nil {
		_ = store.set(folderStorageKey(repo), string(b))
	}
}
