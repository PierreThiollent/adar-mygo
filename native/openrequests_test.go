package main

import (
	"net/url"
	"path/filepath"
	"slices"
	"testing"

	"github.com/PierreThiollent/adar-mygo/native/internal/system"
)

func TestQueueArgs(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "a b.md")
	u := url.URL{Scheme: "file", Path: "/" + filepath.ToSlash(file)[len(filepath.VolumeName(file))+1:]}
	if filepath.VolumeName(file) != "" {
		u.Path = "/" + filepath.ToSlash(file)
	}
	var q system.OpenRequests
	queueArgs(&q, []string{"--open-repo=repo", u.String(), file, "--open-repo=", "https://example.org"}, dir)
	if got := q.Take(nil); !slices.Equal(got, []string{filepath.Join(dir, "repo"), file}) {
		t.Fatal(got)
	}
}
