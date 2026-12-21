package hosting

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/url"
	"regexp"
	"strings"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// MaxAvatarAsks is the most authors asked about in one question to a service.
const MaxAvatarAsks = 40

var (
	noreplyAddress = regexp.MustCompile(`(?i)^(\d{1,12})\+[^@\s]+@users\.noreply\.github\.com$`)
	cloudAddress   = regexp.MustCompile(`<([^<>\s]+)>\s*$`)
	avatarSHA      = regexp.MustCompile(`^[0-9a-f]{40}$`)
)

// GithubNoreplyAvatar returns the picture linked to a numeric GitHub noreply address.
func GithubNoreplyAvatar(email string) (string, bool) {
	m := noreplyAddress.FindStringSubmatch(email)
	if m == nil {
		return "", false
	}
	return "https://avatars.githubusercontent.com/u/" + m[1] + "?s=64&v=4", true
}

// GithubAvatarQuery batches author and committer lookups. Only validated commit IDs are inlined.
func GithubAvatarQuery(asks []shared.AuthorAsk) string {
	const person = `email avatarUrl(size: 64) user { login }`
	const field = `c%d: object(oid: "%s") { ... on Commit { author { ` + person + ` } committer { ` + person + ` } } }`
	var fields []string
	for _, ask := range asks {
		if avatarSHA.MatchString(ask.SHA) {
			fields = append(fields, fmt.Sprintf(field, len(fields), ask.SHA))
		}
	}
	return `query($owner: String!, $name: String!) { repository(owner: $owner, name: $name) { ` + strings.Join(fields, " ") + ` } }`
}

// GithubAvatars returns only pictures linked to accounts, not generated identicons.
func GithubAvatars(data json.RawMessage, asks []shared.AuthorAsk) map[string]string {
	repo := asObject(decoded(data)).child("repository")
	out := make(map[string]string)
	index := 0
	for _, ask := range asks {
		if !avatarSHA.MatchString(ask.SHA) {
			continue
		}
		commit := repo.child(fmt.Sprintf("c%d", index))
		index++
		for _, role := range []string{"author", "committer"} {
			who := commit.child(role)
			if !strings.EqualFold(strings.TrimSpace(who.str("email")), ask.Email) {
				continue
			}
			if picture := who.str("avatarUrl"); picture != "" && who.child("user").str("login") != "" {
				out[ask.Email] = picture
				break
			}
		}
	}
	return out
}

func onHost(address, base string) (string, bool) {
	origin, err := url.Parse(base)
	if err != nil || address == "" || origin.Host == "" {
		return "", false
	}
	u, err := origin.Parse(address)
	if err != nil || u.User != nil || u.Scheme != origin.Scheme || !strings.EqualFold(u.Host, origin.Host) {
		return "", false
	}
	return u.String(), true
}

// GitlabAvatar accepts pictures stored by GitLab itself, not Gravatar fallbacks.
func GitlabAvatar(answer json.RawMessage, base string) (string, bool) {
	return onHost(asObject(decoded(answer)).str("avatar_url"), base)
}

// CloudCommitAvatar returns the linked Bitbucket Cloud account picture for email.
func CloudCommitAvatar(commit json.RawMessage, email string) (string, bool) {
	author := asObject(decoded(commit)).child("author")
	m := cloudAddress.FindStringSubmatch(author.str("raw"))
	if m == nil || !strings.EqualFold(m[1], email) {
		return "", false
	}
	picture := author.child("user").child("links").child("avatar").str("href")
	return picture, picture != ""
}

// ServerCommitAvatar returns the Data Center picture of a matching author or committer.
func ServerCommitAvatar(commit json.RawMessage, email, base string) (string, bool) {
	data := asObject(decoded(commit))
	for _, role := range []string{"author", "committer"} {
		who := data.child(role)
		if strings.EqualFold(strings.TrimSpace(who.str("emailAddress")), email) {
			if picture, ok := onHost(who.str("avatarUrl"), base); ok {
				return picture, true
			}
		}
	}
	return "", false
}

func (g *githubProvider) avatars(asks []shared.AuthorAsk) (map[string]string, error) {
	out := make(map[string]string)
	var rest []shared.AuthorAsk
	for _, ask := range asks {
		if picture, ok := GithubNoreplyAvatar(ask.Email); ok && g.at.Server == "" {
			out[ask.Email] = picture
		} else {
			rest = append(rest, ask)
		}
	}
	if len(rest) > 0 {
		data, err := g.graphql(GithubAvatarQuery(rest), g.variables())
		if err != nil {
			return out, unlessRefused(err)
		}
		maps.Copy(out, GithubAvatars(data, rest))
	}
	return out, nil
}

func lookupAvatars(asks []shared.AuthorAsk, lookup func(shared.AuthorAsk) (string, error)) (map[string]string, error) {
	pictures := make([]string, len(asks))
	errs := make([]error, len(asks))
	parallel(len(asks), 4, func(i int) {
		pictures[i], errs[i] = lookup(asks[i])
	})
	out := make(map[string]string)
	for i, picture := range pictures {
		if err := unlessRefused(errs[i]); err != nil {
			return nil, err
		}
		if picture != "" {
			out[asks[i].Email] = picture
		}
	}
	return out, nil
}

// gitlabCommitAvatars asks for the account GitLab has linked to each commit.
func (g *gitlabProvider) gitlabCommitAvatars(asks []shared.AuthorAsk) (map[string]string, error) {
	out := make(map[string]string)
	var fields []string
	var valid []shared.AuthorAsk
	for _, ask := range asks {
		if avatarSHA.MatchString(ask.SHA) {
			fields = append(fields, fmt.Sprintf(`c%d: commit(ref: "%s") { author { avatarUrl } }`, len(valid), ask.SHA))
			valid = append(valid, ask)
		}
	}
	if len(valid) == 0 {
		return out, nil
	}
	query := `query($project: ID!) { project(fullPath: $project) { repository { ` + strings.Join(fields, " ") + ` } } }`
	api := *g.apiClient
	api.base = strings.TrimSuffix(api.base, "/api/v4")
	raw, err := api.json("POST", "/api/graphql", map[string]any{
		"query": query, "variables": map[string]string{"project": g.at.Owner + "/" + g.at.Name},
	})
	if err != nil {
		return out, unlessRefused(err)
	}
	repo := asObject(decoded(raw)).child("data").child("project").child("repository")
	for i, ask := range valid {
		avatar := repo.child(fmt.Sprintf("c%d", i)).child("author").str("avatarUrl")
		if picture, ok := onHost(avatar, g.base); ok {
			out[ask.Email] = picture
		}
	}
	return out, nil
}

func (g *gitlabProvider) avatars(asks []shared.AuthorAsk) (map[string]string, error) {
	out, err := g.gitlabCommitAvatars(asks)
	if err != nil {
		return out, err
	}
	var missing []shared.AuthorAsk
	for _, ask := range asks {
		if out[ask.Email] == "" {
			missing = append(missing, ask)
		}
	}
	fallback, err := lookupAvatars(missing, func(ask shared.AuthorAsk) (string, error) {
		data, err := g.get("/avatar?email=" + url.QueryEscape(ask.Email) + "&size=64")
		picture, _ := GitlabAvatar(data, g.base)
		return picture, err
	})
	maps.Copy(out, fallback)
	return out, err
}

func (b *bitbucketProvider) avatars(asks []shared.AuthorAsk) (map[string]string, error) {
	return lookupAvatars(asks, func(ask shared.AuthorAsk) (string, error) {
		if b.cloud {
			data, err := b.get(b.path + "/commit/" + ask.SHA)
			picture, _ := CloudCommitAvatar(data, ask.Email)
			return picture, err
		}
		data, err := b.get(b.path + "/commits/" + ask.SHA + "?avatarSize=64")
		picture, _ := ServerCommitAvatar(data, ask.Email, b.base)
		return picture, err
	})
}
