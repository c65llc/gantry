// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package capture

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io/fs"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/c65llc/gantry/internal/evidence"
	"github.com/c65llc/gantry/internal/project"
	"github.com/c65llc/gantry/internal/records"
	"github.com/c65llc/gantry/internal/scaffold"
)

const (
	gantryYAML = "version: 1\nplatforms:\n  ios: {}\n  web: {}\nappearances: [light, dark]\napps: [tasks]\nevidence:\n  store: { backend: lfs }\n"
	lfsAttrs   = "docs/design/evidence/blobs/** filter=lfs diff=lfs merge=lfs -text\n"
	manifest   = "docs/design/evidence/manifest.yaml"
	sha1       = "0123456789abcdef0123456789abcdef01234567"
)

// tinyPNG is a w×h PNG, built by the encoder so that no binary is checked in.
func tinyPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	var b bytes.Buffer
	require.NoError(t, png.Encode(&b, image.NewGray(image.Rect(0, 0, w, h))))
	return b.Bytes()
}

func atHead(sha string, dirty bool) HeadFunc {
	return func() (string, bool, error) { return sha, dirty, nil }
}

// projectFS is a project with platforms ios and web, pass 001 and LFS
// tracking the blobs.
func projectFS(t *testing.T) project.MemFS {
	t.Helper()
	fsys := project.MemFS{"gantry.yaml": []byte(gantryYAML), ".gitattributes": []byte(lfsAttrs)}
	p, _, err := project.Load(fsys)
	require.NoError(t, err)
	_, file, data, err := scaffold.NewPass(p, "first", "First", "2026-01-02")
	require.NoError(t, err)
	fsys[file] = data
	return fsys
}

type failAfter struct {
	project.MemFS
	n *int
}

func (f failAfter) WriteFile(name string, data []byte) error {
	if *f.n <= 0 {
		return errors.New("disk full")
	}
	*f.n--
	return f.MemFS.WriteFile(name, data)
}

type brokenReads struct{ project.MemFS }

func (brokenReads) Open(string) (fs.File, error) { return nil, errors.New("unreadable") }

func TestCaptureAdd(t *testing.T) {
	t.Run("records a frame", func(t *testing.T) {
		fsys := projectFS(t)
		data := tinyPNG(t, 2, 3)
		res, err := Add(fsys, atHead(sha1, true), []Input{{"shots/Home Screen.png", data}},
			Options{Platform: "ios", Appearance: "dark", Pass: "001", Device: "iPhone 17", App: "tasks", Note: "a note"})
		require.NoError(t, err)
		require.Len(t, res.Frames, 1)
		f := res.Frames[0]
		assert.Equal(t, "001-ios-dark-home-screen", f.ID)
		assert.Equal(t, "image/png", f.MIME)
		assert.Equal(t, []int{2, 3}, []int{f.Width, f.Height})
		assert.Equal(t, int64(len(data)), f.Bytes)
		assert.Equal(t, sha1, f.Commit)
		assert.True(t, f.Dirty)
		assert.Empty(t, res.Warnings)
		assert.True(t, res.WroteBlobs)
		assert.True(t, res.Tracked)
		assert.Equal(t, manifest, res.Manifest)
		blob := "docs/design/evidence/blobs/" + f.SHA256[:2] + "/" + f.SHA256 + ".png"
		assert.Equal(t, []string{blob, manifest}, res.Written)
		assert.Equal(t, data, fsys[blob])
		m, ds := records.ParseManifest(manifest, fsys[manifest])
		require.Empty(t, ds)
		assert.Equal(t, []records.Frame{f}, m.Frames)
	})

	t.Run("dedupes by hash", func(t *testing.T) {
		fsys := projectFS(t)
		data := tinyPNG(t, 2, 3)
		res, err := Add(fsys, atHead(sha1, false), []Input{{"a.png", data}, {"b.png", data}}, Options{Platform: "web", Appearance: "light"})
		require.NoError(t, err)
		assert.Len(t, res.Frames, 2)
		assert.Len(t, res.Written, 2, "one blob and the manifest")
		res, err = Add(fsys, atHead(sha1, false), []Input{{"c.png", data}}, Options{Platform: "web", Appearance: "light", Label: "c"})
		require.NoError(t, err)
		assert.False(t, res.WroteBlobs, "the blob was already stored")
		assert.Equal(t, []string{manifest}, res.Written)
		assert.True(t, res.Tracked)
	})

	t.Run("labels", func(t *testing.T) {
		fsys := projectFS(t)
		_, err := Add(fsys, atHead(sha1, false), []Input{{"a.png", tinyPNG(t, 2, 3)}}, Options{Platform: "web", Appearance: "light", Label: "home"})
		require.NoError(t, err)
		before := string(fsys[manifest])
		for _, tc := range []struct {
			inputs []Input
			label  string
			kind   Kind
			text   string
		}{
			{[]Input{{"b.png", tinyPNG(t, 4, 4)}}, "home", LabelTaken, "label home is already a frame; give this one another label"},
			{[]Input{{"b.png", tinyPNG(t, 4, 4)}}, "Not Kebab", LabelNotKebab, `label "Not Kebab" is not kebab-case (lower-case words joined by -)`},
			{[]Input{{"x/s.png", tinyPNG(t, 4, 4)}, {"y/s.png", tinyPNG(t, 5, 5)}}, "", LabelRepeated, "label web-light-s is used by more than one file"},
		} {
			_, err := Add(fsys, atHead(sha1, false), tc.inputs, Options{Platform: "web", Appearance: "light", Label: tc.label})
			var invalid *InvalidError
			require.ErrorAs(t, err, &invalid, tc.text)
			require.Len(t, invalid.Problems, 1)
			assert.Equal(t, tc.kind, invalid.Problems[0].Kind)
			assert.Equal(t, tc.text, invalid.Problems[0].String())
			assert.Equal(t, before, string(fsys[manifest]), "nothing is written")
		}
	})

	t.Run("every problem at once", func(t *testing.T) {
		fsys := projectFS(t)
		fsys[manifest] = []byte("frames: 3\n")
		inputs := []Input{{"a.png", tinyPNG(t, 2, 3)}}
		o := Options{Platform: "tv", Appearance: "sepia", Pass: "009", App: "x"}
		problems, err := Check(fsys, inputs, o)
		require.NoError(t, err)
		kinds := []Kind{}
		for _, p := range problems {
			kinds = append(kinds, p.Kind)
		}
		assert.Equal(t, []Kind{ManifestInvalid, UnknownPlatform, UnknownAppearance, UnknownPass, UnknownApp}, kinds)
		assert.Equal(t, []string{"", "tv", "sepia", "009", "x"}, []string{problems[0].Value, problems[1].Value, problems[2].Value, problems[3].Value, problems[4].Value})
		_, err = Add(fsys, atHead(sha1, false), inputs, o)
		require.Error(t, err)
		assert.True(t, strings.HasPrefix(err.Error(), manifest+" does not load ("), err.Error())
		assert.True(t, strings.HasSuffix(err.Error(), "); fix it with gantry lint first; no platform tv in gantry.yaml; appearance sepia is not one of gantry.yaml's appearances (light, dark); no pass 009; no app x in gantry.yaml"), err.Error())
		assert.Equal(t, "frames: 3\n", string(fsys[manifest]), "a manifest that does not load is never overwritten")

		problems, err = Check(projectFS(t), inputs, Options{Platform: "web", Appearance: "light"})
		require.NoError(t, err)
		assert.Empty(t, problems)
	})

	t.Run("no appearances configured", func(t *testing.T) {
		fsys := projectFS(t)
		fsys["gantry.yaml"] = []byte(strings.Replace(gantryYAML, "appearances: [light, dark]\n", "", 1))
		problems, err := Check(fsys, []Input{{"a.png", tinyPNG(t, 2, 3)}}, Options{Platform: "web", Appearance: "light"})
		require.NoError(t, err)
		require.Len(t, problems, 1)
		assert.Equal(t, "gantry.yaml lists no appearances; add the ones you capture, such as appearances: [light]", problems[0].text)
	})

	t.Run("without a commit", func(t *testing.T) {
		for err, want := range map[error]string{
			evidence.ErrNotWorkTree: "not a git work tree; frames carry no commit",
			evidence.ErrNoCommits:   "no commits yet; frames carry no commit",
		} {
			fsys := projectFS(t)
			res, aerr := Add(fsys, func() (string, bool, error) { return "abc", true, err }, []Input{{"a.png", tinyPNG(t, 2, 3)}}, Options{Platform: "web", Appearance: "light"})
			require.NoError(t, aerr)
			assert.Equal(t, []string{want}, res.Warnings)
			assert.Equal(t, "", res.Frames[0].Commit)
			assert.False(t, res.Frames[0].Dirty)
			assert.Contains(t, string(fsys[manifest]), "commit: \"\"\n")
		}
	})

	t.Run("warns when blobs are not LFS-tracked", func(t *testing.T) {
		fsys := projectFS(t)
		delete(fsys, ".gitattributes")
		res, err := Add(fsys, atHead(sha1, false), []Input{{"a.png", tinyPNG(t, 2, 3)}}, Options{Platform: "web", Appearance: "light"})
		require.NoError(t, err)
		assert.False(t, res.Tracked)
		require.Len(t, res.Warnings, 1)
		assert.Equal(t, "warning: the project's .gitattributes does not store "+res.Written[0]+" through Git LFS, so git would commit it as a regular object; run `git lfs track \"docs/design/evidence/blobs/**\"` from the project directory before git add", res.Warnings[0])
	})

	t.Run("does not warn when the backend is git", func(t *testing.T) {
		fsys := projectFS(t)
		delete(fsys, ".gitattributes")
		fsys["gantry.yaml"] = []byte(strings.Replace(gantryYAML, "backend: lfs", "backend: git", 1))
		res, err := Add(fsys, atHead(sha1, false), []Input{{"a.png", tinyPNG(t, 2, 3)}}, Options{Platform: "web", Appearance: "light"})
		require.NoError(t, err)
		assert.False(t, res.Tracked, "no blob goes through LFS")
		assert.Empty(t, res.Warnings)
	})

	t.Run("keeps manifest comments", func(t *testing.T) {
		fsys := projectFS(t)
		sha := strings.Repeat("a", 64)
		old := "# head comment\nframes:\n  # about old\n  - id: old\n    sha256: " + sha + "\n    bytes: 3\n    mime: image/png # trailing\n"
		fsys[manifest] = []byte(old)
		_, err := Add(fsys, atHead(sha1, false), []Input{{"a.png", tinyPNG(t, 2, 3)}}, Options{Platform: "web", Appearance: "light", Label: "zeta"})
		require.NoError(t, err)
		assert.True(t, strings.HasPrefix(string(fsys[manifest]), old), string(fsys[manifest]))
		assert.Contains(t, string(fsys[manifest]), "id: zeta\n")

		for _, src := range []string{"frames: []\n", "# head\nframes: []\n"} {
			fsys := projectFS(t)
			fsys[manifest] = []byte(src)
			_, err := Add(fsys, atHead(sha1, false), []Input{{"a.png", tinyPNG(t, 2, 3)}}, Options{Platform: "web", Appearance: "light"})
			require.NoError(t, err, src)
			m, ds := records.ParseManifest(manifest, fsys[manifest])
			require.Empty(t, ds, src)
			assert.Len(t, m.Frames, 1, src)
		}
	})

	t.Run("failures", func(t *testing.T) {
		in := []Input{{"a.png", tinyPNG(t, 2, 3)}}
		o := Options{Platform: "web", Appearance: "light"}

		_, err := Add(projectFS(t), func() (string, bool, error) { return "", false, errors.New("git broke") }, in, o)
		assert.EqualError(t, err, "git broke")

		_, err = Add(project.MemFS{}, atHead(sha1, false), in, o)
		assert.ErrorIs(t, err, project.ErrNoProject)
		_, err = Check(project.MemFS{}, in, o)
		assert.ErrorIs(t, err, project.ErrNoProject)

		_, err = Add(project.MemFS{"gantry.yaml": []byte("version: [")}, atHead(sha1, false), in, o)
		assert.ErrorIs(t, err, ErrNotLoaded)
		assert.EqualError(t, err, "gantry.yaml does not load; run gantry lint")

		_, err = Add(brokenReads{projectFS(t)}, atHead(sha1, false), in, o)
		assert.Error(t, err)

		// The blob write fails, then the manifest write; no manifest is
		// left naming a blob that was not written.
		for n := range 2 {
			fsys := projectFS(t)
			left := n
			_, err := Add(failAfter{fsys, &left}, atHead(sha1, false), in, o)
			assert.EqualError(t, err, "disk full", n)
			assert.NotContains(t, fsys, manifest)
		}
	})
}

func TestDescribe(t *testing.T) {
	var jb, gb bytes.Buffer
	require.NoError(t, jpeg.Encode(&jb, image.NewGray(image.Rect(0, 0, 4, 5)), nil))
	require.NoError(t, gif.Encode(&gb, image.NewPaletted(image.Rect(0, 0, 6, 7), color.Palette{color.Black}), nil))
	for _, tc := range []struct {
		name, mime string
		data       []byte
		w, h       int
	}{
		{"a.jpg", "image/jpeg", jb.Bytes(), 4, 5},
		{"a.gif", "image/gif", gb.Bytes(), 6, 7},
		{"a.txt", "text/plain", []byte("hello"), 0, 0},
		{"a.svg", "image/svg+xml", []byte{0, 1, 2, 3}, 0, 0},
		{"a", "application/octet-stream", []byte{0, 1, 2, 3}, 0, 0},
		{"a.png", "image/png", []byte("\x89PNG\r\n\x1a\nnot a png"), 0, 0},
	} {
		f := describe(Input{tc.name, tc.data}, Options{Label: "x"})
		assert.Equal(t, tc.mime, f.MIME, tc.name)
		assert.Equal(t, tc.w, f.Width, tc.name)
		assert.Equal(t, tc.h, f.Height, tc.name)
	}
}

func TestDefaultLabel(t *testing.T) {
	assert.Equal(t, "001-ios-dark-home-screen-2", defaultLabel(Options{Pass: "001", Platform: "ios", Appearance: "dark"}, "/x/Home  Screen_2.PNG"))
	// A pass with capitals and punctuation is cut into the label the same way;
	// web/app's stemOf strips that prefix (test/unit/compare.test.ts).
	assert.Equal(t, "q4-beta-ios-light-home", defaultLabel(Options{Pass: "Q4_beta", Platform: "ios", Appearance: "light"}, "home.png"))
	assert.Equal(t, "web-light-s", defaultLabel(Options{Platform: "web", Appearance: "light"}, "s.png"))
}

func TestCaptureAddShouldRecordClipsAndTraces(t *testing.T) {
	webm := append([]byte("\x1a\x45\xdf\xa3"), make([]byte, 40)...)
	trace := []byte(`{"version": 1, "animations": [{"target": "a", "duration": 200, "delay": 0, "easing": "ease"}]}`)

	t.Run("a clip keeps its video type and a .webm blob", func(t *testing.T) {
		fsys := projectFS(t)
		res, err := Add(fsys, atHead(sha1, false), []Input{{"sheet.webm", webm}},
			Options{Platform: "web", Appearance: "light", Pass: "001", Label: "001-web-sheet", Kind: evidence.KindClip})
		require.NoError(t, err)
		require.Len(t, res.Frames, 1)
		f := res.Frames[0]
		assert.Equal(t, "clip", f.Kind)
		assert.Equal(t, "video/webm", f.MIME)
		assert.True(t, strings.HasSuffix(res.Written[0], ".webm"), res.Written[0])
		assert.Contains(t, string(fsys[manifest]), "kind: clip")
	})
	t.Run("a trace is recorded as JSON with a .json blob", func(t *testing.T) {
		fsys := projectFS(t)
		res, err := Add(fsys, atHead(sha1, false), []Input{{"sheet.trace.json", trace}},
			Options{Platform: "web", Appearance: "light", Kind: evidence.KindTrace})
		require.NoError(t, err)
		f := res.Frames[0]
		assert.Equal(t, "trace", f.Kind)
		assert.Equal(t, "application/json", f.MIME)
		assert.Equal(t, "web-light-sheet-trace", f.ID)
		assert.True(t, strings.HasSuffix(res.Written[0], ".json"), res.Written[0])
	})
	t.Run("kind frame is the default and is not written", func(t *testing.T) {
		fsys := projectFS(t)
		res, err := Add(fsys, atHead(sha1, false), []Input{{"home.png", tinyPNG(t, 1, 1)}},
			Options{Platform: "web", Appearance: "light", Kind: evidence.KindFrame})
		require.NoError(t, err)
		assert.Empty(t, res.Frames[0].Kind)
		assert.NotContains(t, string(fsys[manifest]), "kind:")
	})
	t.Run("refuses an unknown kind, a clip that is not a video and an invalid trace", func(t *testing.T) {
		fsys := projectFS(t)
		_, err := Add(fsys, atHead(sha1, false), []Input{{"home.png", tinyPNG(t, 1, 1)}},
			Options{Platform: "web", Appearance: "light", Kind: "movie"})
		var invalid *InvalidError
		require.ErrorAs(t, err, &invalid)
		assert.Equal(t, UnknownKind, invalid.Problems[0].Kind)
		assert.Contains(t, err.Error(), "kind movie is not one of frame, clip, trace")

		_, err = Add(fsys, atHead(sha1, false), []Input{{"shots/home.png", tinyPNG(t, 1, 1)}},
			Options{Platform: "web", Appearance: "light", Kind: evidence.KindClip})
		require.ErrorAs(t, err, &invalid)
		assert.Equal(t, NotAClip, invalid.Problems[0].Kind)
		assert.Equal(t, "home.png is image/png, and a clip is WebM, MP4 or GIF", invalid.Problems[0].String())

		_, err = Add(fsys, atHead(sha1, false), []Input{{"t.json", []byte(`{"version": 1}`)}},
			Options{Platform: "web", Appearance: "light", Kind: evidence.KindTrace})
		require.ErrorAs(t, err, &invalid)
		assert.Equal(t, NotATrace, invalid.Problems[0].Kind)
		assert.Contains(t, err.Error(), "t.json is not a valid trace: animations is missing")
		assert.NotContains(t, fsys, manifest)
	})
}
