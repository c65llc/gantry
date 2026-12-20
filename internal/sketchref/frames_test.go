// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package sketchref

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestReadFramesPortableAndActualCLIMigratedDocument(t *testing.T) {
	portable, err := os.ReadFile("testdata/portable-146.sketch")
	require.NoError(t, err)
	native, err := os.ReadFile("testdata/native-197.sketch")
	require.NoError(t, err)
	before, err := ReadFrames(portable)
	require.NoError(t, err)
	after, err := ReadFrames(native)
	require.NoError(t, err)
	require.Equal(t, 146, before.Version)
	require.Equal(t, 197, after.Version)
	require.Equal(t, fmt.Sprintf("%x", sha256.Sum256(native)), after.SHA256)
	require.Equal(t, before.Frames, after.Frames)
	require.Len(t, after.Frames, 1)
	frame, err := after.Resolve("Probe Frame")
	require.NoError(t, err)
	require.Equal(t, "A69A15A6-03F2-5922-8F37-5E1E0FE54BB7", frame.ID)
	require.Equal(t, "EED88065-0D60-56E2-9EF3-87052783F151", frame.PageID)
	same, err := after.Resolve(strings.ToLower(frame.ID))
	require.NoError(t, err)
	require.Equal(t, frame, same)
	_, err = after.Resolve("Swatch sample")
	require.ErrorContains(t, err, "no frame")
}

func archiveFixture(t *testing.T, names, bodies []string) []byte {
	t.Helper()
	var data bytes.Buffer
	w := zip.NewWriter(&data)
	for i, name := range names {
		entry, err := w.Create(name)
		require.NoError(t, err)
		_, err = entry.Write([]byte(bodies[i]))
		require.NoError(t, err)
	}
	require.NoError(t, w.Close())
	return data.Bytes()
}

const pageID = "11111111-1111-4111-8111-111111111111"
const frameOne = "22222222-2222-4222-8222-222222222222"
const frameTwo = "33333333-3333-4333-8333-333333333333"
const document = `{"_class":"document","pages":[{"_class":"MSJSONFileReference","_ref_class":"MSImmutablePage","_ref":"pages/` + pageID + `"}]}`

func frameJSON(id, name string) string {
	return `{"_class":"group","groupBehavior":1,"do_objectID":"` + id + `","name":"` + name + `","frame":{"width":100,"height":200}}`
}
func pageJSON(layers string) string {
	return `{"_class":"page","do_objectID":"` + pageID + `","layers":` + layers + `}`
}
func docFixture(t *testing.T, layers string) []byte {
	t.Helper()
	return archiveFixture(t, []string{"document.json", "meta.json", "pages/" + pageID + ".json"}, []string{document, `{"version":197}`, pageJSON(layers)})
}

func TestReadNestedFramesAndRefuseAmbiguousNames(t *testing.T) {
	nested := `[{"_class":"group","groupBehavior":0,"layers":[` + frameJSON(frameOne, "Panel") + `,` + frameJSON(frameTwo, "Panel") + `]}]`
	inventory, err := ReadFrames(docFixture(t, nested))
	require.NoError(t, err)
	require.Len(t, inventory.Frames, 2)
	_, err = inventory.Resolve("Panel")
	require.ErrorContains(t, err, "ambiguous")
	frame, err := inventory.Resolve(frameTwo)
	require.NoError(t, err)
	require.Equal(t, 100.0, frame.Width)
	require.Equal(t, 200.0, frame.Height)
	_, err = inventory.Resolve("")
	require.Error(t, err)
	_, err = ReadFrames(docFixture(t, `[`+frameJSON(frameOne, "One")+`,`+frameJSON(frameOne, "Two")+`]`))
	require.ErrorContains(t, err, "duplicate")
	_, err = ReadFrames(docFixture(t, `[`+frameJSON("bad", "One")+`]`))
	require.ErrorContains(t, err, "identity")
}

func TestReadFramesRefusesMalformedArchiveDeclarations(t *testing.T) {
	for _, test := range []struct {
		name          string
		names, bodies []string
		message       string
	}{
		{"duplicate", []string{"document.json", "document.json", "meta.json"}, []string{document, document, `{"version":197}`}, "duplicate"},
		{"unsafe", []string{"../document.json"}, []string{document}, "archive path"},
		{"missing", []string{"meta.json"}, []string{`{"version":197}`}, "document.json"},
		{"unknown version", []string{"meta.json"}, []string{`{"version":200}`}, "version"},
		{"duplicate JSON", []string{"meta.json", "document.json"}, []string{`{"version":197}`, `{"_class":"document","_class":"document"}`}, "duplicate"},
		{"wrong class", []string{"meta.json", "document.json"}, []string{`{"version":197}`, `{"_class":"page"}`}, "document class"},
		{"dangling page", []string{"meta.json", "document.json"}, []string{`{"version":197}`, document}, "pages/" + pageID},
		{"wrong page class", []string{"meta.json", "document.json", "pages/" + pageID + ".json"}, []string{`{"version":197}`, document, `{"_class":"group","do_objectID":"` + pageID + `"}`}, "page identity"},
	} {
		t.Run(test.name, func(t *testing.T) {
			inventory, err := ReadFrames(archiveFixture(t, test.names, test.bodies))
			require.ErrorContains(t, err, test.message)
			require.Empty(t, inventory.Frames)
		})
	}
	_, err := ReadFrames([]byte("bad ZIP"))
	require.Error(t, err)
}

func TestReadFramesPreservesArchiveErrorsAndChecksStructuralLimits(t *testing.T) {
	_, err := ReadFrames([]byte("bad ZIP"))
	require.ErrorIs(t, err, zip.ErrFormat)
	_, err = ReadFrames(make([]byte, archiveLimit+1))
	require.ErrorContains(t, err, "64 MiB")
	names := make([]string, entryLimit+1)
	bodies := make([]string, len(names))
	for i := range names {
		names[i] = fmt.Sprintf("entries/%d", i)
	}
	_, err = ReadFrames(archiveFixture(t, names, bodies))
	require.ErrorContains(t, err, "entries")
	oversized := archiveFixture(t, []string{"meta.json", "document.json"}, []string{`{"version":197}`, `{"_class":"document","extra":"` + strings.Repeat("x", jsonLimit) + `"}`})
	_, err = ReadFrames(oversized)
	require.ErrorContains(t, err, "under 8 MiB")
	var data bytes.Buffer
	w := zip.NewWriter(&data)
	f, err := w.CreateRaw(&zip.FileHeader{Name: "large", Method: zip.Store, UncompressedSize64: 4*archiveLimit + 1})
	require.NoError(t, err)
	_, err = f.Write(nil)
	require.NoError(t, err)
	require.NoError(t, w.Close())
	_, err = ReadFrames(data.Bytes())
	require.ErrorContains(t, err, "256 MiB")
	data.Reset()
	w = zip.NewWriter(&data)
	header := &zip.FileHeader{Name: "link", Method: zip.Store}
	header.SetMode(os.ModeSymlink | 0o777)
	f, err = w.CreateHeader(header)
	require.NoError(t, err)
	_, err = f.Write([]byte("document.json"))
	require.NoError(t, err)
	require.NoError(t, w.Close())
	_, err = ReadFrames(data.Bytes())
	require.ErrorContains(t, err, "archive entry type")
}

func TestSketchFrameDecoderRefusesCorruptAndUnsupportedEntryCompression(t *testing.T) {
	var data bytes.Buffer
	w := zip.NewWriter(&data)
	f, err := w.CreateRaw(&zip.FileHeader{Name: "meta.json", Method: 99})
	require.NoError(t, err)
	_, err = f.Write(nil)
	require.NoError(t, err)
	require.NoError(t, w.Close())
	_, err = ReadFrames(data.Bytes())
	require.ErrorIs(t, err, zip.ErrAlgorithm)
	data.Reset()
	w = zip.NewWriter(&data)
	f, err = w.CreateHeader(&zip.FileHeader{Name: "meta.json", Method: zip.Store})
	require.NoError(t, err)
	_, err = f.Write([]byte(`{"version":197}`))
	require.NoError(t, err)
	require.NoError(t, w.Close())
	reader, err := zip.NewReader(bytes.NewReader(data.Bytes()), int64(data.Len()))
	require.NoError(t, err)
	offset, err := reader.File[0].DataOffset()
	require.NoError(t, err)
	data.Bytes()[offset] ^= 1
	_, err = ReadFrames(data.Bytes())
	require.ErrorIs(t, err, zip.ErrChecksum)
}

func TestSketchFrameDecoderRejectsDuplicatePageAndInvalidNestedFrames(t *testing.T) {
	// Two references to one page are invalid even if each page entry is readable.
	repeated := `{"_class":"document","pages":[{"_class":"MSJSONFileReference","_ref_class":"MSImmutablePage","_ref":"pages/` + pageID + `"},{"_class":"MSJSONFileReference","_ref_class":"MSImmutablePage","_ref":"pages/` + pageID + `"}]}`
	_, err := ReadFrames(archiveFixture(t, []string{"meta.json", "document.json", "pages/" + pageID + ".json"}, []string{`{"version":197}`, repeated, pageJSON(`[]`)}))
	require.ErrorContains(t, err, "duplicate page reference")
	_, err = ReadFrames(docFixture(t, `[{"_class":"group","layers":[`+frameJSON("wrong", "Nested")+`]}]`))
	require.ErrorContains(t, err, "frame identity")
	_, err = ReadFrames(docFixture(t, `[`+strings.Replace(frameJSON(frameOne, "Zero"), `"width":100`, `"width":0`, 1)+`]`))
	require.ErrorContains(t, err, "dimensions")
	_, err = ReadFrames(archiveFixture(t, []string{"meta.json"}, []string{`[]`}))
	require.ErrorContains(t, err, "decode meta.json")
}

func TestSketchFrameJSONRejectsTrailingDeepAndMalformedData(t *testing.T) {
	require.ErrorContains(t, checkJSON([]byte(`{} {}`)), "trailing")
	require.ErrorContains(t, checkJSON([]byte(strings.Repeat("[", depthLimit+2)+"0"+strings.Repeat("]", depthLimit+2))), "nesting")
	require.Error(t, checkJSON([]byte(`{"a":1,}`)))
	require.Error(t, checkJSON([]byte(`{"a":[]`)))
	require.NoError(t, checkJSON([]byte(`{"a":[1,{"a":2}],"b":true}`)))
}
