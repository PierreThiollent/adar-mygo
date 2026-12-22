package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
)

// fileStorage keeps the palette's and the console's lists in a JSON file of the user data folder, as Electron kept
// them in localStorage. The zero value keeps them in memory only.
type fileStorage struct {
	path   string
	mu     sync.Mutex
	values map[string]string
}

func (f *fileStorage) load() {
	if f.values != nil {
		return
	}
	f.values = map[string]string{}
	if f.path == "" {
		return
	}
	if data, err := os.ReadFile(f.path); err == nil {
		// A file that does not read is started afresh.
		_ = json.Unmarshal(data, &f.values)
	}
}

func (f *fileStorage) get(key string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.load()
	return f.values[key]
}

func (f *fileStorage) set(key, value string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.load()
	f.values[key] = value
	if f.path == "" {
		return
	}
	data, err := json.Marshal(f.values)
	if err != nil {
		return
	}
	tmp := f.path + ".tmp"
	if os.MkdirAll(filepath.Dir(f.path), 0o700) != nil || os.WriteFile(tmp, data, 0o600) != nil {
		return
	}
	// A failed rename keeps the previous file: the lists are a convenience.
	_ = os.Rename(tmp, f.path)
}
