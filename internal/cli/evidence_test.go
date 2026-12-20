// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/c65llc/gantry/core"
	"github.com/c65llc/gantry/internal/evidence"
	"github.com/c65llc/gantry/internal/hostexec"
	"github.com/c65llc/gantry/internal/project"
	"github.com/c65llc/gantry/internal/records"
)

const evidenceConfig = "version: 1\nplatforms:\n  ios: {}\n  web: {}\nappearances: [light, dark]\napps: [tasks]\nevidence:\n  store: { backend: lfs }\n"

const lfsAttrs = "docs/design/evidence/blobs/** filter=lfs diff=lfs merge=lfs -text\n"

const manifestPath = "docs/design/evidence/manifest.yaml"

// tinyPNG is a 2x3 PNG, built by the encoder so that no binary is checked in.
func tinyPNG(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	require.NoError(t, png.Encode(&b, image.NewGray(image.Rect(0, 0, 2, 3))))
	return b.Bytes()
}

func atHead(sha string, dirty bool) headFunc {
	return func() (string, bool, error) { return sha, dirty, nil }
}

const sha1 = "0123456789abcdef0123456789abcdef01234567"

func evidenceFS(t *testing.T) project.MemFS {
	t.Helper()
	fsys := project.MemFS{"gantry.yaml": []byte(evidenceConfig), ".gitattributes": []byte(lfsAttrs)}
	var out, errb bytes.Buffer
	require.Equal(t, ExitOK, newPass(fsys, "first", "First", "2026-01-02", &out, &errb), errb.String())
	return fsys
}

func add(fsys project.WriteFS, head headFunc, inputs []addInput, bad []string, o addOpts) (int, string, string) {
	var out, errb bytes.Buffer
	code := addEvidence(fsys, head, inputs, bad, o, &out, &errb)
	return code, out.String(), errb.String()
}

func TestAddWarnsWhenBlobsAreNotLFSTracked(t *testing.T) {
	fsys := evidenceFS(t)
	delete(fsys, ".gitattributes")
	code, out, errs := add(fsys, atHead(sha1, false), []addInput{{"a.png", tinyPNG(t)}}, nil,
		addOpts{platform: "ios", appearance: "dark", pass: "001", device: "d", app: "tasks"})
	require.Equal(t, ExitOK, code, errs)
	assert.NotContains(t, out, "Git LFS stores the blobs")
	assert.Contains(t, errs, "warning")
	assert.Contains(t, errs, `git lfs track "docs/design/evidence/blobs/**"`)
	assert.Contains(t, errs, "from the project directory")
}

func TestAddRecordsAFrame(t *testing.T) {
	fsys := evidenceFS(t)
	data := tinyPNG(t)
	code, out, errs := add(fsys, atHead(sha1, true), []addInput{{"shots/Home Screen.png", data}}, nil,
		addOpts{platform: "ios", appearance: "dark", pass: "001", device: "iPhone 17", app: "tasks", note: "a note"})
	require.Equal(t, ExitOK, code, errs)

	sha, n, err := evidence.Hash(bytes.NewReader(data))
	require.NoError(t, err)
	assert.EqualValues(t, len(data), n)

	id := "001-ios-dark-home-screen"
	assert.Contains(t, out, "added "+id+" ("+sha[:12]+", 2x3)\n")
	assert.Contains(t, out, "git add "+manifestPath)
	assert.Contains(t, out, "Git LFS stores the blobs")

	m, ds := records.ParseManifest(manifestPath, fsys[manifestPath])
	require.Empty(t, ds)
	require.Len(t, m.Frames, 1)
	f := m.Frames[0]
	assert.Equal(t, records.Frame{
		ID: id, SHA256: sha, Bytes: int64(len(data)), MIME: "image/png", Width: 2, Height: 3,
		Platform: "ios", Device: "iPhone 17", Appearance: "dark", App: "tasks", Pass: "001",
		Commit: sha1, Dirty: true, Note: "a note",
	}, f)
	assert.Equal(t, data, fsys[evidence.BlobPath("docs/design", f)])
	assert.Equal(t, "docs/design/evidence/blobs/"+sha[:2]+"/"+sha+".png", evidence.BlobPath("docs/design", f))

	// The manifest is in the form gantry fmt leaves it.
	assert.True(t, strings.HasPrefix(string(fsys[manifestPath]), "frames:\n  - id: "+id+"\n    sha256: "+sha+"\n"), string(fsys[manifestPath]))
	var fmtOut, fmtErr bytes.Buffer
	formatProject(fsys, true, &fmtOut, &fmtErr)
	assert.NotContains(t, fmtOut.String(), manifestPath, "gantry fmt would change the manifest")
}

func TestAddDedupesByHash(t *testing.T) {
	fsys := evidenceFS(t)
	data := tinyPNG(t)
	code, _, errs := add(fsys, atHead(sha1, false), []addInput{{"a.png", data}, {"b.png", data}}, nil,
		addOpts{platform: "web", appearance: "light"})
	require.Equal(t, ExitOK, code, errs)
	m, _ := records.ParseManifest(manifestPath, fsys[manifestPath])
	require.Len(t, m.Frames, 2)
	assert.Equal(t, m.Frames[0].SHA256, m.Frames[1].SHA256)
	var blobs int
	for name := range fsys {
		if strings.Contains(name, "/evidence/blobs/") {
			blobs++
		}
	}
	assert.Equal(t, 1, blobs, "one blob serves both frames")

	// Added again under another label, the bytes are not rewritten.
	n := 0
	counting := failAfter{fsys, &n}
	n = 1 // only the manifest may be written
	code, _, errs = add(counting, atHead(sha1, false), []addInput{{"c.png", data}}, nil, addOpts{platform: "web", appearance: "light", label: "c"})
	require.Equal(t, ExitOK, code, errs)
	m, _ = records.ParseManifest(manifestPath, fsys[manifestPath])
	assert.Len(t, m.Frames, 3)
}

func TestAddDuplicateLabel(t *testing.T) {
	fsys := evidenceFS(t)
	o := addOpts{platform: "web", appearance: "light", label: "home"}
	code, _, errs := add(fsys, atHead(sha1, false), []addInput{{"a.png", tinyPNG(t)}}, nil, o)
	require.Equal(t, ExitOK, code, errs)
	before := string(fsys[manifestPath])
	files := len(fsys)

	other := append(tinyPNG(t), 0) // different bytes: would be a new blob
	code, _, errs = add(fsys, atHead(sha1, false), []addInput{{"b.png", other}}, nil, o)
	assert.Equal(t, ExitFindings, code)
	assert.Contains(t, errs, "label home is already a frame")
	assert.Equal(t, before, string(fsys[manifestPath]))
	assert.Len(t, fsys, files, "no blob was written")

	// Two new files that name the same label clash with each other.
	code, _, errs = add(fsys, atHead(sha1, false), []addInput{{"x/s.png", other}, {"y/s.png", other}}, nil, addOpts{platform: "web", appearance: "light"})
	assert.Equal(t, ExitFindings, code)
	assert.Contains(t, errs, "label web-light-s is used by more than one file")
	assert.Equal(t, before, string(fsys[manifestPath]))
}

func TestAddValidation(t *testing.T) {
	data := tinyPNG(t)
	ok := addOpts{platform: "web", appearance: "light"}
	for name, tc := range map[string]struct {
		o    addOpts
		bad  []string
		want string
	}{
		"platform":   {addOpts{platform: "tv", appearance: "light"}, nil, "no platform tv"},
		"appearance": {addOpts{platform: "web", appearance: "sepia"}, nil, "appearance sepia is not one of gantry.yaml's appearances (light, dark)"},
		"pass":       {addOpts{platform: "web", appearance: "light", pass: "009"}, nil, "no pass 009"},
		"app":        {addOpts{platform: "web", appearance: "light", app: "nope"}, nil, "no app nope"},
		"label":      {addOpts{platform: "web", appearance: "light", label: "Not Kebab"}, nil, `label "Not Kebab" is not kebab-case`},
		"unreadable": {ok, []string{"cannot read missing.png: gone"}, "cannot read missing.png: gone"},
	} {
		t.Run(name, func(t *testing.T) {
			fsys := evidenceFS(t)
			files := len(fsys)
			code, out, errs := add(fsys, atHead(sha1, false), []addInput{{"a.png", data}}, tc.bad, tc.o)
			assert.Equal(t, ExitFindings, code)
			assert.Contains(t, errs, tc.want)
			assert.Empty(t, out)
			assert.Len(t, fsys, files, "nothing written")
		})
	}
}

func TestAddReportsEveryProblem(t *testing.T) {
	fsys := evidenceFS(t)
	code, _, errs := add(fsys, atHead(sha1, false), []addInput{{"a.png", tinyPNG(t)}}, nil, addOpts{platform: "tv", appearance: "sepia", app: "x"})
	assert.Equal(t, ExitFindings, code)
	assert.Equal(t, 3, strings.Count(errs, "gantry: "))
}

func TestAddUnknownTypeThenLint(t *testing.T) {
	fsys := evidenceFS(t)
	pdf := []byte("%PDF-1.4\n%fake\n")
	code, _, errs := add(fsys, atHead(sha1, false), []addInput{{"spec.pdf", pdf}}, nil, addOpts{platform: "web", appearance: "light", pass: "001"})
	require.Equal(t, ExitOK, code, errs)
	m, _ := records.ParseManifest(manifestPath, fsys[manifestPath])
	require.Len(t, m.Frames, 1)
	assert.Equal(t, "application/pdf", m.Frames[0].MIME)
	name := evidence.BlobPath("docs/design", m.Frames[0])
	assert.True(t, strings.HasSuffix(name, ".bin"), name)
	assert.Equal(t, pdf, fsys[name])

	var out, errb bytes.Buffer
	lintProject(fsys, "text", false, nil, &out, &errb)
	assert.Contains(t, out.String(), "evidence evidence-blob-missing: examined 1, findings 0\n")
	assert.Contains(t, out.String(), "evidence evidence-hash-mismatch: examined 0, findings 0\n")
	assert.NotContains(t, out.String(), "error evidence-blob-missing")
}

func TestAddWithoutAWorkTree(t *testing.T) {
	fsys := evidenceFS(t)
	notTree := func() (string, bool, error) { return "", false, hostexec.ErrNotWorkTree }
	code, _, errs := add(fsys, notTree, []addInput{{"a.png", tinyPNG(t)}}, nil, addOpts{platform: "web", appearance: "light"})
	require.Equal(t, ExitOK, code)
	assert.Equal(t, "gantry: not a git work tree; frames carry no commit\n", errs)
	assert.Contains(t, string(fsys[manifestPath]), "commit: \"\"\n")
	assert.Contains(t, string(fsys[manifestPath]), "dirty: false\n")
}

func TestAddKeepsManifestComments(t *testing.T) {
	fsys := evidenceFS(t)
	sha := strings.Repeat("a", 64)
	fsys[manifestPath] = []byte("# head comment\nframes:\n  # about old\n  - id: old\n    sha256: " + sha + "\n    bytes: 3\n    mime: image/png # trailing\n")
	code, _, errs := add(fsys, atHead(sha1, false), []addInput{{"a.png", tinyPNG(t)}}, nil, addOpts{platform: "web", appearance: "light", label: "zeta"})
	require.Equal(t, ExitOK, code, errs)
	got := string(fsys[manifestPath])
	want := "# head comment\nframes:\n  # about old\n  - id: old\n    sha256: " + sha + "\n    bytes: 3\n    mime: image/png # trailing\n"
	assert.True(t, strings.HasPrefix(got, "# head comment\nframes:\n  # about old\n"), got)
	assert.Contains(t, got, strings.TrimPrefix(want, "# head comment\nframes:\n"), "the old frame is as written")
	assert.Contains(t, got, "id: zeta\n")

	// An empty frames list takes a frame.
	for _, src := range []string{"frames: []\n", "# head\nframes: []\n"} {
		fsys := evidenceFS(t)
		fsys[manifestPath] = []byte(src)
		code, _, errs := add(fsys, atHead(sha1, false), []addInput{{"a.png", tinyPNG(t)}}, nil, addOpts{platform: "web", appearance: "light"})
		require.Equal(t, ExitOK, code, errs)
		m, ds := records.ParseManifest(manifestPath, fsys[manifestPath])
		require.Empty(t, ds, src)
		assert.Len(t, m.Frames, 1, src)
	}
}

func TestAddInAnUnbornRepo(t *testing.T) {
	fsys := evidenceFS(t)
	noCommits := func() (string, bool, error) { return "", false, hostexec.ErrNoCommits }
	code, _, errs := add(fsys, noCommits, []addInput{{"a.png", tinyPNG(t)}}, nil, addOpts{platform: "web", appearance: "light"})
	require.Equal(t, ExitOK, code)
	assert.Equal(t, "gantry: no commits yet; frames carry no commit\n", errs)
	assert.Contains(t, string(fsys[manifestPath]), "commit: \"\"\n")
}

func TestAddFailures(t *testing.T) {
	in := []addInput{{"a.png", tinyPNG(t)}}
	o := addOpts{platform: "web", appearance: "light"}

	code, _, errs := add(evidenceFS(t), func() (string, bool, error) { return "", false, errors.New("git broke") }, in, nil, o)
	assert.Equal(t, ExitUsage, code)
	assert.Contains(t, errs, "git broke")

	code, _, errs = add(project.MemFS{}, atHead(sha1, false), in, nil, o)
	assert.Equal(t, ExitUsage, code)
	assert.NotEmpty(t, errs)

	code, _, errs = add(project.MemFS{"gantry.yaml": []byte("version: [")}, atHead(sha1, false), in, nil, o)
	assert.Equal(t, ExitFindings, code)
	assert.Contains(t, errs, "gantry.yaml does not load")

	code, _, errs = add(brokenReads{evidenceFS(t)}, atHead(sha1, false), in, nil, o)
	assert.Equal(t, ExitUsage, code)
	assert.NotEmpty(t, errs)

	// A manifest that does not load is never overwritten.
	fsys := evidenceFS(t)
	fsys[manifestPath] = []byte("frames: 3\n")
	code, _, errs = add(fsys, atHead(sha1, false), in, nil, o)
	assert.Equal(t, ExitFindings, code)
	assert.Contains(t, errs, manifestPath+" does not load")
	assert.Equal(t, "frames: 3\n", string(fsys[manifestPath]))

	// The blob write fails, then the manifest write.
	for n := range 2 {
		fsys := evidenceFS(t)
		left := n
		code, _, errs = add(failAfter{fsys, &left}, atHead(sha1, false), in, nil, o)
		assert.Equal(t, ExitUsage, code, n)
		assert.NotEmpty(t, errs)
		assert.NotContains(t, fsys, manifestPath)
	}
}

func TestEvidenceAddCommand(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "gantry.yaml"), []byte(evidenceConfig), 0o600))
	shot := filepath.Join(dir, "shot.png")
	require.NoError(t, os.WriteFile(shot, tinyPNG(t), 0o600))

	for name, args := range map[string][]string{
		"no files":        {"--dir", dir, "evidence", "add", "--platform", "web", "--appearance", "light"},
		"no platform":     {"--dir", dir, "evidence", "add", shot, "--appearance", "light"},
		"label with many": {"--dir", dir, "evidence", "add", shot, shot, "--platform", "web", "--appearance", "light", "--label", "x"},
		"no project":      {"--dir", t.TempDir(), "evidence", "add", shot, "--platform", "web", "--appearance", "light"},
		"unknown subcmd":  {"--dir", dir, "evidence", "nope"},
		"missing subcmd":  {"--dir", dir, "evidence"},
		"platform twice":  {"--dir", dir, "evidence", "add", shot, "--platform", "web", "--platform", "ios", "--appearance", "light"},
	} {
		code, _, _ := run(args...)
		assert.Equal(t, ExitUsage, code, name)
	}

	code, _, errs := run("--dir", dir, "evidence", "add", filepath.Join(dir, "gone.png"), "--platform", "web", "--appearance", "light")
	assert.Equal(t, ExitFindings, code)
	assert.Contains(t, errs, "cannot read")
	assert.NoFileExists(t, filepath.Join(dir, "docs"))

	code, out, errs := run("--dir", dir, "evidence", "add", shot, "--platform", "web", "--appearance", "light", "--label", "home")
	require.Equal(t, ExitOK, code, errs)
	assert.Contains(t, out, "added home (")
	assert.Contains(t, errs, "not a git work tree")
	got, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(manifestPath))) //nolint:gosec // G304: a test reads its own temp directory
	require.NoError(t, err)
	assert.Contains(t, string(got), "id: home\n")
}

func TestEvidenceAddRefusesAnEscapingSymlink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need privileges on Windows")
	}
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "gantry.yaml"), []byte(evidenceConfig), 0o600))
	outside := filepath.Join(t.TempDir(), "secret.png")
	require.NoError(t, os.WriteFile(outside, tinyPNG(t), 0o600))
	sub := filepath.Join(dir, "shots")
	require.NoError(t, os.Mkdir(sub, 0o750))
	link := filepath.Join(sub, "link.png")
	require.NoError(t, os.Symlink(outside, link))

	code, _, errs := run("--dir", dir, "evidence", "add", link, "--platform", "web", "--appearance", "light")
	assert.Equal(t, ExitFindings, code)
	assert.Contains(t, errs, "cannot read")
	assert.NoFileExists(t, filepath.Join(dir, filepath.FromSlash(manifestPath)))
}

// framesFS is evidenceFS with one pulled PNG frame "a" (pass 001, ios/dark)
// and returns the frame's blob path.
func framesFS(t *testing.T) (project.MemFS, string) {
	t.Helper()
	fsys := evidenceFS(t)
	code, _, errs := add(fsys, atHead(sha1, false), []addInput{{"a.png", tinyPNG(t)}}, nil,
		addOpts{platform: "ios", appearance: "dark", pass: "001", label: "a"})
	require.Equal(t, ExitOK, code, errs)
	m, _ := records.ParseManifest(manifestPath, fsys[manifestPath])
	return fsys, evidence.BlobPath("docs/design", m.Frames[0])
}

func pointerFor(oid string, size int) []byte {
	return []byte("version https://git-lfs.github.com/spec/v1\noid sha256:" + oid + "\nsize " + strconv.Itoa(size) + "\n")
}

func TestLsTextAndJSON(t *testing.T) {
	fsys, blob := framesFS(t)
	var out, errb bytes.Buffer
	require.Equal(t, ExitOK, listEvidence(fsys, "", false, &out, &errb), errb.String())
	assert.Equal(t, "a  pulled  ios/dark  001  2x3\n", out.String())

	fsys[blob] = pointerFor(strings.Repeat("a", 64), 5)
	out.Reset()
	require.Equal(t, ExitOK, listEvidence(fsys, "001", true, &out, &errb))
	var got []core.Frame
	require.NoError(t, json.Unmarshal(out.Bytes(), &got))
	require.Len(t, got, 1)
	assert.Equal(t, "pointer", got[0].State)
	assert.Equal(t, "a", got[0].ID)
	assert.Contains(t, out.String(), `"sha256"`)

	delete(fsys, blob)
	out.Reset()
	require.Equal(t, ExitOK, listEvidence(fsys, "", false, &out, &errb))
	assert.Contains(t, out.String(), "a  missing  ")
}

func TestLsEmptyAndErrors(t *testing.T) {
	fsys := evidenceFS(t)
	var out, errb bytes.Buffer
	require.Equal(t, ExitOK, listEvidence(fsys, "", false, &out, &errb))
	assert.Empty(t, out.String())
	require.Equal(t, ExitOK, listEvidence(fsys, "", true, &out, &errb))
	assert.Equal(t, "[]\n", out.String())

	assert.Equal(t, ExitFindings, listEvidence(fsys, "nope", false, &out, &errb))
	assert.Contains(t, errb.String(), "no pass nope")

	errb.Reset()
	assert.Equal(t, ExitFindings, listEvidence(project.MemFS{"gantry.yaml": []byte(":\n- [")}, "", false, &out, &errb))
	assert.Contains(t, errb.String(), "does not load")
	assert.Equal(t, ExitUsage, listEvidence(project.MemFS{}, "", false, &out, &errb))
}

// failingBlobs fails to open anything under blobs/.
type failingBlobs struct{ project.MemFS }

func (f failingBlobs) Open(name string) (fs.File, error) {
	if strings.Contains(name, "/blobs/") {
		return nil, errors.New("disk on fire")
	}
	return f.MemFS.Open(name)
}

func TestLsUnreadableBlob(t *testing.T) {
	fsys, _ := framesFS(t)
	var out, errb bytes.Buffer
	assert.Equal(t, ExitUsage, listEvidence(failingBlobs{fsys}, "", false, &out, &errb))
	assert.Contains(t, errb.String(), "frame a")
	errb.Reset()
	assert.Equal(t, ExitUsage, pullEvidence(failingBlobs{fsys}, "", nil, nil, &out, &errb))
	assert.Contains(t, errb.String(), "frame a")
}

func verify(fsys fs.FS, pass, form string) (int, string, string) {
	var out, errb bytes.Buffer
	code := verifyEvidence(fsys, pass, form, &out, &errb)
	return code, out.String(), errb.String()
}

func TestVerifyCleanPulled(t *testing.T) {
	fsys, _ := framesFS(t)
	code, out, errs := verify(fsys, "", "text")
	require.Equal(t, ExitOK, code, errs+out)
	assert.Contains(t, out, "verify")
	assert.Contains(t, out, "verified 1 pulled, 0 not pulled\n")
}

func TestVerifyDetectsATamperedPulledFile(t *testing.T) {
	fsys, blob := framesFS(t)
	fsys[blob] = []byte("other bytes")
	code, out, _ := verify(fsys, "", "text")
	assert.Equal(t, ExitFindings, code)
	assert.Contains(t, out, "evidence-hash-mismatch")
	assert.Contains(t, out, "frame a")
	assert.Contains(t, out, "verified 1 pulled, 0 not pulled")
}

func TestVerifyCountsPointers(t *testing.T) {
	fsys, blob := framesFS(t)
	m, _ := records.ParseManifest(manifestPath, fsys[manifestPath])
	fsys[blob] = pointerFor(m.Frames[0].SHA256, int(m.Frames[0].Bytes))
	code, out, errs := verify(fsys, "", "text")
	require.Equal(t, ExitOK, code, errs+out)
	assert.Contains(t, out, "verified 0 pulled, 1 not pulled\n")

	fsys[blob] = pointerFor(strings.Repeat("b", 64), 1)
	code, out, _ = verify(fsys, "", "text")
	assert.Equal(t, ExitFindings, code)
	assert.Contains(t, out, "evidence-hash-mismatch")
	assert.Contains(t, out, "oid")
}

func TestVerifyHonoursTheNotPulledSeverity(t *testing.T) {
	fsys, blob := framesFS(t)
	m, _ := records.ParseManifest(manifestPath, fsys[manifestPath])
	fsys[blob] = pointerFor(m.Frames[0].SHA256, int(m.Frames[0].Bytes))
	code, out, errs := verify(fsys, "", "text")
	require.Equal(t, ExitOK, code, errs+out)
	assert.Contains(t, out, "evidence-not-pulled")

	cfg := string(fsys["gantry.yaml"])
	fsys["gantry.yaml"] = []byte(cfg + "lint:\n  rules:\n    evidence-not-pulled: off\n")
	code, out, errs = verify(fsys, "", "text")
	require.Equal(t, ExitOK, code, errs+out)
	assert.NotContains(t, out, "evidence-not-pulled")
	assert.Contains(t, out, "verified 0 pulled, 1 not pulled\n")

	fsys["gantry.yaml"] = []byte(cfg + "lint:\n  rules:\n    evidence-not-pulled: warn\n")
	code, out, errs = verify(fsys, "", "text")
	require.Equal(t, ExitOK, code, errs+out)
	assert.Contains(t, out, "warning")
	assert.Contains(t, out, "evidence-not-pulled")

	fsys["gantry.yaml"] = []byte(cfg + "lint:\n  rules:\n    evidence-not-pulled: error\n")
	code, out, _ = verify(fsys, "", "text")
	assert.Equal(t, ExitFindings, code, out)
	assert.Contains(t, out, "1 error")
}

func TestAddOfAnAlreadyStoredBlobClaimsNoLFS(t *testing.T) {
	fsys := evidenceFS(t)
	o := addOpts{platform: "ios", appearance: "dark", pass: "001", device: "d", app: "tasks"}
	data := tinyPNG(t)
	code, _, errs := add(fsys, atHead(sha1, false), []addInput{{"a.png", data}}, nil, o)
	require.Equal(t, ExitOK, code, errs)
	code, out, errs := add(fsys, atHead(sha1, false), []addInput{{"b.png", data}}, nil, o)
	require.Equal(t, ExitOK, code, errs)
	assert.NotContains(t, out, "Git LFS stores the blobs")
	assert.Contains(t, out, "already stored")
}

func TestVerifyMissingJSONAndPass(t *testing.T) {
	fsys, blob := framesFS(t)
	delete(fsys, blob)
	code, out, _ := verify(fsys, "001", "json")
	assert.Equal(t, ExitFindings, code)
	assert.Contains(t, out, `"evidence-blob-missing"`)
	assert.Contains(t, out, `"verify"`)
	assert.Contains(t, out, "frame a has no file, real or LFS pointer, at docs/design/evidence/blobs/", "the message lint gives")

	code, out, _ = verify(fsys, "", "github")
	assert.Equal(t, ExitFindings, code)
	assert.Contains(t, out, "evidence-blob-missing")

	// A pass with no frames examines nothing and is clean.
	var o, e bytes.Buffer
	require.Equal(t, ExitOK, newPass(fsys, "second", "Second", "2026-01-03", &o, &e), e.String())
	code, out, _ = verify(fsys, "002", "text")
	assert.Equal(t, ExitOK, code, out)

	code, _, errs := verify(fsys, "nope", "text")
	assert.Equal(t, ExitFindings, code)
	assert.Contains(t, errs, "no pass nope")
	code, _, _ = verify(project.MemFS{}, "", "text")
	assert.Equal(t, ExitUsage, code)
}

func TestVerifyUnreadable(t *testing.T) {
	fsys, _ := framesFS(t)
	code, _, errs := verify(failingBlobs{fsys}, "", "text")
	assert.Equal(t, ExitUsage, code)
	assert.Contains(t, errs, "cannot read docs/design/evidence/blobs/")
	assert.NotContains(t, errs, "evidence-blob-missing")
}

// openOnce lets Inspect succeed and fails the second open of a blob.
type openOnce struct {
	project.MemFS
	opened map[string]int
}

func (o *openOnce) Open(name string) (fs.File, error) {
	o.opened[name]++
	if strings.Contains(name, "/blobs/") && o.opened[name] > 1 {
		return nil, errors.New("gone")
	}
	return o.MemFS.Open(name)
}

func TestVerifyReadErrorBetweenChecks(t *testing.T) {
	fsys, _ := framesFS(t)
	code, out, errs := verify(&openOnce{fsys, map[string]int{}}, "", "text")
	assert.Equal(t, ExitUsage, code)
	assert.NotContains(t, out, "evidence-blob-missing")
	assert.Contains(t, errs, "cannot read")
}

func pointerFS(t *testing.T) project.MemFS {
	t.Helper()
	fsys, blob := framesFS(t)
	m, _ := records.ParseManifest(manifestPath, fsys[manifestPath])
	fsys[blob] = pointerFor(m.Frames[0].SHA256, int(m.Frames[0].Bytes))
	return fsys
}

// pullsReal is a pull that replaces every pointer blob in fsys with a file.
func pullsReal(t *testing.T, fsys project.MemFS, got *[]string) pullFunc {
	t.Helper()
	return func(inc []string) error {
		if got != nil {
			*got = inc
		}
		for name, b := range fsys {
			if strings.Contains(name, "/blobs/") && strings.HasPrefix(string(b), "version https://git-lfs") {
				fsys[name] = tinyPNG(t)
			}
		}
		return nil
	}
}

func TestPullReportsFramesStillPointers(t *testing.T) {
	fsys := pointerFS(t)
	var out, errb bytes.Buffer
	code := pullEvidence(fsys, "", func() (string, error) { return "", nil }, func([]string) error { return nil }, &out, &errb)
	assert.Equal(t, ExitFindings, code)
	assert.Equal(t, "pulled 0 frames\n", out.String())
	assert.Contains(t, errb.String(), "1 frame not pulled: a")
	assert.Contains(t, errb.String(), "lfs.fetchexclude")
}

func TestEvidenceCommandsRejectABrokenManifest(t *testing.T) {
	fsys, _ := framesFS(t)
	fsys[manifestPath] = []byte("frames: 3\n")
	var out, errb bytes.Buffer
	noPrefix := func() (string, error) { return "", nil }
	for name, run := range map[string]func() int{
		"ls":     func() int { return listEvidence(fsys, "", false, &out, &errb) },
		"verify": func() int { return verifyEvidence(fsys, "", "text", &out, &errb) },
		"pull":   func() int { return pullEvidence(fsys, "", noPrefix, nil, &out, &errb) },
	} {
		out.Reset()
		errb.Reset()
		assert.Equal(t, ExitFindings, run(), name)
		assert.Contains(t, errb.String(), manifestPath+" does not load", name)
		assert.NotContains(t, out.String(), "verified", name)
	}
}

func TestPullNothingToPull(t *testing.T) {
	fsys, _ := framesFS(t) // pulled already
	var out, errb bytes.Buffer
	pull := func([]string) error { t.Fatal("git must not be called"); return nil }
	prefix := func() (string, error) { t.Fatal("git must not be called"); return "", nil }
	require.Equal(t, ExitOK, pullEvidence(fsys, "", prefix, pull, &out, &errb))
	assert.Equal(t, "nothing to pull\n", out.String())
}

func TestPullPassesIncludes(t *testing.T) {
	fsys := pointerFS(t)
	m, _ := records.ParseManifest(manifestPath, fsys[manifestPath])
	sha := m.Frames[0].SHA256
	want := "docs/design/evidence/blobs/" + sha[:2] + "/" + sha + ".png"

	var got []string
	var out, errb bytes.Buffer
	pull := pullsReal(t, fsys, &got)
	require.Equal(t, ExitOK, pullEvidence(fsys, "001", func() (string, error) { return "", nil }, pull, &out, &errb), errb.String())
	assert.Equal(t, []string{want}, got)
	assert.Equal(t, "pulled 1 frame\n", out.String())

	// A project in a subdirectory of its repository is named from the root.
	got = nil
	fsys = pointerFS(t)
	pull = pullsReal(t, fsys, &got)
	require.Equal(t, ExitOK, pullEvidence(fsys, "", func() (string, error) { return "sub/dir/", nil }, pull, &out, &errb))
	assert.Equal(t, []string{"sub/dir/" + want}, got)
}

func TestPullFailures(t *testing.T) {
	fsys := pointerFS(t)
	var out, errb bytes.Buffer
	noPrefix := func() (string, error) { return "", nil }

	code := pullEvidence(fsys, "", noPrefix, func([]string) error { return hostexec.ErrNoLFS }, &out, &errb)
	assert.Equal(t, ExitUsage, code)
	assert.Contains(t, errb.String(), "git lfs install")

	errb.Reset()
	code = pullEvidence(fsys, "", noPrefix, func([]string) error { return errors.New("smudge failed") }, &out, &errb)
	assert.Equal(t, ExitUsage, code)
	assert.Contains(t, errb.String(), "smudge failed")

	errb.Reset()
	code = pullEvidence(fsys, "", func() (string, error) { return "", hostexec.ErrNotWorkTree }, nil, &out, &errb)
	assert.Equal(t, ExitUsage, code)
	assert.Contains(t, errb.String(), "not a git work tree")

	errb.Reset()
	code = pullEvidence(fsys, "", func() (string, error) { return "", errors.New("boom") }, nil, &out, &errb)
	assert.Equal(t, ExitUsage, code)
	assert.Contains(t, errb.String(), "boom")

	errb.Reset()
	assert.Equal(t, ExitFindings, pullEvidence(fsys, "nope", noPrefix, nil, &out, &errb))
	assert.Equal(t, ExitFindings, pullEvidence(project.MemFS{"gantry.yaml": []byte(":\n- [")}, "", noPrefix, nil, &out, &errb))
}

func TestEvidenceCommandsOnDisk(t *testing.T) {
	dir := t.TempDir()
	run := func(args ...string) (int, string, string) {
		var out, errb bytes.Buffer
		code := Run(append([]string{"--dir", dir}, args...), strings.NewReader(""), &out, &errb)
		return code, out.String(), errb.String()
	}
	code, _, errs := run("init")
	require.Equal(t, ExitOK, code, errs)
	shot := filepath.Join(t.TempDir(), "shot.png")
	require.NoError(t, os.WriteFile(shot, tinyPNG(t), 0o600))
	code, _, errs = run("evidence", "add", shot, "--platform", "web", "--appearance", "light", "--label", "home")
	require.Equal(t, ExitOK, code, errs)

	code, out, _ := run("evidence", "ls")
	assert.Equal(t, ExitOK, code)
	assert.Contains(t, out, "home  pulled  web/light  -  2x3")
	code, out, _ = run("evidence", "verify")
	assert.Equal(t, ExitOK, code)
	assert.Contains(t, out, "verified 1 pulled, 0 not pulled")
	code, out, _ = run("evidence", "pull")
	assert.Equal(t, ExitOK, code)
	assert.Equal(t, "nothing to pull\n", out)

	for _, sub := range []string{"ls", "verify", "pull"} {
		code, _, _ = run("evidence", sub, "extra")
		assert.Equal(t, ExitUsage, code, sub)
	}
	code, _, _ = run("evidence", "verify", "--json", "--format", "github")
	assert.Equal(t, ExitUsage, code)

	// Outside a project every one of them fails to find it.
	empty := t.TempDir()
	for _, sub := range []string{"ls", "verify", "pull"} {
		var out, errb bytes.Buffer
		code := Run([]string{"--dir", empty, "evidence", sub}, strings.NewReader(""), &out, &errb)
		assert.Equal(t, ExitUsage, code, sub)
	}
}

func TestVerifyAllPointersIsNeverClean(t *testing.T) {
	fsys := pointerFS(t)
	code, out, _ := verify(fsys, "", "text")
	assert.Equal(t, ExitOK, code)
	assert.Contains(t, out, "evidence-not-pulled")
	assert.Contains(t, out, "1 frame not pulled: a; run gantry evidence pull")
	assert.Contains(t, out, "0 errors, 0 warnings, 1 info")

	code, out, _ = verify(fsys, "", "json")
	assert.Equal(t, ExitOK, code)
	assert.Contains(t, out, `"rule": "evidence-not-pulled"`)
	assert.Contains(t, out, `"severity": "info"`)

	code, out, _ = verify(fsys, "", "github")
	assert.Equal(t, ExitOK, code)
	assert.Contains(t, out, "evidence-not-pulled")
	assert.Contains(t, out, "verify") // the tally row
	assert.Contains(t, out, "1 frame not pulled: a")
}

func TestVerifyGithubRendersTallyRow(t *testing.T) {
	fsys, _ := framesFS(t)
	code, out, _ := verify(fsys, "", "github")
	assert.Equal(t, ExitOK, code)
	assert.Contains(t, out, "evidence")
	assert.Contains(t, out, "verify")
}

func TestPullCountsFramesNotBlobs(t *testing.T) {
	fsys, blob := framesFS(t)
	m, _ := records.ParseManifest(manifestPath, fsys[manifestPath])
	// A second frame with the same bytes shares the blob.
	code, _, errs := add(fsys, atHead(sha1, false), []addInput{{"a.png", tinyPNG(t)}}, nil,
		addOpts{platform: "ios", appearance: "dark", pass: "001", label: "b"})
	require.Equal(t, ExitOK, code, errs)
	fsys[blob] = pointerFor(m.Frames[0].SHA256, int(m.Frames[0].Bytes))
	var got []string
	var out, errb bytes.Buffer
	pull := pullsReal(t, fsys, &got)
	require.Equal(t, ExitOK, pullEvidence(fsys, "", func() (string, error) { return "", nil }, pull, &out, &errb))
	assert.Len(t, got, 1)
	assert.Equal(t, "pulled 2 frames\n", out.String())
}

func TestEvidenceAddCommandShouldRecordATrace(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "gantry.yaml"), []byte(evidenceConfig), 0o600))
	trace := filepath.Join(dir, "sheet.trace.json")
	require.NoError(t, os.WriteFile(trace, []byte(`{"version": 1, "animations": []}`), 0o600))
	code, out, errs := run("--dir", dir, "evidence", "add", trace, "--kind", "trace", "--platform", "web", "--appearance", "light", "--label", "sheet-trace")
	require.Equal(t, ExitOK, code, errs)
	assert.Contains(t, out, "added sheet-trace (")
	got, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(manifestPath))) //nolint:gosec // G304: a test reads its own temp directory
	require.NoError(t, err)
	assert.Contains(t, string(got), "mime: application/json\n    kind: trace\n")

	code, out, errs = run("--dir", dir, "evidence", "ls", "--json")
	require.Equal(t, ExitOK, code, errs)
	assert.Contains(t, out, `"kind": "trace"`)

	code, _, errs = run("--dir", dir, "evidence", "add", trace, "--kind", "clip", "--platform", "web", "--appearance", "light")
	assert.Equal(t, ExitFindings, code)
	assert.Contains(t, errs, "sheet.trace.json is text/plain, and a clip is WebM, MP4 or GIF")
}

func TestLsFigmaEvidencePreservesProvenance(t *testing.T) {
	fsys, _ := framesFS(t)
	manifest, diagnostics := records.ParseManifest(manifestPath, fsys[manifestPath])
	require.Empty(t, diagnostics)
	frame := manifest.Frames[0]
	fsys[manifestPath] = []byte(fmt.Sprintf("frames:\n  - {id: a, sha256: %s, bytes: %d, mime: image/png, width: %d, height: %d, source: figma, figma: {file: ExampleKey, node: '1:2', version: '123', scale: 2}, pass: '001'}\n", frame.SHA256, frame.Bytes, frame.Width, frame.Height))
	var out, errs bytes.Buffer
	require.Equal(t, ExitOK, listEvidence(fsys, "", true, &out, &errs), errs.String())
	var got []core.Frame
	require.NoError(t, json.Unmarshal(out.Bytes(), &got))
	require.Len(t, got, 1)
	assert.Equal(t, "figma", got[0].Source)
	assert.Equal(t, &core.FigmaProvenance{File: "ExampleKey", Node: "1:2", Version: "123", Scale: 2}, got[0].Figma)
	out.Reset()
	require.Equal(t, ExitOK, listEvidence(fsys, "", false, &out, &errs), errs.String())
	assert.Equal(t, "a  pulled  figma:ExampleKey/1:2@123  001  2x3\n", out.String())
}

func TestLsFigmaEvidenceWithAppearanceAndFailedOutput(t *testing.T) {
	fsys, _ := framesFS(t)
	manifest, diagnostics := records.ParseManifest(manifestPath, fsys[manifestPath])
	require.Empty(t, diagnostics)
	frame := manifest.Frames[0]
	fsys[manifestPath] = []byte(fmt.Sprintf("frames:\n  - {id: a, sha256: %s, bytes: %d, mime: image/png, width: %d, height: %d, source: figma, figma: {file: ExampleKey, node: '1:2', version: '123'}, pass: '001', appearance: dark}\n", frame.SHA256, frame.Bytes, frame.Width, frame.Height))
	var out, errs bytes.Buffer
	require.Equal(t, ExitOK, listEvidence(fsys, "", false, &out, &errs), errs.String())
	assert.Equal(t, "a  pulled  figma:ExampleKey/1:2@123/dark  001  2x3\n", out.String())
	assert.Equal(t, ExitUsage, listEvidence(fsys, "", true, failWriter{}, &errs))
	assert.Contains(t, errs.String(), "gantry: disk full")
}
