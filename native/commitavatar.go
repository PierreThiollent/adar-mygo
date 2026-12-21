package main

import (
	"bytes"
	"encoding/base64"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	"strings"
	"time"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	_ "golang.org/x/image/webp"
)

const commitAvatarBatch = 40
const commitAvatarCacheSize = 512

type commitAvatarScope struct {
	repo               string
	gravatar, provider bool
}

type commitAvatarKey struct {
	scope commitAvatarScope
	email string
}

type commitAvatarSlot struct {
	picture          *ui.Signal[*ui.Bitmap]
	waiting          bool
	wanted, triedSHA string
	tried            time.Time
}

// commitAvatarQueue holds a bounded in-memory cache and coalesces mounted graph
// rows into one backend request per repository and batch.
type commitAvatarQueue struct {
	slots              map[commitAvatarKey]*commitAvatarSlot
	order              []commitAvatarKey
	pending            map[commitAvatarScope][]shared.AuthorAsk
	scheduled, running bool
}

func (q *commitAvatarQueue) slot(key commitAvatarKey) *commitAvatarSlot {
	if q.slots == nil {
		q.slots = make(map[commitAvatarKey]*commitAvatarSlot)
		q.pending = make(map[commitAvatarScope][]shared.AuthorAsk)
	}
	if hit := q.slots[key]; hit != nil {
		return hit
	}
	if len(q.order) == commitAvatarCacheSize {
		delete(q.slots, q.order[0])
		q.order = q.order[1:]
	}
	slot := &commitAvatarSlot{picture: ui.NewSignal((*ui.Bitmap)(nil))}
	q.slots[key] = slot
	q.order = append(q.order, key)
	return slot
}

func (a *app) queueCommitAvatar(scope commitAvatarScope, ask shared.AuthorAsk) *commitAvatarSlot {
	q := &a.commitAvatars
	slot := q.slot(commitAvatarKey{scope, ask.Email})
	slot.wanted = ask.SHA
	if !slot.waiting && slot.picture.Peek() == nil && (slot.triedSHA != ask.SHA || time.Since(slot.tried) >= 10*time.Minute) {
		slot.waiting = true
		q.pending[scope] = append(q.pending[scope], ask)
		a.scheduleCommitAvatars()
	}
	return slot
}

func (a *app) scheduleCommitAvatars() {
	q := &a.commitAvatars
	if q.scheduled || q.running || len(q.pending) == 0 {
		return
	}
	q.scheduled = true
	a.window.After(60*time.Millisecond, func() {
		q.scheduled = false
		a.flushCommitAvatars()
	})
}

func (a *app) flushCommitAvatars() {
	q := &a.commitAvatars
	for scope, queue := range q.pending {
		asks := queue[:min(len(queue), commitAvatarBatch)]
		if len(queue) == len(asks) {
			delete(q.pending, scope)
		} else {
			q.pending[scope] = queue[len(asks):]
		}
		q.running = true
		pictures := make(map[string]*ui.Bitmap, len(asks))
		a.run(func() {
			urls, _ := a.b.CommitAvatars(scope.repo, asks)
			for email, data := range urls {
				pictures[email] = decodeCommitAvatar(data)
			}
		}, func() {
			for _, ask := range asks {
				if slot := q.slots[commitAvatarKey{scope, ask.Email}]; slot != nil {
					slot.waiting, slot.triedSHA, slot.tried = false, ask.SHA, time.Now()
					slot.picture.Set(pictures[ask.Email])
					if slot.picture.Peek() == nil && slot.wanted != ask.SHA {
						a.queueCommitAvatar(scope, shared.AuthorAsk{Email: ask.Email, SHA: slot.wanted})
					}
				}
			}
			q.running = false
			a.scheduleCommitAvatars()
		})
		return
	}
}

func decodeCommitAvatar(data string) *ui.Bitmap {
	media, encoded, ok := strings.Cut(data, ";base64,")
	if !ok || len(encoded) > base64.StdEncoding.EncodedLen(256<<10) {
		return nil
	}
	switch media {
	case "data:image/png", "data:image/jpeg", "data:image/webp", "data:image/gif":
	default:
		return nil
	}
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 1024 || cfg.Height > 1024 {
		return nil
	}
	bitmap, err := ui.DecodeBitmapScaled(raw, 64)
	if err != nil {
		return nil
	}
	return bitmap
}

// commitAvatar mounts a picture for an author with a commit identity, or the usual initials.
func (a *app) commitAvatar(repo, name, email, sha string, size float64) {
	email = strings.ToLower(strings.TrimSpace(email))
	if !strings.Contains(email, "@") || len(email) > 254 || sha == "" {
		avatar(name, email, size)
		return
	}
	type request struct {
		scope commitAvatarScope
		sha   string
	}
	current := ui.NewMemo(func() request {
		st := a.settings.Get()
		mode := commitAvatarScope{repo, st.Gravatar, st.ProviderAvatars && a.pulls.Get()[repo].Data != nil}
		candidate := sha
		if mode.provider && a.active.Get() == repo {
			if published := a.avatarCandidates.Get()[email]; published != "" {
				candidate = published
			}
		}
		return request{mode, candidate}
	})
	bind := func(req request) *commitAvatarSlot {
		if req.scope.gravatar || req.scope.provider {
			return a.queueCommitAvatar(req.scope, shared.AuthorAsk{Email: email, SHA: req.sha})
		}
		return nil
	}
	source := ui.NewSignal(bind(ui.Untrack(current.Get)))
	ui.Watch(current.Get, func(req, _ request) { source.Set(bind(req)) })
	ui.DynamicOn(func() *ui.Bitmap {
		if slot := source.Get(); slot != nil {
			return slot.picture.Get()
		}
		return nil
	}, func(picture *ui.Bitmap) {
		if picture == nil {
			avatar(name, email, size)
			return
		}
		ui.Image(picture).Fit(ui.Cover).Label(name).Style(s.Width(size), s.Height(size), s.NoShrink(true), s.Radius(size/2), s.Overflow(s.Clip))
	})
}

// publishedAvatarCommits picks one commit per author from the loaded history of
// the GitHub remote, not a local-only commit or a commit from another remote.
// The graph log lists children before parents, so one pass marks the ancestry.
func publishedAvatarCommits(commits []shared.Commit, refs []shared.Ref, remote string) map[string]string {
	reachable := make(map[string]bool)
	for _, ref := range refs {
		if ref.Remote == remote {
			reachable[ref.SHA] = true
		}
	}
	if len(reachable) == 0 {
		return nil
	}
	out := make(map[string]string)
	for _, commit := range commits {
		if !reachable[commit.SHA] {
			continue
		}
		for _, parent := range commit.Parents {
			reachable[parent] = true
		}
		email := strings.ToLower(strings.TrimSpace(commit.AuthorEmail))
		if email != "" && out[email] == "" {
			out[email] = commit.SHA
		}
	}
	return out
}
