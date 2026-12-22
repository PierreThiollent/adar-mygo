package main

// What the window looks like, kept from one run to the next beside the settings: the graph's columns, what is
// collapsed in the left panel, the panels hidden and the widths dragged. The settings file keeps what both versions of
// Adar share; this is the native one's own.

import (
	"encoding/json"
	"time"

	"github.com/egoist/mygo/ui"
)

const (
	windowMemoryKey   = "window"
	windowMemoryDelay = 400 * time.Millisecond
	// maxFolderChoices is how many folders opened or closed are kept per repository, the latest.
	maxFolderChoices = 500
)

// folderChoice is a folder of the left panel the user opened or closed.
type folderChoice struct {
	Key      string `json:"key"`
	Expanded bool   `json:"expanded"`
}

// folderChoices are in the order they were made, so that the oldest go first.
type folderChoices []folderChoice

// windowMemory is what is kept.
type windowMemory struct {
	Columns      *columnWidths            `json:"columns,omitempty"`
	Collapsed    map[sectionID]bool       `json:"collapsed,omitempty"`
	Folders      map[string]folderChoices `json:"folders,omitempty"`
	LeftHidden   bool                     `json:"leftHidden,omitempty"`
	RightHidden  bool                     `json:"rightHidden,omitempty"`
	TreeHidden   bool                     `json:"treeHidden,omitempty"`
	TreeWidth    float32                  `json:"treeWidth,omitempty"`
	HistoryWidth float32                  `json:"historyWidth,omitempty"`
	BlameWidth   float64                  `json:"blameWidth,omitempty"`
}

// recallWindow puts the window back as it was.
func (a *app) recallWindow() {
	if a.store == nil {
		return
	}
	var m windowMemory
	if json.Unmarshal([]byte(a.store.get(windowMemoryKey)), &m) != nil {
		return
	}
	if m.Columns != nil {
		a.columns.Set(m.Columns.clamped())
	}
	if m.Collapsed != nil {
		a.collapsedSections.Set(m.Collapsed)
	}
	if m.Folders != nil {
		a.folders.Set(m.Folders)
	}
	a.leftHidden.Set(m.LeftHidden)
	a.rightHidden.Set(m.RightHidden)
	a.treeHidden.Set(m.TreeHidden)
	if m.TreeWidth > 0 {
		a.treeWidth.Set(m.TreeWidth)
	}
	if m.HistoryWidth > 0 {
		a.historyWidth.Set(m.HistoryWidth)
	}
	if m.BlameWidth > 0 {
		a.blameWidth.Set(m.BlameWidth)
	}
}

// windowNow is what to keep of the window, following its changes.
func (a *app) windowNow() windowMemory {
	columns := a.columns.Get()
	folders := map[string]folderChoices{}
	for repo, list := range a.folders.Get() {
		if len(list) > 0 {
			folders[repo] = list[max(0, len(list)-maxFolderChoices):]
		}
	}
	return windowMemory{
		Columns: &columns, Collapsed: a.collapsedSections.Get(), Folders: folders,
		LeftHidden: a.leftHidden.Get(), RightHidden: a.rightHidden.Get(), TreeHidden: a.treeHidden.Get(),
		TreeWidth: a.treeWidth.Get(), HistoryWidth: a.historyWidth.Get(), BlameWidth: a.blameWidth.Get(),
	}
}

// rememberWindow keeps the window's look as it changes, once a drag settles.
func (a *app) rememberWindow(c *ui.Context) {
	var cancel func()
	first := true
	ui.Effect(func() {
		now := a.windowNow()
		if first || a.store == nil {
			first = false
			return
		}
		if cancel != nil {
			cancel()
		}
		cancel = c.After(windowMemoryDelay, func() {
			// Numbers, booleans and names: it always encodes.
			data, _ := json.Marshal(now)
			a.store.set(windowMemoryKey, string(data))
		})
	})
}
