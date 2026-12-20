package main

import (
	"context"
	"image"
	imgcolor "image/color"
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
	// not ported
	return 0
}

// compareImages compares images aligned at their top left, or returns nil on cancellation.
func compareImages(ctx context.Context, before, after *image.NRGBA, opts imageCompareOptions) *imageComparison {
	// not ported
	return nil
}

// changedAreas groups changed pixels in reading order.
func changedAreas(mask []byte, width, height int) []image.Rectangle {
	// not ported
	return nil
}

// differenceImage paints changes over a faded copy of the new image.
func differenceImage(before, after *image.NRGBA, cmp *imageComparison) *image.NRGBA {
	// not ported
	return nil
}
