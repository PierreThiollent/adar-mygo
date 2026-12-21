package main

import (
	"testing"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

func TestPullNoticeIDs(t *testing.T) {
	for _, c := range []struct {
		id   string
		repo string
		n    int
		ok   bool
	}{
		{"pull:/Users/me/w#a#42:review", "/Users/me/w#a", 42, true},
		{"pull:/r#7:inbox", "/r", 7, true},
		{"other", "", 0, false},
		{"pull:/r#x:review", "", 0, false},
	} {
		repo, n, ok := parsePullNoticeID(c.id)
		if repo != c.repo || n != c.n || ok != c.ok {
			t.Errorf("parsePullNoticeID(%q) = %q, %d, %v", c.id, repo, n, ok)
		}
	}
}

func TestFollowingAndSeen(t *testing.T) {
	a, _ := newTestApp(t, nil)
	data := &shared.RepoPullRequests{Host: "github.com", Owner: "acme", Name: "w", Pulls: []shared.PullRequest{{Number: 3, HeadSha: "0123456789abcdef0123456789abcdef01234567"}}}
	a.pulls.Set(map[string]repoPulls{"/r": {Data: data}})
	pr := data.Pulls[0]
	a.setFollowing("/r", pr, true)
	if got := a.settings.Peek().PullsFollowed; len(got) != 1 || got[0] != "github.com/acme/w#3" {
		t.Errorf("followed %q", got)
	}
	a.setFollowing("/r", pr, false)
	if st := a.settings.Peek(); len(st.PullsFollowed) != 0 || len(st.PullsUnfollowed) != 1 {
		t.Errorf("unfollowed %q %q", st.PullsFollowed, st.PullsUnfollowed)
	}
	a.markSeen("/r", pr)
	if seen := a.settings.Peek().PullsSeen["github.com/acme/w#3"]; seen.Head != pr.HeadSha || seen.At == "" {
		t.Errorf("seen %+v", seen)
	}
}
