package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDraftFlow(t *testing.T) {
	repo := actionRepo(t)
	a := actionApp(t, repo)
	var fire func()
	a.draftAfter = func(delay time.Duration, f func()) func() {
		if delay != 600*time.Millisecond {
			t.Fatal(delay)
		}
		fire = f
		return func() { fire = nil }
	}
	a.newDraft(repo)
	p := strings.TrimPrefix(a.filesOpen.Peek()[repo], "draft:")
	d := a.docs[p]
	if d == nil || d.phase != docReady {
		t.Fatal("draft not ready")
	}
	a.newDraft(repo)
	if len(a.fileDrafts.draftsOf(repo)) != 1 {
		t.Fatal("duplicate draft")
	}
	check := func(path, want string) {
		b, err := os.ReadFile(path)
		if err != nil || string(b) != want {
			t.Fatalf("%s: %q %v", path, b, err)
		}
	}
	d.state.Buffer.Edit(editorEdit(0, "Notes\n"))
	a.keepSoon(d)
	check(p, "")
	fire()
	check(p, "Notes\n")
	if d.title != "Notes" {
		t.Fatal(d.title)
	}
	target := filepath.Join(repo, "notes.txt")
	a.writeDraftAs(repo, p, target, textOf(d))
	check(target, "Notes\n")
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Fatal("draft retained")
	}
	a.newDraft(repo)
	p = strings.TrimPrefix(a.filesOpen.Peek()[repo], "draft:")
	a.docs[p].state.Buffer.Edit(editorEdit(0, "Text"))
	a.discardDraft(repo, p)
	answerAction(t, a, "Discard", "")
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Fatal("discard failed")
	}
}
