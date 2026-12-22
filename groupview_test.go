package main

import (
	"testing"

	"github.com/PierreThiollent/adar-mygo/internal/shared"
)

func TestCommonFolder(t *testing.T) {
	for _, c := range []struct {
		paths []string
		want  string
	}{
		{[]string{"/w/shop/api", "/w/shop/app"}, "/w/shop"},
		{[]string{"/w/shop/api"}, "/w/shop"},
		{[]string{"/w/shop/api", "/w/shopping/app"}, "/w"},
		{[]string{"/w/shop/api", "/x/app"}, "/"},
		{[]string{`C:\w\shop\api`, `C:\w\shop\app`}, `C:\w\shop`},
		{[]string{`\\server\code\api`, `\\server\code\app`}, `\\server\code`},
		{nil, ""},
	} {
		eq(t, "folder", commonFolder(c.paths), c.want)
	}
}

func TestGroupView(t *testing.T) {
	a, tt, repo, _, _ := newNoticeApp(t)
	a.groupTabs("Shop", []string{repo})
	id := a.settings.Peek().TabGroups[0].ID
	owner := shared.GroupOwner(id)
	a.openGroupTerminal(id)
	frames(tt, 3)
	shot(t, tt, "group-view")
	for _, text := range []string{"GROUP", "Shop", "REPOSITORIES", "main", "no changes", "Start a terminal"} {
		if !tt.HasText(text) {
			t.Errorf("no %q in %q", text, tt.Texts())
		}
	}
	eq(t, "folder", a.terminalFolder(owner), parentFolder(repo))
	if c, _ := a.commandByID("commit"); c.when() {
		t.Error("offers a repository's commands in a group's view")
	}

	t.Run("a click on a repository goes to its tab", func(t *testing.T) {
		if err := tt.Click(folderName(repo)); err != nil {
			t.Fatal(err)
		}
		frames(tt, 2)
		eq(t, "active", a.active.Peek(), repo)
	})

	t.Run("the group's terminals end with it, once confirmed", func(t *testing.T) {
		a.openGroupTerminal(id)
		a.terms.infos["t1"] = shared.TerminalInfo{ID: "t1", Owner: owner, Name: "Claude Code", Busy: true}
		a.terms.workspaces[owner] = terminalWorkspace{tabs: []terminalTab{{id: "tab", tree: pane("t1"), focused: "t1"}}, active: "tab"}
		a.forgetGroup(id)
		q := a.question.Peek()
		if q == nil {
			t.Fatal("ends a running program without asking")
		}
		q.onConfirm("")
		eq(t, "groups", len(a.settings.Peek().TabGroups), 0)
		eq(t, "terminals", len(a.terms.workspaces[owner].tabs), 0)
		eq(t, "active", a.active.Peek(), repo)
	})
}
