// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"math"
	"slices"
	"strconv"

	"github.com/c65llc/gantry/internal/capture"
	"github.com/c65llc/gantry/internal/figmaclient"
	"github.com/c65llc/gantry/internal/hostexec"
	"github.com/c65llc/gantry/internal/osfs"
	"github.com/c65llc/gantry/internal/project"
	"github.com/c65llc/gantry/internal/records"
	"github.com/c65llc/gantry/internal/refs"
)

const (
	maxFigmaFrameBatch = 100
	maxFigmaBatchBytes = 128 << 20
)

type figmaAddOptions struct {
	pass, appearance, note string
	labels                 []string
	scale                  float64
}

type figmaRenderer interface {
	FileMetadata(context.Context, string) (figmaclient.Metadata, error)
	RenderImages(context.Context, []string, string, float64) (map[string]figmaclient.RenderedImage, error)
}

type figmaDownloader interface {
	Download(context.Context, figmaclient.RenderedImage) ([]byte, error)
}

func runEvidenceAddFigma(inv *invocation) int {
	options := figmaAddOptions{
		pass: inv.value("pass"), appearance: inv.value("appearance"), note: inv.value("note"),
		labels: *inv.lists["label"], scale: 2,
	}
	if text := inv.value("scale"); text != "" {
		var err error
		options.scale, err = strconv.ParseFloat(text, 64)
		if err != nil {
			return inv.usageError("Figma PNG scale must be a number between 0.01 and 4")
		}
	}
	if err := checkFigmaOptions(inv.args, options); err != nil {
		return inv.usageError("%s", err)
	}
	root, err := osfs.FindRoot(inv.dir)
	if err != nil {
		return inv.fail(err)
	}
	dir, err := osfs.Open(root)
	if err != nil {
		return inv.fail(err)
	}
	defer func() { _ = dir.Close() }()
	client, err := figmaclient.New(hostexec.FigmaToken(), nil)
	if err != nil {
		return inv.fail(err)
	}
	return addFigmaEvidence(context.Background(), dir, client, figmaclient.NewPNGDownloader(), inv.args, options, inv.stdout, inv.stderr)
}

func checkFigmaOptions(addresses []string, options figmaAddOptions) error {
	if len(addresses) == 0 || len(addresses) > maxFigmaFrameBatch {
		return fmt.Errorf("evidence add-figma takes 1 to %d nodes; supply a bounded batch", maxFigmaFrameBatch)
	}
	if options.pass == "" {
		return errors.New("--pass is required for design evidence")
	}
	if len(options.labels) != len(addresses) {
		return errors.New("supply one --label for each Figma node in the same order")
	}
	if math.IsNaN(options.scale) || math.IsInf(options.scale, 0) || options.scale < 0.01 || options.scale > 4 {
		return errors.New("the Figma PNG scale must be finite and between 0.01 and 4")
	}
	return nil
}

func addFigmaEvidence(ctx context.Context, fsys project.WriteFS, renderer figmaRenderer, downloader figmaDownloader, addresses []string, options figmaAddOptions, stdout, stderr io.Writer) int {
	if err := checkFigmaOptions(addresses, options); err != nil {
		_, _ = fmt.Fprintf(stderr, "gantry: %s\n", err)
		return ExitUsage
	}
	inputs, err := collectFigmaRenders(ctx, renderer, downloader, addresses, options)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "gantry: %v\n", err)
		return ExitFindings
	}
	result, err := capture.AddFigma(fsys, inputs, capture.FigmaOptions{
		Pass: options.pass, Appearance: options.appearance, Note: options.note,
	})
	var invalid *capture.InvalidError
	switch {
	case errors.Is(err, capture.ErrNotLoaded):
		_, _ = fmt.Fprintf(stderr, "gantry: %v\n", err)
		return ExitFindings
	case errors.As(err, &invalid):
		for _, problem := range invalid.Problems {
			_, _ = fmt.Fprintf(stderr, "gantry: %s\n", problem)
		}
		return ExitFindings
	case err != nil:
		_, _ = fmt.Fprintf(stderr, "gantry: %v\n", err)
		return ExitUsage
	}
	return printEvidenceResult(result, stdout, stderr)
}

func collectFigmaRenders(ctx context.Context, renderer figmaRenderer, downloader figmaDownloader, addresses []string, options figmaAddOptions) ([]capture.FigmaInput, error) {
	sources := make([]refs.FigmaAddress, len(addresses))
	groups := make(map[string][]refs.FigmaAddress)
	for i, address := range addresses {
		source, err := refs.ParseFigmaAddress(address)
		if err != nil {
			return nil, err
		}
		sources[i] = source
		groups[source.FileKey] = append(groups[source.FileKey], source)
	}
	// Batch per file and keep input label order separate from network grouping.
	rendered := make(map[refs.FigmaAddress]capture.FigmaInput, len(sources))
	bytesRead := 0
	for _, file := range slices.Sorted(maps.Keys(groups)) {
		batch := groups[file]
		citations := make([]string, len(batch))
		for i, address := range batch {
			citations[i] = address.Ref()
		}
		metadata, err := renderer.FileMetadata(ctx, citations[0])
		if err != nil {
			return nil, err
		}
		results, err := renderer.RenderImages(ctx, citations, metadata.Version, options.scale)
		if err != nil {
			return nil, err
		}
		for _, address := range batch {
			if _, found := rendered[address]; found {
				continue
			}
			data, err := downloader.Download(ctx, results[address.NodeID])
			if err != nil {
				return nil, err
			}
			bytesRead += len(data)
			if bytesRead > maxFigmaBatchBytes {
				return nil, errors.New("the Figma PNG batch exceeds 128 MiB; reduce the scale or select fewer nodes and retry")
			}
			rendered[address] = capture.FigmaInput{Data: data, Provenance: records.FigmaProvenance{
				File: address.FileKey, Node: address.NodeID, Version: metadata.Version, Scale: options.scale,
			}}
		}
	}
	inputs := make([]capture.FigmaInput, len(sources))
	for i, source := range sources {
		inputs[i] = rendered[source]
		inputs[i].Label = options.labels[i]
	}
	return inputs, nil
}
