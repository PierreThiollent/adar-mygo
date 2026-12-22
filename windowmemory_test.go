package main

import (
	"path/filepath"
	"testing"

	"github.com/PierreThiollent/adar-mygo/internal/shared"
	"github.com/egoist/mygo/ui"
)

func TestWindowMemory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "palette.json")
	a, _ := newTestApp(t, nil)
	a.store = &fileStorage{path: path}
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()
	a.leftHidden.Set(true)
	a.fileView.Set(detailsTree)
	a.toggleSection(sectionTags)
	wide := 260.0
	a.columns.Set(setWidth(a.columns.Peek(), columnRefs, &wide))
	a.changeFolders("/w/api", func(f folderChoices) folderChoices {
		return withExpanded(f, []sidebarNode{{key: "f:local:feature"}}, true)
	})
	tt.Frame()
	tt.Advance(memoryDelay * 2)

	again, _ := newTestApp(t, nil)
	again.store = &fileStorage{path: path}
	again.recallWindow()
	eq(t, "left panel hidden", again.leftHidden.Peek(), true)
	eq(t, "files as a tree", again.fileView.Peek(), detailsTree)
	eq(t, "sections", again.collapsedSections.Peek(), map[sectionID]bool{sectionTags: true})
	eq(t, "columns", again.columns.Peek().Refs, 260)
	eq(t, "folders", again.folders.Peek(), map[string]folderChoices{"/w/api": {{Key: "f:local:feature", Expanded: true}}})
}

func TestDraftsComeBack(t *testing.T) {
	a, tt, repo, _, _ := newNoticeApp(t)
	draft, err := a.b.CreateDraft(repo)
	if err != nil {
		t.Fatal(err)
	}
	file, err := a.b.ReadTextFile(draft.Path, shared.ReadTextFileOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.b.SaveTextFile(draft.Path, shared.TextFileSave{Text: "Check the rounding\nwith Ane", Expected: &file.Version}); err != nil {
		t.Fatal(err)
	}
	a.toggleFiles(repo)
	tt.Frame()
	shot(t, tt, "files-drafts")
	if err := tt.Click("Check the rounding"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	eq(t, "open", a.filesOpen.Peek()[repo], "draft:"+draft.Path)
	eq(t, "menu", menuLabels(a.draftMenu(repo, draft.Path)), []string{"Save to a File…", "Copy Text", "Discard Draft…"})
}

func TestBranchDrawnInItsLane(t *testing.T) {
	a, tt, repo, _, _ := newNoticeApp(t)
	tt.Frame()
	head := a.refs.Peek()[repo].Branches[0]
	line, _ := a.branchColors(head)
	eq(t, "colour", line, laneColor(a.graphFor(repo).model.Rows[0].Color))
}
