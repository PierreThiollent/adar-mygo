package main

import (
	"context"
	"image"
	imgcolor "image/color"
	"math"
	"testing"
)

var diffBlack = imgcolor.NRGBA{A: 255}

// diffCanvas creates an opaque white image.
func diffCanvas(w, h int) *image.NRGBA {
	p := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i := range p.Pix {
		p.Pix[i] = 255
	}
	return p
}

// diffPaint fills a rectangle without premultiplying transparent pixels.
func diffPaint(p *image.NRGBA, x, y, w, h int, c imgcolor.NRGBA) {
	for yy := y; yy < y+h; yy++ {
		for xx := x; xx < x+w; xx++ {
			p.SetNRGBA(xx, yy, c)
		}
	}
}

// diffCopy clones a test image with independent pixel storage.
func diffCopy(p *image.NRGBA) *image.NRGBA {
	out := image.NewNRGBA(p.Bounds())
	copy(out.Pix, p.Pix)
	return out
}

// requireImageDiff checks that an uncancelled comparison completed.
func requireImageDiff(t *testing.T, a, b *image.NRGBA, ignore bool) *imageComparison {
	t.Helper()
	cmp := compareImages(t.Context(), a, b, imageCompareOptions{ignoreAntialiasing: ignore})
	if cmp == nil {
		t.Fatal("missing comparison")
	}
	return cmp
}

// TestImageComparison covers image comparison.
func TestImageComparison(t *testing.T) {
	t.Run("measures colour difference as the eye sees it", func(t *testing.T) {
		p := diffCanvas(3, 1)
		diffPaint(p, 1, 0, 1, 1, diffBlack)
		diffPaint(p, 2, 0, 1, 1, imgcolor.NRGBA{255, 255, 255, 0})
		eq(t, "same", colourDelta(p.Pix, 0, p.Pix, 0), 0.0)
		if got := colourDelta(p.Pix, 0, p.Pix, 4); !(math.Abs(got-32857) < .5) {
			t.Errorf("delta = %v, want about 32857", got)
		}
		eq(t, "transparent", colourDelta(p.Pix, 0, p.Pix, 8), 0.0)
	})
	t.Run("finds nothing in identical images, and leaves out what the eye barely sees", func(t *testing.T) {
		a := diffCanvas(60, 40)
		diffPaint(a, 10, 10, 20, 10, imgcolor.NRGBA{30, 80, 200, 255})
		same := requireImageDiff(t, a, diffCopy(a), true)
		eq(t, "width", same.width, 60)
		eq(t, "height", same.height, 40)
		eq(t, "changed", same.changed, 0)
		eq(t, "areas", len(same.areas), 0)
		b := diffCopy(a)
		diffPaint(b, 10, 10, 20, 10, imgcolor.NRGBA{31, 81, 201, 255})
		eq(t, "nearly identical", requireImageDiff(t, a, b, false).changed, 0)
	})
	t.Run("groups changed pixels into areas in reading order", func(t *testing.T) {
		a := diffCanvas(400, 300)
		b := diffCopy(a)
		diffPaint(b, 300, 40, 30, 10, diffBlack)
		diffPaint(b, 20, 40, 12, 8, diffBlack)
		diffPaint(b, 50, 200, 40, 40, imgcolor.NRGBA{200, 30, 30, 255})
		diffPaint(b, 100, 200, 5, 5, diffBlack)
		cmp := requireImageDiff(t, a, b, true)
		eq(t, "changed", cmp.changed, 30*10+12*8+40*40+25)
		eq(t, "areas", cmp.areas, []image.Rectangle{image.Rect(20, 40, 32, 48), image.Rect(300, 40, 330, 50), image.Rect(50, 200, 105, 240)})
		eq(t, "changed pixel", *diffAt(t, cmp.mask, 40*400+20), pixelChanged)
		eq(t, "same pixel", *diffAt(t, cmp.mask, 0), pixelSame)
	})
	t.Run("lines images of different sizes up at the top left, and counts what only one has as changed", func(t *testing.T) {
		cmp := requireImageDiff(t, diffCanvas(50, 40), diffCanvas(50, 60), true)
		eq(t, "width", cmp.width, 50)
		eq(t, "height", cmp.height, 60)
		eq(t, "changed", cmp.changed, 50*20)
		eq(t, "areas", cmp.areas, []image.Rectangle{image.Rect(0, 40, 50, 60)})
	})
	t.Run("leaves out anti-aliased edges when asked", func(t *testing.T) {
		a := diffCanvas(20, 12)
		diffPaint(a, 0, 0, 10, 12, diffBlack)
		b := diffCopy(a)
		diffPaint(b, 10, 0, 1, 12, imgcolor.NRGBA{128, 128, 128, 255})
		ignoring := requireImageDiff(t, a, b, true)
		eq(t, "smoothed", ignoring.changed, 0)
		eq(t, "areas", len(ignoring.areas), 0)
		strict := requireImageDiff(t, a, b, false)
		eq(t, "strict", strict.changed, 12)
		eq(t, "strict areas", strict.areas, []image.Rectangle{image.Rect(10, 0, 11, 12)})
		moved := diffCopy(a)
		diffPaint(moved, 10, 0, 4, 12, diffBlack)
		eq(t, "real", requireImageDiff(t, a, moved, true).changed, 48)
		eq(t, "edge", *diffAt(t, ignoring.mask, 5*20+10), pixelAntialiased)
	})
	t.Run("stops when cancelled", func(t *testing.T) {
		a := diffCanvas(2000, 400)
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		eq(t, "cancelled", compareImages(ctx, a, diffCopy(a), imageCompareOptions{ignoreAntialiasing: true}) == nil, true)
	})
	t.Run("reads areas on one line from left to right, even when the right one starts higher", func(t *testing.T) {
		const width = 300
		mask := make([]byte, width*100)
		fill := func(x, y, w, h int) {
			for yy := y; yy < y+h; yy++ {
				for xx := x; xx < x+w; xx++ {
					mask[yy*width+xx] = pixelChanged
				}
			}
		}
		fill(200, 40, 60, 20)
		fill(20, 42, 30, 12)
		fill(100, 80, 10, 10)
		var xs []int
		for _, a := range changedAreas(mask, width, 100) {
			xs = append(xs, a.Min.X)
		}
		eq(t, "order", xs, []int{20, 200, 100})
	})
	t.Run("merges boxes that overlap, and lists a noisy image as it is", func(t *testing.T) {
		const width, height = 200, 200
		mask := make([]byte, width*height)
		for x := range 180 {
			mask[10*width+x] = pixelChanged
		}
		for y := 10; y < 190; y++ {
			mask[y*width+179] = pixelChanged
		}
		mask[100*width+60] = pixelChanged
		eq(t, "merged", changedAreas(mask, width, height), []image.Rectangle{image.Rect(0, 10, 180, 190)})
	})
	t.Run("paints the Difference picture: changes in red over a faded After", func(t *testing.T) {
		a := diffCanvas(4, 1)
		diffPaint(a, 0, 0, 1, 1, diffBlack)
		b := diffCopy(a)
		diffPaint(b, 3, 0, 1, 1, diffBlack)
		cmp := requireImageDiff(t, a, b, false)
		out := differenceImage(a, b, cmp)
		if out == nil || len(out.Pix) < 16 {
			t.Fatal("missing difference image")
		}
		eq(t, "red", out.NRGBAAt(3, 0), changedPixelColour)
		eq(t, "white", out.NRGBAAt(1, 0), imgcolor.NRGBA{255, 255, 255, 255})
		eq(t, "faded", out.Pix[0], byte(199))
	})
}

// diffAt is items[index], failing the test when there is none.
func diffAt[T any](t *testing.T, items []T, index int) *T {
	t.Helper()
	if index < 0 || index >= len(items) {
		t.Fatalf("no item %d among %d", index, len(items))
	}
	return &items[index]
}
