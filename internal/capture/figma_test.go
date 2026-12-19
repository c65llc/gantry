// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package capture

import (
	"encoding/binary"
	"hash/crc32"
	"maps"
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/c65llc/gantry/internal/project"
	"github.com/c65llc/gantry/internal/records"
)

func figmaInput(t *testing.T, label string) FigmaInput {
	t.Helper()
	return FigmaInput{
		Label:      label,
		Data:       tinyPNG(t, 2, 3),
		Provenance: records.FigmaProvenance{File: "DesignFile123", Node: "12:34", Version: "5678", Scale: 2},
	}
}

func TestAddFigmaSharesBlobsAndPreservesCaptureProvenance(t *testing.T) {
	fsys := projectFS(t)
	first := figmaInput(t, "design-home")
	capture, err := Add(fsys, atHead(sha1, true), []Input{{"actual.png", first.Data}},
		Options{Platform: "ios", Device: "Phone", Appearance: "dark", Pass: "001", Label: "actual"})
	require.NoError(t, err)
	previous := string(fsys[manifest])
	second := first
	second.Label = "design-details"
	second.Provenance.Node = "12:35"

	result, err := AddFigma(fsys, []FigmaInput{first, second}, FigmaOptions{Pass: "001", Appearance: "dark", Note: "Review"})
	require.NoError(t, err)
	assert.Equal(t, []string{manifest}, result.Written)
	assert.False(t, result.WroteBlobs)
	assert.True(t, result.Tracked)
	assert.Empty(t, result.Warnings)
	assert.Len(t, result.Frames, 2)
	assert.Contains(t, string(fsys[manifest]), previous)
	m, diagnostics := records.ParseManifest(manifest, fsys[manifest])
	require.Empty(t, diagnostics)
	assert.Equal(t, []records.Frame{capture.Frames[0], result.Frames[1], result.Frames[0]}, m.Frames)
	for i, input := range []FigmaInput{first, second} {
		expected := records.Frame{
			ID: input.Label, SHA256: capture.Frames[0].SHA256, Bytes: int64(len(input.Data)),
			MIME: "image/png", Width: 2, Height: 3, Pass: "001", Appearance: "dark", Note: "Review",
			Source: "figma", Figma: &input.Provenance,
		}
		assert.Equal(t, expected, result.Frames[i])
	}
	assert.NotContains(t, string(fsys[manifest])[len(previous):], "commit:")
	assert.NotContains(t, string(fsys[manifest])[len(previous):], "dirty:")
}

func TestAddFigmaWritesDesignOnlyFrame(t *testing.T) {
	fsys := projectFS(t)
	input := figmaInput(t, "design")
	result, err := AddFigma(fsys, []FigmaInput{input}, FigmaOptions{Pass: "001"})
	require.NoError(t, err)
	require.Len(t, result.Written, 2)
	assert.Equal(t, input.Data, fsys[result.Written[0]])
	assert.Equal(t, manifest, result.Written[1])
	assert.True(t, result.WroteBlobs)
	assert.Empty(t, result.Frames[0].Appearance)
	assert.Empty(t, result.Frames[0].Platform)
}

func TestAddFigmaRefusesInvalidBatchBeforeWriting(t *testing.T) {
	cases := []struct {
		name    string
		change  func(*FigmaInput, *FigmaOptions)
		message string
	}{
		{"label", func(in *FigmaInput, _ *FigmaOptions) { in.Label = "Bad Label" }, "kebab-case"},
		{"duplicate", func(in *FigmaInput, _ *FigmaOptions) { in.Label = "good" }, "more than one file"},
		{"pass required", func(_ *FigmaInput, opts *FigmaOptions) { opts.Pass = "" }, "pass"},
		{"unknown pass", func(_ *FigmaInput, opts *FigmaOptions) { opts.Pass = "999" }, "999"},
		{"unknown appearance", func(_ *FigmaInput, opts *FigmaOptions) { opts.Appearance = "sepia" }, "sepia"},
		{"missing file", func(in *FigmaInput, _ *FigmaOptions) { in.Provenance.File = "" }, "figma"},
		{"invalid node", func(in *FigmaInput, _ *FigmaOptions) { in.Provenance.Node = "12-34" }, "figma"},
		{"missing version", func(in *FigmaInput, _ *FigmaOptions) { in.Provenance.Version = "" }, "figma"},
		{"invalid scale", func(in *FigmaInput, _ *FigmaOptions) { in.Provenance.Scale = 5 }, "figma"},
		{"nonfinite scale", func(in *FigmaInput, _ *FigmaOptions) { in.Provenance.Scale = math.NaN() }, "figma"},
		{"non PNG", func(in *FigmaInput, _ *FigmaOptions) { in.Data = []byte("invalid") }, "PNG"},
		{"truncated PNG", func(in *FigmaInput, _ *FigmaOptions) { in.Data = in.Data[:33] }, "PNG"},
		{"byte limit", func(in *FigmaInput, _ *FigmaOptions) { in.Data = make([]byte, MaxFigmaBytes+1) }, "MiB"},
		{"pixel limit", func(in *FigmaInput, _ *FigmaOptions) {
			// The PNG header declares dimensions that would need a huge
			// buffer. Keep the header checksum valid so config decoding works.
			binary.BigEndian.PutUint32(in.Data[16:20], 8192)
			binary.BigEndian.PutUint32(in.Data[20:24], 8192)
			binary.BigEndian.PutUint32(in.Data[29:33], crc32.ChecksumIEEE(in.Data[12:29]))
		}, "megapixels"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fsys := projectFS(t)
			before := maps.Clone(fsys)
			bad := figmaInput(t, "bad")
			opts := FigmaOptions{Pass: "001"}
			tc.change(&bad, &opts)
			_, err := AddFigma(fsys, []FigmaInput{figmaInput(t, "good"), bad}, opts)
			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.message)
			assert.Equal(t, before, fsys)
		})
	}
	t.Run("missing project", func(t *testing.T) {
		_, err := AddFigma(project.MemFS{}, []FigmaInput{figmaInput(t, "design")}, FigmaOptions{Pass: "001"})
		assert.ErrorIs(t, err, project.ErrNoProject)
	})
	t.Run("invalid existing manifest", func(t *testing.T) {
		fsys := projectFS(t)
		fsys[manifest] = []byte("frames: invalid\n")
		before := maps.Clone(fsys)
		_, err := AddFigma(fsys, []FigmaInput{figmaInput(t, "design")}, FigmaOptions{Pass: "001"})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "does not load")
		assert.Equal(t, before, fsys)
	})
	t.Run("no inputs", func(t *testing.T) {
		fsys := projectFS(t)
		before := maps.Clone(fsys)
		_, err := AddFigma(fsys, nil, FigmaOptions{Pass: "001"})
		require.Error(t, err)
		assert.Equal(t, before, fsys)
	})
	t.Run("existing label", func(t *testing.T) {
		fsys := projectFS(t)
		input := figmaInput(t, "existing")
		_, err := AddFigma(fsys, []FigmaInput{input}, FigmaOptions{Pass: "001"})
		require.NoError(t, err)
		before := maps.Clone(fsys)
		_, err = AddFigma(fsys, []FigmaInput{input}, FigmaOptions{Pass: "001"})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "already a frame")
		assert.Equal(t, before, fsys)
	})
}

func TestAddFigmaPreservesManifestOnWriteFailure(t *testing.T) {
	for writes := range 2 {
		fsys := projectFS(t)
		input := figmaInput(t, "design")
		remaining := writes
		_, err := AddFigma(failAfter{fsys, &remaining}, []FigmaInput{input}, FigmaOptions{Pass: "001"})
		assert.EqualError(t, err, "disk full")
		assert.NotContains(t, fsys, manifest)
	}
}
