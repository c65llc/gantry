// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package core_test

import (
	"bytes"
	"encoding/base64"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	. "github.com/c65llc/gantry/core" //nolint:revive // the tests read as core's own
	"github.com/c65llc/gantry/internal/capture"
	"github.com/c65llc/gantry/internal/cli"
)

const capManifest = "docs/design/evidence/manifest.yaml"

// capPDF is a PDF by its magic number, so it is stored as application/pdf.
const capPDF = "%PDF-1.4\n1 0 obj\n<< /Type /Catalog >>\nendobj\ntrailer\n<< /Root 1 0 R >>\n%%EOF\n"

func b64(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }

// capInputs are a PNG and a PDF, as a host passes them.
func capInputs(t *testing.T) []CaptureInput {
	t.Helper()
	return []CaptureInput{
		{Name: "shots/Home Screen.png", Data: b64(pngOf(t, 8, 5))},
		{Name: "spec.pdf", Data: b64(capPDF)},
	}
}

// capWrites is what the CLI changed in dir since before: every new or
// rewritten file, by path, with its bytes.
func capWrites(t *testing.T, dir string, before Files) map[string]string {
	t.Helper()
	out := map[string]string{}
	for name, data := range readTree(t, dir) {
		if strings.HasPrefix(name, ".git/") {
			continue
		}
		if old, ok := before[name]; !ok || old != data {
			out[name] = data
		}
	}
	return out
}

// cliAdd runs `gantry evidence add` in dir on files written under a second
// directory, and returns its stderr.
func cliAdd(t *testing.T, dir string, ins []CaptureInput, flags ...string) string {
	t.Helper()
	src := t.TempDir()
	args := []string{"--dir", dir, "evidence", "add"}
	args = append(args, flags...)
	for _, in := range ins {
		data, err := base64.StdEncoding.DecodeString(in.Data)
		require.NoError(t, err)
		p := filepath.Join(src, filepath.FromSlash(in.Name))
		require.NoError(t, os.MkdirAll(filepath.Dir(p), 0o750))
		require.NoError(t, os.WriteFile(p, data, 0o600))
		args = append(args, p)
	}
	var stdout, stderr bytes.Buffer
	code := cli.Run(args, strings.NewReader(""), &stdout, &stderr)
	require.Equal(t, cli.ExitOK, code, "%s%s", stdout.String(), stderr.String())
	return stderr.String()
}

// capSeedManifest is a manifest with comments and a frame, committed
// before the CLI and core add to it: both must keep what is there.
const capSeedManifest = "# Evidence for the tab bar.\nframes:\n  # the first capture\n  - id: old-shot\n    sha256: " +
	"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\n    bytes: 3\n    mime: image/png # keep me\n"

// TestCaptureMatchesCLI commits examples/reference-slice with a commented
// manifest, runs `gantry evidence add` on a PNG and a PDF and then on a
// second PNG, and checks each time that core.Capture, given the project
// before and the head the CLI read (commit and whether tracked files differ),
// returns the manifest text and the blob bytes the CLI wrote, the commit and
// dirty flag it stamped, and the warnings it gave, exactly. It does so on a
// clean tree, on a tree with a modified tracked file, and on a project whose
// .gitattributes does not store blobs through LFS.
func TestCaptureMatchesCLI(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	for _, tc := range []struct {
		name  string
		setup func(t *testing.T, dir string)
		dirty []bool // what the CLI sees at each round
		warn  bool
	}{
		// The first add rewrites a tracked file (the seeded manifest), so
		// the second sees a dirty tree.
		{"clean tree", func(*testing.T, string) {}, []bool{false, true}, false},
		{"dirty tracked file", func(t *testing.T, dir string) {
			require.NoError(t, os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("changed\n"), 0o600))
		}, []bool{true, true}, false},
		{"no LFS attributes", func(t *testing.T, dir string) {
			require.NoError(t, os.Remove(filepath.Join(dir, ".gitattributes")))
			git(t, dir, "commit", "-q", "-am", "drop attributes")
		}, []bool{false, true}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			seed := readTree(t, filepath.Join("..", "examples", "reference-slice"))
			seed[capManifest] = capSeedManifest
			seed["notes.txt"] = "base\n"
			dir := writeTree(t, seed)
			git(t, dir, "init", "-q", "-b", "main")
			git(t, dir, "add", ".")
			git(t, dir, "commit", "-q", "-m", "base")
			tc.setup(t, dir)
			commit := gitOut(t, dir, "rev-parse", "HEAD")
			before := readTree(t, dir)
			delete(before, ".git")

			opts := CaptureOptions{Platform: "ios", Appearance: "dark", Pass: "037", Device: "iPhone 17", App: "edit", Note: "a note"}
			flags := []string{"--platform", "ios", "--appearance", "dark", "--pass", "037", "--device", "iPhone 17", "--app", "edit", "--note", "a note"}
			for round, ins := range [][]CaptureInput{
				capInputs(t),
				{{Name: "second.png", Data: b64(pngOf(t, 3, 9))}},
			} {
				dirty := gitOut(t, dir, "status", "--porcelain", "--untracked-files=no") != ""
				require.Equal(t, tc.dirty[round], dirty, "the scenario is what it says, round %d", round)
				got, err := Capture(dropGit(before), ins, opts, Head{Commit: commit, Dirty: dirty})
				require.NoError(t, err, "round %d", round)
				cliWarn := cliAdd(t, dir, ins, flags...)
				want := capWrites(t, dir, before)

				assert.Equal(t, len(want), len(got.Files)+len(got.Blobs), "the same files, round %d", round)
				assert.Equal(t, want[capManifest], got.Files[capManifest], "the manifest text, round %d", round)
				assert.Contains(t, got.Files[capManifest], "# Evidence for the tab bar.\n", "comments kept")
				assert.Contains(t, got.Files[capManifest], "mime: image/png # keep me\n", "comments kept")
				assert.Len(t, got.Files, 1)
				assert.Len(t, got.Blobs, len(ins), "not vacuous")
				for name, enc := range got.Blobs {
					raw, err := base64.StdEncoding.DecodeString(enc)
					require.NoError(t, err)
					assert.Equal(t, want[name], string(raw), "blob %s, round %d", name, round)
				}
				wantWarn := []string{}
				if line := strings.TrimSpace(strings.ReplaceAll(cliWarn, "gantry: ", "")); line != "" {
					wantWarn = strings.Split(line, "\n")
				}
				assert.Equal(t, wantWarn, got.Warnings, "round %d", round)
				assert.Equal(t, tc.warn, len(wantWarn) > 0, "the scenario warns or not as it says")
				require.Len(t, got.Frames, len(ins))
				for _, fr := range got.Frames {
					assert.Equal(t, commit, fr.Commit)
					assert.Equal(t, dirty, fr.Dirty)
					assert.Equal(t, "pulled", fr.State)
					assert.Contains(t, want[capManifest], "id: "+fr.ID+"\n")
				}
				assert.Contains(t, want[capManifest], "dirty: "+strconv.FormatBool(dirty)+"\n", "the CLI stamped what the host passed")
				before = readTree(t, dir)
			}
		})
	}
}

// dropGit is f without the repository's own files.
func dropGit(f Files) Files {
	out := Files{}
	for name, data := range f {
		if !strings.HasPrefix(name, ".git/") {
			out[name] = data
		}
	}
	return out
}

// gitOut is the trimmed output of git in dir.
func gitOut(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...) //nolint:gosec // the test's own git arguments
	cmd.Dir = dir
	out, err := cmd.Output()
	require.NoError(t, err)
	return strings.TrimSpace(string(out))
}

func capProject(t *testing.T) Files {
	t.Helper()
	return readTree(t, filepath.Join("..", "examples", "reference-slice"))
}

func TestCaptureFramesAndWarnings(t *testing.T) {
	f := capProject(t)
	ins := []CaptureInput{{Name: "a.png", Data: b64(pngOf(t, 4, 2))}}
	res, err := Capture(f, ins, CaptureOptions{Platform: "web", Appearance: "light", Label: "home"}, Head{Commit: "abc123", Dirty: true})
	require.NoError(t, err)
	require.Len(t, res.Frames, 1)
	fr := res.Frames[0]
	assert.Equal(t, "home", fr.ID)
	assert.Equal(t, "image/png", fr.MIME)
	assert.Equal(t, [2]int{4, 2}, [2]int{fr.Width, fr.Height})
	assert.True(t, fr.Dirty)
	assert.Equal(t, "abc123", fr.Commit)
	assert.Contains(t, res.Files[capManifest], "dirty: true\n")
	assert.Empty(t, res.Warnings, "an LFS-tracked project warns of nothing")
	assert.NotNil(t, res.Warnings)

	// No commit: the frame carries none, and the result says so, as the CLI does outside a work tree.
	res, err = Capture(f, ins, CaptureOptions{Platform: "web", Appearance: "light"}, Head{})
	require.NoError(t, err)
	assert.Equal(t, []string{"not a git work tree; frames carry no commit"}, res.Warnings)
	assert.Contains(t, res.Files[capManifest], "commit: \"\"\n")

	// A project that stores blobs outside LFS gets the CLI's warning.
	delete(f, ".gitattributes")
	res, err = Capture(f, ins, CaptureOptions{Platform: "web", Appearance: "light"}, Head{Commit: "abc"})
	require.NoError(t, err)
	require.Len(t, res.Warnings, 1)
	assert.Contains(t, res.Warnings[0], `git lfs track "docs/design/evidence/blobs/**"`)
}

func TestCaptureDoesNotChangeItsInput(t *testing.T) {
	f := capProject(t)
	snapshot := map[string]string{}
	for k, v := range f {
		snapshot[k] = v
	}
	_, err := Capture(f, capInputs(t), CaptureOptions{Platform: "web", Appearance: "light"}, Head{Commit: "abc"})
	require.NoError(t, err)
	assert.Equal(t, Files(snapshot), f)
}

// TestCaptureDedupes: a blob the project already stores is not sent again,
// and the same bytes under two labels are one blob.
func TestCaptureDedupes(t *testing.T) {
	f := capProject(t)
	png := b64(pngOf(t, 6, 6))
	res, err := Capture(f, []CaptureInput{{Name: "a.png", Data: png}, {Name: "b.png", Data: png}},
		CaptureOptions{Platform: "web", Appearance: "light"}, Head{Commit: "c"})
	require.NoError(t, err)
	assert.Len(t, res.Frames, 2)
	assert.Len(t, res.Blobs, 1, "two frames, one blob")
	assert.Equal(t, res.Frames[0].SHA256, res.Frames[1].SHA256)

	// The host writes what came back; adding the same bytes again sends no blob.
	for name, data := range res.Files {
		f[name] = data
	}
	for name, enc := range res.Blobs {
		raw, err := base64.StdEncoding.DecodeString(enc)
		require.NoError(t, err)
		f[name] = string(raw)
	}
	again, err := Capture(f, []CaptureInput{{Name: "c.png", Data: png}}, CaptureOptions{Platform: "web", Appearance: "light"}, Head{Commit: "c"})
	require.NoError(t, err)
	assert.Empty(t, again.Blobs)
	assert.NotNil(t, again.Blobs)
	assert.Contains(t, again.Files[capManifest], "id: web-light-c\n")
	assert.Equal(t, "pulled", again.Frames[0].State)
}

func TestCaptureValidation(t *testing.T) {
	f := capProject(t)
	png := b64(pngOf(t, 2, 2))
	one := []CaptureInput{{Name: "a.png", Data: png}}
	ok := CaptureOptions{Platform: "web", Appearance: "light"}
	taken, err := Capture(f, one, CaptureOptions{Platform: "web", Appearance: "light", Label: "taken"}, Head{Commit: "c"})
	require.NoError(t, err)
	withTaken := Files{}
	for k, v := range f {
		withTaken[k] = v
	}
	withTaken[capManifest] = taken.Files[capManifest]

	for _, tc := range []struct {
		name   string
		files  Files
		inputs []CaptureInput
		opts   CaptureOptions
		want   []string
	}{
		{"no inputs", f, nil, ok, []string{"capture takes one or more files"}},
		{"no platform", f, one, CaptureOptions{Appearance: "light"}, []string{"platform and appearance are required"}},
		{"no appearance", f, one, CaptureOptions{Platform: "web"}, []string{"platform and appearance are required"}},
		{"label with two files", f, []CaptureInput{one[0], one[0]}, CaptureOptions{Platform: "web", Appearance: "light", Label: "x"},
			[]string{"label names one frame; it cannot be given with 2 files"}},
		{"bad base64", f, []CaptureInput{{Name: "a.png", Data: "!!"}}, ok, []string{"cannot read a.png: the data is not base64"}},
		{"empty file", f, []CaptureInput{{Name: "a.png", Data: ""}}, ok, []string{"cannot read a.png: the file is empty"}},
		{"over 64 MiB", f, []CaptureInput{{Name: "big.png", Data: base64.StdEncoding.EncodeToString(make([]byte, capture.MaxBytes+1))}}, ok,
			[]string{"cannot read big.png: the file is larger than 64 MiB, the most gantry_evidence_add records"}},
		{"unknown platform", f, one, CaptureOptions{Platform: "beos", Appearance: "light"}, []string{"no platform beos in gantry.yaml"}},
		{"unknown appearance", f, one, CaptureOptions{Platform: "web", Appearance: "sepia"},
			[]string{"appearance sepia is not one of gantry.yaml's appearances (light, dark)"}},
		{"unknown pass", f, one, CaptureOptions{Platform: "web", Appearance: "light", Pass: "999"}, []string{"no pass 999"}},
		{"unknown app", f, one, CaptureOptions{Platform: "web", Appearance: "light", App: "nope"}, []string{"no app nope in gantry.yaml"}},
		{"label not kebab", f, one, CaptureOptions{Platform: "web", Appearance: "light", Label: "Not Kebab"},
			[]string{`label "Not Kebab" is not kebab-case (lower-case words joined by -)`}},
		{"label taken", withTaken, one, CaptureOptions{Platform: "web", Appearance: "light", Label: "taken"}, []string{"label taken is already a frame; give this one another label"}},
		{"every problem at once", f, one, CaptureOptions{Platform: "beos", Appearance: "sepia", Pass: "999"},
			[]string{
				"no platform beos in gantry.yaml",
				"appearance sepia is not one of gantry.yaml's appearances (light, dark)",
				"no pass 999",
			}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res, err := Capture(tc.files, tc.inputs, tc.opts, Head{Commit: "c"})
			var ce *CaptureError
			require.ErrorAs(t, err, &ce)
			assert.Equal(t, tc.want, ce.Problems)
			assert.Equal(t, strings.Join(tc.want, "; "), err.Error())
			assert.Equal(t, CaptureResult{}, res)
		})
	}
}

func TestCaptureProjectErrors(t *testing.T) {
	ins := []CaptureInput{{Name: "a.png", Data: b64(pngOf(t, 2, 2))}}
	ok := CaptureOptions{Platform: "web", Appearance: "light"}

	_, err := Capture(Files{}, ins, ok, Head{})
	assert.ErrorIs(t, err, ErrNoProject)

	_, err = Capture(Files{"gantry.yaml": "version: [\n"}, ins, ok, Head{})
	assert.True(t, errors.Is(err, ErrCaptureNotLoaded), "%v", err)

	_, err = Capture(Files{"/abs": "x"}, ins, ok, Head{})
	assert.ErrorIs(t, err, ErrInvalidPath)

	f := capProject(t)
	f[capManifest] = "frames: [\n"
	_, err = Capture(f, ins, ok, Head{Commit: "c"})
	var ce *CaptureError
	require.ErrorAs(t, err, &ce)
	assert.Contains(t, ce.Problems[0], capManifest+" does not load")
	assert.Contains(t, ce.Problems[0], "fix it with gantry lint first")
}

// TestCaptureSizeCapIsExact: a file of exactly 64 MiB is accepted, and a
// huge base64 string is refused without being decoded.
func TestCaptureSizeCapIsExact(t *testing.T) {
	f := capProject(t)
	ok := CaptureOptions{Platform: "web", Appearance: "light"}
	atCap := base64.StdEncoding.EncodeToString(make([]byte, capture.MaxBytes))
	res, err := Capture(f, []CaptureInput{{Name: "a.bin", Data: atCap}}, ok, Head{Commit: "c"})
	require.NoError(t, err)
	assert.Len(t, res.Blobs, 1)

	_, err = Capture(f, []CaptureInput{{Name: "a.bin", Data: strings.Repeat("A", capture.MaxBytes*2)}}, ok, Head{Commit: "c"})
	var ce *CaptureError
	require.ErrorAs(t, err, &ce)
	assert.Contains(t, ce.Problems[0], "larger than 64 MiB")
}
