// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package capture

import (
	"bytes"
	"fmt"
	"image/png"
	"slices"
	"strings"

	"github.com/c65llc/gantry/internal/evidence"
	"github.com/c65llc/gantry/internal/project"
	"github.com/c65llc/gantry/internal/records"
)

// MaxFigmaBytes bounds a rendered PNG before decoding it.
const MaxFigmaBytes = 32 << 20

// MaxFigmaPixels bounds decoded images even when their PNG is small.
const MaxFigmaPixels = 32 << 20

// FigmaInput is a validated render candidate and its pinned design identity.
// Each input has its own required kebab-case evidence label.
type FigmaInput struct {
	Label      string
	Data       []byte
	Provenance records.FigmaProvenance
}

// FigmaOptions describe the design pass, optional appearance and note.
type FigmaOptions struct {
	Pass, Appearance, Note string
}

// AddFigma records a batch of PNG renders without capture or Git metadata.
// All candidates, their labels, context and the resulting manifest are
// checked before any bytes are written. Invalid inputs return InvalidError;
// storage and unreadable project errors retain their original cause.
func AddFigma(w project.WriteFS, inputs []FigmaInput, options FigmaOptions) (Result, error) {
	st, bad, err := loadStage(w)
	if err != nil {
		return Result{}, err
	}
	if options.Pass == "" {
		bad = append(bad, Problem{UnknownPass, "", "a Figma render requires a pass; supply --pass"})
	} else if _, ok := st.p.Passes[options.Pass]; !ok {
		bad = append(bad, Problem{UnknownPass, options.Pass, st.p.NoPass(options.Pass)})
	}
	if options.Appearance != "" && !slices.Contains(st.p.Config.Appearances, options.Appearance) {
		bad = append(bad, Problem{UnknownAppearance, options.Appearance, fmt.Sprintf(
			"appearance %s is not one of gantry.yaml's appearances (%s)",
			options.Appearance, strings.Join(st.p.Config.Appearances, ", "))})
	}
	if len(inputs) == 0 {
		bad = append(bad, Problem{InvalidFigma, "", "no Figma render to record; supply at least one node"})
	}
	for _, input := range inputs {
		frame, problem := describeFigma(input, options)
		if problem != nil {
			bad = append(bad, *problem)
			continue
		}
		if problem := st.addFrame(frame, input.Data); problem != nil {
			bad = append(bad, *problem)
		}
	}
	if len(bad) > 0 {
		return Result{}, &InvalidError{bad}
	}
	data, err := appendFrames(st.manifest, st.p.Sources[st.manifest], st.added, st.p.Config)
	if err != nil {
		return Result{}, err
	}
	// Validate the entire canonical document, including the pinned
	// provenance, before writing any blobs.
	if _, diagnostics := records.ParseManifest(st.manifest, data); len(diagnostics) > 0 {
		return Result{}, &InvalidError{[]Problem{{InvalidFigma, "", fmt.Sprintf(
			"figma manifest: %s; correct the design evidence and retry", diagnostics[0].Message)}}}
	}
	return writeStaged(w, st, newResult(st), data)
}

func describeFigma(input FigmaInput, options FigmaOptions) (records.Frame, *Problem) {
	problem := func(message string) (records.Frame, *Problem) {
		return records.Frame{}, &Problem{InvalidFigma, input.Label, fmt.Sprintf("figma frame %q: %s", input.Label, message)}
	}
	if len(input.Data) > MaxFigmaBytes {
		return problem("PNG exceeds 32 MiB; reduce the render scale and retry")
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(input.Data))
	if err != nil {
		return problem(fmt.Sprintf("invalid PNG (%s); render the node again", err))
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > MaxFigmaPixels/cfg.Height {
		return problem("PNG exceeds 32 megapixels; reduce the render scale and retry")
	}
	if _, err := png.Decode(bytes.NewReader(input.Data)); err != nil {
		return problem(fmt.Sprintf("incomplete PNG (%s); render the node again", err))
	}
	sha, size, _ := evidence.Hash(bytes.NewReader(input.Data))
	return records.Frame{
		ID: input.Label, SHA256: sha, Bytes: size, MIME: "image/png",
		Width: cfg.Width, Height: cfg.Height,
		Source: "figma", Figma: &input.Provenance,
		Pass: options.Pass, Appearance: options.Appearance, Note: options.Note,
	}, nil
}
