package hosting

// Pull requests: sign-in, reading, creating and merging against fake GitHub, Bitbucket, GitLab and Azure DevOps APIs,
// and the local branch for a pull request against real repositories (the service's address is rewritten to a bare
// repository on disk with url.<path>.insteadOf).

import (
	"encoding/base64"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
	"github.com/PierreThiollent/adar-mygo/native/internal/system"
)

var (
	TOKEN    = "ghp_" + strings.Repeat("a", 36)
	GH_TOKEN = "gho_" + strings.Repeat("b", 36)
)

const GH = "https://api.github.com"

var userRoute = map[string]route{"GET " + GH + "/user": ok(obj("login", "mikel"))}

// with is routes plus more.
func with(routes map[string]route, more map[string]route) map[string]route {
	all := map[string]route{}
	for k, v := range routes {
		all[k] = v
	}
	for k, v := range more {
		all[k] = v
	}
	return all
}

// ghSignedIn is gh signed in to github.com with token.
func ghSignedIn(token string) func(*Deps) {
	return func(d *Deps) {
		d.GH = fakeGh{
			token: func(string) (string, bool) { return token, token != "" },
			login: func(string) (string, bool) { return "mikel", token != "" },
		}
	}
}

func TestGithubSignInHelpers(t *testing.T) {
	t.Run("reads the token glab keeps in the keychain from its status, never a masked one", func(t *testing.T) {
		token := "glpat-" + strings.Repeat("k", 26)
		status := func(line string) string {
			return "gitlab.example.com\n  ✓ Logged in to gitlab.example.com as mikel (keyring)\n  " + line + "\n"
		}
		for _, c := range []struct {
			stderr string
			want   string
		}{
			{status("✓ Token: " + token), token},
			{status("✓ Token found: " + token), token},
			{status("✓ Token: **************************"), ""},
			{"x No token provided in configuration file.", ""},
		} {
			if got, _ := GlabStatusToken("", c.stderr); got != c.want {
				t.Errorf("GlabStatusToken(%q) = %q, want %q", c.stderr, got, c.want)
			}
		}
	})

	t.Run("reads gh’s github.com user from hosts.yml", func(t *testing.T) {
		yaml := "gitlab.com:\n    user: other\ngithub.com:\n    users:\n        mikel:\n    git_protocol: ssh\n    user: mikel\n"
		if got, ok := GhUserFromHosts(yaml, ""); !ok || got != "mikel" {
			t.Errorf("github.com user %q, %v", got, ok)
		}
		if got, ok := GhUserFromHosts("gitlab.com:\n    user: other\n", ""); ok {
			t.Errorf("user %q", got)
		}
		if got, _ := GhUserFromHosts("\"github.example.com\":\n    user: ane\ngithub.com:\n    user: mikel\n", "github.example.com"); got != "ane" {
			t.Errorf("server user %q", got)
		}
		if got, ok := GhUserFromHosts("", ""); ok {
			t.Errorf("user %q", got)
		}
		if got := GhConfigDir(map[string]string{"GH_CONFIG_DIR": "/x"}, "darwin", "/home/me"); got != "/x" {
			t.Errorf("GhConfigDir = %q", got)
		}
		if got, want := GhConfigDir(map[string]string{}, "linux", "/home/me"), filepath.Join("/home/me", ".config", "gh"); got != want {
			t.Errorf("GhConfigDir = %q, want %q", got, want)
		}
		if !IsPlausibleToken(TOKEN) || IsPlausibleToken("ghp_short") || IsPlausibleToken(TOKEN+" x") {
			t.Error("IsPlausibleToken")
		}
	})

	t.Run("keeps the token in the keychain, and refuses to store it without protected storage", func(t *testing.T) {
		dir := tmpDir(t)
		kc := &fakeKeychain{}
		store := NewTokenStore(kc, "github-token")
		must(t, store.Write(TOKEN))
		noFileHolds(t, dir, TOKEN)
		if got, ok := store.Read(); !ok || got != TOKEN {
			t.Errorf("read %q, %v", got, ok)
		}
		must(t, store.Clear())
		if got, ok := store.Read(); ok {
			t.Errorf("read after clear %q", got)
		}
		none := NewTokenStore(&fakeKeychain{broken: true}, "github-token")
		fails(t, none.Write(TOKEN), "protected storage")
		if NewTokenStore(nil, "github-token").Available() {
			t.Error("a store without a keychain is available")
		}
	})

	t.Run("picks the remote pull requests live on", func(t *testing.T) {
		pick := func(lines, preferred string) any {
			r, ok := shared.PickHostingRemote(ParseRemoteURLs(lines), shared.KnownServers{}, preferred)
			if !ok {
				return nil
			}
			return r
		}
		lines := "remote.fork.url git@github.com:me/widgets.git\nremote.origin.url https://github.com/acme/widgets.git\nremote.lab.url git@gitlab.com:x/y.git"
		like(t, pick(lines, ""), `{"remote":"origin","provider":"github","owner":"acme","name":"widgets"}`)
		like(t, pick(lines, "fork"), `{"remote":"fork","owner":"me","name":"widgets"}`)
		like(t, pick("remote.up.stream.url git@github.com-work:acme/widgets", ""), `{"remote":"up.stream","owner":"acme","name":"widgets"}`)
		like(t, pick("remote.origin.url git@gitlab.com:x/y.git", ""), `{"remote":"origin","provider":"gitlab","owner":"x","name":"y","server":"https://gitlab.com"}`)
		if got := pick("remote.origin.url git@codeberg.org:x/y.git", ""); got != nil {
			t.Errorf("codeberg: %+v", got)
		}
		if got := pick("remote.-x.url git@github.com:a/b.git", ""); got != nil {
			t.Errorf("-x: %+v", got)
		}
	})
}

func TestGithubPullRequests(t *testing.T) {
	t.Run("stays off, and silent, until turned on", func(t *testing.T) {
		h := setup(t, nil)
		repo := githubRepo(t, "git@github.com:acme/widgets.git")
		if res, err := h.s.PullRequests(repo); res != nil || err != nil {
			t.Errorf("pulls %+v, %v", res, err)
		}
		conn, _ := h.s.GithubConnection(shared.GithubConnectionOptions{})
		like(t, conn, `{"method":null,"login":null,"ghLogin":null,"canStoreToken":true}`)
		conn, _ = h.s.GithubConnection(shared.GithubConnectionOptions{DetectGh: true})
		like(t, conn, `{"method":null,"ghLogin":null}`)
		_, err := h.s.CreatePullRequest(repo, shared.CreatePullOptions{Head: "x", Base: "main", Title: "T"})
		fails(t, err, "off")
		if calls := h.http.all(); len(calls) != 0 {
			t.Errorf("asked %+v", calls)
		}
	})

	t.Run("signs in with a token (checked, then kept in the keychain) or with gh, and signs out", func(t *testing.T) {
		h := setup(t, userRoute, ghSignedIn(GH_TOKEN))
		_, err := h.s.ConnectGithub(shared.GithubAuthMethodToken, "nope", nil)
		failsWith(t, err, shared.CodeInvalidArgument)
		// gh is only asked when the sign-in dialog wants to know, or when it is the sign-in.
		conn, _ := h.s.GithubConnection(shared.GithubConnectionOptions{})
		like(t, conn, `{"ghLogin":null}`)
		conn, _ = h.s.GithubConnection(shared.GithubConnectionOptions{DetectGh: true})
		like(t, conn, `{"ghLogin":"mikel"}`)
		conn, err = h.s.ConnectGithub(shared.GithubAuthMethodToken, TOKEN, nil)
		must(t, err)
		like(t, conn, `{"method":"token","login":"mikel","error":null,"ghLogin":null}`)
		like(t, h.http.last(), `{"method":"GET","url":"https://api.github.com/user","auth":"Bearer `+TOKEN+`"}`)
		like(t, h.appSettings(t), `{"githubAuth":"token"}`)
		noFileHolds(t, h.userData, TOKEN)
		if !h.keychain.holds(TOKEN) {
			t.Error("the token was not kept")
		}

		conn, err = h.s.ConnectGithub(shared.GithubAuthMethodGH, "", nil)
		must(t, err)
		like(t, conn, `{"method":"gh","login":"mikel"}`)
		like(t, h.http.last(), `{"auth":"Bearer `+GH_TOKEN+`"}`)
		// Switching to gh forgets the stored token.
		if h.keychain.holds(TOKEN) {
			t.Error("the token is still kept")
		}

		conn, _ = h.s.DisconnectGithub("")
		like(t, conn, `{"method":null,"login":null}`)
		like(t, h.appSettings(t), `{"githubAuth":""}`)
	})

	t.Run("reports a revoked sign-in instead of failing silently", func(t *testing.T) {
		revoked := false
		answerOr := func(json any) route {
			return func(any) reply {
				if revoked {
					return reply{status: 401, json: obj("message", "Bad credentials")}
				}
				return reply{json: json}
			}
		}
		h := setup(t, map[string]route{"GET " + GH + "/user": answerOr(obj("login", "mikel")), "POST " + GH + "/graphql": answerOr(obj("data", nil))})
		repo := githubRepo(t, "git@github.com:acme/widgets.git")
		_, err := h.s.ConnectGithub(shared.GithubAuthMethodToken, TOKEN, nil)
		must(t, err)
		revoked = true
		_, err = h.s.PullRequests(repo)
		failsWith(t, err, shared.CodeAuthFailed)
		conn, _ := h.s.GithubConnection(shared.GithubConnectionOptions{})
		like(t, conn, `{"method":"token","login":null}`)
		if conn.Error == nil || !strings.Contains(*conn.Error, "did not accept") {
			t.Errorf("error %v", deref(conn.Error))
		}
	})

	t.Run("reads the pull requests of the GitHub remote", func(t *testing.T) {
		node := obj(
			"number", 42, "title", "Workspaces", "url", "https://github.com/acme/widgets/pull/42", "state", "OPEN", "isDraft", false,
			"headRefName", "feat/workspaces", "headRefOid", sha40("a"), "isCrossRepository", false, "baseRefName", "main",
			"author", obj("login", "mikel"), "reviewDecision", "APPROVED", "mergeable", "MERGEABLE",
			"commits", obj("totalCount", 3, "nodes", []any{obj("commit", obj("statusCheckRollup", obj("state", "SUCCESS", "contexts", obj("nodes", []any{}))))}),
		)
		h := setup(t, with(userRoute, map[string]route{
			"POST " + GH + "/graphql": ok(obj("data", obj(
				"viewer", obj("login", "mikel"),
				"repository", obj(
					"url", "https://github.com/acme/widgets", "viewerPermission", "WRITE",
					"squashMergeAllowed", true, "mergeCommitAllowed", false, "rebaseMergeAllowed", true,
					"defaultBranchRef", obj("name", "main"),
					"open", obj("nodes", []any{node}), "done", obj("nodes", []any{}),
				),
			))),
		}))
		repo := githubRepo(t, "git@github.com:acme/widgets.git")
		_, err := h.s.ConnectGithub(shared.GithubAuthMethodToken, TOKEN, nil)
		must(t, err)
		res, err := h.s.PullRequests(repo)
		must(t, err)
		like(t, h.http.last(), `{"body":{"variables":{"owner":"acme","name":"widgets"}}}`)
		like(t, res, `{"owner":"acme","name":"widgets","remote":"origin","canMerge":true,"mergeMethods":["squash","rebase"]}`)
		like(t, res, `{"pulls":[{"number":42,"state":"open","checks":"passed","review":"approved","mergeable":"clean","commitCount":3,"viewerIsAuthor":true}]}`)
		// Not a GitHub repository: nothing to ask.
		if res, err := h.s.PullRequests(initRepo(t)); res != nil || err != nil {
			t.Errorf("plain repository: %+v, %v", res, err)
		}
	})

	t.Run("creates and merges pull requests with validated input", func(t *testing.T) {
		created := obj(
			"number", 43, "html_url", "https://github.com/acme/widgets/pull/43", "state", "open", "draft", true, "title", "Dashboard",
			"user", obj("login", "mikel"),
			"head", obj("ref", "feat/dash", "sha", sha40("c"), "repo", obj("full_name", "acme/widgets")),
			"base", obj("ref", "main", "repo", obj("full_name", "acme/widgets")),
		)
		h := setup(t, with(userRoute, map[string]route{
			"POST " + GH + "/repos/acme/widgets/pulls":                        answer(reply{status: 201, json: created}),
			"GET " + GH + "/repos/acme/widgets/pulls/43/commits?per_page=100": ok([]any{obj("sha", sha40("c"), "commit", obj("message", "Dashboard\n\nMore", "author", obj("name", "Ana")))}),
			"PUT " + GH + "/repos/acme/widgets/pulls/43/merge": func(body any) reply {
				if b, _ := body.(map[string]any); b["sha"] == sha40("c") {
					return reply{json: obj("merged", true)}
				}
				return reply{status: 409, json: obj("message", "Head branch was modified. Review and try the merge again.")}
			},
		}))
		repo := githubRepo(t, "https://github.com/acme/widgets")
		_, err := h.s.ConnectGithub(shared.GithubAuthMethodToken, TOKEN, nil)
		must(t, err)
		base := shared.CreatePullOptions{Head: "feat/dash", Base: "main", Title: "  Dashboard ", Body: "Body", Draft: true}
		changed := func(f func(*shared.CreatePullOptions)) shared.CreatePullOptions {
			o := base
			f(&o)
			return o
		}
		_, err = h.s.CreatePullRequest(repo, changed(func(o *shared.CreatePullOptions) { o.Title = " " }))
		fails(t, err, "title")
		_, err = h.s.CreatePullRequest(repo, changed(func(o *shared.CreatePullOptions) { o.Head = "--upload-pack=x" }))
		fails(t, err, "branch")
		_, err = h.s.CreatePullRequest(repo, changed(func(o *shared.CreatePullOptions) { o.Head = "main" }))
		fails(t, err, "different")
		pr, err := h.s.CreatePullRequest(repo, base)
		must(t, err)
		like(t, h.http.last(), `{"method":"POST","body":{"title":"Dashboard","head":"feat/dash","base":"main","body":"Body","draft":true}}`)
		like(t, pr, `{"number":43,"state":"draft","headRef":"feat/dash","headFork":null}`)

		commits, err := h.s.PullRequestCommits(repo, 43)
		must(t, err)
		same(t, commits, `[{"sha":"`+sha40("c")+`","subject":"Dashboard","author":"Ana"}]`)
		must(t, h.s.MergePullRequest(repo, 43, shared.MergePullOptions{Method: shared.MergeMethodSquash, HeadSHA: sha40("c")}))
		like(t, h.http.last(), `{"method":"PUT","body":{"merge_method":"squash","sha":"`+sha40("c")+`"}}`)
		fails(t, h.s.MergePullRequest(repo, 43, shared.MergePullOptions{Method: shared.MergeMethodSquash, HeadSHA: sha40("d")}), "changed on GitHub")
		fails(t, h.s.MergePullRequest(repo, 43, shared.MergePullOptions{Method: "octopus", HeadSHA: sha40("c")}), "method")
	})

	t.Run("makes the local branch of a pull request, from the same repository or from a fork", func(t *testing.T) {
		// "GitHub": a bare repository with feat/x and a fork's pull request at refs/pull/7/head.
		work := initRepo(t)
		base := commitFile(t, work, "a.txt", "a\n", "first")
		git(t, work, "checkout", "-q", "-b", "feat/x")
		featSha := commitFile(t, work, "b.txt", "b\n", "feature")
		git(t, work, "checkout", "-q", "-b", "fork-work", base)
		forkSha := commitFile(t, work, "c.txt", "c\n", "from a fork")
		bare := filepath.Join(tmpDir(t), "widgets.git")
		git(t, work, "init", "-q", "--bare", bare)
		git(t, work, "push", "-q", bare, "main", "feat/x")
		git(t, work, "push", "-q", bare, forkSha+":refs/pull/7/head")

		pull := func(number int, ref, sha, fork string) route {
			return ok(obj(
				"number", number, "html_url", "https://github.com/acme/widgets/pull/"+itoa(number), "state", "open", "user", obj("login", "ane"),
				"head", obj("ref", ref, "sha", sha, "repo", obj("full_name", fork)),
				"base", obj("ref", "main", "repo", obj("full_name", "acme/widgets")),
			))
		}
		h := setup(t, with(userRoute, map[string]route{
			"GET " + GH + "/repos/acme/widgets/pulls/5": pull(5, "feat/x", featSha, "acme/widgets"),
			"GET " + GH + "/repos/acme/widgets/pulls/7": pull(7, "fix", forkSha, "ane/widgets"),
		}))
		repo := tmpDir(t)
		git(t, repo, "clone", "-q", bare, ".")
		git(t, repo, "remote", "set-url", "origin", "https://github.com/acme/widgets.git")
		git(t, repo, "config", "url."+bare+".insteadOf", "https://github.com/acme/widgets.git")
		_, err := h.s.ConnectGithub(shared.GithubAuthMethodToken, TOKEN, nil)
		must(t, err)

		branch := func(n int, want string) {
			t.Helper()
			if got, err := h.s.PullRequestBranch(repo, n); err != nil || got != want {
				t.Fatalf("PullRequestBranch(%d) = %q, %v; want %q", n, got, err, want)
			}
		}
		branch(5, "feat/x")
		if got := head(t, repo, "feat/x"); got != featSha {
			t.Errorf("feat/x at %s", got)
		}
		if got := strings.TrimSpace(git(t, repo, "rev-parse", "--abbrev-ref", "feat/x@{upstream}")); got != "origin/feat/x" {
			t.Errorf("upstream %q", got)
		}
		// Again: the branch is there already.
		branch(5, "feat/x")

		branch(7, "pr/7")
		if got := head(t, repo, "pr/7"); got != forkSha {
			t.Errorf("pr/7 at %s", got)
		}
		// Checked out and behind the pull request: fast-forwarded.
		git(t, repo, "checkout", "-q", "pr/7")
		git(t, repo, "reset", "-q", "--hard", base)
		branch(7, "pr/7")
		if got := head(t, repo, "HEAD"); got != forkSha {
			t.Errorf("HEAD at %s", got)
		}
		// Local commits that are not in the pull request are never overwritten.
		git(t, repo, "checkout", "-q", "main")
		git(t, repo, "branch", "-f", "pr/7", base)
		branch(7, "pr/7") // fast-forward from base is fine
		git(t, repo, "checkout", "-q", "pr/7")
		git(t, repo, "commit", "-q", "--allow-empty", "-m", "mine")
		git(t, repo, "checkout", "-q", "main")
		_, err = h.s.PullRequestBranch(repo, 7)
		var adarErr *shared.AdarError
		if !errors.As(err, &adarErr) {
			t.Errorf("overwrote local commits: %v", err)
		}
	})
}

func itoa(n int) string { return strconv.Itoa(n) }

// ── Bitbucket ──────────────────────────────────────────────────────────────

const (
	API      = "https://api.bitbucket.org/2.0"
	REPO_API = API + "/repositories/acme/widgets"
)

var BB_TOKEN = "ATATT" + strings.Repeat("x", 60)

// withGlab is the GitLab CLI answering token.
func withGlab(token func(host string) (string, bool)) func(*Deps) {
	return func(d *Deps) { d.Glab = fakeGlab{token: token} }
}

func TestBitbucketServerAddresses(t *testing.T) {
	t.Run("keeps https addresses without credentials, and well-formed servers only", func(t *testing.T) {
		for _, c := range []struct {
			raw      string
			loopback bool
			want     string
		}{
			{"https://Bitbucket.Example.com/context/", false, "https://bitbucket.example.com/context"},
			{"http://bitbucket.example.com", false, ""},
			{"https://user:pw@bitbucket.example.com", false, ""},
			{"https://bitbucket.example.com/?x=1", false, ""},
			{"http://127.0.0.1:7990", false, ""},
			{"http://127.0.0.1:7990", true, "http://127.0.0.1:7990"},
		} {
			if got, _ := system.NormalizeServerURL(c.raw, c.loopback); got != c.want {
				t.Errorf("NormalizeServerURL(%q, %v) = %q, want %q", c.raw, c.loopback, got, c.want)
			}
		}
		same(t, system.SanitizeServers([]any{
			obj("url", "https://a.example.com/", "hosts", []any{"A.example.com", "ssh.example.com:7999", "bad host"}),
			obj("url", "https://a.example.com"),
			obj("url", "ftp://b.example.com", "hosts", []any{}),
			"junk",
		}), `[{"url":"https://a.example.com","hosts":["a.example.com","ssh.example.com:7999"]}]`)
		for _, c := range []struct{ remote, fork, want string }{
			{"git@bitbucket.org:acme/widgets.git", "ane/widgets", "git@bitbucket.org:ane/widgets.git"},
			{"https://bitbucket.org/acme/widgets.git", "ane/widgets", "https://bitbucket.org/ane/widgets.git"},
			{"https://bitbucket.org/acme/widgets.git", "../x", ""},
		} {
			if got, _ := CloudForkURL(c.remote, c.fork); got != c.want {
				t.Errorf("CloudForkURL(%q, %q) = %q, want %q", c.remote, c.fork, got, c.want)
			}
		}
	})
}

func TestBitbucketCloudPullRequests(t *testing.T) {
	prJSON := func(state, hash string) map[string]any {
		return obj(
			"id", 128, "title", "Saved cards", "state", state,
			"author", obj("display_name", "Ane", "uuid", "{ane}"),
			"source", obj("branch", obj("name", "feat/cards"), "commit", obj("hash", hash), "repository", obj("full_name", "acme/widgets")),
			"destination", obj("branch", obj("name", "main", "merge_strategies", []any{"merge_commit", "squash"}, "default_merge_strategy", "merge_commit"), "repository", obj("full_name", "acme/widgets")),
			"links", obj("html", obj("href", "https://bitbucket.org/acme/widgets/pull-requests/128")),
			"updated_on", "2026-10-25T10:00:00Z",
			"task_count", 1,
			"participants", []any{obj("user", obj("display_name", "Jon", "uuid", "{jon}"), "approved", true, "state", "approved")},
			"reviewers", []any{obj("display_name", "Jon", "uuid", "{jon}")},
		)
	}
	listed := prJSON("OPEN", "abcdef123456")
	delete(listed, "participants")
	delete(listed, "reviewers")
	declined := prJSON("DECLINED", "abcdef123456")
	declined["id"] = 120
	createdPR := prJSON("OPEN", "abcdef123456")
	createdPR["id"], createdPR["title"] = 129, "Search"
	merges := 0
	routes := map[string]route{
		"GET " + API + "/user": ok(obj("display_name", "Mikel Garcia", "uuid", "{me}", "account_id", "acc-me")),
		"GET " + REPO_API:      ok(obj("mainbranch", obj("name", "main"))),
		"GET " + REPO_API + "/pullrequests?state=OPEN&pagelen=50":                                                    ok(obj("values", []any{listed})),
		"GET " + REPO_API + "/pullrequests?state=MERGED&state=DECLINED&state=SUPERSEDED&sort=-updated_on&pagelen=30": ok(obj("values", []any{declined})),
		"GET " + API + "/user/permissions/repositories?q=" + url.QueryEscape(`repository.full_name="acme/widgets"`):  ok(obj("values", []any{obj("permission", "write")})),
		"GET " + REPO_API + "/pullrequests/128":                                                                      ok(prJSON("OPEN", "abcdef123456")),
		"GET " + REPO_API + "/pullrequests/128/statuses?pagelen=50":                                                  ok(obj("values", []any{obj("name", "test", "state", "SUCCESSFUL")})),
		"GET " + REPO_API + "/pullrequests/128/commits?pagelen=100":                                                  ok(obj("values", []any{obj("hash", sha40("c"), "message", "Saved cards")})),
		"POST " + REPO_API + "/pullrequests":                                                                         answer(reply{status: 201, json: createdPR}),
		"POST " + REPO_API + "/pullrequests/128/merge": func(any) reply {
			merges++
			return reply{status: 202, json: obj(), headers: map[string]string{"Location": REPO_API + "/pullrequests/128/merge/task-status/t1"}}
		},
		"GET " + REPO_API + "/pullrequests/128/merge/task-status/t1": ok(obj("task_status", "SUCCESS")),
	}

	t.Run("signs in with the email and an API token, then reads, creates and merges", func(t *testing.T) {
		h := setup(t, routes)
		repo := githubRepo(t, "git@bitbucket.org:acme/widgets.git")
		if res, _ := h.s.PullRequests(repo); res != nil {
			t.Errorf("pulls before sign-in: %+v", res)
		}
		if calls := h.http.all(); len(calls) != 0 {
			t.Errorf("asked %+v", calls)
		}
		_, err := h.s.ConnectBitbucket(shared.BitbucketConnect{Kind: shared.BitbucketKindCloud, Email: "nope", Token: BB_TOKEN})
		fails(t, err, "email")
		conn, err := h.s.ConnectBitbucket(shared.BitbucketConnect{Kind: shared.BitbucketKindCloud, Email: "mikel@example.com", Token: BB_TOKEN})
		must(t, err)
		same(t, conn.Cloud, `{"email":"mikel@example.com","login":"Mikel Garcia","error":null}`)
		if got, want := deref(h.http.last().Auth), "Basic "+base64.StdEncoding.EncodeToString([]byte("mikel@example.com:"+BB_TOKEN)); got != want {
			t.Errorf("auth %v", got)
		}
		like(t, h.appSettings(t), `{"bitbucketAuth":"token"}`)
		noFileHolds(t, h.userData, BB_TOKEN)

		res, err := h.s.PullRequests(repo)
		must(t, err)
		like(t, res, `{"provider":"bitbucket-cloud","host":"bitbucket.org","defaultBranch":"main","canMerge":true,"reportsConflicts":false,"mergeMethods":["merge","squash"]}`)
		if res != nil {
			same(t, pick(res.Pulls, func(p shared.PullRequest) []any {
				return []any{p.Number, p.State, p.Checks, p.OpenTasks, strings.Join(p.ApprovedBy, ",")}
			}), `[[128,"open","passed",1,"Jon"],[120,"closed","none",1,"Jon"]]`)
		}
		commits, err := h.s.PullRequestCommits(repo, 128)
		must(t, err)
		same(t, commits, `[{"sha":"`+sha40("c")+`","subject":"Saved cards","author":""}]`)
		if checks, err := h.s.PullRequestMergeChecks(repo, 128); checks != nil || err != nil {
			t.Errorf("merge checks %+v, %v", checks, err)
		}

		created, err := h.s.CreatePullRequest(repo, shared.CreatePullOptions{Head: "feat/search", Base: "main", Title: "Search", Body: "B", Draft: true})
		must(t, err)
		if created.Number != 129 {
			t.Errorf("created %d", created.Number)
		}
		same(t, h.http.find(func(c call) bool { return c.Method == "POST" && c.URL == REPO_API+"/pullrequests" }).Body,
			`{"title":"Search","description":"B","source":{"branch":{"name":"feat/search"}},"destination":{"branch":{"name":"main"}},"draft":true,"close_source_branch":false}`)

		// The full sha of the abbreviated head is accepted; another commit is refused before merging.
		full := "abcdef123456" + strings.Repeat("0", 28)
		fails(t, h.s.MergePullRequest(repo, 128, shared.MergePullOptions{Method: shared.MergeMethodSquash, HeadSHA: sha40("9")}), "changed on Bitbucket")
		fails(t, h.s.MergePullRequest(repo, 128, shared.MergePullOptions{Method: shared.MergeMethodRebase, HeadSHA: full}), "does not allow")
		must(t, h.s.MergePullRequest(repo, 128, shared.MergePullOptions{Method: shared.MergeMethodSquash, HeadSHA: full}))
		if merges != 1 {
			t.Errorf("%d merges", merges)
		}
		same(t, h.http.find(func(c call) bool { return strings.HasSuffix(c.URL, "/pullrequests/128/merge") }).Body, `{"merge_strategy":"squash","close_source_branch":false}`)

		conn, _ = h.s.DisconnectBitbucket(shared.BitbucketTarget{Kind: shared.BitbucketKindCloud})
		if conn.Cloud != nil {
			t.Errorf("still signed in: %+v", conn.Cloud)
		}
		if res, _ := h.s.PullRequests(repo); res != nil {
			t.Errorf("pulls after sign-out: %+v", res)
		}
	})
}

// serverClone is a clone of a bare repository standing for a server at remote, whose commit base is on main and
// forkSha at ref.
func serverClone(t *testing.T, remote, ref string) (repo, base, forkSha string) {
	t.Helper()
	work := initRepo(t)
	base = commitFile(t, work, "a.txt", "a\n", "first")
	git(t, work, "checkout", "-q", "-b", "fork")
	forkSha = commitFile(t, work, "f.txt", "f\n", "from a fork")
	bare := filepath.Join(tmpDir(t), "widgets.git")
	git(t, work, "init", "-q", "--bare", bare)
	git(t, work, "push", "-q", bare, base+":refs/heads/main", forkSha+":"+ref)
	repo = tmpDir(t)
	git(t, repo, "clone", "-q", bare, ".")
	git(t, repo, "remote", "set-url", "origin", remote)
	git(t, repo, "config", "url."+bare+".insteadOf", remote)
	return repo, base, forkSha
}

func TestBitbucketDataCenterPullRequests(t *testing.T) {
	const SERVER = "https://bitbucket.example.com"
	const R = SERVER + "/rest/api/1.0/projects/WEB/repos/widgets"
	pr := func(id int, from, project string) map[string]any {
		branch := "fix"
		if id == 57 {
			branch = "fix/rounding"
		}
		return obj(
			"id", id, "version", 4, "title", "PR "+itoa(id), "state", "OPEN",
			"fromRef", obj("displayId", branch, "latestCommit", from, "repository", obj("slug", "widgets", "project", obj("key", project))),
			"toRef", obj("displayId", "main", "latestCommit", sha40("b"), "repository", obj("slug", "widgets", "project", obj("key", "WEB"))),
			"author", obj("user", obj("name", "ane", "displayName", "Ane")),
			"reviewers", []any{obj("user", obj("name", "mikel", "displayName", "Mikel"), "status", "UNAPPROVED")},
			"properties", obj("openTaskCount", 1, "mergeResult", obj("outcome", "CLEAN")),
		)
	}

	t.Run("signs in with an HTTP access token, reads, checks and merges, and checks out a fork’s pull request", func(t *testing.T) {
		// "The server": a bare repository with the pull request refs Bitbucket keeps.
		repo, _, forkSha := serverClone(t, SERVER+"/scm/web/widgets.git", "refs/pull-requests/58/from")
		h := setup(t, map[string]route{
			"GET " + SERVER + "/rest/api/1.0/application-properties":           answer(reply{json: obj("version", "8.19.0"), headers: map[string]string{"X-AUSERNAME": "mikel"}}),
			"GET " + R + "/pull-requests?state=OPEN&limit=50":                  ok(obj("values", []any{pr(57, sha40("a"), "WEB"), pr(58, forkSha, "~ANE")})),
			"GET " + R + "/pull-requests?state=MERGED&order=NEWEST&limit=20":   ok(obj("values", []any{})),
			"GET " + R + "/pull-requests?state=DECLINED&order=NEWEST&limit=10": ok(obj("values", []any{})),
			"GET " + R + "/settings/pull-requests":                             ok(obj("mergeConfig", obj("defaultStrategy", obj("id", "no-ff"), "strategies", []any{obj("id", "no-ff"), obj("id", "squash")}))),
			"GET " + R + "/default-branch":                                     ok(obj("displayId", "main")),
			"GET " + SERVER + "/rest/build-status/1.0/commits/" + sha40("a"):   ok(obj("values", []any{obj("name", "ci", "state", "FAILED")})),
			"GET " + SERVER + "/rest/build-status/1.0/commits/" + forkSha:      ok(obj("values", []any{})),
			"GET " + R + "/pull-requests/57/merge":                             ok(obj("canMerge", false, "conflicted", false, "vetoes", []any{obj("summaryMessage", "Requires 2 approvals")})),
			"GET " + R + "/pull-requests/57":                                   ok(pr(57, sha40("a"), "WEB")),
			"POST " + R + "/pull-requests/57/merge?version=4":                  ok(obj("state", "MERGED")),
			"GET " + R + "/pull-requests/58":                                   ok(pr(58, forkSha, "~ANE")),
		})
		_, err := h.s.ConnectBitbucket(shared.BitbucketConnect{Kind: shared.BitbucketKindServer, URL: "http://bitbucket.example.com", Token: BB_TOKEN})
		fails(t, err, "https")
		conn, err := h.s.ConnectBitbucket(shared.BitbucketConnect{Kind: shared.BitbucketKindServer, URL: SERVER + "/", Token: BB_TOKEN, RemoteHost: "bitbucket.example.com"})
		must(t, err)
		same(t, conn.Servers, `[{"url":"`+SERVER+`","host":"bitbucket.example.com","login":"mikel","error":null}]`)
		like(t, h.http.last(), `{"auth":"Bearer `+BB_TOKEN+`"}`)
		same(t, h.appSettings(t).BitbucketServers, `[{"url":"`+SERVER+`","hosts":["bitbucket.example.com"]}]`)

		res, err := h.s.PullRequests(repo)
		must(t, err)
		like(t, res, `{"provider":"bitbucket-server","host":"bitbucket.example.com","viewer":"mikel","mergeMethods":["merge","squash"],"mergeChecks":true,"reportsConflicts":true}`)
		if res != nil {
			same(t, pick(res.Pulls, func(p shared.PullRequest) []any {
				return []any{p.Number, p.Checks, p.ReviewRequested, deref(p.HeadFork), p.URL}
			}), `[[57,"failed",true,null,"`+SERVER+`/projects/WEB/repos/widgets/pull-requests/57"],[58,"none",true,"~ane/widgets","`+SERVER+`/projects/WEB/repos/widgets/pull-requests/58"]]`)
		}
		checks, err := h.s.PullRequestMergeChecks(repo, 57)
		must(t, err)
		same(t, checks, `{"blocked":true,"reasons":["Requires 2 approvals"],"conflicts":false}`)

		must(t, h.s.MergePullRequest(repo, 57, shared.MergePullOptions{Method: shared.MergeMethodMerge, HeadSHA: sha40("a")}))
		like(t, h.http.last(), `{"method":"POST","url":"`+R+`/pull-requests/57/merge?version=4","body":{"strategyId":"no-ff"}}`)
		fails(t, h.s.MergePullRequest(repo, 57, shared.MergePullOptions{Method: shared.MergeMethodMerge, HeadSHA: sha40("e")}), "changed on Bitbucket")

		if got, err := h.s.PullRequestBranch(repo, 58); err != nil || got != "pr/58" {
			t.Fatalf("branch %q, %v", got, err)
		}
		if got := head(t, repo, "pr/58"); got != forkSha {
			t.Errorf("pr/58 at %s", got)
		}

		conn, _ = h.s.DisconnectBitbucket(shared.BitbucketTarget{Kind: shared.BitbucketKindServer, URL: SERVER})
		same(t, conn.Servers, `[]`)
		if res, _ := h.s.PullRequests(repo); res != nil {
			t.Errorf("pulls after sign-out: %+v", res)
		}
	})
}

// ── GitLab ─────────────────────────────────────────────────────────────────

func TestGitlabMergeRequests(t *testing.T) {
	const SERVER = "https://gitlab.example.com"
	P := SERVER + "/api/v4/projects/web%2Fshop%2Fwidgets"
	GL_TOKEN := "glpat-" + strings.Repeat("g", 26)
	mr := func(iid int, sha string, extra ...any) map[string]any {
		branch, source := "fix", 7
		if iid == 12 {
			branch = "fix/rounding"
		}
		if iid == 13 {
			source = 99
		}
		m := obj(
			"iid", iid, "title", "MR "+itoa(iid), "description", "Body", "state", "opened", "draft", false,
			"author", obj("username", "ane", "name", "Ane"),
			"source_branch", branch, "target_branch", "main", "sha", sha,
			"source_project_id", source, "target_project_id", 7,
			"reviewers", []any{obj("username", "mikel", "name", "Mikel"), obj("username", "jon", "name", "Jon")},
			"detailed_merge_status", "mergeable", "has_conflicts", false, "updated_at", "2026-10-26T10:00:00Z",
		)
		for k, v := range obj(extra...) {
			m[k] = v
		}
		return m
	}

	t.Run("signs in with a personal access token, reads, checks, creates and merges, and checks out a fork’s merge request", func(t *testing.T) {
		// "The instance": a bare repository with the merge request refs GitLab keeps.
		repo, _, forkSha := serverClone(t, SERVER+"/web/shop/widgets.git", "refs/merge-requests/13/head")
		h := setup(t, map[string]route{
			"GET " + SERVER + "/api/v4/user": ok(obj("username", "mikel", "name", "Mikel Garcia")),
			"GET " + P:                       ok(obj("default_branch", "main", "merge_method", "merge", "squash_option", "default_on", "permissions", obj("project_access", obj("access_level", 30), "group_access", nil))),
			"GET " + P + "/merge_requests?state=opened&order_by=updated_at&sort=desc&per_page=50": ok([]any{mr(12, sha40("a")), mr(13, forkSha)}),
			"GET " + P + "/merge_requests?state=merged&order_by=updated_at&sort=desc&per_page=20": ok([]any{mr(10, sha40("c"), "state", "merged", "merged_at", "2026-10-25T10:00:00Z")}),
			"GET " + P + "/merge_requests?state=closed&order_by=updated_at&sort=desc&per_page=10": ok([]any{}),
			"GET " + P + "/merge_requests/12": ok(func() map[string]any {
				m := mr(12, sha40("a"), "detailed_merge_status", "ci_still_running")
				m["head_pipeline"] = obj("id", 500, "project_id", 7, "status", "running")
				m["user"] = obj("can_merge", true)
				return m
			}()),
			"GET " + P + "/merge_requests/12/approvals": ok(obj("approved_by", []any{obj("user", obj("username", "jon", "name", "Jon"))})),
			"GET " + SERVER + "/api/v4/projects/7/pipelines/500/jobs?per_page=100": ok([]any{
				obj("name", "test", "status", "running"),
				obj("name", "lint", "status", "success"),
				obj("name", "flaky", "status", "failed", "allow_failure", true),
			}),
			"GET " + P + "/merge_requests/13":                      ok(mr(13, forkSha)),
			"GET " + P + "/merge_requests/13/approvals":            ok(obj("approved_by", []any{})),
			"GET " + SERVER + "/api/v4/projects/99":                ok(obj("path_with_namespace", "ane/widgets")),
			"GET " + P + "/merge_requests/12/commits?per_page=100": ok([]any{obj("id", sha40("a"), "title", "Round prices", "author_name", "Ane")}),
			"POST " + P + "/merge_requests": func(body any) reply {
				m := mr(14, sha40("d"))
				m["title"], m["draft"] = body.(map[string]any)["title"], true
				return reply{status: 201, json: m}
			},
			"PUT " + P + "/merge_requests/12/merge": ok(obj("state", "merged")),
		})
		if res, _ := h.s.PullRequests(repo); res != nil {
			t.Errorf("pulls before sign-in: %+v", res)
		}
		if calls := h.http.all(); len(calls) != 0 {
			t.Errorf("asked %+v", calls)
		}
		_, err := h.s.ConnectGitlab(shared.GitlabConnect{URL: "http://gitlab.example.com", Token: GL_TOKEN})
		fails(t, err, "https")
		conn, err := h.s.ConnectGitlab(shared.GitlabConnect{URL: SERVER + "/", Token: GL_TOKEN, RemoteHost: "gitlab.example.com"})
		must(t, err)
		same(t, conn.Servers, `[{"url":"`+SERVER+`","host":"gitlab.example.com","method":"token","login":"Mikel Garcia","error":null}]`)
		like(t, h.http.last(), `{"auth":"Bearer `+GL_TOKEN+`"}`)
		same(t, h.appSettings(t).GitlabServers, `[{"url":"`+SERVER+`","hosts":["gitlab.example.com"]}]`)
		noFileHolds(t, h.userData, GL_TOKEN)

		res, err := h.s.PullRequests(repo)
		must(t, err)
		like(t, res, `{"provider":"gitlab","host":"gitlab.example.com","owner":"web/shop","viewer":"mikel","webUrl":"`+SERVER+`/web/shop/widgets","mergeMethods":["squash","merge"],"canMerge":true,"mergeChecks":true,"reportsConflicts":true}`)
		if res != nil {
			same(t, pick(res.Pulls, func(p shared.PullRequest) []any {
				return []any{p.Number, p.State, p.Checks, len(p.CheckRuns), strings.Join(p.ApprovedBy, ","), p.ReviewRequested, deref(p.HeadFork), p.URL}
			}), `[[12,"open","running",3,"Jon",true,null,"`+SERVER+`/web/shop/widgets/-/merge_requests/12"],[13,"open","none",0,"",true,"ane/widgets","`+SERVER+`/web/shop/widgets/-/merge_requests/13"],[10,"merged","none",0,"",false,null,"`+SERVER+`/web/shop/widgets/-/merge_requests/10"]]`)
		}
		checks, err := h.s.PullRequestMergeChecks(repo, 12)
		must(t, err)
		same(t, checks, `{"blocked":true,"reasons":["The pipeline is still running"],"conflicts":false}`)
		commits, err := h.s.PullRequestCommits(repo, 12)
		must(t, err)
		same(t, commits, `[{"sha":"`+sha40("a")+`","subject":"Round prices","author":"Ane"}]`)

		created, err := h.s.CreatePullRequest(repo, shared.CreatePullOptions{Head: "feat/search", Base: "main", Title: "Search", Body: "B", Draft: true})
		must(t, err)
		like(t, created, `{"number":14,"state":"draft","title":"Draft: Search"}`)
		same(t, h.http.find(func(c call) bool { return c.Method == "POST" }).Body, `{"source_branch":"feat/search","target_branch":"main","title":"Draft: Search","description":"B","remove_source_branch":false}`)

		fails(t, h.s.MergePullRequest(repo, 12, shared.MergePullOptions{Method: shared.MergeMethodSquash, HeadSHA: sha40("e")}), "merge request changed on GitLab")
		fails(t, h.s.MergePullRequest(repo, 12, shared.MergePullOptions{Method: shared.MergeMethodFastForward, HeadSHA: sha40("a")}), "does not allow")
		must(t, h.s.MergePullRequest(repo, 12, shared.MergePullOptions{Method: shared.MergeMethodSquash, HeadSHA: sha40("a")}))
		like(t, h.http.last(), `{"method":"PUT","url":"`+P+`/merge_requests/12/merge","body":{"sha":"`+sha40("a")+`","squash":true,"should_remove_source_branch":false}}`)

		if got, err := h.s.PullRequestBranch(repo, 13); err != nil || got != "mr/13" {
			t.Fatalf("branch %q, %v", got, err)
		}
		if got := head(t, repo, "mr/13"); got != forkSha {
			t.Errorf("mr/13 at %s", got)
		}

		conn, _ = h.s.DisconnectGitlab(SERVER)
		same(t, conn.Servers, `[]`)
		if res, _ := h.s.PullRequests(repo); res != nil {
			t.Errorf("pulls after sign-out: %+v", res)
		}
	})

	t.Run("signs in through the GitLab CLI or the token git keeps, and never stores either", func(t *testing.T) {
		GLAB_TOKEN := "glpat-" + strings.Repeat("l", 26)
		GIT_TOKEN := "glpat-" + strings.Repeat("t", 26)
		glabToken := GLAB_TOKEN
		accepted := map[string]bool{"Bearer " + GLAB_TOKEN: true, "Bearer " + GIT_TOKEN: true}
		var h *harness
		h = setup(t, map[string]route{
			"GET " + SERVER + "/api/v4/user": func(any) reply {
				if a := h.http.last().Auth; a != nil && accepted[*a] {
					return reply{json: obj("username", "mikel", "name", "Mikel Garcia")}
				}
				return reply{status: 401, json: obj("message", "401 Unauthorized")}
			},
		}, withGlab(func(host string) (string, bool) {
			if host == "gitlab.example.com" && glabToken != "" {
				return glabToken, true
			}
			return "", false
		}))
		// What git's credential helper keeps: git's own "store" helper, with a file of its own.
		creds := filepath.Join(tmpDir(t), "credentials")
		keep := func(secret string) {
			must(t, os.WriteFile(creds, []byte("https://oauth2:"+secret+"@gitlab.example.com\n"), 0o600))
		}
		repo := initRepo(t)
		helperKey := "credential." + SERVER + ".helper"
		t.Cleanup(func() { git(t, repo, "config", "--global", "--unset-all", helperKey) })
		storedNothing := func() {
			t.Helper()
			if h.keychain.holds(GLAB_TOKEN) || h.keychain.holds(GIT_TOKEN) {
				t.Error("a token was kept")
			}
			noFileHolds(t, h.userData, GLAB_TOKEN)
			noFileHolds(t, h.userData, GIT_TOKEN)
		}

		conns, _ := h.s.GitlabConnections(shared.GitlabConnectionsOptions{Detect: SERVER})
		same(t, conns.Found, `{"glab":true,"git":false}`)
		conns, _ = h.s.GitlabConnections(shared.GitlabConnectionsOptions{})
		if conns.Found != nil {
			t.Errorf("found %+v", conns.Found)
		}
		keep(GIT_TOKEN)
		git(t, repo, "config", "--global", helperKey, "store --file="+filepath.ToSlash(creds))
		conns, _ = h.s.GitlabConnections(shared.GitlabConnectionsOptions{Detect: SERVER + "/"})
		same(t, conns.Found, `{"glab":true,"git":true}`)

		viaGlab, err := h.s.ConnectGitlab(shared.GitlabConnect{URL: SERVER, Method: shared.ServerAuthGlab, RemoteHost: "gitlab.example.com"})
		must(t, err)
		same(t, viaGlab.Servers, `[{"url":"`+SERVER+`","host":"gitlab.example.com","method":"glab","login":"Mikel Garcia","error":null}]`)
		like(t, h.http.last(), `{"auth":"Bearer `+GLAB_TOKEN+`"}`)
		same(t, h.appSettings(t).GitlabServers, `[{"url":"`+SERVER+`","hosts":["gitlab.example.com"],"auth":"glab"}]`)
		storedNothing()
		// Signed out of glab: the server says so instead of failing quietly.
		glabToken = ""
		conns, _ = h.s.GitlabConnections(shared.GitlabConnectionsOptions{})
		if len(conns.Servers) != 1 || conns.Servers[0].Method != shared.ServerAuthGlab || conns.Servers[0].Login != nil ||
			conns.Servers[0].Error == nil || !strings.Contains(*conns.Servers[0].Error, "GitLab CLI is not signed in to gitlab.example.com") {
			t.Errorf("servers %+v", conns.Servers)
		}
		_, err = h.s.ConnectGitlab(shared.GitlabConnect{URL: SERVER, Method: shared.ServerAuthGlab})
		fails(t, err, "not signed in")

		viaGit, err := h.s.ConnectGitlab(shared.GitlabConnect{URL: SERVER, Method: shared.ServerAuthGit})
		must(t, err)
		same(t, viaGit.Servers, `[{"url":"`+SERVER+`","host":"gitlab.example.com","method":"git","login":"Mikel Garcia","error":null}]`)
		like(t, h.http.last(), `{"auth":"Bearer `+GIT_TOKEN+`"}`)
		// The hosts it was turned on with are kept when the method changes.
		same(t, h.appSettings(t).GitlabServers, `[{"url":"`+SERVER+`","hosts":["gitlab.example.com"],"auth":"git"}]`)
		storedNothing()

		// An account password git keeps for pushing over https is not a token GitLab's API takes.
		keep("my-account-password-1234")
		_, err = h.s.ConnectGitlab(shared.GitlabConnect{URL: SERVER, Method: shared.ServerAuthGit})
		fails(t, err, "not a token GitLab accepts")
		os.Remove(creds)
		_, err = h.s.ConnectGitlab(shared.GitlabConnect{URL: SERVER, Method: shared.ServerAuthGit})
		fails(t, err, `Git has no saved token for gitlab\.example\.com`)
		_, err = h.s.ConnectGitlab(shared.GitlabConnect{URL: SERVER, Method: "password"})
		fails(t, err, "Unknown sign-in method")
	})
}

func TestProtectedBranches(t *testing.T) {
	protected := func(t *testing.T, h *harness, repo string, want string) {
		t.Helper()
		branches, known, err := h.s.ProtectedBranches(repo)
		must(t, err)
		if want == "null" {
			if known {
				t.Errorf("known %q", branches)
			}
			return
		}
		if !known {
			t.Errorf("not known, want %s", want)
		}
		same(t, branches, want)
	}

	t.Run("asks GitHub for its protected branches, only once pull requests are on", func(t *testing.T) {
		rep := reply{json: []any{obj("name", "main", "protected", true), obj("name", "release/4.2"), obj("name", "-x"), obj("name", "main")}}
		h := setup(t, with(userRoute, map[string]route{"GET " + GH + "/repos/acme/widgets/branches?protected=true&per_page=100": func(any) reply { return rep }}))
		repo := githubRepo(t, "git@github.com:acme/widgets.git")
		_, _, err := h.s.ProtectedBranches(repo)
		fails(t, err, "off")
		if calls := h.http.all(); len(calls) != 0 {
			t.Errorf("asked %+v", calls)
		}
		_, err = h.s.ConnectGithub(shared.GithubAuthMethodToken, TOKEN, nil)
		must(t, err)
		protected(t, h, repo, `["main","release/4.2"]`)
		rep = reply{status: 403, json: obj("message", "Resource not accessible by personal access token")}
		protected(t, h, repo, "null")
		rep = reply{status: 500, json: obj("message", "Oops")}
		_, _, err = h.s.ProtectedBranches(repo)
		failsWith(t, err, shared.CodeNetwork)
	})

	t.Run("reads GitLab’s protected branches and patterns, or nothing when the role may not see them", func(t *testing.T) {
		const SERVER = "https://gitlab.example.com"
		P := SERVER + "/api/v4/projects/web%2Fwidgets"
		status := 200
		h := setup(t, map[string]route{
			"GET " + SERVER + "/api/v4/user": ok(obj("username", "mikel", "name", "Mikel")),
			"GET " + P + "/protected_branches?per_page=100": func(any) reply {
				if status == 200 {
					return reply{json: []any{obj("name", "main"), obj("name", "release/*"), obj("name", "a b")}}
				}
				return reply{status: status, json: obj("message", "403 Forbidden")}
			},
		})
		repo := githubRepo(t, SERVER+"/web/widgets.git")
		_, err := h.s.ConnectGitlab(shared.GitlabConnect{URL: SERVER, Token: "glpat-" + strings.Repeat("g", 26), RemoteHost: "gitlab.example.com"})
		must(t, err)
		protected(t, h, repo, `["main","release/*"]`)
		status = 403
		protected(t, h, repo, "null")
	})

	t.Run("asks Bitbucket Cloud only when the sign-in administers the repository", func(t *testing.T) {
		permission := "write"
		h := setup(t, map[string]route{
			"GET " + API + "/user": ok(obj("display_name", "Mikel", "uuid", "{me}")),
			"GET " + API + "/user/permissions/repositories?q=" + url.QueryEscape(`repository.full_name="acme/widgets"`): func(any) reply {
				return reply{json: obj("values", []any{obj("permission", permission)})}
			},
			"GET " + REPO_API + "/branch-restrictions?pagelen=100": ok(obj("values", []any{
				obj("kind", "push", "branch_match_kind", "glob", "pattern", "main"),
				obj("kind", "delete", "branch_match_kind", "glob", "pattern", "env/*"),
				obj("kind", "push", "branch_match_kind", "branching_model", "branch_type", "release"),
			})),
		})
		repo := githubRepo(t, "git@bitbucket.org:acme/widgets.git")
		_, err := h.s.ConnectBitbucket(shared.BitbucketConnect{Kind: shared.BitbucketKindCloud, Email: "mikel@example.com", Token: BB_TOKEN})
		must(t, err)
		protected(t, h, repo, "null")
		if c := h.http.find(func(c call) bool { return strings.Contains(c.URL, "branch-restrictions") }); c.URL != "" {
			t.Error("asked for the restrictions without being an admin")
		}
		permission = "admin"
		protected(t, h, repo, `["main","env/*"]`)
	})

	t.Run("reads Bitbucket Data Center’s branch permissions, or nothing for someone who is not an admin", func(t *testing.T) {
		const SERVER = "https://bitbucket.example.com"
		const RESTRICTIONS = SERVER + "/rest/branch-permissions/2.0/projects/WEB/repos/widgets/restrictions?limit=100"
		status := 200
		h := setup(t, map[string]route{
			"GET " + SERVER + "/rest/api/1.0/application-properties": answer(reply{json: obj(), headers: map[string]string{"X-AUSERNAME": "mikel"}}),
			"GET " + RESTRICTIONS: func(any) reply {
				if status == 200 {
					return reply{json: obj("values", []any{
						obj("type", "no-deletes", "matcher", obj("id", "refs/heads/pre", "type", obj("id", "BRANCH"), "active", true)),
						obj("type", "read-only", "matcher", obj("id", "release/*", "type", obj("id", "PATTERN"), "active", true)),
						obj("type", "read-only", "matcher", obj("id", "production", "type", obj("id", "MODEL_BRANCH"), "active", true)),
					})}
				}
				return reply{status: status, json: obj("errors", []any{obj("message", "You are not permitted to access this resource")})}
			},
		})
		repo := githubRepo(t, SERVER+"/scm/web/widgets.git")
		_, err := h.s.ConnectBitbucket(shared.BitbucketConnect{Kind: shared.BitbucketKindServer, URL: SERVER, Token: BB_TOKEN, RemoteHost: "bitbucket.example.com"})
		must(t, err)
		protected(t, h, repo, `["pre","release/*"]`)
		status = 401
		protected(t, h, repo, "null")
	})
}

func TestAzureDevopsPullRequests(t *testing.T) {
	const ORG = "https://dev.azure.com/contoso"
	const R = ORG + "/Web/_apis/git/repositories/widgets"
	AZ_TOKEN := strings.Repeat("a", 52)
	v := func(path string) string {
		if strings.Contains(path, "?") {
			return path + "&api-version=7.1"
		}
		return path + "?api-version=7.1"
	}
	pr := func(id int, status string, extra ...any) map[string]any {
		m := obj(
			"pullRequestId", id, "status", status, "title", "PR "+itoa(id), "description", "Body",
			"createdBy", obj("id", "u-ane", "displayName", "Ane", "uniqueName", "ane@contoso.com"),
			"creationDate", "2026-11-01T10:00:00Z",
			"sourceRefName", "refs/heads/feat/cards", "targetRefName", "refs/heads/main",
			"lastMergeSourceCommit", obj("commitId", sha40("a")),
			"mergeStatus", "succeeded",
			"reviewers", []any{obj("id", "u-me", "displayName", "Mikel", "vote", 0)},
		)
		for k, val := range obj(extra...) {
			m[k] = val
		}
		return m
	}

	t.Run("signs in with a personal access token per organization, then reads, creates, checks and completes", func(t *testing.T) {
		completed := false
		evaluations := obj("value", []any{obj("status", "rejected", "configuration", obj("isEnabled", true, "isBlocking", true, "type", obj("displayName", "Minimum number of reviewers")))})
		h := setup(t, map[string]route{
			"GET " + ORG + "/_apis/connectionData": ok(obj("authenticatedUser", obj("id", "u-me", "providerDisplayName", "Mikel Garcia", "properties", obj("Account", obj("$value", "mikel@contoso.com"))))),
			"GET " + v(R):                          ok(obj("id", "r1", "defaultBranch", "refs/heads/main", "project", obj("id", "p1", "name", "Web"))),
			"GET " + v(R+"/pullrequests?searchCriteria.status=active&$top=50"):    ok(obj("value", []any{pr(12, "active")})),
			"GET " + v(R+"/pullrequests?searchCriteria.status=completed&$top=20"): ok(obj("value", []any{pr(10, "completed", "closedDate", "2026-10-30T10:00:00Z")})),
			"GET " + v(R+"/pullrequests?searchCriteria.status=abandoned&$top=10"): ok(obj("value", []any{})),
			"GET " + v(ORG+"/Web/_apis/policy/configurations"): ok(obj("value", []any{obj("isEnabled", true, "isBlocking", true, "type", obj("displayName", "Build"),
				"settings", obj("scope", []any{obj("refName", "refs/heads/main", "matchKind", "Exact", "repositoryId", "r1")}))})),
			"GET " + v(R+"/pullRequests/12/statuses"): ok(obj("value", []any{obj("state", "succeeded", "context", obj("genre", "ci", "name", "tests"))})),
			"GET " + ORG + "/Web/_apis/policy/evaluations?artifactId=" + url.QueryEscape("vstfs:///CodeReview/CodeReviewId/p1/12") + "&api-version=7.1-preview.1": ok(evaluations),
			"GET " + v(R+"/pullrequests/12"): func(any) reply {
				if completed {
					return reply{json: pr(12, "completed")}
				}
				return reply{json: pr(12, "active")}
			},
			"GET " + v(R+"/pullRequests/12/commits?$top=100"): ok(obj("value", []any{obj("commitId", sha40("c"), "comment", "Saved cards", "author", obj("name", "Ane"))})),
			"POST " + v(R+"/pullrequests"):                    answer(reply{status: 201, json: pr(13, "active", "title", "Search", "isDraft", true)}),
			"PATCH " + v(R+"/pullrequests/12"): func(any) reply {
				completed = true
				return reply{json: pr(12, "active")}
			},
		})
		repo := githubRepo(t, "git@ssh.dev.azure.com:v3/contoso/Web/widgets")
		if res, _ := h.s.PullRequests(repo); res != nil {
			t.Errorf("pulls before sign-in: %+v", res)
		}
		if calls := h.http.all(); len(calls) != 0 {
			t.Errorf("asked %+v", calls)
		}

		_, err := h.s.ConnectAzure(shared.AzureConnect{URL: "https://example.com/contoso", Token: AZ_TOKEN})
		fails(t, err, "organization")
		conn, err := h.s.ConnectAzure(shared.AzureConnect{URL: "https://dev.azure.com/Contoso/", Token: AZ_TOKEN})
		must(t, err)
		same(t, conn.Organizations, `[{"url":"`+ORG+`","name":"contoso","login":"mikel@contoso.com","error":null}]`)
		if got, want := deref(h.http.last().Auth), "Basic "+base64.StdEncoding.EncodeToString([]byte(":"+AZ_TOKEN)); got != want {
			t.Errorf("auth %v", got)
		}
		same(t, h.appSettings(t).AzureServers, `[{"url":"`+ORG+`","hosts":["dev.azure.com","ssh.dev.azure.com","contoso.visualstudio.com"]}]`)
		noFileHolds(t, h.userData, AZ_TOKEN)

		res, err := h.s.PullRequests(repo)
		must(t, err)
		like(t, res, `{"provider":"azure","host":"dev.azure.com","owner":"Web","name":"widgets","viewer":"mikel@contoso.com","defaultBranch":"main","mergeChecks":true}`)
		if res != nil {
			same(t, pick(res.Pulls, func(p shared.PullRequest) []any {
				return []any{p.Number, p.State, p.Checks, p.MergeBlocked, p.ReviewRequested, p.URL}
			}), `[[12,"open","passed",true,true,"https://dev.azure.com/contoso/Web/_git/widgets/pullrequest/12"],[10,"merged","none",false,false,"https://dev.azure.com/contoso/Web/_git/widgets/pullrequest/10"]]`)
		}
		commits, err := h.s.PullRequestCommits(repo, 12)
		must(t, err)
		same(t, commits, `[{"sha":"`+sha40("c")+`","subject":"Saved cards","author":"Ane"}]`)
		checks, err := h.s.PullRequestMergeChecks(repo, 12)
		must(t, err)
		same(t, checks, `{"blocked":true,"reasons":["It needs more approvals"],"conflicts":false}`)
		branches, known, err := h.s.ProtectedBranches(repo)
		must(t, err)
		if !known {
			t.Error("protected branches not known")
		}
		same(t, branches, `["main"]`)

		created, err := h.s.CreatePullRequest(repo, shared.CreatePullOptions{Head: "feat/search", Base: "main", Title: "Search", Body: "B", Draft: true})
		must(t, err)
		like(t, created, `{"number":13,"state":"draft"}`)
		same(t, h.http.find(func(c call) bool { return c.Method == "POST" }).Body, `{"sourceRefName":"refs/heads/feat/search","targetRefName":"refs/heads/main","title":"Search","description":"B","isDraft":true}`)

		fails(t, h.s.MergePullRequest(repo, 12, shared.MergePullOptions{Method: shared.MergeMethodSquash, HeadSHA: sha40("9")}), "changed on Azure DevOps")
		fails(t, h.s.MergePullRequest(repo, 12, shared.MergePullOptions{Method: shared.MergeMethodFastForward, HeadSHA: sha40("a")}), "fast-forwarding")
		must(t, h.s.MergePullRequest(repo, 12, shared.MergePullOptions{Method: shared.MergeMethodSquash, HeadSHA: sha40("a")}))
		same(t, h.http.find(func(c call) bool { return c.Method == "PATCH" }).Body, `{"status":"completed","lastMergeSourceCommit":{"commitId":"`+sha40("a")+`"},"completionOptions":{"mergeStrategy":"squash","deleteSourceBranch":false}}`)

		conn, _ = h.s.DisconnectAzure(ORG)
		same(t, conn.Organizations, `[]`)
		if res, _ := h.s.PullRequests(repo); res != nil {
			t.Errorf("pulls after sign-out: %+v", res)
		}
	})

	t.Run("reports a token Azure DevOps does not accept", func(t *testing.T) {
		h := setup(t, map[string]route{
			// A wrong token gets a sign-in page (HTTP 203), not an answer.
			"GET " + ORG + "/_apis/connectionData": answer(reply{status: 203, text: "<html>Sign in</html>"}),
		})
		_, err := h.s.ConnectAzure(shared.AzureConnect{URL: ORG, Token: AZ_TOKEN})
		failsWith(t, err, shared.CodeAuthFailed)
	})
}

func TestGithubEnterprisePullRequests(t *testing.T) {
	const SERVER = "https://github.example.com"
	graphql := ok(obj("data", obj(
		"viewer", obj("login", "ane"),
		"repository", obj(
			"url", SERVER+"/acme/widgets", "viewerPermission", "WRITE",
			"squashMergeAllowed", true, "mergeCommitAllowed", true, "rebaseMergeAllowed", false,
			"defaultBranchRef", obj("name", "main"),
			"open", obj("nodes", []any{obj(
				"number", 7, "title", "Rates", "url", SERVER+"/acme/widgets/pull/7", "state", "OPEN", "isDraft", false,
				"headRefName", "feat/rates", "headRefOid", sha40("b"), "isCrossRepository", false, "baseRefName", "main",
				"author", obj("login", "ane"),
			)}),
			"done", obj("nodes", []any{}),
		),
	)))

	t.Run("signs in to a server with a token or with gh for its host, and reads its pull requests at /api", func(t *testing.T) {
		var asked []string
		h := setup(t, map[string]route{
			"GET " + SERVER + "/api/v3/user":  ok(obj("login", "ane")),
			"POST " + SERVER + "/api/graphql": graphql,
		}, func(d *Deps) {
			d.GH = fakeGh{
				token: func(host string) (string, bool) {
					asked = append(asked, host)
					return GH_TOKEN, host == "github.example.com"
				},
				login: func(host string) (string, bool) { return "ane", host == "github.example.com" },
			}
		})
		repo := githubRepo(t, "git@github.example.com:acme/widgets.git")

		// Not on until it is turned on, even though the host looks like GitHub.
		if res, _ := h.s.PullRequests(repo); res != nil {
			t.Errorf("pulls before sign-in: %+v", res)
		}
		if calls := h.http.all(); len(calls) != 0 {
			t.Errorf("asked %+v", calls)
		}
		conn, _ := h.s.GithubConnection(shared.GithubConnectionOptions{DetectGh: true, Server: SERVER})
		like(t, conn, `{"ghLogin":"ane"}`)
		_, err := h.s.ConnectGithub(shared.GithubAuthMethodToken, TOKEN, &shared.GithubServerTarget{URL: "http://github.example.com"})
		fails(t, err, "https")

		conn, err = h.s.ConnectGithub(shared.GithubAuthMethodToken, TOKEN, &shared.GithubServerTarget{URL: SERVER + "/", RemoteHost: "github.example.com"})
		must(t, err)
		same(t, conn.Servers, `[{"url":"`+SERVER+`","host":"github.example.com","method":"token","login":"ane","error":null}]`)
		if conn.Method != nil {
			t.Errorf("method %v", *conn.Method)
		}
		like(t, h.http.last(), `{"url":"`+SERVER+`/api/v3/user","auth":"Bearer `+TOKEN+`"}`)
		same(t, h.appSettings(t).GithubServers, `[{"url":"`+SERVER+`","hosts":["github.example.com"]}]`)

		res, err := h.s.PullRequests(repo)
		must(t, err)
		like(t, h.http.last(), `{"method":"POST","url":"`+SERVER+`/api/graphql"}`)
		like(t, res, `{"provider":"github","host":"github.example.com","owner":"acme","name":"widgets","webUrl":"`+SERVER+`/acme/widgets","mergeMethods":["squash","merge"]}`)
		if res != nil {
			same(t, pick(res.Pulls, func(p shared.PullRequest) []any { return []any{p.Number, p.URL} }), `[[7,"`+SERVER+`/acme/widgets/pull/7"]]`)
		}

		// gh signed in to the server's host: nothing stored.
		viaGh, err := h.s.ConnectGithub(shared.GithubAuthMethodGH, "", &shared.GithubServerTarget{URL: SERVER})
		must(t, err)
		same(t, viaGh.Servers, `[{"url":"`+SERVER+`","host":"github.example.com","method":"gh","login":"ane","error":null}]`)
		like(t, h.http.last(), `{"auth":"Bearer `+GH_TOKEN+`"}`)
		if !strings.Contains(strings.Join(asked, ","), "github.example.com") {
			t.Errorf("gh asked for %q", asked)
		}
		same(t, h.appSettings(t).GithubServers, `[{"url":"`+SERVER+`","hosts":["github.example.com"],"auth":"gh"}]`)
		if h.keychain.holds(TOKEN) || h.keychain.holds(GH_TOKEN) {
			t.Error("a token is still kept")
		}

		conn, _ = h.s.DisconnectGithub(SERVER)
		same(t, conn.Servers, `[]`)
		if res, _ := h.s.PullRequests(repo); res != nil {
			t.Errorf("pulls after sign-out: %+v", res)
		}
	})
}

func TestSigningInToGithubFromTheBrowser(t *testing.T) {
	const WEB = "https://github.com"
	OAUTH_TOKEN := "gho_" + strings.Repeat("o", 36)

	type device struct {
		*harness
		tick func(seconds int)
	}
	// setupDevice is a service whose sign-in from the browser GitHub answers with answers, one per question.
	setupDevice := func(t *testing.T, answers []map[string]any, clientID string, code map[string]any, keychain *fakeKeychain) device {
		t.Helper()
		clock := int64(1_000_000)
		if code == nil {
			code = obj("device_code", "dc-secret", "user_code", "ABCD-1234", "verification_uri", WEB+"/login/device", "expires_in", 900, "interval", 5)
		}
		h := setup(t, map[string]route{
			"POST " + WEB + "/login/device/code": ok(code),
			"POST " + WEB + "/login/oauth/access_token": func(any) reply {
				if len(answers) == 0 {
					return reply{json: obj("error", "authorization_pending")}
				}
				a := answers[0]
				answers = answers[1:]
				return reply{json: a}
			},
			"GET " + GH + "/user": ok(obj("login", "mikel")),
		}, func(d *Deps) {
			d.GithubOAuth = &OAuth{ClientID: clientID, Now: func() time.Time { return time.UnixMilli(clock) }}
			if keychain != nil {
				d.Keychain = keychain
			}
		})
		if keychain != nil {
			h.keychain = keychain
		}
		return device{h, func(seconds int) { clock += int64(seconds) * 1000 }}
	}
	form := func(c call, key string) string {
		v, _ := url.ParseQuery(c.Raw)
		return v.Get(key)
	}

	t.Run("is only offered with an OAuth app", func(t *testing.T) {
		d := setupDevice(t, nil, "", nil, nil)
		conn, _ := d.s.GithubConnection(shared.GithubConnectionOptions{})
		if conn.CanUseBrowser {
			t.Error("offered without an app")
		}
		_, err := d.s.StartGithubSignIn()
		fails(t, err, "not available")
		if calls := d.http.all(); len(calls) != 0 {
			t.Errorf("asked %+v", calls)
		}
	})

	t.Run("shows a code, waits as GitHub asks, then keeps the token in the keychain", func(t *testing.T) {
		d := setupDevice(t, []map[string]any{obj("error", "authorization_pending"), obj("error", "slow_down", "interval", 10), obj("access_token", OAUTH_TOKEN, "token_type", "bearer", "scope", "repo")}, "Ov23liTestClient01", nil, nil)
		conn, _ := d.s.GithubConnection(shared.GithubConnectionOptions{})
		if !conn.CanUseBrowser {
			t.Error("not offered")
		}
		_, err := d.s.ConnectGithub(shared.GithubAuthMethodBrowser, "", nil)
		fails(t, err, "Unknown sign-in method")

		code, err := d.s.StartGithubSignIn()
		must(t, err)
		like(t, code, `{"userCode":"ABCD-1234","verificationUri":"`+WEB+`/login/device","interval":5}`)
		// The device code never leaves the service.
		if strings.Contains(string(mustJSON(t, code)), "dc-secret") {
			t.Error("the device code was handed out")
		}
		calls := d.http.all()
		if len(calls) == 0 || form(calls[0], "scope") != "repo" {
			t.Fatalf("calls %+v", calls)
		}

		count := func(want int) {
			t.Helper()
			if got := len(d.http.all()); got != want {
				t.Errorf("%d calls, want %d", got, want)
			}
		}
		pending := func() {
			t.Helper()
			if conn, err := d.s.CheckGithubSignIn(code.ID); conn != nil || err != nil {
				t.Errorf("check: %+v, %v", conn, err)
			}
		}
		// Asked too soon: GitHub is not asked at all.
		pending()
		count(1)
		d.tick(5)
		pending()
		if c := d.http.all(); len(c) < 2 || form(c[1], "device_code") != "dc-secret" {
			t.Errorf("calls %+v", c)
		}
		d.tick(5)
		pending() // slow_down: every 10 s from now on
		d.tick(5)
		pending()
		count(3)
		d.tick(5)
		got, err := d.s.CheckGithubSignIn(code.ID)
		must(t, err)
		like(t, got, `{"method":"browser","login":"mikel","error":null}`)
		like(t, d.http.last(), `{"url":"https://api.github.com/user","auth":"Bearer `+OAUTH_TOKEN+`"}`)
		like(t, d.appSettings(t), `{"githubAuth":"browser"}`)
		noFileHolds(t, d.userData, OAUTH_TOKEN)
		_, err = d.s.CheckGithubSignIn(code.ID)
		fails(t, err, "over")

		// Adar opened again: the kept token still signs in.
		again := setupDevice(t, nil, "Ov23liTestClient01", nil, d.keychain)
		again.settings = d.settings
		again.s = NewService(Deps{UserDataDir: d.userData, Settings: system.NewSettingsStore(d.userData), HTTP: again.s.deps.HTTP, Keychain: d.keychain, GH: fakeGh{}, Glab: fakeGlab{token: func(string) (string, bool) { return "", false }}, GithubOAuth: again.s.deps.GithubOAuth})
		conn, _ = again.s.GithubConnection(shared.GithubConnectionOptions{})
		like(t, conn, `{"method":"browser","login":"mikel","error":null}`)
		conn, _ = again.s.DisconnectGithub("")
		if conn.Method != nil {
			t.Errorf("method %v", *conn.Method)
		}
	})

	t.Run("stops when the code is refused, expires or is given up, and only opens GitHub’s own page", func(t *testing.T) {
		d := setupDevice(t, []map[string]any{obj("error", "access_denied")}, "Ov23liTestClient01", nil, nil)
		denied, err := d.s.StartGithubSignIn()
		must(t, err)
		d.tick(5)
		_, err = d.s.CheckGithubSignIn(denied.ID)
		fails(t, err, "cancelled on GitHub")

		late, err := d.s.StartGithubSignIn()
		must(t, err)
		d.tick(901)
		_, err = d.s.CheckGithubSignIn(late.ID)
		fails(t, err, "expired")

		dropped, err := d.s.StartGithubSignIn()
		must(t, err)
		must(t, d.s.CancelGithubSignIn(dropped.ID))
		_, err = d.s.CheckGithubSignIn(dropped.ID)
		fails(t, err, "over")

		elsewhere := setupDevice(t, nil, "Ov23liTestClient01", obj("device_code", "dc", "user_code", "ABCD-1234", "verification_uri", "https://evil.example.com/login/device", "interval", 5), nil)
		_, err = elsewhere.s.StartGithubSignIn()
		fails(t, err, "did not give a code")
		refused := setupDevice(t, nil, "Ov23liTestClient01", obj("error", "device_flow_disabled", "error_description", "Device Flow must be explicitly enabled for this App"), nil)
		_, err = refused.s.StartGithubSignIn()
		fails(t, err, "GitHub: Device Flow must be explicitly enabled")
	})
}
