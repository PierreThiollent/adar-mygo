package hosting

// Authors' pictures from the hosting services, for repositories whose pull requests are on. What each one knows:
// GitHub links commits to accounts by any verified email (asked per commit, in one GraphQL question), GitLab answers
// by public email (/avatar), Bitbucket by the commit (Cloud: the linked account, Data Center: the linked user). Azure
// DevOps would need another token scope (Identity), so it gives none. Gravatar's pictures are never taken from them.

import (
	"encoding/json"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// MaxAvatarAsks is the most authors asked about in one question to a service.
const MaxAvatarAsks = 40

// GithubNoreplyAvatar returns an account's picture straight from its GitHub noreply address
// ("12345+login@users.noreply.github.com").
func GithubNoreplyAvatar(email string) (url string, ok bool) {
	// not ported
	return "", false
}

// GithubAvatarQuery is the one GraphQL question for the commits' authors and committers (only checked hex shas are
// inlined).
func GithubAvatarQuery(asks []shared.AuthorAsk) string {
	// not ported
	return ""
}

// GithubAvatars returns email → picture from the answer to GithubAvatarQuery, for people GitHub linked to an account
// (not the identicons it makes up).
func GithubAvatars(data json.RawMessage, asks []shared.AuthorAsk) map[string]string {
	// not ported
	return nil
}

// GitlabAvatar returns the picture in GitLab's /avatar answer when it is one GitLab keeps itself, on base's host.
func GitlabAvatar(answer json.RawMessage, base string) (url string, ok bool) {
	// not ported
	return "", false
}

// CloudCommitAvatar returns the picture of the account a Bitbucket Cloud commit by email is linked to.
func CloudCommitAvatar(commit json.RawMessage, email string) (url string, ok bool) {
	// not ported
	return "", false
}

// ServerCommitAvatar returns the picture, on the server, of the user a Bitbucket Data Center commit's author or
// committer with that email is linked to.
func ServerCommitAvatar(commit json.RawMessage, email, base string) (url string, ok bool) {
	// not ported
	return "", false
}
