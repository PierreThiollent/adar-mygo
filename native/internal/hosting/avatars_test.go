package hosting

// Authors' pictures from the hosting services: what each answer gives, and AuthorAvatars against fake GitHub and
// GitLab APIs (only while pull requests are on, cached, pictures only, the sign-in only sent to the service's host).

import (
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

var png = []byte{0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a, 0x00, 0x00, 0x00, 0x0d, 0x49, 0x48, 0x44, 0x52}

func raw(t *testing.T, v any) json.RawMessage { return mustJSON(t, v) }

func TestWhatEachServiceSaysAboutAnAuthorsPicture(t *testing.T) {
	t.Run("GitHub: noreply addresses, and commits linked to an account", func(t *testing.T) {
		if got, ok := GithubNoreplyAvatar("12345+ane@users.noreply.github.com"); !ok || got != "https://avatars.githubusercontent.com/u/12345?s=64&v=4" {
			t.Errorf("noreply %q, %v", got, ok)
		}
		for _, email := range []string{"ane@users.noreply.github.com", "ane@example.com"} {
			if got, ok := GithubNoreplyAvatar(email); ok {
				t.Errorf("GithubNoreplyAvatar(%q) = %q", email, got)
			}
		}

		asks := []shared.AuthorAsk{{Email: "ane@example.com", SHA: sha40("a")}, {Email: "jon@example.com", SHA: sha40("b")}, {Email: "mikel@example.com", SHA: sha40("c")}}
		query := GithubAvatarQuery(append(append([]shared.AuthorAsk{}, asks...), shared.AuthorAsk{Email: "x@example.com", SHA: `") { evil`}))
		if !strings.Contains(query, `c0: object(oid: "`+sha40("a")+`")`) || strings.Contains(query, "evil") {
			t.Errorf("query %q", query)
		}
		data := obj("repository", obj(
			"c0", obj("author", obj("email", "Ane@Example.com", "avatarUrl", "https://avatars.githubusercontent.com/u/1?v=4", "user", obj("login", "ane"))),
			// Not linked to an account: GitHub's made-up picture is not taken.
			"c1", obj("author", obj("email", "jon@example.com", "avatarUrl", "https://avatars.githubusercontent.com/u/e?email=jon", "user", nil)),
			// The person asked about committed it.
			"c2", obj(
				"author", obj("email", "ane@example.com", "avatarUrl", "https://avatars.githubusercontent.com/u/1?v=4", "user", obj("login", "ane")),
				"committer", obj("email", "mikel@example.com", "avatarUrl", "https://avatars.githubusercontent.com/u/3?v=4", "user", obj("login", "mikel")),
			),
		))
		same(t, GithubAvatars(raw(t, data), asks), `{"ane@example.com":"https://avatars.githubusercontent.com/u/1?v=4","mikel@example.com":"https://avatars.githubusercontent.com/u/3?v=4"}`)
	})

	t.Run("GitLab and Bitbucket: only pictures they keep themselves", func(t *testing.T) {
		base := "https://gitlab.example.com/api/v4"
		for _, c := range []struct {
			answer any
			want   string
		}{
			{obj("avatar_url", "https://gitlab.example.com/uploads/-/system/user/avatar/7/a.png"), "https://gitlab.example.com/uploads/-/system/user/avatar/7/a.png"},
			{obj("avatar_url", "/uploads/-/system/user/avatar/7/a.png"), "https://gitlab.example.com/uploads/-/system/user/avatar/7/a.png"},
			{obj("avatar_url", "https://www.gravatar.com/avatar/abc?s=64&d=identicon"), ""},
			{obj("avatar_url", nil), ""},
		} {
			if got, _ := GitlabAvatar(raw(t, c.answer), base); got != c.want {
				t.Errorf("GitlabAvatar(%v) = %q, want %q", c.answer, got, c.want)
			}
		}

		const atlassian = "https://avatar-management--avatars.us-west-2.prod.public.atl-paas.net/1/a/128"
		linked := raw(t, obj("author", obj("raw", "Ane <ane@example.com>", "user", obj("links", obj("avatar", obj("href", atlassian))))))
		if got, _ := CloudCommitAvatar(linked, "ane@example.com"); got != atlassian {
			t.Errorf("linked %q", got)
		}
		if got, ok := CloudCommitAvatar(linked, "jon@example.com"); ok {
			t.Errorf("someone else %q", got)
		}
		if got, ok := CloudCommitAvatar(raw(t, obj("author", obj("raw", "Ane <ane@example.com>"))), "ane@example.com"); ok {
			t.Errorf("not linked %q", got)
		}

		server := "https://bitbucket.example.com/bitbucket"
		commit := raw(t, obj(
			"author", obj("name", "ane", "emailAddress", "ane@example.com", "avatarUrl", "/bitbucket/users/ane/avatar.png?s=64", "slug", "ane"),
			"committer", obj("name", "Jon", "emailAddress", "jon@example.com", "avatarUrl", "https://secure.gravatar.com/avatar/x"),
		))
		if got, _ := ServerCommitAvatar(commit, "ane@example.com", server); got != "https://bitbucket.example.com/bitbucket/users/ane/avatar.png?s=64" {
			t.Errorf("server %q", got)
		}
		if got, ok := ServerCommitAvatar(commit, "jon@example.com", server); ok {
			t.Errorf("gravatar %q", got)
		}
	})
}

func TestAuthorAvatars(t *testing.T) {
	picture := func(contentType string) route {
		return answer(reply{body: png, headers: map[string]string{"Content-Type": contentType}})
	}
	dataURL := func(contentType string) string {
		return "data:" + contentType + ";base64," + base64.StdEncoding.EncodeToString(png)
	}
	noAuth := func(c call) bool { return c.Auth == nil }

	t.Run("GitHub: noreply addresses and linked commits, once, and nothing while pull requests are off", func(t *testing.T) {
		h := setup(t, map[string]route{
			"GET " + GH + "/user": ok(obj("login", "mikel")),
			"POST " + GH + "/graphql": ok(obj("data", obj("repository", obj(
				"c0", obj("author", obj("email", "ane@example.com", "avatarUrl", "https://avatars.githubusercontent.com/u/1?s=64&v=4", "user", obj("login", "ane"))),
				"c1", obj("author", obj("email", "svg@example.com", "avatarUrl", "https://avatars.githubusercontent.com/u/2?s=64&v=4", "user", obj("login", "svg"))),
			)))),
			"GET https://avatars.githubusercontent.com/u/1?s=64&v=4":     picture("image/png"),
			"GET https://avatars.githubusercontent.com/u/2?s=64&v=4":     picture("image/svg+xml"),
			"GET https://avatars.githubusercontent.com/u/12345?s=64&v=4": picture("image/png"),
		})
		repo := githubRepo(t, "git@github.com:acme/widgets.git")
		authors := []shared.AuthorAsk{
			{Email: "12345+jon@users.noreply.github.com", SHA: sha40("a")},
			{Email: "Ane@Example.com", SHA: sha40("b")},
			{Email: "svg@example.com", SHA: sha40("c")},
			{Email: "not an email", SHA: sha40("d")},
			{Email: "x@example.com", SHA: "HEAD"},
		}
		avatars := func(want string) {
			t.Helper()
			got, err := h.s.AuthorAvatars(repo, authors)
			must(t, err)
			if len(got) == 0 {
				got = map[string]string{}
			}
			same(t, got, want)
		}

		avatars(`{}`)
		if calls := h.http.all(); len(calls) != 0 {
			t.Errorf("asked %+v", calls)
		}

		_, err := h.s.ConnectGithub(shared.GithubAuthMethodToken, TOKEN, nil)
		must(t, err)
		h.http.reset()
		both := `{"12345+jon@users.noreply.github.com":"` + dataURL("image/png") + `","ane@example.com":"` + dataURL("image/png") + `"}`
		avatars(both)
		// One question to GitHub, pictures fetched without the token.
		graphql := 0
		for _, c := range h.http.all() {
			if strings.Contains(c.URL, "graphql") {
				graphql++
			}
			if strings.HasPrefix(c.URL, "https://avatars.githubusercontent.com/") && !noAuth(c) {
				t.Errorf("sent the token to %s", c.URL)
			}
		}
		if graphql != 1 {
			t.Errorf("%d questions to GitHub", graphql)
		}

		h.http.reset()
		avatars(both)
		if calls := h.http.all(); len(calls) != 0 {
			t.Errorf("not cached: %+v", calls)
		}

		_, err = h.settings.UpdateSettings(map[string]any{"providerAvatars": false})
		must(t, err)
		avatars(`{}`)
		// (A list of authors that is not one cannot be passed in Go: the TS "Invalid authors" case has no equivalent.)
	})

	t.Run("GitLab: by public email, the picture fetched from GitLab itself with the sign-in", func(t *testing.T) {
		const SERVER = "https://gitlab.example.com"
		GL_TOKEN := "glpat-" + strings.Repeat("g", 26)
		const avatarPath = "/uploads/-/system/user/avatar/7/ane.png"
		h := setup(t, map[string]route{
			"GET " + SERVER + "/api/v4/user":                                   ok(obj("username", "mikel", "name", "Mikel")),
			"POST " + SERVER + "/api/graphql":                                  ok(obj("data", nil)),
			"GET " + SERVER + "/api/v4/avatar?email=ane%40example.com&size=64": ok(obj("avatar_url", SERVER+avatarPath)),
			"GET " + SERVER + "/api/v4/avatar?email=jon%40example.com&size=64": ok(obj("avatar_url", "https://www.gravatar.com/avatar/x?d=identicon")),
			// GitLab may keep the file in a bucket: the redirect is followed without the token.
			"GET " + SERVER + avatarPath:                    answer(reply{status: 302, headers: map[string]string{"Location": "https://storage.example.com/ane.png?sig=1"}}),
			"GET https://storage.example.com/ane.png?sig=1": picture("image/jpeg"),
		})
		repo := githubRepo(t, SERVER+"/web/widgets.git")
		_, err := h.s.ConnectGitlab(shared.GitlabConnect{URL: SERVER, Token: GL_TOKEN})
		must(t, err)
		h.http.reset()

		res, err := h.s.AuthorAvatars(repo, []shared.AuthorAsk{{Email: "ane@example.com", SHA: sha40("a")}, {Email: "jon@example.com", SHA: sha40("b")}})
		must(t, err)
		same(t, res, `{"ane@example.com":"`+dataURL("image/jpeg")+`"}`)
		if c := h.http.find(func(c call) bool { return c.URL == SERVER+avatarPath }); deref(c.Auth) != "Bearer "+GL_TOKEN {
			t.Errorf("GitLab's picture asked with %v", deref(c.Auth))
		}
		if c := h.http.find(func(c call) bool { return strings.HasPrefix(c.URL, "https://storage.example.com/") }); c.URL == "" || !noAuth(c) {
			t.Errorf("the bucket was asked with %v (%q)", deref(c.Auth), c.URL)
		}
		// Gravatar's picture was never fetched.
		if c := h.http.find(func(c call) bool { return strings.Contains(c.URL, "gravatar") }); c.URL != "" {
			t.Errorf("fetched %s", c.URL)
		}
	})
}
