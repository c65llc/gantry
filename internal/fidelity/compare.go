// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Package fidelity compares a screen's capture with its design comp. It
// scales both to one small grid and scores two kinds of difference: how
// differently they look (Perceptual, one minus the mean structural
// similarity of their luma over 8×8 windows) and how differently they are
// laid out (Structural, the share of a coarse grid's cells whose mean
// colour differs). Both are 0 for identical images and at most 1. It also
// draws the side-by-side a person reads: comp, capture, and where they
// differ.
package fidelity

import (
	"image"
	"image/color"
	"math"
)

// Width is the width both images are scaled to before scoring.
const Width = 320

// gridColumns is how many columns the structural grid has; rows follow the
// capture's aspect ratio.
const gridColumns = 16

// cellTolerance is how far apart, as a share of the RGB cube's diagonal,
// two cells' mean colours may be and still count as the same.
const cellTolerance = 0.1

// Score is how far a capture is from its comp.
type Score struct {
	Perceptual float64 `json:"perceptual"`
	Structural float64 `json:"structural"`
}

// Max is the larger of the two scores, the one a threshold is held to.
func (s Score) Max() float64 { return math.Max(s.Perceptual, s.Structural) }

// raster is an image scaled to w×h, as RGB in 0..255.
type raster struct {
	w, h    int
	r, g, b []float64
}

func (r raster) luma(i int) float64 { return 0.299*r.r[i] + 0.587*r.g[i] + 0.114*r.b[i] }

// scale averages src's pixels into a w×h raster (area sampling), with
// transparency composited over white.
func scale(src image.Image, w, h int) raster {
	out := raster{w: w, h: h, r: make([]float64, w*h), g: make([]float64, w*h), b: make([]float64, w*h)}
	bd := src.Bounds()
	sw, sh := bd.Dx(), bd.Dy()
	for y := range h {
		y0, y1 := bd.Min.Y+y*sh/h, bd.Min.Y+max((y+1)*sh/h, y*sh/h+1)
		for x := range w {
			x0, x1 := bd.Min.X+x*sw/w, bd.Min.X+max((x+1)*sw/w, x*sw/w+1)
			var sr, sg, sb, n float64
			for yy := y0; yy < y1; yy++ {
				for xx := x0; xx < x1; xx++ {
					c := color.NRGBAModel.Convert(src.At(xx, yy)).(color.NRGBA)
					a := float64(c.A) / 255
					sr += float64(c.R)*a + 255*(1-a)
					sg += float64(c.G)*a + 255*(1-a)
					sb += float64(c.B)*a + 255*(1-a)
					n++
				}
			}
			i := y*w + x
			out.r[i], out.g[i], out.b[i] = sr/n, sg/n, sb/n
		}
	}
	return out
}

// size is the grid both images are scaled to: Width wide, as tall as the
// capture's aspect ratio makes it, at least 8.
func size(capture image.Image) (int, int) {
	b := capture.Bounds()
	h := int(math.Round(float64(Width) * float64(b.Dy()) / float64(max(b.Dx(), 1))))
	return Width, max(h, 8)
}

// Compare scores capture against comp and draws their side-by-side. The
// comp is stretched to the capture's aspect ratio: both are of the same
// screen at the same form factor.
func Compare(comp, capture image.Image) (Score, image.Image) {
	w, h := size(capture)
	a, b := scale(comp, w, h), scale(capture, w, h)
	s := Score{Perceptual: perceptual(a, b), Structural: structural(a, b)}
	return s, sideBySide(a, b)
}

// perceptual is 1 minus the mean SSIM of the two lumas over 8×8 windows.
func perceptual(a, b raster) float64 {
	const c1, c2 = (0.01 * 255) * (0.01 * 255), (0.03 * 255) * (0.03 * 255)
	var sum float64
	var n int
	for y0 := 0; y0+8 <= a.h; y0 += 8 {
		for x0 := 0; x0+8 <= a.w; x0 += 8 {
			var ma, mb float64
			for y := y0; y < y0+8; y++ {
				for x := x0; x < x0+8; x++ {
					ma += a.luma(y*a.w + x)
					mb += b.luma(y*a.w + x)
				}
			}
			ma, mb = ma/64, mb/64
			var va, vb, cov float64
			for y := y0; y < y0+8; y++ {
				for x := x0; x < x0+8; x++ {
					da, db := a.luma(y*a.w+x)-ma, b.luma(y*a.w+x)-mb
					va += da * da
					vb += db * db
					cov += da * db
				}
			}
			va, vb, cov = va/63, vb/63, cov/63
			sum += ((2*ma*mb + c1) * (2*cov + c2)) / ((ma*ma + mb*mb + c1) * (va + vb + c2))
			n++
		}
	}
	return clamp(1 - sum/float64(n))
}

// structural is the share of grid cells whose mean colours differ by more
// than cellTolerance.
func structural(a, b raster) float64 {
	cols := gridColumns
	rows := max(1, int(math.Round(float64(cols)*float64(a.h)/float64(a.w))))
	differ := 0
	for gy := range rows {
		for gx := range cols {
			y0, y1 := gy*a.h/rows, (gy+1)*a.h/rows
			x0, x1 := gx*a.w/cols, (gx+1)*a.w/cols
			var d [3]float64
			n := float64((y1 - y0) * (x1 - x0))
			for y := y0; y < y1; y++ {
				for x := x0; x < x1; x++ {
					i := y*a.w + x
					d[0] += a.r[i] - b.r[i]
					d[1] += a.g[i] - b.g[i]
					d[2] += a.b[i] - b.b[i]
				}
			}
			dist := math.Sqrt(d[0]*d[0]+d[1]*d[1]+d[2]*d[2]) / n / (255 * math.Sqrt(3))
			if dist > cellTolerance {
				differ++
			}
		}
	}
	return float64(differ) / float64(rows*cols)
}

func clamp(v float64) float64 { return math.Min(1, math.Max(0, v)) }

// gap is the white space between the side-by-side's panels.
const gap = 8

// sideBySide draws comp | capture | difference, the last in grey with the
// differing pixels in red, stronger where they differ more.
func sideBySide(a, b raster) image.Image {
	img := image.NewNRGBA(image.Rect(0, 0, 3*a.w+2*gap, a.h))
	for i := range img.Pix {
		img.Pix[i] = 255
	}
	for y := range a.h {
		for x := range a.w {
			i := y*a.w + x
			img.SetNRGBA(x, y, rgb(a.r[i], a.g[i], a.b[i]))
			img.SetNRGBA(a.w+gap+x, y, rgb(b.r[i], b.g[i], b.b[i]))
			grey := 0.5*b.luma(i) + 127
			diff := math.Abs(a.luma(i)-b.luma(i)) / 255
			img.SetNRGBA(2*(a.w+gap)+x, y, rgb(grey+(255-grey)*diff, grey*(1-diff), grey*(1-diff)))
		}
	}
	return img
}

func rgb(r, g, b float64) color.NRGBA {
	return color.NRGBA{R: uint8(math.Round(r)), G: uint8(math.Round(g)), B: uint8(math.Round(b)), A: 255}
}
