package main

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
func sectionStorageKey(id sectionID) string {
	// not ported
	return ""
}

// folderStorageKey names a repository's saved folders.
func folderStorageKey(repo string) string {
	// not ported
	return ""
}

// loadCollapsedSections reads global section choices.
func loadCollapsedSections(store sidebarStorage) map[sectionID]bool {
	// not ported
	return nil
}

// saveCollapsedSections writes global section choices.
func saveCollapsedSections(collapsed map[sectionID]bool, store sidebarStorage) {
	// not ported

}

// loadFolders reads valid folder choices in order.
func loadFolders(repo string, store sidebarStorage) folderChoices {
	// not ported
	return nil
}

// saveFolders saves the most recent folder choices.
func saveFolders(repo string, folders folderChoices, store sidebarStorage) {
	// not ported

}
