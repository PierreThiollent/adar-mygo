package main

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/png"
	"testing"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"

	"github.com/egoist/mygo/ui"
)

func TestDecodeCommitAvatarOnlyAcceptsSmallRasterImages(t *testing.T) {
	picture := func(w, h int) string {
		var b bytes.Buffer
		if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, w, h))); err != nil {
			t.Fatal(err)
		}
		return "data:image/png;base64," + base64.StdEncoding.EncodeToString(b.Bytes())
	}
	source := decodeCommitAvatar(picture(128, 64))
	if source == nil {
		t.Fatal("valid avatar rejected")
	}
	if w, h := ui.ImageSize(source); w != 64 || h != 32 {
		t.Fatalf("decoded image not reduced: %.0f × %.0f", w, h)
	}
	for _, data := range []string{"data:image/svg+xml;base64,PHN2Zy8+", "data:image/png;base64,broken", picture(1025, 1)} {
		if decodeCommitAvatar(data) != nil {
			t.Fatal("unsupported or oversized avatar accepted")
		}
	}
}

func TestPublishedAvatarCommitsPrefersGitHubHistory(t *testing.T) {
	commits := []shared.Commit{
		{SHA: "local", AuthorEmail: "me@example.com", Parents: []string{"published"}},
		{SHA: "mirror", AuthorEmail: "me@example.com"},
		{SHA: "published", AuthorEmail: "other@example.com", Parents: []string{"older"}},
		{SHA: "older", AuthorEmail: " ME@example.com "},
	}
	refs := []shared.Ref{{Remote: "gitlab", SHA: "mirror"}, {Remote: "origin", SHA: "published"}}
	got := publishedAvatarCommits(commits, refs, "origin")
	if got["me@example.com"] != "older" || got["other@example.com"] != "published" {
		t.Fatalf("unexpected published commits: %v", got)
	}
	if got := publishedAvatarCommits(commits, refs, "unknown"); len(got) != 0 {
		t.Fatalf("used a different remote's history: %v", got)
	}
}
