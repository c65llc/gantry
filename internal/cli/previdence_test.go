// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package cli

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/c65llc/gantry/internal/fidelity"
	"github.com/c65llc/gantry/internal/project"
)

// prFS is fidelityFS with source files on each screen, a screen with no
// comp, and home's fidelity recorded.
func prFS(t *testing.T) project.MemFS {
	t.Helper()
	fsys := fidelityFS(t)
	fsys["docs/flows/screens.yaml"] = []byte(`screens:
  home:
    comp: comps/home.png
    fidelity: matched
    files: {ios: [ios/Home.swift]}
  plain:
    files: {ios: [ios/Plain.swift]}
  trip.detail:
    area: trip
    comp: {phone: comps/detail.html}
    files: {ios: [ios/Detail.swift]}
  trip.map:
    comp: comps/map.png
    files: {ios: [ios/Map.swift]}
`)
	return fsys
}

func prOut(t *testing.T, fsys project.MemFS, changed []string, o prEvidenceOpts) (int, string, string) {
	t.Helper()
	var out, errb bytes.Buffer
	o.Gate, o.Out = "fidelity", DefaultFidelityOut
	if o.Threshold == 0 {
		o.Threshold = 0.15
	}
	code := prEvidence(fsys, changed, o, &out, &errb)
	return code, out.String(), errb.String()
}

func TestPREvidenceTable(t *testing.T) {
	code, out, errs := prOut(t, prFS(t), []string{"ios/Home.swift", "ios/Detail.swift", "ios/Plain.swift", "comps/map.png", "README.md"}, prEvidenceOpts{})
	require.Equal(t, ExitOK, code, errs)
	lines := strings.Split(strings.TrimSpace(out), "\n")
	require.Len(t, lines, 8, out)
	assert.Equal(t, "Screens this change touches, captured in pass 001:", lines[0])
	assert.True(t, strings.HasPrefix(lines[4], "| `home` | ios | phone | `comps/home.png` | `001-ios-home-phone` | 0.000 (perceptual 0.000, structural 0.000) | within (threshold 0.15) | matched |"), lines[4])
	assert.Equal(t, "| `plain` |  |  | no comp |  |  |  |  |", lines[5])
	assert.Contains(t, lines[6], "| `trip.detail` | ios | phone | `comps/detail.png` | `001-ios-trip-detail-phone` |")
	assert.Contains(t, lines[6], "| over (threshold 0.15) | not judged |")
	assert.NotContains(t, out, "trip.map` | ios", "map has no capture")
	// trip.map's comp changed, and it has no capture.
	assert.Contains(t, out, "| `trip.map` |  |  |  | no capture compared |  | run `starboard capture --pass 001`, then `gantry fidelity` | not judged |")
}

func TestPREvidenceShowsWhatWasNotCompared(t *testing.T) {
	fsys := prFS(t)
	delete(fsys, "comps/home.png")
	code, out, errs := prOut(t, fsys, []string{"ios/Home.swift"}, prEvidenceOpts{})
	require.Equal(t, ExitOK, code, errs)
	assert.Contains(t, out, "| `home` | ios | phone |  | `001-ios-home-phone` |  | not compared: home's comp cannot be read:")
	assert.NotContains(t, out, "no capture compared", "the capture exists; only its comparison failed")
}

func TestPREvidenceTouchedThroughARenderedComp(t *testing.T) {
	code, out, errs := prOut(t, prFS(t), []string{"comps/detail.png"}, prEvidenceOpts{})
	require.Equal(t, ExitOK, code, errs)
	assert.Contains(t, out, "| `trip.detail` | ios | phone |", "detail.html is compared through detail.png")
}

func TestPREvidenceShowsCapturesWithoutAComp(t *testing.T) {
	fsys := prFS(t)
	code, _, errs := add(fsys, atHead(sha1, false), []addInput{{"tab.png", screenPNG(t, false)}}, nil, addOpts{
		platform: "ios", appearance: "light", pass: "001", device: "tablet", app: "tasks",
		label: fidelity.Label("001", "ios", "trip.detail", "tablet"),
	})
	require.Equal(t, ExitOK, code, errs)
	code, out, errs := prOut(t, fsys, []string{"ios/Detail.swift"}, prEvidenceOpts{})
	require.Equal(t, ExitOK, code, errs)
	assert.Contains(t, out, "| `trip.detail` | ios | phone | `comps/detail.png` |")
	assert.Contains(t, out, "| `trip.detail` | ios | tablet |  | `001-ios-trip-detail-tablet` |  | not compared: trip.detail has no comp for tablet |")
}

func TestPREvidenceNeedsTheRegistry(t *testing.T) {
	for name, edit := range map[string]func(project.MemFS){
		"malformed screens": func(f project.MemFS) { f["docs/flows/screens.yaml"] = []byte("screens: [\n") },
		"no starboard":      func(f project.MemFS) { delete(f, "starboard.yaml") },
	} {
		t.Run(name, func(t *testing.T) {
			fsys := prFS(t)
			edit(fsys)
			code, out, errs := prOut(t, fsys, []string{"ios/Home.swift"}, prEvidenceOpts{})
			assert.Equal(t, ExitFindings, code)
			assert.Empty(t, out)
			assert.Contains(t, errs, "no Starboard screens registry was read")
		})
	}
}

func TestPREvidenceLinks(t *testing.T) {
	_, out, _ := prOut(t, prFS(t), []string{"ios/Home.swift"}, prEvidenceOpts{linkBase: "https://example.test/blob/abc/"})
	assert.Contains(t, out, "[comps/home.png](https://example.test/blob/abc/comps/home.png)")
	assert.Contains(t, out, "[001-ios-home-phone](https://example.test/blob/abc/docs/design/evidence/blobs/")
}

func TestPREvidenceNothingTouched(t *testing.T) {
	code, out, _ := prOut(t, prFS(t), []string{"README.md"}, prEvidenceOpts{})
	assert.Equal(t, ExitOK, code)
	assert.Equal(t, "This change touches no screen's files.\n", out)
}

func TestPREvidenceErrors(t *testing.T) {
	code, _, errs := prOut(t, prFS(t), nil, prEvidenceOpts{Options: prPass("009")})
	assert.Equal(t, ExitUsage, code)
	assert.Contains(t, errs, "no pass 009")

	bare := project.MemFS{"gantry.yaml": []byte(evidenceConfig), "docs/design/rulings/.gitkeep": nil, "starboard.yaml": []byte("version: 1\n"),
		"docs/flows/screens.yaml": []byte("screens:\n  home:\n    comp: c.png\n    files: {ios: [a.swift]}\n")}
	code, out, errs := prOut(t, bare, []string{"a.swift"}, prEvidenceOpts{})
	require.Equal(t, ExitOK, code, errs)
	assert.Contains(t, out, "captured in pass (none)")
	assert.Contains(t, out, "record a pass with `gantry new pass`")

	code, _, _ = prOut(t, project.MemFS{}, nil, prEvidenceOpts{})
	assert.Equal(t, ExitUsage, code)
}

func TestRunPREvidence(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	dir := onDisk(t, prFS(t))
	g := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.test", "-c", "commit.gpgsign=false"}, args...)...) //nolint:gosec // G204: git with the test's own arguments
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		require.NoError(t, err, string(out))
	}
	g("init", "-q", "-b", "main")
	g("add", ".")
	g("commit", "-q", "-m", "one")
	g("checkout", "-q", "-b", "side")
	require.NoError(t, writeFileIn(dir, "ios/Home.swift", "struct Home {}\n"))
	g("add", ".")

	var out, errb bytes.Buffer
	code := Run([]string{"--dir", dir, "pr-evidence", "--base", "main", "--threshold", "0.2"}, strings.NewReader(""), &out, &errb)
	require.Equal(t, ExitOK, code, errb.String())
	assert.Contains(t, out.String(), "| `home` | ios | phone |")
	assert.Contains(t, out.String(), "within (threshold 0.20)")

	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"pr-evidence"}, "--base is required"},
		{[]string{"pr-evidence", "x"}, "takes no arguments"},
		{[]string{"pr-evidence", "--base", "main", "--threshold", "7"}, "--threshold must be a number"},
		{[]string{"pr-evidence", "--base", "nope/nope"}, "nope/nope"},
	} {
		out.Reset()
		errb.Reset()
		code = Run(append([]string{"--dir", dir}, tc.args...), strings.NewReader(""), &out, &errb)
		assert.NotEqual(t, ExitOK, code, tc.args)
		assert.Contains(t, errb.String(), tc.want, tc.args)
	}
}

func prPass(pass string) fidelity.Options { return fidelity.Options{Pass: pass} }

// writeFileIn writes data to the slash path name under dir.
func writeFileIn(dir, name, data string) error {
	full := filepath.Join(dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
		return err
	}
	return os.WriteFile(full, []byte(data), 0o600)
}
