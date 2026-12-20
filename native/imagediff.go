package main

// The diff of a changed image (src/renderer/src/components/diff/ImageDiff.tsx): Before and After next to each
// other, After over Before cut by a line or faded one into the other, or only what changed, in red.

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"image"
	"image/draw"
	_ "image/gif"  // image.Decode reads GIF
	_ "image/jpeg" // and JPEG
	_ "image/png"  // and PNG

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// shownImage is a side of an image diff: its pixels, the bitmap shown and its size in bytes.
type shownImage struct {
	pixels *image.NRGBA
	bitmap *ui.Bitmap
	size   int64
}

// loadedImages are both sides of an image diff, nil for a side the file is missing from.
type loadedImages struct {
	old, new *shownImage
	err      error
}

// imageModes are the ways images compare, with their labels.
var imageModes = []struct {
	mode  shared.ImageDiffMode
	label string
}{
	{shared.ImageDiffSide, "Side by side"},
	{shared.ImageDiffSwipe, "Swipe"},
	{shared.ImageDiffOnion, "Onion skin"},
	{shared.ImageDiffDifference, "Difference"},
}

// readImages reads both sides of an image diff off the window's thread.
func (a *app) readImages(repo string, target shared.DiffTarget, diff shared.FileDiff) loadedImages {
	var out loadedImages
	read := func(src *contentSource) *shownImage {
		if src == nil || out.err != nil {
			return nil
		}
		fc, err := a.b.FileContent(repo, src.path, src.rev)
		if (err != nil || !fc.Exists) && src.fallbackRev != "" {
			fc, err = a.b.FileContent(repo, src.path, src.fallbackRev)
		}
		if err != nil || !fc.Exists || fc.Base64 == nil {
			out.err = err
			return nil
		}
		data, err := base64.StdEncoding.DecodeString(*fc.Base64)
		if err != nil {
			out.err = err
			return nil
		}
		img, _, err := image.Decode(bytes.NewReader(data))
		if err != nil {
			out.err = fmt.Errorf("cannot display this image: %w", err)
			return nil
		}
		pixels := image.NewNRGBA(img.Bounds().Sub(img.Bounds().Min))
		draw.Draw(pixels, pixels.Rect, img, img.Bounds().Min, draw.Src)
		return &shownImage{pixels: pixels, bitmap: ui.NewBitmap(pixels), size: fc.Size}
	}
	sources := contentSources(target, diff)
	out.old, out.new = read(sources.old), read(sources.new)
	return out
}

// imageDiff is the diff of a changed image.
func (a *app) imageDiff(repo string, target shared.DiffTarget, diff shared.FileDiff) {
	loaded := ui.NewSignalFunc[*loadedImages](nil, func(x, y *loadedImages) bool { return x == y })
	var imgs loadedImages
	a.run(func() { imgs = a.readImages(repo, target, diff) }, func() { loaded.Set(&imgs) })
	labels := make([]string, len(imageModes))
	current := 0
	for i, m := range imageModes {
		labels[i] = m.label
		if m.mode == ui.Untrack(a.settings.Get).ImageDiffMode {
			current = i
		}
	}
	mode := ui.NewSignal(current)
	ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Justify(s.Center), s.Height(44), s.NoShrink(true)).Children(func() {
			ui.Show(func() bool { l := loaded.Get(); return l != nil && l.old != nil && l.new != nil }, func() {
				ui.Segmented(mode, labels...).OnChange(func() {
					a.update(map[string]any{"imageDiffMode": string(imageModes[mode.Peek()].mode)})
				})
			})
		})
		ui.Dynamic(func() {
			l := loaded.Get()
			switch {
			case l == nil:
				ui.Box().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() { ui.Spinner() })
			case l.err != nil:
				diffNote("image-off", "Cannot display this image", shared.DescribeError(l.err))
			case l.old == nil || l.new == nil:
				imageSides(l)
			default:
				switch imageModes[mode.Get()].mode {
				case shared.ImageDiffSwipe:
					imageSwipe(l)
				case shared.ImageDiffOnion:
					imageOnion(l)
				case shared.ImageDiffDifference:
					a.imageDifference(l)
				default:
					imageSides(l)
				}
			}
		})
	})
}

// imagePane is a side of the image diff: its label, size and picture, or missing when the file is not there.
func imagePane(label, missing string, color s.Color, img *shownImage) {
	ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(8), s.Padding(12)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text(label).Style(s.FontSize(fsXS), s.FontWeight(s.Bold), s.LetterSpacing(0.5), s.Padding(2, 6), s.Radius(radiusSM), s.Background(color.Alpha(0.16)), s.TextColor(color))
			if img != nil {
				b := img.pixels.Rect
				ui.Text(fmt.Sprintf("%d × %d px · %s", b.Dx(), b.Dy(), formatBytes(img.size))).Style(s.FontSize(fsSM), s.TextColor(tk.Text2))
			}
		})
		ui.Box().Style(s.Grow(1), s.MinHeight(0), s.Align(s.Center), s.Justify(s.Center), s.Padding(8), s.Radius(radius), s.BorderWidth(1), s.BorderColor(color.Alpha(0.5)), s.Background(tk.Bg1)).Children(func() {
			if img == nil {
				ui.Text(missing).Style(s.TextColor(tk.Text3))
				return
			}
			ui.Image(img.bitmap).Fit(ui.ScaleDown).Style(s.MaxWidth(s.Fill), s.MaxHeight(s.Fill))
		})
	})
}

// imageSides shows Before and After next to each other.
func imageSides(l *loadedImages) {
	ui.Row().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Align(s.Stretch)).Children(func() {
		imagePane("BEFORE", "File added", tk.FileDeleted, l.old)
		imagePane("AFTER", "File deleted", tk.FileAdded, l.new)
	})
}

// imageOnion fades After over Before, as far as its slider says.
func imageOnion(l *loadedImages) {
	fade := ui.NewSignal(0.5)
	ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Align(s.Center), s.Gap(12), s.Padding(12)).Children(func() {
		ui.Box().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
			ui.Image(l.old.bitmap).Fit(ui.ScaleDown)
			ui.Image(l.new.bitmap).Fit(ui.ScaleDown).Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Dynamic(func() s.Attr { return s.Opacity(fade.Get()) }))
		})
		ui.Row().Style(s.Align(s.Center), s.Gap(10), s.Width(320)).Children(func() {
			ui.Text("Before").Style(s.FontSize(fsSM), s.TextColor(tk.FileDeleted))
			ui.Slider(fade, 0, 1).Label("After's opacity").Style(s.Grow(1))
			ui.Text("After").Style(s.FontSize(fsSM), s.TextColor(tk.FileAdded))
		})
	})
}

// imageSwipe shows After over Before, cut by a line the user drags.
func imageSwipe(l *loadedImages) {
	cut := ui.NewSignal(0.5)
	w, h := l.new.pixels.Rect.Dx(), l.new.pixels.Rect.Dy()
	ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Align(s.Center), s.Gap(12), s.Padding(12)).Children(func() {
		ui.Box().Style(s.Width(float64(w)), s.Height(float64(h))).Children(func() {
			ui.Image(l.old.bitmap)
			ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Height(float64(h)), s.Overflow(s.Clip), s.Dynamic(func() s.Attr { return s.Width(cut.Get() * float64(w)) })).Children(func() {
				ui.Image(l.new.bitmap)
			})
		})
		ui.Slider(cut, 0, 1).Label("Where After ends").Style(s.Width(320))
	})
}

// imageDifference shows what changed, in red over a faded After, computed off the window's thread.
func (a *app) imageDifference(l *loadedImages) {
	type result struct {
		bitmap  *ui.Bitmap
		changed int
	}
	done := ui.NewSignalFunc[*result](nil, func(x, y *result) bool { return x == y })
	var r result
	a.run(func() {
		cmp := compareImages(context.Background(), l.old.pixels, l.new.pixels, imageCompareOptions{ignoreAntialiasing: true})
		r = result{bitmap: ui.NewBitmap(differenceImage(l.old.pixels, l.new.pixels, cmp)), changed: cmp.changed}
	}, func() { done.Set(&r) })
	ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Align(s.Center), s.Gap(12), s.Padding(12)).Children(func() {
		ui.Dynamic(func() {
			r := done.Get()
			if r == nil {
				ui.Spinner()
				return
			}
			if r.changed == 0 {
				ui.Text("No visible change").Style(s.TextColor(tk.Text2))
			} else {
				ui.Text(fmt.Sprintf("%d changed pixel%s", r.changed, plural(r.changed))).Style(s.FontSize(fsSM), s.TextColor(tk.Text2))
			}
			ui.Image(r.bitmap).Fit(ui.ScaleDown).Style(s.Grow(1), s.MinHeight(0))
		})
	})
}
