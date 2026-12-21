package hosting

import (
	"crypto/sha256"
	"encoding/hex"
	"time"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// CommitAvatars reads a bounded batch of author pictures, preferring opt-in Gravatar
// and falling back to the repository's configured hosting service.
func (s *Service) CommitAvatars(repo string, authors []shared.AuthorAsk) (map[string]string, error) {
	if err := assertRepo(repo); err != nil {
		return nil, err
	}
	settings, err := s.deps.Settings.Settings()
	if err != nil {
		return nil, err
	}
	out := make(map[string]string)
	if !settings.Gravatar && !settings.ProviderAvatars {
		return out, nil
	}
	asks := uniqueAuthors(authors[:min(len(authors), MaxAvatarAsks)])
	if settings.Gravatar {
		client := newAPIClient(s.deps, "https://www.gravatar.com", "Gravatar", "")
		pictures := make([]string, len(asks))
		parallel(len(asks), 4, func(i int) {
			email := asks[i].Email
			key := "gravatar|" + email
			if cached, ok := s.avatars.get(key); ok && (cached.data != "" || time.Since(cached.at) < 10*time.Minute) {
				pictures[i] = cached.data
				return
			}
			digest := sha256.Sum256([]byte(email))
			data := client.fetchImage(client.base+"/avatar/"+hex.EncodeToString(digest[:])+"?s=64&d=404", false)
			s.avatars.set(key, avatarEntry{data: data, at: time.Now()})
			pictures[i] = data
		})
		for i, data := range pictures {
			if data != "" {
				out[asks[i].Email] = data
			}
		}
	}
	if !settings.ProviderAvatars {
		return out, nil
	}
	var missing []shared.AuthorAsk
	for _, ask := range asks {
		if out[ask.Email] == "" {
			missing = append(missing, ask)
		}
	}
	if len(missing) == 0 {
		return out, nil
	}
	r, err := s.providerFor(repo)
	if err != nil {
		return out, nil
	}
	p, ok := r.provider.(avatarProvider)
	if !ok {
		return out, nil
	}
	for key, data := range s.pictures(r, p, missing) {
		out[key] = data
	}
	return out, nil
}
