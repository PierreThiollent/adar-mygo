package hosting

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

func TestCommitAvatarsRespectPreferencesAndCache(t *testing.T) {
	asks := []shared.AuthorAsk{
		{Email: "Ane@Example.com", SHA: sha40("a")},
		{Email: "42+dev@users.noreply.github.com", SHA: sha40("b")},
	}
	gravatar := func(email string) string {
		digest := sha256.Sum256([]byte(email))
		return "https://www.gravatar.com/avatar/" + hex.EncodeToString(digest[:]) + "?s=64&d=404"
	}
	provider := "https://avatars.githubusercontent.com/u/42?s=64&v=4"
	picture := answer(reply{body: png, headers: map[string]string{"Content-Type": "image/png"}})
	h := setup(t, map[string]route{
		"GET " + GH + "/user":                ok(obj("login", "mikel")),
		"GET " + gravatar("ane@example.com"): picture,
		"GET " + gravatar(asks[1].Email):     answer(reply{status: 404}),
		"GET " + provider:                    picture,
	})
	repo := githubRepo(t, "git@github.com:acme/widgets.git")
	_, err := h.s.ConnectGithub(shared.GithubAuthMethodToken, TOKEN, nil)
	must(t, err)
	_, err = h.settings.UpdateSettings(map[string]any{"gravatar": false, "providerAvatars": false})
	must(t, err)
	h.http.reset()
	got, err := h.s.CommitAvatars(repo, asks)
	must(t, err)
	if len(got) != 0 || len(h.http.all()) != 0 {
		t.Fatal("disabled avatar settings must not make requests")
	}
	_, err = h.settings.UpdateSettings(map[string]any{"gravatar": true, "providerAvatars": true})
	must(t, err)
	got, err = h.s.CommitAvatars(repo, asks)
	must(t, err)
	if got["ane@example.com"] == "" || got[asks[1].Email] == "" {
		t.Fatalf("expected Gravatar and provider fallback: %v", got)
	}
	calls := h.http.all()
	if len(calls) != 3 {
		t.Fatalf("expected three requests, got %v", calls)
	}
	for _, c := range calls {
		if c.Auth != nil || strings.Contains(c.URL, "@") {
			t.Fatalf("unexpected credentials or plain email: %v", c)
		}
	}
	h.http.reset()
	got, err = h.s.CommitAvatars(repo, asks)
	must(t, err)
	if len(got) != 2 || len(h.http.all()) != 0 {
		t.Fatalf("missed cached pictures: %v, %v", got, h.http.all())
	}
}

func TestCommitAvatarsUsesGitLabPicturesWithoutExternalFallback(t *testing.T) {
	const server = "https://gitlab.example.com"
	const stored = "/uploads/-/system/user/avatar/7/photo.png"
	h := setup(t, map[string]route{
		"GET " + server + "/api/v4/user": ok(obj("username", "tester")),
		"POST " + server + "/api/graphql": ok(obj("data", obj("project", obj("repository", obj(
			"c0", nil,
			"c1", obj("author", obj("avatarUrl", "https://www.gravatar.com/avatar/placeholder")),
			"c2", obj("author", obj("avatarUrl", stored)),
		))))),
		"GET " + server + "/api/v4/avatar?email=public%40example.com&size=64":  ok(obj("avatar_url", stored)),
		"GET " + server + "/api/v4/avatar?email=private%40example.com&size=64": ok(obj("avatar_url", "https://www.gravatar.com/avatar/placeholder")),
		"GET " + server + stored: answer(reply{body: png, headers: map[string]string{"Content-Type": "image/png"}}),
	})
	repo := githubRepo(t, server+"/example/widget.git")
	_, err := h.s.ConnectGitlab(shared.GitlabConnect{URL: server, Token: "glpat-" + strings.Repeat("x", 26)})
	must(t, err)
	h.http.reset()
	got, err := h.s.CommitAvatars(repo, []shared.AuthorAsk{
		{Email: "public@example.com", SHA: sha40("a")},
		{Email: "private@example.com", SHA: sha40("b")},
		{Email: "linked@example.com", SHA: sha40("c")},
	})
	must(t, err)
	if got["public@example.com"] == "" || got["linked@example.com"] == "" || len(got) != 2 {
		t.Fatalf("unexpected pictures: %v", got)
	}
	for _, c := range h.http.all() {
		if strings.Contains(c.URL, "linked%40") {
			t.Fatalf("looked up a linked profile by email: %v", c)
		}
		if !strings.HasPrefix(c.URL, server+"/") {
			t.Fatalf("contacted an external avatar service: %v", c)
		}
	}
}

func TestCommitAvatarGitHubMissDoesNotHidePublishedCommit(t *testing.T) {
	const email = "ane@example.com"
	const avatar = "https://avatars.githubusercontent.com/u/1?s=64&v=4"
	local, published := sha40("a"), sha40("b")
	picture := obj("author", obj("email", email, "avatarUrl", avatar, "user", obj("login", "ane")))
	h := setup(t, map[string]route{
		"GET " + GH + "/user": ok(obj("login", "mikel")),
		"POST " + GH + "/graphql": func(body any) reply {
			var commit any
			if strings.Contains(asObject(body).str("query"), published) {
				commit = picture
			}
			return ok(obj("data", obj("repository", obj("c0", commit))))(body)
		},
		"GET " + avatar: answer(reply{body: png, headers: map[string]string{"Content-Type": "image/png"}}),
	})
	repo := githubRepo(t, "git@github.com:acme/widgets.git")
	_, err := h.s.ConnectGithub(shared.GithubAuthMethodToken, TOKEN, nil)
	must(t, err)
	_, err = h.settings.UpdateSettings(map[string]any{"gravatar": false, "providerAvatars": true})
	must(t, err)
	get := func(sha string) string {
		t.Helper()
		got, err := h.s.CommitAvatars(repo, []shared.AuthorAsk{{Email: email, SHA: sha}})
		must(t, err)
		return got[email]
	}
	if get(local) != "" {
		t.Fatal("local commit unexpectedly returned a photo")
	}
	h.http.reset()
	if get(local) != "" || len(h.http.all()) != 0 {
		t.Fatal("same unsuccessful commit should be cached")
	}
	if get(published) == "" {
		t.Fatal("local commit miss masked the published commit")
	}
	h.http.reset()
	if get(local) == "" || len(h.http.all()) != 0 {
		t.Fatal("published avatar was not reused for the same author")
	}
}
