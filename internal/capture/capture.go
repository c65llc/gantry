// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Package capture records screenshots as evidence frames: it stores each
// file's bytes as a blob under the content directory, once per hash, and
// appends a frame for it to the evidence manifest, keeping the manifest's
// comments. `gantry evidence add` and the MCP tool gantry_evidence_add both
// go through Add.
package capture

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	_ "image/gif"  // registers the decoder DecodeConfig uses
	_ "image/jpeg" // registers the decoder DecodeConfig uses
	_ "image/png"  // registers the decoder DecodeConfig uses
	"io/fs"
	"maps"
	"mime"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/c65llc/gantry/internal/config"
	"github.com/c65llc/gantry/internal/evidence"
	"github.com/c65llc/gantry/internal/format"
	"github.com/c65llc/gantry/internal/motion"
	"github.com/c65llc/gantry/internal/project"
	"github.com/c65llc/gantry/internal/records"
)

var (
	kebabLabel = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	nonLabel   = regexp.MustCompile(`[^a-z0-9]+`)
)

// MaxBytes is the largest file a capture records, whoever asks: the MCP
// tool and core's Capture both refuse a larger one with ErrTooBig.
const MaxBytes = 64 << 20

// ErrTooBig is the sentence for a file over MaxBytes.
const ErrTooBig = "the file is larger than 64 MiB, the most gantry_evidence_add records"

// Input is one file to record: its name as the caller gave it (only its
// base name and extension are used), and its bytes.
type Input struct {
	Name string
	Data []byte
}

// Options describe the frames: where and how they were captured. Platform
// and Appearance are required; Label names the frame, and with it only one
// input may be given. Kind is frame (and what "" means), clip or trace.
type Options struct{ Platform, Appearance, Pass, Device, App, Label, Note, Kind string }

// HeadFunc reports the commit the frames are captured at, as hostexec.Head does:
// evidence.ErrNotWorkTree and evidence.ErrNoCommits leave the frames
// without a commit, with a warning.
type HeadFunc func() (sha string, dirty bool, err error)

// Result is what Add recorded: the new frames, in input order; the warnings
// to show (a frame without a commit, a blob Git LFS would not store); the
// files written, blobs first and the manifest last; the manifest's path;
// whether any blob was new; and whether .gitattributes stores every blob
// through Git LFS.
type Result struct {
	Frames     []records.Frame
	Warnings   []string
	Written    []string
	Manifest   string
	WroteBlobs bool
	Tracked    bool
}

// ErrNotLoaded is returned when gantry.yaml does not load.
var ErrNotLoaded = errors.New("gantry.yaml does not load; run gantry lint")

// Kind is the kind of a Problem.
type Kind int

// The problems Add checks for.
const (
	ManifestInvalid   Kind = iota + 1 // the manifest does not load
	UnknownPlatform                   // Options.Platform is not in gantry.yaml
	UnknownAppearance                 // Options.Appearance is not in gantry.yaml
	UnknownPass                       // Options.Pass names no pass
	UnknownApp                        // Options.App is not in gantry.yaml
	LabelNotKebab                     // a frame's label is not kebab-case
	LabelRepeated                     // two inputs would take the same label
	LabelTaken                        // a frame already has the label
	UnknownKind                       // Options.Kind is not frame, clip or trace
	NotAClip                          // a clip's file is not WebM, MP4 or GIF
	NotATrace                         // a trace's file is not a valid trace
	InvalidFigma                      // design evidence is incomplete or invalid
)

// Problem is one reason Add wrote nothing. Value is the option or label it
// is about, empty for ManifestInvalid; String is the CLI's sentence for it,
// which may quote gantry.yaml and the manifest.
type Problem struct {
	Kind  Kind
	Value string
	text  string
}

func (p Problem) String() string { return p.text }

// InvalidError is every problem found before anything was written.
type InvalidError struct{ Problems []Problem }

func (e *InvalidError) Error() string {
	texts := make([]string, len(e.Problems))
	for i, p := range e.Problems {
		texts[i] = p.text
	}
	return strings.Join(texts, "; ")
}

// Check loads the project in fsys and returns the problems Add would refuse
// inputs for, without writing anything. A project that cannot be read is
// its error; a gantry.yaml that does not load is ErrNotLoaded.
func Check(fsys fs.FS, inputs []Input, o Options) ([]Problem, error) {
	_, bad, err := plan(fsys, inputs, o)
	return bad, err
}

// staged is the work Add plans before writing: the project, the frames
// and the blobs they need.
type staged struct {
	p        *project.Project
	manifest string
	added    []records.Frame
	blobs    map[string][]byte
	taken    map[string]bool
	addedIDs map[string]bool
}

// loadStage loads the manifest and the labels already in use.
func loadStage(fsys fs.FS) (staged, []Problem, error) {
	p, ds, err := project.Load(fsys)
	switch {
	case err != nil:
		return staged{}, nil, err
	case p == nil:
		return staged{}, nil, ErrNotLoaded
	}
	content := path.Clean(p.Config.Content)
	st := staged{
		p: p, manifest: path.Join(content, "evidence", "manifest.yaml"),
		blobs: map[string][]byte{}, taken: map[string]bool{}, addedIDs: map[string]bool{},
	}
	for _, f := range p.Manifest.Frames {
		st.taken[f.ID] = true
	}
	var bad []Problem
	for _, d := range ds {
		if d.File == st.manifest {
			bad = append(bad, Problem{ManifestInvalid, "", fmt.Sprintf("%s does not load (%s); fix it with gantry lint first", st.manifest, d.Message)})
			break
		}
	}
	return st, bad, nil
}

// plan loads the project and builds the frames, checking everything
// before anything is written.
func plan(fsys fs.FS, inputs []Input, o Options) (staged, []Problem, error) {
	st, bad, err := loadStage(fsys)
	if err != nil {
		return staged{}, nil, err
	}
	bad = append(bad, checkContext(st.p, o)...)
	if o.Kind != "" && !slices.Contains(evidence.Kinds, o.Kind) {
		bad = append(bad, Problem{UnknownKind, o.Kind, fmt.Sprintf("kind %s is not one of %s", o.Kind, strings.Join(evidence.Kinds, ", "))})
	}

	for _, in := range inputs {
		f := describe(in, o)
		if why := checkKind(in, f); why != nil {
			bad = append(bad, *why)
		}
		if why := st.addFrame(f, in.Data); why != nil {
			bad = append(bad, *why)
		}
	}
	return st, bad, nil
}

// addFrame stages a frame and its content-addressed bytes once per hash.
func (st *staged) addFrame(f records.Frame, data []byte) *Problem {
	switch {
	case !kebabLabel.MatchString(f.ID):
		return &Problem{LabelNotKebab, f.ID, fmt.Sprintf("label %q is not kebab-case (lower-case words joined by -)", f.ID)}
	case st.addedIDs[f.ID]:
		return &Problem{LabelRepeated, f.ID, fmt.Sprintf("label %s is used by more than one file", f.ID)}
	case st.taken[f.ID]:
		return &Problem{LabelTaken, f.ID, fmt.Sprintf("label %s is already a frame; give this one another label", f.ID)}
	}
	st.addedIDs[f.ID] = true
	st.added = append(st.added, f)
	st.blobs[evidence.BlobPath(path.Clean(st.p.Config.Content), f)] = data
	return nil
}

// Add records each input as a frame: its blob goes under the content
// directory (once per hash) and the manifest is rewritten in its canonical
// form with the new frames, its comments kept. Everything is checked before
// anything is written: an unknown platform, appearance, pass or app, or a
// label that is not kebab-case or is taken, is an *InvalidError listing
// every problem. A gantry.yaml that does not load is ErrNotLoaded; a
// project that cannot be read, head failing otherwise, and a write that
// fails return that error. Blobs are written before the manifest, so a
// manifest never names a blob that was not written.
func Add(w project.WriteFS, head HeadFunc, inputs []Input, o Options) (Result, error) {
	st, bad, err := plan(w, inputs, o)
	if err != nil {
		return Result{}, err
	}
	if len(bad) > 0 {
		return Result{}, &InvalidError{bad}
	}
	res := newResult(st)
	sha, dirty, err := head()
	switch {
	case errors.Is(err, evidence.ErrNotWorkTree):
		res.Warnings = append(res.Warnings, "not a git work tree; frames carry no commit")
		sha, dirty = "", false
	case errors.Is(err, evidence.ErrNoCommits):
		res.Warnings = append(res.Warnings, "no commits yet; frames carry no commit")
		sha, dirty = "", false
	case err != nil:
		return Result{}, err
	}
	for i := range st.added {
		st.added[i].Commit, st.added[i].Dirty = sha, dirty
	}
	data, err := appendFrames(st.manifest, st.p.Sources[st.manifest], st.added, st.p.Config)
	if err != nil {
		return Result{}, err
	}
	return writeStaged(w, st, res, data)
}

func newResult(st staged) Result {
	return Result{Manifest: st.manifest, Frames: []records.Frame{}, Warnings: []string{}, Written: []string{}}
}

func writeStaged(w project.WriteFS, st staged, res Result, data []byte) (Result, error) {
	names := slices.Sorted(maps.Keys(st.blobs))
	for _, name := range names {
		if _, err := fs.Stat(w, name); err == nil {
			continue // the same bytes are already stored
		}
		if err := w.WriteFile(name, st.blobs[name]); err != nil {
			return Result{}, err
		}
		res.Written = append(res.Written, name)
	}
	if err := w.WriteFile(st.manifest, data); err != nil {
		return Result{}, err
	}
	res.Written = append(res.Written, st.manifest)
	res.Frames = append(res.Frames, st.added...)
	res.WroteBlobs = len(res.Written) > 1
	blobDir := path.Join(path.Dir(st.manifest), "blobs")
	attrs, _ := fs.ReadFile(w, ".gitattributes") // absent is empty
	var untracked []string
	for _, name := range names {
		if !evidence.LFSTracked(string(attrs), name) {
			untracked = append(untracked, name)
		}
	}
	res.Tracked = len(untracked) == 0
	if st.p.Config.EvidenceBackend == config.GitBackend {
		// Regular git objects on purpose: nothing to warn about, and no LFS.
		res.Tracked = false
	} else if !res.Tracked {
		res.Warnings = append(res.Warnings, fmt.Sprintf("warning: the project's .gitattributes does not store %s through Git LFS, so git would commit it as a regular object; run `git lfs track \"%s/**\"` from the project directory before git add",
			untracked[0], blobDir))
	}
	return res, nil
}

// checkContext reports what in o the project does not know.
func checkContext(p *project.Project, o Options) []Problem {
	var bad []Problem
	if _, ok := p.Config.Platforms[o.Platform]; !ok {
		bad = append(bad, Problem{UnknownPlatform, o.Platform, fmt.Sprintf("no platform %s in gantry.yaml", o.Platform)})
	}
	switch {
	case len(p.Config.Appearances) == 0:
		bad = append(bad, Problem{UnknownAppearance, o.Appearance, fmt.Sprintf("gantry.yaml lists no appearances; add the ones you capture, such as appearances: [%s]", o.Appearance)})
	case !slices.Contains(p.Config.Appearances, o.Appearance):
		bad = append(bad, Problem{UnknownAppearance, o.Appearance, fmt.Sprintf("appearance %s is not one of gantry.yaml's appearances (%s)", o.Appearance, strings.Join(p.Config.Appearances, ", "))})
	}
	if o.Pass != "" {
		if _, ok := p.Passes[o.Pass]; !ok {
			bad = append(bad, Problem{UnknownPass, o.Pass, p.NoPass(o.Pass)})
		}
	}
	if o.App != "" && !slices.Contains(p.Config.Apps, o.App) {
		bad = append(bad, Problem{UnknownApp, o.App, fmt.Sprintf("no app %s in gantry.yaml", o.App)})
	}
	return bad
}

// checkKind is the problem with in as evidence of f's kind, or nil: a
// clip must be a video or GIF, and a trace a valid trace.
func checkKind(in Input, f records.Frame) *Problem {
	name := filepath.Base(in.Name)
	switch f.Kind {
	case evidence.KindClip:
		if !slices.Contains(evidence.ClipMIMEs, f.MIME) {
			return &Problem{NotAClip, name, fmt.Sprintf("%s is %s, and a clip is WebM, MP4 or GIF", name, f.MIME)}
		}
	case evidence.KindTrace:
		if _, err := motion.ParseTrace(in.Data); err != nil {
			return &Problem{NotATrace, name, fmt.Sprintf("%s is %v", name, err)}
		}
	}
	return nil
}

// describe is the frame for one input, without its commit.
func describe(in Input, o Options) records.Frame {
	sha, n, _ := evidence.Hash(bytes.NewReader(in.Data)) // reading memory cannot fail
	mt := mimeOf(in.Name, in.Data)
	kind := o.Kind
	switch kind {
	case evidence.KindFrame:
		kind = "" // the default, which the manifest does not write
	case evidence.KindTrace:
		mt = motion.TraceMIME
	}
	f := records.Frame{
		ID: o.Label, SHA256: sha, Bytes: n, MIME: mt, Kind: kind,
		Platform: o.Platform, Device: o.Device, Appearance: o.Appearance, App: o.App, Pass: o.Pass, Note: o.Note,
	}
	if f.ID == "" {
		f.ID = defaultLabel(o, in.Name)
	}
	if slices.Contains([]string{"image/png", "image/jpeg", "image/gif"}, mt) {
		if cfg, _, err := image.DecodeConfig(bytes.NewReader(in.Data)); err == nil {
			f.Width, f.Height = cfg.Width, cfg.Height
		}
	}
	return f
}

// mimeOf is the media type of data, sniffed from its first 512 bytes, else
// guessed from name's extension, without parameters.
func mimeOf(name string, data []byte) string {
	t := sniff(data[:min(len(data), 512)])
	if t == "application/octet-stream" {
		if byExt := mime.TypeByExtension(filepath.Ext(name)); byExt != "" {
			t = byExt
		}
	}
	if base, _, err := mime.ParseMediaType(t); err == nil {
		return base
	}
	return t
}

// defaultLabel is <pass>-<platform>-<appearance>-<stem>, skipping empty
// parts, lower-cased, with runs of anything but a-z and 0-9 made one dash.
func defaultLabel(o Options, name string) string {
	stem := strings.TrimSuffix(filepath.Base(name), filepath.Ext(name))
	var parts []string
	for _, s := range []string{o.Pass, o.Platform, o.Appearance, stem} {
		if s != "" {
			parts = append(parts, s)
		}
	}
	label := nonLabel.ReplaceAllString(strings.ToLower(strings.Join(parts, "-")), "-")
	return strings.Trim(label, "-")
}

// manifestFrame is a frame as the manifest writes it. The commit and the
// dirty flag are present for captures even outside a work tree; design
// renders carry their pinned Figma revision instead.
type manifestFrame struct {
	ID         string                   `yaml:"id"`
	SHA256     string                   `yaml:"sha256"`
	Bytes      int64                    `yaml:"bytes"`
	MIME       string                   `yaml:"mime"`
	Kind       string                   `yaml:"kind,omitempty"`
	Width      int                      `yaml:"width"`
	Height     int                      `yaml:"height"`
	Platform   string                   `yaml:"platform,omitempty"`
	Device     string                   `yaml:"device,omitempty"`
	Appearance string                   `yaml:"appearance,omitempty"`
	App        string                   `yaml:"app,omitempty"`
	Pass       string                   `yaml:"pass,omitempty"`
	Commit     *string                  `yaml:"commit,omitempty"`
	Dirty      *bool                    `yaml:"dirty,omitempty"`
	Source     string                   `yaml:"source,omitempty"`
	Figma      *records.FigmaProvenance `yaml:"figma,omitempty"`
	Note       string                   `yaml:"note,omitempty"`
}

// appendFrames is the manifest src with frames added to its frames
// sequence, in the form gantry fmt leaves it. Everything already in src,
// comments included, is kept as written; an empty or absent src starts a
// new manifest.
func appendFrames(file string, src []byte, frames []records.Frame, cfg *config.Config) ([]byte, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(src, &doc); err != nil {
		return nil, err
	}
	if doc.Kind == 0 {
		doc = yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{{Kind: yaml.MappingNode, Tag: "!!map"}}}
	}
	root := doc.Content[0]
	var seq *yaml.Node
	for i := 0; i+1 < len(root.Content); i += 2 {
		if root.Content[i].Value == "frames" {
			seq = root.Content[i+1]
		}
	}
	if seq == nil {
		seq = &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
		root.Content = append(root.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "frames"}, seq)
	}
	for _, f := range frames {
		var n yaml.Node
		entry := manifestFrame{
			ID: f.ID, SHA256: f.SHA256, Bytes: f.Bytes, MIME: f.MIME, Kind: f.Kind, Width: f.Width, Height: f.Height,
			Platform: f.Platform, Device: f.Device, Appearance: f.Appearance, App: f.App, Pass: f.Pass,
			Source: f.Source, Figma: f.Figma, Note: f.Note,
		}
		if f.Source != "figma" {
			entry.Commit, entry.Dirty = &f.Commit, &f.Dirty
		}
		if err := n.Encode(entry); err != nil {
			return nil, err
		}
		seq.Content = append(seq.Content, &n)
	}
	raw, err := yaml.Marshal(&doc)
	if err != nil {
		return nil, err
	}
	return format.File(file, raw, cfg)
}
