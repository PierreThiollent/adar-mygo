package main

// The system notifications Adar shows and what a click on one opens. MyGo keeps a notification's ID while it waits in
// the Notification Center, Adar closed included: what to open is written in it.

import (
	"encoding/json"
	"strings"

	"github.com/PierreThiollent/adar-mygo/internal/shared"
	"github.com/egoist/mygo"
)

// noticeTarget is what a click on a notification opens: one of its fields.
type noticeTarget struct {
	Terminal *shared.TerminalNoticeOpen `json:"terminal,omitempty"`
	Agent    *shared.AgentOpen          `json:"agent,omitempty"`
	Repo     string                     `json:"repo,omitempty"`
}

const noticePrefix = "open:"

// id is the target as a notification's ID.
func (t noticeTarget) id() string {
	// Strings and nothing else: it always encodes.
	data, _ := json.Marshal(t)
	return noticePrefix + string(data)
}

// parseNoticeTarget reads a target back from a notification's ID.
func parseNoticeTarget(id string) (t noticeTarget, ok bool) {
	data, ok := strings.CutPrefix(id, noticePrefix)
	if !ok || json.Unmarshal([]byte(data), &t) != nil {
		return noticeTarget{}, false
	}
	return t, t.Terminal != nil || t.Agent != nil || t.Repo != ""
}

// openNotice shows what the notification id was about.
func (a *app) openNotice(id string) {
	if repo, number, ok := parsePullNoticeID(id); ok {
		a.openFromNotice(repo, number)
		return
	}
	switch t, _ := parseNoticeTarget(id); {
	case t.Terminal != nil:
		a.showTerminal(t.Terminal.Owner, t.Terminal.ID)
	case t.Agent != nil:
		a.showAgentWork(*t.Agent)
	case t.Repo != "" && a.repoTab(t.Repo) != nil:
		a.active.Set(t.Repo)
	}
}

func showTerminalNotice(n shared.TerminalNotice) {
	mygo.NewNotification(mygo.NotificationOptions{ID: noticeTarget{Terminal: &n.Open}.id(), Title: n.Title, Subtitle: n.Subtitle, Body: n.Body, Group: "terminals"}).Show()
}

func showAgentNotice(n shared.AgentNotice) {
	mygo.NewNotification(mygo.NotificationOptions{ID: noticeTarget{Agent: &n.Open}.id(), Title: n.Title, Subtitle: n.Subtitle, Body: n.Body, Group: "agents"}).Show()
}

func showCommitsNotice(title, body, repo string) {
	mygo.NewNotification(mygo.NotificationOptions{ID: noticeTarget{Repo: repo}.id(), Title: title, Body: body, Group: "commits:" + repo}).Show()
}
