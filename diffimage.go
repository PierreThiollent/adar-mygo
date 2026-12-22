package main

import (
	"cmp"
	"context"
	"image"
	imgcolor "image/color"
	"math"
	"slices"
)

const (
	pixelSame byte = iota
	pixelChanged
	pixelAntialiased
)

var changedPixelColour = imgcolor.NRGBA{R: 229, G: 72, B: 45, A: 255}

// imageComparison describes changed pixels and their bounding rectangles.
type imageComparison struct {
	width, height int
	mask          []byte
	changed       int
	areas         []image.Rectangle
}

// imageCompareOptions controls sensitivity and smoothing detection.
type imageCompareOptions struct {
	ignoreAntialiasing bool
	threshold          *float64
}

// colourDelta measures perceptual distance between non-premultiplied RGBA pixels.
func colourDelta(a []byte, i int, b []byte, j int) float64 {
	if a[i] == b[j] && a[i+1] == b[j+1] && a[i+2] == b[j+2] && a[i+3] == b[j+3] {
		return 0
	}
	r1, g1, b1 := onWhite(a, i)
	r2, g2, b2 := onWhite(b, j)
	y := luma(r1, g1, b1) - luma(r2, g2, b2)
	iq := r1*0.59597799 - g1*0.2741761 - b1*0.32180189 - (r2*0.59597799 - g2*0.2741761 - b2*0.32180189)
	q := r1*0.21147017 - g1*0.52261711 + b1*0.31114694 - (r2*0.21147017 - g2*0.52261711 + b2*0.31114694)
	return 0.5053*y*y + 0.299*iq*iq + 0.1957*q*q
}

// maxColourDelta is the largest YIQ difference there is: black against white.
const maxColourDelta = 35215

// maxAreas is the most changed areas listed: a noisy image would list thousands.
const maxAreas = 500

// onWhite is a pixel's colour as seen on white: transparent parts count as white.
func onWhite(d []byte, i int) (r, g, b float64) {
	a := float64(d[i+3]) / 255
	return 255 + (float64(d[i])-255)*a, 255 + (float64(d[i+1])-255)*a, 255 + (float64(d[i+2])-255)*a
}

func luma(r, g, b float64) float64 { return r*0.29889531 + g*0.58662247 + b*0.11448223 }

// brightness is a pixel's luma on white.
func brightness(p *image.NRGBA, x, y int) float64 { return luma(onWhite(p.Pix, p.PixOffset(x, y))) }

func samePixel(p *image.NRGBA, x1, y1, x2, y2 int) bool {
	i, j := p.PixOffset(x1, y1), p.PixOffset(x2, y2)
	return p.Pix[i] == p.Pix[j] && p.Pix[i+1] == p.Pix[j+1] && p.Pix[i+2] == p.Pix[j+2] && p.Pix[i+3] == p.Pix[j+3]
}

// onEdge counts the image's edge as a neighbour of the same colour.
func onEdge(p *image.NRGBA, x, y int) int {
	w, h := p.Rect.Dx(), p.Rect.Dy()
	if x == 0 || y == 0 || x == w-1 || y == h-1 {
		return 1
	}
	return 0
}

// inFlatArea says whether at least three of a pixel's neighbours have its exact colour.
func inFlatArea(p *image.NRGBA, x, y int) bool {
	same := onEdge(p, x, y)
	w, h := p.Rect.Dx(), p.Rect.Dy()
	for ny := max(0, y-1); ny <= min(h-1, y+1); ny++ {
		for nx := max(0, x-1); nx <= min(w-1, x+1); nx++ {
			if (nx != x || ny != y) && samePixel(p, x, y, nx, ny) {
				if same++; same > 2 {
					return true
				}
			}
		}
	}
	return false
}

// isAntialiased says whether a pixel of p is an anti-aliased edge (after V. Vysniauskas, 2009): between a darker
// and a brighter neighbour, with few of its own colour, the darkest or brightest lying in a flat area in both.
func isAntialiased(p *image.NRGBA, x, y int, other *image.NRGBA) bool {
	ow, oh := other.Rect.Dx(), other.Rect.Dy()
	if x >= ow || y >= oh {
		return false
	}
	w, h := p.Rect.Dx(), p.Rect.Dy()
	same := onEdge(p, x, y)
	own := brightness(p, x, y)
	var darkest, brightest float64
	dx, dy, bx, by := -1, -1, -1, -1
	for ny := max(0, y-1); ny <= min(h-1, y+1); ny++ {
		for nx := max(0, x-1); nx <= min(w-1, x+1); nx++ {
			if nx == x && ny == y {
				continue
			}
			switch delta := brightness(p, nx, ny) - own; {
			case delta == 0:
				if same++; same > 2 {
					return false
				}
			case delta < darkest:
				darkest, dx, dy = delta, nx, ny
			case delta > brightest:
				brightest, bx, by = delta, nx, ny
			}
		}
	}
	if darkest == 0 || brightest == 0 {
		return false
	}
	flat := func(cx, cy int) bool { return cx < ow && cy < oh && inFlatArea(p, cx, cy) && inFlatArea(other, cx, cy) }
	return flat(dx, dy) || flat(bx, by)
}

// compareImages compares images aligned at their top left, or returns nil on cancellation.
func compareImages(ctx context.Context, before, after *image.NRGBA, opts imageCompareOptions) *imageComparison {
	bw, bh, aw, ah := before.Rect.Dx(), before.Rect.Dy(), after.Rect.Dx(), after.Rect.Dy()
	width, height := max(bw, aw), max(bh, ah)
	mask := make([]byte, width*height)
	threshold := 0.1
	if opts.threshold != nil {
		threshold = *opts.threshold
	}
	limit := maxColourDelta * threshold * threshold
	changed := 0
	for y := range height {
		if ctx.Err() != nil {
			return nil
		}
		for x := range width {
			k := y*width + x
			if x >= bw || y >= bh || x >= aw || y >= ah {
				mask[k] = pixelChanged
				changed++
				continue
			}
			if colourDelta(before.Pix, before.PixOffset(x, y), after.Pix, after.PixOffset(x, y)) <= limit {
				continue
			}
			if opts.ignoreAntialiasing && (isAntialiased(before, x, y, after) || isAntialiased(after, x, y, before)) {
				mask[k] = pixelAntialiased
				continue
			}
			mask[k] = pixelChanged
			changed++
		}
	}
	return &imageComparison{width: width, height: height, mask: mask, changed: changed, areas: changedAreas(mask, width, height)}
}

// changedAreas groups changed pixels in reading order.
func changedAreas(mask []byte, width, height int) []image.Rectangle {
	// The surface is cut into square cells; cells with a change that touch or are one cell apart join an area.
	cell := max(8, int(math.Round(float64(max(width, height))/150)))
	cols, rows := (width+cell-1)/cell, (height+cell-1)/cell
	boxes := make([]image.Rectangle, cols*rows)
	has := make([]bool, cols*rows)
	for y := range height {
		for x := range width {
			if mask[y*width+x] != pixelChanged {
				continue
			}
			c := (y/cell)*cols + x/cell
			px := image.Rect(x, y, x+1, y+1)
			if !has[c] {
				boxes[c], has[c] = px, true
			} else {
				boxes[c] = boxes[c].Union(px)
			}
		}
	}
	seen := make([]bool, cols*rows)
	var areas []image.Rectangle
	for start := range cols * rows {
		if seen[start] || !has[start] {
			continue
		}
		seen[start] = true
		stack := []int{start}
		area := boxes[start]
		for len(stack) > 0 {
			c := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			area = area.Union(boxes[c])
			cx, cy := c%cols, c/cols
			for ny := max(0, cy-2); ny <= min(rows-1, cy+2); ny++ {
				for nx := max(0, cx-2); nx <= min(cols-1, cx+2); nx++ {
					if n := ny*cols + nx; !seen[n] && has[n] {
						seen[n] = true
						stack = append(stack, n)
					}
				}
			}
		}
		areas = append(areas, area)
	}
	// Boxes of separate groups can still overlap: merge until none do. A noisy image is listed as it is.
	for merged := len(areas) <= maxAreas*4; merged; {
		merged = false
	outer:
		for i := range areas {
			for j := i + 1; j < len(areas); j++ {
				if areas[i].Overlaps(areas[j]) {
					areas[i] = areas[i].Union(areas[j])
					areas = slices.Delete(areas, j, j+1)
					merged = true
					break outer
				}
			}
		}
	}
	areas = readingOrder(areas)
	return areas[:min(len(areas), maxAreas)]
}

// readingOrder lists areas in rows from top to bottom (areas whose heights overlap share a row), left to right.
func readingOrder(areas []image.Rectangle) []image.Rectangle {
	sorted := slices.Clone(areas)
	slices.SortFunc(sorted, func(p, q image.Rectangle) int { return cmp.Or(p.Min.Y-q.Min.Y, p.Min.X-q.Min.X) })
	byX := func(p, q image.Rectangle) int { return p.Min.X - q.Min.X }
	var out, row []image.Rectangle
	bottom := -1
	for _, a := range sorted {
		if len(row) > 0 && a.Min.Y >= bottom {
			slices.SortFunc(row, byX)
			out = append(out, row...)
			row = nil
		}
		row = append(row, a)
		if len(row) == 1 {
			bottom = a.Max.Y
		} else {
			bottom = max(bottom, a.Max.Y)
		}
	}
	slices.SortFunc(row, byX)
	return append(out, row...)
}

// differenceImage paints changes over a faded copy of the new image.
func differenceImage(before, after *image.NRGBA, cmp *imageComparison) *image.NRGBA {
	out := image.NewNRGBA(image.Rect(0, 0, cmp.width, cmp.height))
	aw, ah := after.Rect.Dx(), after.Rect.Dy()
	for y := range cmp.height {
		for x := range cmp.width {
			if cmp.mask[y*cmp.width+x] == pixelChanged {
				out.SetNRGBA(x, y, changedPixelColour)
				continue
			}
			src := before
			if x < aw && y < ah {
				src = after
			}
			// After faded to a light grey, so that even one changed pixel stands out.
			// Rounded, as Uint8ClampedArray stores it.
			faded := uint8(math.Round(255 - (255-luma(onWhite(src.Pix, src.PixOffset(x, y))))*0.22))
			out.SetNRGBA(x, y, imgcolor.NRGBA{R: faded, G: faded, B: faded, A: 255})
		}
	}
	return out
}
