// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package fidelity

import (
	"image"
	"image/color"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSelftestPassesAtTheDefault(t *testing.T) {
	st := Selftest(DefaultThreshold)
	assert.Equal(t, 1, st.Flagged)
	assert.Equal(t, 1, st.Ignored)
	assert.True(t, st.OK)
}

func TestSelftestFailsAtAThresholdThatCannotTellThemApart(t *testing.T) {
	assert.False(t, Selftest(1).OK, "nothing is over 1, so the drifted board passes")
}

func TestCompareIdenticalIsZero(t *testing.T) {
	s, side := Compare(board(false), board(false))
	assert.Equal(t, Score{}, s)
	assert.Equal(t, 0.0, s.Max())
	h := 693 // Width * 844 / 390, rounded
	assert.Equal(t, image.Rect(0, 0, 3*Width+2*gap, h), side.Bounds())
}

func TestCompareScoresDrift(t *testing.T) {
	s, _ := Compare(board(false), board(true))
	assert.Greater(t, s.Structural, DefaultThreshold)
	assert.Greater(t, s.Perceptual, 0.0)
	assert.Equal(t, s.Structural, s.Max())
}

func TestCompareStretchesTheCompAndReadsTransparency(t *testing.T) {
	// A transparent comp is white; a white capture of another size matches it.
	comp := image.NewNRGBA(image.Rect(0, 0, 40, 40))
	capture := image.NewNRGBA(image.Rect(0, 0, 100, 1))
	for i := range capture.Pix {
		capture.Pix[i] = 255
	}
	s, side := Compare(comp, capture)
	assert.Equal(t, Score{}, s)
	assert.Equal(t, 8, side.Bounds().Dy(), "a short capture still makes an 8-pixel-tall grid")
	assert.Equal(t, color.NRGBA{255, 255, 255, 255}, side.At(0, 0))
}

func TestLabel(t *testing.T) {
	assert.Equal(t, "004-web-trip-timeline-web-wide", Label("004", "web", "trip.timeline", "web-wide"))
	assert.Equal(t, "004-ios-tripmap-phone", Label("004", "iOS", "tripMap", "phone"))
}
