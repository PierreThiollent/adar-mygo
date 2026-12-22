package main

import (
	"bytes"
	"image"
	imgcolor "image/color"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// squarePNG is a 40×40 white picture with a filled square, for the image diffs.
func squarePNG(t *testing.T, square image.Rectangle) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 40, 40))
	for y := range 40 {
		for x := range 40 {
			c := imgcolor.NRGBA{255, 255, 255, 255}
			if image.Pt(x, y).In(square) {
				c = imgcolor.NRGBA{20, 120, 220, 255}
			}
			img.SetNRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestImageDiffView(t *testing.T) {
	repo := t.TempDir()
	logo := filepath.Join(repo, "logo.png")
	if err := os.WriteFile(logo, squarePNG(t, image.Rect(5, 5, 15, 15)), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"add", "."}, {"-c", "user.name=T", "-c", "user.email=t@example.com", "commit", "-q", "-m", "Logo"}} {
		if out, err := runTestGit(repo, args...); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	// The square moves.
	if err := os.WriteFile(logo, squarePNG(t, image.Rect(20, 20, 30, 30)), 0o644); err != nil {
		t.Fatal(err)
	}
	a, _ := newTestApp(t, map[string]string{
		"trusted.json":  `{"version":1,"repos":[` + quoted(repo) + `]}`,
		"settings.json": `{"openTabs":[` + quoted(repo) + `],"activeTab":` + quoted(repo) + `}`,
	})
	tt := ui.NewTester(a.view, 1440, 900)
	for range 5 {
		tt.Frame()
	}
	if err := tt.Click("logo.png"); err != nil {
		t.Fatal(err)
	}
	for range 4 {
		tt.Frame()
	}
	for _, want := range []string{"BEFORE", "AFTER"} {
		if !tt.HasText(want) {
			t.Errorf("no %q in %q", want, tt.Texts())
		}
	}
	if !slices.ContainsFunc(tt.Texts(), func(s string) bool { return strings.HasPrefix(s, "40 × 40 px · ") }) {
		t.Errorf("no size in %q", tt.Texts())
	}
	shot(t, tt, "image")
	if err := tt.Click("Difference"); err != nil {
		t.Fatal(err)
	}
	for range 4 {
		tt.Frame()
	}
	if !tt.HasText("200 changed pixels") {
		t.Errorf("difference: %q", tt.Texts())
	}
	shot(t, tt, "image-difference")
}
