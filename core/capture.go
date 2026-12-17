// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package core

import (
	"encoding/base64"
	"errors"
	"fmt"
	"path"
	"strings"

	"github.com/c65llc/gantry/internal/capture"
	"github.com/c65llc/gantry/internal/evidence"
	"github.com/c65llc/gantry/internal/project"
)

// CaptureInput is one file to record as evidence: Name is the file's name
// as the caller has it (only its base name and extension are used, to label
// the frame and, for a type its bytes do not give away, to guess its media
// type), and Data is its bytes, base64 encoded (standard alphabet).
type CaptureInput struct {
	Name string `json:"name"`
	Data string `json:"data"`
}

// CaptureOptions describe the frames, as the flags of `gantry evidence add`
// do. Platform and Appearance are required. Label names the frame, and
// with it only one input may be given; without it each frame is labelled
// <pass>-<platform>-<appearance>-<file stem>.
type CaptureOptions struct {
	Platform   string `json:"platform"`
	Appearance string `json:"appearance"`
	Pass       string `json:"pass"`
	Device     string `json:"device"`
	App        string `json:"app"`
	Label      string `json:"label"`
	Note       string `json:"note"`
	// Kind is frame (a screenshot, and what "" means), clip (a WebM, MP4
	// or GIF of a transition) or trace (animation timings, as JSON).
	Kind string `json:"kind,omitempty"`
}

// Head is the commit the frames are captured at, and whether tracked files
// differ from it, as the host read them from git. An empty Commit says the
// host has none (no work tree, or no commits yet): the frames then carry no
// commit, and the result warns, as the CLI does outside a work tree.
type Head struct {
	Commit string `json:"commit"`
	Dirty  bool   `json:"dirty"`
}

// CaptureResult is what a capture wrote, for the host to write: Files holds
// the text files, the evidence manifest, with its full new content; Blobs
// holds the new binary blobs, base64 encoded, by project-relative path (a
// blob already stored is not sent again). Frames are the new frames in
// input order, and Warnings what the CLI would warn of.
type CaptureResult struct {
	Files    map[string]string `json:"files"`
	Blobs    map[string]string `json:"blobs"`
	Frames   []Frame           `json:"frames"`
	Warnings []string          `json:"warnings"`
}

// CaptureError is a capture that was refused before anything was written:
// every problem found, each in the words the CLI uses for it. Its text is
// the problems joined with "; ", as the CLI's findings read on one line.
type CaptureError struct{ Problems []string }

func (e *CaptureError) Error() string { return strings.Join(e.Problems, "; ") }

// ErrCaptureNotLoaded is returned by Capture when gantry.yaml does not
// load; it is the CLI's own sentence, and lint says why.
var ErrCaptureNotLoaded = capture.ErrNotLoaded

// Capture is `gantry evidence add` as a pure function: it records each
// input as a frame in f. Each blob is stored once per hash under the
// content directory, and the evidence manifest is rewritten in its
// canonical form with the new frames added, its comments kept. The bytes
// are the CLI's: the same manifest text and blobs for the same inputs and
// head. Capture changes nothing it was given; the host writes Files and
// Blobs.
//
// Refusals are a *CaptureError (no inputs, a missing platform or
// appearance, a label with several files, a file that is not base64, empty or over 64 MiB, an
// unknown platform, appearance, pass or app, a label that is not kebab-case
// or is taken, an evidence manifest that does not load), ErrCaptureNotLoaded, ErrNoProject or
// ErrInvalidPath.
func Capture(f Files, inputs []CaptureInput, opts CaptureOptions, head Head) (CaptureResult, error) {
	if err := checkNames(f); err != nil {
		return CaptureResult{}, err
	}
	in, err := captureInputs(inputs, opts)
	if err != nil {
		return CaptureResult{}, err
	}
	fsys := project.MemFS{}
	for name, data := range f {
		fsys[name] = []byte(data)
	}
	res, err := capture.Add(fsys, func() (string, bool, error) {
		if head.Commit == "" {
			return "", false, evidence.ErrNotWorkTree
		}
		return head.Commit, head.Dirty, nil
	}, in, capture.Options{
		Platform: opts.Platform, Appearance: opts.Appearance, Pass: opts.Pass,
		Device: opts.Device, App: opts.App, Label: opts.Label, Note: opts.Note, Kind: opts.Kind,
	})
	var invalid *capture.InvalidError
	if errors.As(err, &invalid) {
		problems := make([]string, len(invalid.Problems))
		for i, p := range invalid.Problems {
			problems[i] = p.String()
		}
		return CaptureResult{}, &CaptureError{Problems: problems}
	}
	if err != nil {
		return CaptureResult{}, err
	}
	out := CaptureResult{Files: map[string]string{}, Blobs: map[string]string{}, Frames: []Frame{}, Warnings: res.Warnings}
	for _, name := range res.Written {
		if name == res.Manifest {
			out.Files[name] = string(fsys[name])
		} else {
			out.Blobs[name] = base64.StdEncoding.EncodeToString(fsys[name])
		}
	}
	content := path.Dir(path.Dir(res.Manifest))
	for _, fr := range res.Frames {
		out.Frames = append(out.Frames, frameOf(fsys, content, fr))
	}
	return out, nil
}

// captureInputs decodes the inputs and checks what `gantry evidence add`
// checks of its arguments before it reads the project.
func captureInputs(inputs []CaptureInput, o CaptureOptions) ([]capture.Input, error) {
	var bad []string
	if len(inputs) == 0 {
		bad = append(bad, "capture takes one or more files")
	}
	if o.Platform == "" || o.Appearance == "" {
		bad = append(bad, "platform and appearance are required")
	}
	if o.Label != "" && len(inputs) > 1 {
		bad = append(bad, fmt.Sprintf("label names one frame; it cannot be given with %d files", len(inputs)))
	}
	out := make([]capture.Input, 0, len(inputs))
	for _, x := range inputs {
		// The size is checked before decoding, so a hostile host cannot
		// make core allocate what it would refuse.
		if base64.StdEncoding.DecodedLen(len(x.Data)) > capture.MaxBytes+2 {
			bad = append(bad, fmt.Sprintf("cannot read %s: %s", x.Name, capture.ErrTooBig))
			continue
		}
		data, err := base64.StdEncoding.DecodeString(x.Data)
		switch {
		case err != nil:
			bad = append(bad, fmt.Sprintf("cannot read %s: the data is not base64", x.Name))
			continue
		case len(data) == 0:
			bad = append(bad, fmt.Sprintf("cannot read %s: the file is empty", x.Name))
			continue
		case len(data) > capture.MaxBytes:
			bad = append(bad, fmt.Sprintf("cannot read %s: %s", x.Name, capture.ErrTooBig))
			continue
		}
		out = append(out, capture.Input{Name: x.Name, Data: data})
	}
	if len(bad) > 0 {
		return nil, &CaptureError{Problems: bad}
	}
	return out, nil
}
