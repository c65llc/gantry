// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package cli

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/c65llc/gantry/internal/gate"
)

func TestFidelityShouldCompareCommittedFigmaCompPNGsThroughTheFilesystemCLI(t *testing.T) {
	files := fidelityFS(t)
	source := []byte(`screens:
  home:
    comp:
      phone:
        figma: https://www.figma.com/design/ExampleKey/Plans?node-id=1-2
        file: comps/home.png
        version: "opaque-version"
  trip.detail:
    comp: {phone: comps/detail.png}
`)
	files["docs/flows/screens.yaml"] = source
	files["comps/detail.png"] = screenPNG(t, true)
	directory := onDisk(t, files)
	compare := func() (int, gate.Report) {
		var output, errors bytes.Buffer
		code := Run([]string{"--dir", directory, "fidelity", "--pass", "001", "--out", "shots"}, strings.NewReader(""), &output, &errors)
		require.Empty(t, errors.String())
		var report gate.Report
		require.NoError(t, json.Unmarshal(output.Bytes(), &report), output.String())
		return code, report
	}
	code, report := compare()
	require.Equal(t, ExitOK, code)
	assert.Empty(t, report.Findings)
	assert.Equal(t, 2, report.Scanned.Items)
	assert.FileExists(t, filepath.Join(directory, "shots", "001-ios-home-phone.png"))
	require.NoError(t, os.WriteFile(filepath.Join(directory, "comps", "home.png"), screenPNG(t, true), 0o600))
	code, report = compare()
	assert.Equal(t, ExitFindings, code)
	require.Len(t, report.Findings, 1)
	assert.Contains(t, report.Findings[0].Message, "home")
	assert.Contains(t, report.Findings[0].Message, "drifts")
	reopened, err := fs.ReadFile(os.DirFS(directory), "docs/flows/screens.yaml")
	require.NoError(t, err)
	assert.Equal(t, source, reopened)
}
