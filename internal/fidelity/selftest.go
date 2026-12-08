// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package fidelity

import (
	"image"
	"image/color"

	"github.com/c65llc/gantry/internal/gate"
)

// Selftest proves the comparison still tells drift from a match at
// threshold: a screen compared with itself must pass, and the same screen
// with its main block moved and recoloured must fail.
func Selftest(threshold float64) *gate.Selftest {
	comp := board(false)
	same, _ := Compare(comp, board(false))
	moved, _ := Compare(comp, board(true))
	st := &gate.Selftest{}
	if same.Max() <= threshold {
		st.Ignored++
	}
	if moved.Max() > threshold {
		st.Flagged++
	}
	st.OK = st.Ignored == 1 && st.Flagged == 1
	return st
}

// board draws a small phone-shaped screen: a header bar, a card and a
// button. drifted moves the card down and recolours it, the drift the gate
// is for.
func board(drifted bool) image.Image {
	img := image.NewNRGBA(image.Rect(0, 0, 390, 844))
	fill(img, img.Bounds(), color.NRGBA{248, 248, 250, 255})
	fill(img, image.Rect(0, 0, 390, 96), color.NRGBA{30, 60, 120, 255})
	card := image.Rect(16, 120, 374, 420)
	cardColour := color.NRGBA{255, 255, 255, 255}
	if drifted {
		card = card.Add(image.Pt(0, 300))
		cardColour = color.NRGBA{220, 90, 60, 255}
	}
	fill(img, card, cardColour)
	fill(img, image.Rect(16, 760, 374, 812), color.NRGBA{30, 60, 120, 255})
	return img
}

func fill(img *image.NRGBA, r image.Rectangle, c color.NRGBA) {
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			img.SetNRGBA(x, y, c)
		}
	}
}
