// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package lint

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"

	"github.com/bmatcuk/doublestar/v4"

	"github.com/c65llc/gantry/internal/diag"
	"github.com/c65llc/gantry/internal/evidence"
	"github.com/c65llc/gantry/internal/project"
	"github.com/c65llc/gantry/internal/yamlschema"
)

// evidenceRules are the evidence rung's rules. They check every frame's
// identity without downloading it: lint reads at most evidence.HeadSize
// bytes of each blob, which is enough to tell a Git LFS pointer from the
// real file, and never hashes a pulled file (gantry evidence verify does).
var evidenceRules = []Rule{
	correctness(diag.RungEvidence, "evidence-blob-missing", "A manifest entry has no file, real or LFS pointer, at its blob path.", ruleBlobMissing),
	correctness(diag.RungEvidence, "evidence-hash-mismatch", "A frame's LFS pointer names another oid than the manifest's sha256, or another size than its bytes.", ruleHashMismatch),
	correctness(diag.RungEvidence, "evidence-not-lfs", "The project has frames, and .gitattributes does not store the evidence blob directory through Git LFS.", ruleNotLFS),
	{
		ID: "evidence-unreferenced", Rung: diag.RungEvidence, Default: diag.Warn, Run: ruleUnreferenced,
		Summary: "A frame in the manifest is cited by no defect, amendment or @evidence reference, and belongs to no pass.",
	},
	{
		ID: "evidence-not-pulled", Rung: diag.RungEvidence, Default: diag.Info, Run: ruleNotPulled,
		Summary: "Frames whose blob is still an LFS pointer, so their content is unchecked until they are pulled.",
	},
}

// gitAttributes is the project-root attributes file evidence-not-lfs reads.
const gitAttributes = ".gitattributes"

// notPulledListed is how many frames evidence-not-pulled names.
const notPulledListed = 10

// evidenceScan is every manifest frame and what is at its blob path, with
// the line of each manifest path.
type evidenceScan struct {
	frames []frameBlob
	lines  map[string]int
}

// frameBlob is one manifest frame and what is at its blob path.
type frameBlob struct {
	id, sha string
	bytes   int64
	pass    string
	at      string // frames[i]
	line    int
	blob    string
	state   evidence.State
	pointer evidence.Pointer
	err     error // the blob could not be read
}

// scanEvidence inspects every manifest frame's blob once per lint run and
// keeps the result in ctx for the other evidence rules.
func scanEvidence(p *project.Project, ctx *Context) *evidenceScan {
	if ctx.evidence != nil {
		return ctx.evidence
	}
	sc := &evidenceScan{lines: map[string]int{}}
	if root, _ := yamlschema.Decode(p.Manifest.File, p.Sources[p.Manifest.File]); root != nil {
		sc.lines = yamlschema.Lines(root)
	}
	for i, f := range p.Manifest.Frames {
		at := fmt.Sprintf("frames[%d]", i)
		fb := frameBlob{id: f.ID, sha: f.SHA256, bytes: f.Bytes, pass: f.Pass, at: at, line: sc.lines[at],
			blob: evidence.BlobPath(p.Config.Content, f)}
		fb.state, fb.pointer, fb.err = evidence.Inspect(p.FS, fb.blob)
		sc.frames = append(sc.frames, fb)
	}
	ctx.evidence = sc
	return sc
}

// ruleBlobMissing reports each frame with no file at its blob path, or one
// that cannot be read.
func ruleBlobMissing(p *project.Project, ctx *Context) ([]diag.Diagnostic, int) {
	var out []diag.Diagnostic
	fbs := scanEvidence(p, ctx).frames
	for _, fb := range fbs {
		var msg string
		switch {
		case fb.err != nil:
			msg = fmt.Sprintf("frame %s: its blob %s cannot be read: %v", fb.id, fb.blob, fb.err)
		case fb.state == evidence.Missing:
			msg = fmt.Sprintf("frame %s has no file, real or LFS pointer, at %s", fb.id, fb.blob)
		default:
			continue
		}
		out = append(out, finding("evidence-blob-missing", p.Manifest.File, fb.at, fb.line, msg))
	}
	return out, len(fbs)
}

// ruleHashMismatch compares each LFS pointer's oid and size with the
// manifest. It examines the pointers: a pulled file is not hashed, and a
// missing one has nothing to compare.
func ruleHashMismatch(p *project.Project, ctx *Context) ([]diag.Diagnostic, int) {
	var out []diag.Diagnostic
	examined := 0
	for _, fb := range scanEvidence(p, ctx).frames {
		if fb.err != nil || fb.state != evidence.NotPulled {
			continue
		}
		examined++
		var why []string
		if fb.pointer.OID != fb.sha {
			why = append(why, fmt.Sprintf("its LFS pointer has oid %s, and the manifest sha256 %s", fb.pointer.OID, fb.sha))
		}
		if fb.pointer.Size != fb.bytes {
			why = append(why, fmt.Sprintf("its LFS pointer has size %d, and the manifest bytes %d", fb.pointer.Size, fb.bytes))
		}
		if len(why) > 0 {
			out = append(out, finding("evidence-hash-mismatch", p.Manifest.File, fb.at, fb.line,
				fmt.Sprintf("frame %s: %s", fb.id, strings.Join(why, "; "))))
		}
	}
	return out, examined
}

// ruleNotLFS checks, once per project with frames, that .gitattributes
// stores the blob directory through Git LFS.
func ruleNotLFS(p *project.Project, _ *Context) ([]diag.Diagnostic, int) {
	if len(p.Manifest.Frames) == 0 {
		return nil, 0
	}
	dir := path.Join(p.Config.Content, "evidence/blobs")
	want := fmt.Sprintf("add `%s/** filter=lfs diff=lfs merge=lfs -text` (git lfs track writes it)", dir)
	data, err := fs.ReadFile(p.FS, gitAttributes)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return []diag.Diagnostic{finding("evidence-not-lfs", p.Manifest.File, "", 0,
			fmt.Sprintf("there is no %s, so the blobs under %s are committed as regular git objects; %s", gitAttributes, dir, want))}, 1
	case err != nil:
		return []diag.Diagnostic{finding("evidence-not-lfs", gitAttributes, "", 0,
			fmt.Sprintf("%s cannot be read: %v", gitAttributes, err))}, 1
	case !lfsTracked(string(data), path.Join(dir, "x/y.png")):
		return []diag.Diagnostic{finding("evidence-not-lfs", gitAttributes, "", 0,
			fmt.Sprintf("no line stores %s through Git LFS (filter=lfs); %s", dir, want))}, 1
	}
	return nil, 1
}

// lfsTracked reports whether the .gitattributes text attrs gives name the
// filter=lfs attribute. As in git, a pattern with no slash matches the
// file's base name at any depth, a leading slash anchors at the root, and
// the last line that matches and sets or unsets filter wins.
func lfsTracked(attrs, name string) bool {
	lfs := false
	for line := range strings.Lines(attrs) {
		fields := strings.Fields(line)
		if len(fields) == 0 || strings.HasPrefix(fields[0], "#") {
			continue
		}
		pattern, subject := fields[0], name
		if !strings.Contains(pattern, "/") {
			subject = path.Base(name)
		}
		if ok, _ := doublestar.Match(strings.TrimPrefix(pattern, "/"), subject); !ok {
			continue
		}
		for _, attr := range fields[1:] {
			switch {
			case attr == "filter=lfs":
				lfs = true
			case strings.HasPrefix(attr, "filter=") || attr == "-filter" || attr == "!filter":
				lfs = false
			}
		}
	}
	return lfs
}

// ruleUnreferenced reports each frame that no defect's frames, amendment's
// evidence or @evidence reference cites, and that has no pass: a pass's
// frames are the entries tagged with its ID, so a tagged frame is cited.
func ruleUnreferenced(p *project.Project, ctx *Context) ([]diag.Diagnostic, int) {
	cited := map[string]bool{}
	for _, d := range p.Defects {
		for _, id := range d.Frames {
			cited[id] = true
		}
	}
	for _, r := range p.Rulings {
		for _, am := range r.Amendments {
			for _, id := range am.Evidence {
				cited[id] = true
			}
		}
	}
	for _, c := range citations(p) {
		if c.Kind == "evidence" {
			cited[c.ID] = true
		}
	}
	var out []diag.Diagnostic
	fbs := scanEvidence(p, ctx).frames
	for _, fb := range fbs {
		if fb.pass != "" || cited[fb.id] {
			continue
		}
		out = append(out, finding("evidence-unreferenced", p.Manifest.File, fb.at, fb.line,
			fmt.Sprintf("frame %s is cited by no defect frames, amendment evidence or @evidence reference, and belongs to no pass", fb.id)))
	}
	return out, len(fbs)
}

// ruleNotPulled reports, in one finding, the frames whose blob is an LFS
// pointer, by name: a frame lint could not see is never reported clean.
func ruleNotPulled(p *project.Project, ctx *Context) ([]diag.Diagnostic, int) {
	var ids []string
	sc := scanEvidence(p, ctx)
	fbs := sc.frames
	for _, fb := range fbs {
		if fb.err == nil && fb.state == evidence.NotPulled {
			ids = append(ids, fb.id)
		}
	}
	if len(ids) == 0 {
		return nil, len(fbs)
	}
	noun := "frames"
	if len(ids) == 1 {
		noun = "frame"
	}
	list := strings.Join(ids[:min(len(ids), notPulledListed)], ", ")
	if more := len(ids) - notPulledListed; more > 0 {
		list += fmt.Sprintf(", …and %d more", more)
	}
	return []diag.Diagnostic{finding("evidence-not-pulled", p.Manifest.File, "frames", sc.lines["frames"],
		fmt.Sprintf("%d %s not pulled: %s; run gantry evidence pull", len(ids), noun, list))}, len(fbs)
}
