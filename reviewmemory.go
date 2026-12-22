package main

// What reviews keep on this computer from one run to the next: the comments not sent yet, Adar's own Viewed marks, for
// the services that keep none and for agents' work, and the version of each agent's work last reviewed.

import (
	"cmp"
	"encoding/json"
	"maps"
	"slices"
	"time"

	"github.com/PierreThiollent/adar-mygo/internal/shared"
	"github.com/egoist/mygo/ui"
)

const (
	reviewMemoryKey = "reviews"
	// maxReviewsKept is how many pull requests' marks, and agents' reviews, are kept: the latest.
	maxReviewsKept = 200
)

// viewedFiles are the files of a pull request viewed in Adar: the commit each was viewed at, and when the last one was.
type viewedFiles struct {
	At    int64             `json:"at"`
	Files map[string]string `json:"files"`
}

// reviewMemory is what is kept.
type reviewMemory struct {
	Drafts   map[string][]shared.DraftComment `json:"drafts,omitempty"`
	Viewed   map[string]viewedFiles           `json:"viewed,omitempty"`
	Reviewed map[string]shared.WorkReviewMark `json:"reviewed,omitempty"`
}

// recallReviews reads what the last run kept.
func (a *app) recallReviews() {
	if a.store == nil {
		return
	}
	var m reviewMemory
	if json.Unmarshal([]byte(a.store.get(reviewMemoryKey)), &m) != nil {
		return
	}
	if m.Drafts != nil {
		a.reviewDrafts.Set(m.Drafts)
	}
	if m.Viewed != nil {
		a.viewedMarks.Set(m.Viewed)
	}
	if m.Reviewed != nil {
		a.workReviewed.Set(m.Reviewed)
	}
}

// reviewsNow is what to keep, following its changes.
func (a *app) reviewsNow() reviewMemory {
	return reviewMemory{
		Drafts:   a.reviewDrafts.Get(),
		Viewed:   latest(a.viewedMarks.Get(), func(v viewedFiles) int64 { return v.At }),
		Reviewed: latest(a.workReviewed.Get(), func(m shared.WorkReviewMark) string { return m.At }),
	}
}

// latest is m without its oldest entries when it has more than maxReviewsKept.
func latest[V any, T cmp.Ordered](m map[string]V, at func(V) T) map[string]V {
	if len(m) <= maxReviewsKept {
		return m
	}
	keys := slices.SortedFunc(maps.Keys(m), func(x, y string) int { return cmp.Compare(at(m[y]), at(m[x])) })
	out := make(map[string]V, maxReviewsKept)
	for _, k := range keys[:maxReviewsKept] {
		out[k] = m[k]
	}
	return out
}

// markViewed keeps a file as viewed at head, or as not viewed when head is "".
func (a *app) markViewed(pull, file, head string) {
	all := maps.Clone(a.viewedMarks.Peek())
	files := maps.Clone(all[pull].Files)
	if files == nil {
		files = map[string]string{}
	}
	if head == "" {
		delete(files, file)
	} else {
		files[file] = head
	}
	if len(files) == 0 {
		delete(all, pull)
	} else {
		all[pull] = viewedFiles{At: time.Now().Unix(), Files: files}
	}
	a.viewedMarks.Set(all)
}

// setWorkReviewed keeps the version of an agent's work last reviewed.
func (a *app) setWorkReviewed(key string, mark shared.WorkReviewMark) {
	m := maps.Clone(a.workReviewed.Peek())
	m[key] = mark
	a.workReviewed.Set(m)
}

// keepAs writes what now gives in the store as it changes, once the changes settle.
func keepAs[T any](a *app, c *ui.Context, key string, now func() T) {
	var cancel func()
	first := true
	ui.Effect(func() {
		value := now()
		if first || a.store == nil {
			first = false
			return
		}
		if cancel != nil {
			cancel()
		}
		cancel = c.After(memoryDelay, func() {
			// Plain data: it always encodes.
			data, _ := json.Marshal(value)
			a.store.set(key, string(data))
		})
	})
}
