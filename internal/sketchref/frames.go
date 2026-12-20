// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Package sketchref reads committed Sketch frame identities without executing
// the editor, extracting archive entries, or contacting a service.
package sketchref

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"regexp"
	"strings"
	"unicode"
)

const archiveLimit = 64 << 20
const jsonLimit = 8 << 20
const entryLimit = 4096
const depthLimit = 128

var objectID = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// Error identifies an invalid archive or unresolved frame selector and retains
// the underlying failure for the caller.
type Error struct {
	Problem string
	Cause   error
}

func (e *Error) Error() string {
	message := e.Problem
	if e.Cause != nil {
		message += ": " + e.Cause.Error()
	}
	return message + ". Review the committed Sketch document and frame, then retry"
}

// Unwrap preserves the archive or decoder failure.
func (e *Error) Unwrap() error { return e.Cause }

// Frame identifies a native frame by its stable object and containing page
// IDs, display name, and positive logical dimensions.
type Frame struct {
	ID, PageID, Name string
	Width, Height    float64
}

// Inventory holds frame identities from one verified archive version and the
// exact SHA-256 of the input bytes for evidence provenance.
type Inventory struct {
	Version int
	SHA256  string
	Frames  []Frame
}

// Resolve selects an exact UUID (case-insensitive) or frame name (case-sensitive).
// A repeated name is refused until the user selects a UUID.
func (i Inventory) Resolve(selector string) (Frame, error) {
	for _, frame := range i.Frames {
		if strings.EqualFold(frame.ID, selector) {
			return frame, nil
		}
	}
	var match Frame
	for _, frame := range i.Frames {
		if frame.Name == selector {
			if match.ID != "" {
				return Frame{}, &Error{Problem: fmt.Sprintf("frame name %q is ambiguous; use a frame UUID", selector)}
			}
			match = frame
		}
	}
	if match.ID == "" {
		return Frame{}, &Error{Problem: fmt.Sprintf("no frame named or identified by %q", selector)}
	}
	return match, nil
}

type archiveFiles map[string]*zip.File

type pageReference struct {
	Class          string `json:"_class"`
	ReferenceClass string `json:"_ref_class"`
	Reference      string `json:"_ref"`
}
type sketchDocument struct {
	Class string `json:"_class"`
	Pages []pageReference
}
type sketchLayer struct {
	Class         string `json:"_class"`
	ID            string `json:"do_objectID"`
	Name          string
	GroupBehavior int
	Frame         struct{ Width, Height float64 }
	Layers        []sketchLayer
}

// ReadFrames validates the supported portable 146 and native-migrated 197
// archive structures and returns an inventory. It performs no writes, does
// not extract entries, and returns an empty inventory on invalid data.
func ReadFrames(data []byte) (Inventory, error) {
	result, err := readFrames(data)
	if err != nil {
		return Inventory{}, &Error{Problem: "could not read Sketch frame inventory", Cause: err}
	}
	return result, nil
}

func readFrames(data []byte) (Inventory, error) {
	archive, err := openArchive(data)
	if err != nil {
		return Inventory{}, err
	}
	var meta struct{ Version int }
	if err = archive.decode("meta.json", &meta); err != nil {
		return Inventory{}, err
	}
	if meta.Version != 146 && meta.Version != 197 {
		return Inventory{}, fmt.Errorf("unsupported Sketch document version %d", meta.Version)
	}
	var doc sketchDocument
	if err = archive.decode("document.json", &doc); err != nil {
		return Inventory{}, err
	}
	if doc.Class != "document" {
		return Inventory{}, fmt.Errorf("invalid document class %q", doc.Class)
	}
	result := Inventory{Version: meta.Version, SHA256: fmt.Sprintf("%x", sha256.Sum256(data)), Frames: []Frame{}}
	seenPages, seenFrames := map[string]bool{}, map[string]bool{}
	for _, reference := range doc.Pages {
		pageID, ok := strings.CutPrefix(reference.Reference, "pages/")
		if reference.Class != "MSJSONFileReference" || reference.ReferenceClass != "MSImmutablePage" || !ok || !objectID.MatchString(pageID) || seenPages[strings.ToUpper(pageID)] {
			return Inventory{}, fmt.Errorf("invalid or duplicate page reference %q", reference.Reference)
		}
		seenPages[strings.ToUpper(pageID)] = true
		var page sketchLayer
		if err = archive.decode(reference.Reference+".json", &page); err != nil {
			return Inventory{}, err
		}
		if page.Class != "page" || !strings.EqualFold(page.ID, pageID) {
			return Inventory{}, fmt.Errorf("page identity or class differs from reference %q", reference.Reference)
		}
		if err = appendFrames(&result, strings.ToUpper(pageID), page.Layers, seenFrames); err != nil {
			return Inventory{}, err
		}
	}
	return result, nil
}

func appendFrames(inventory *Inventory, pageID string, layers []sketchLayer, seen map[string]bool) error {
	for _, layer := range layers {
		if layer.Class == "artboard" || layer.Class == "group" && layer.GroupBehavior == 1 {
			id := strings.ToUpper(layer.ID)
			if !objectID.MatchString(id) || strings.TrimSpace(layer.Name) == "" || len(layer.Name) > 4096 || strings.ContainsFunc(layer.Name, unicode.IsControl) || layer.Frame.Width <= 0 || layer.Frame.Height <= 0 {
				return fmt.Errorf("invalid frame identity, name or dimensions for %q", layer.Name)
			}
			if seen[id] {
				return fmt.Errorf("duplicate frame identity %s", id)
			}
			seen[id] = true
			inventory.Frames = append(inventory.Frames, Frame{ID: id, PageID: pageID, Name: layer.Name, Width: layer.Frame.Width, Height: layer.Frame.Height})
		}
		if err := appendFrames(inventory, pageID, layer.Layers, seen); err != nil {
			return err
		}
	}
	return nil
}

func openArchive(data []byte) (archiveFiles, error) {
	if len(data) > archiveLimit {
		return nil, fmt.Errorf("archive exceeds 64 MiB")
	}
	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, err
	}
	if len(reader.File) > entryLimit {
		return nil, fmt.Errorf("archive exceeds %d entries", entryLimit)
	}
	result := make(archiveFiles, len(reader.File))
	var total uint64
	for _, file := range reader.File {
		name := strings.TrimSuffix(file.Name, "/")
		if name == "." || !fs.ValidPath(name) || strings.ContainsAny(name, "\\:") {
			return nil, fmt.Errorf("invalid archive path %q", file.Name)
		}
		if _, exists := result[name]; exists {
			return nil, fmt.Errorf("duplicate archive entry %q", file.Name)
		}
		if file.UncompressedSize64 > 4*archiveLimit-total {
			return nil, fmt.Errorf("archive exceeds 256 MiB uncompressed")
		}
		if !file.Mode().IsRegular() && !file.FileInfo().IsDir() {
			return nil, fmt.Errorf("unsupported archive entry type %q", file.Name)
		}
		total += file.UncompressedSize64
		result[name] = file
	}
	return result, nil
}

func (a archiveFiles) decode(name string, out any) error {
	file, ok := a[name]
	if !ok {
		return fmt.Errorf("missing archive entry %s", name)
	}
	if !file.Mode().IsRegular() || file.UncompressedSize64 > jsonLimit {
		return fmt.Errorf("archive entry %s must be regular JSON under 8 MiB", name)
	}
	reader, err := file.Open()
	if err != nil {
		return fmt.Errorf("open %s: %w", name, err)
	}
	data, readError := io.ReadAll(io.LimitReader(reader, jsonLimit+1))
	if err = errors.Join(readError, reader.Close()); err != nil {
		return fmt.Errorf("read %s: %w", name, err)
	}
	if len(data) > jsonLimit {
		return fmt.Errorf("archive entry %s exceeds 8 MiB", name)
	}
	if err = checkJSON(data); err != nil {
		return fmt.Errorf("parse %s: %w", name, err)
	}
	if err = json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("decode %s: %w", name, err)
	}
	return nil
}

func checkJSON(data []byte) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	if err := checkValue(decoder, 0); err != nil {
		return err
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return fmt.Errorf("trailing JSON data")
	}
	return nil
}

func checkValue(decoder *json.Decoder, depth int) error {
	if depth > depthLimit {
		return fmt.Errorf("JSON nesting exceeds %d levels", depthLimit)
	}
	token, err := decoder.Token()
	if err != nil {
		return err
	}
	delimiter, container := token.(json.Delim)
	if !container {
		return nil
	}
	keys := map[string]bool{}
	for decoder.More() {
		if delimiter == '{' {
			key, err := decoder.Token()
			if err != nil {
				return err
			}
			name := key.(string)
			if keys[name] {
				return fmt.Errorf("duplicate JSON key %q", name)
			}
			keys[name] = true
		}
		if err = checkValue(decoder, depth+1); err != nil {
			return err
		}
	}
	_, err = decoder.Token()
	return err
}
