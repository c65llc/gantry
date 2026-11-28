// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package mcp

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/c65llc/gantry/core"
	"github.com/c65llc/gantry/internal/diag"
	"github.com/c65llc/gantry/internal/evidence"
	"github.com/c65llc/gantry/internal/lint"
	"github.com/c65llc/gantry/internal/lintrun"
	"github.com/c65llc/gantry/internal/project"
	"github.com/c65llc/gantry/internal/query"
	"github.com/c65llc/gantry/internal/records"
)

// tool is one MCP tool. A write tool is left out in read-only mode.
type tool struct {
	name, title, description string
	input                    map[string]any // the JSON Schema of the arguments
	write                    bool
	run                      func(s *server, args json.RawMessage) (toolResult, error)
}

// toolInfo is a tool as tools/list describes it.
type toolInfo struct {
	Name        string         `json:"name"`
	Title       string         `json:"title"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
	Annotations map[string]any `json:"annotations"`
}

// Schema helpers: an object of properties, some required, no others.
func object(required []string, props map[string]any) map[string]any {
	s := map[string]any{"type": "object", "properties": props, "additionalProperties": false}
	if len(required) > 0 {
		s["required"] = required
	}
	return s
}

func str(description string) map[string]any {
	return map[string]any{"type": "string", "description": description}
}

// tools is every tool, in the order tools/list gives them.
var tools = []tool{
	{
		name: "gantry_show", title: "Show a record",
		description: "One record as gantry show --json prints it: {kind, id, file, front, body}, where front is its front matter (a frame's is its manifest entry) and body the Markdown after it; plus recordVersion, the SHA-256 of the file that holds it.",
		input: object([]string{"ref"}, map[string]any{
			"ref": str("The record: kind:id or a bare ID, such as safe-area, ruling:safe-area, defect:D-0001, pass:001, primer:ios or evidence:<frame-id>. A bare ID is looked for among rulings, defects, passes, frames and primers, in that order."),
		}),
		run: show,
	},
	{
		name: "gantry_query", title: "Find records",
		description: "The records an expression selects, as gantry query --json prints them, under records: each one's front matter, sorted by ID. The expression is a kind (rulings, defects, passes or frames) and any number of field=value terms, all of which must hold; a list field matches when any element is the value, and a field the kind lacks is an error that lists the ones it has.",
		input: object([]string{"expr"}, map[string]any{
			"expr": str("The query, such as \"defects status=open platform=ios\" or \"rulings owner=system\"."),
		}),
		run: queryTool,
	},
	{
		name: "gantry_ruling_for_platform", title: "Get a ruling's rule for a platform",
		description: "What a ruling says for one platform, and what has gone wrong with it there. Call it before you change that UI. Returns the ruling; its recordVersion; cell, the platform's cell (null when the ruling has none); value, the cell's text for app when it has an override for it, else its default; primer, the platform's primer file and the lines of it the ruling's defects bring: each line whose defect is one of the ruling's defects, or that one of them owes (a ruling cannot name a primer line itself); and openDefects, the ruling's defects that are not closed or wontfix and whose platforms include this one or are empty.",
		input: object([]string{"ruling", "platform"}, map[string]any{
			"ruling":   str("The ruling ID, such as safe-area."),
			"platform": str("A platform gantry.yaml lists, such as ios."),
			"app":      str("An app gantry.yaml lists. Default: none, so value is the cell's default."),
		}),
		run: rulingForPlatformTool,
	},
	{
		name: "gantry_lint", title: "Lint the project",
		description: "Check the project as gantry lint --json does and return its report: {\"version\":1,\"errors\":[…],\"warnings\":[…],\"infos\":[…],\"tally\":[…]}, each finding with rule, severity, file, line, message and docs. Act on the rule, not the wording. With files, only the findings in those files are reported; the tally stays the whole project's.",
		input: object(nil, map[string]any{
			"files": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Only report findings in these project-relative files, such as docs/design/rulings/tabs.md."},
		}),
		run: lintTool,
	},
	{
		name: "gantry_rules", title: "List lint rules",
		description: "Every lint rule as gantry rules --json lists it: ID, rung, kind (correctness or quality), default severity, summary and documentation page.",
		input:       object(nil, map[string]any{}),
		run:         rules,
	},
	{
		name: "gantry_evidence_list", title: "List evidence frames",
		description: "The frames of the evidence manifest, under frames, each with its metadata and state: pulled (the image is on disk), pointer (a Git LFS pointer, not yet pulled) or missing. gantry_evidence_get returns a pulled frame's image.",
		input: object(nil, map[string]any{
			"pass":     str("Only the frames of this design pass."),
			"platform": str("Only the frames captured on this platform."),
		}),
		run: evidenceList,
	},
	{
		name: "gantry_evidence_get", title: "See an evidence frame",
		description: "One frame: its metadata as text, then the screenshot itself as image content when its type is an image. Only a pulled frame of at most 5 MiB is returned; a pointer, a missing blob or a larger file is an error that says what to do.",
		input: object([]string{"frame"}, map[string]any{
			"frame": str("The frame ID, as gantry_evidence_list lists it."),
		}),
		run: evidenceGet,
	},
}

// ToolSpec is a tool's wire name, its title and whether it writes, for the
// tests that keep the shipped skills and docs in step with the server.
type ToolSpec struct {
	Name, Title string
	Write       bool
}

// Tools lists every tool the server can offer, in tools/list order.
func Tools() []ToolSpec {
	out := make([]ToolSpec, len(tools))
	for i, t := range tools {
		out[i] = ToolSpec{Name: t.name, Title: t.title, Write: t.write}
	}
	return out
}

// listTools describes the tools the session offers.
func (s *server) listTools() []toolInfo {
	out := []toolInfo{}
	for _, t := range tools {
		if t.write && s.opts.ReadOnly {
			continue
		}
		ann := map[string]any{"title": t.title, "readOnlyHint": !t.write, "openWorldHint": false}
		if t.write {
			ann["destructiveHint"] = true
			ann["idempotentHint"] = true
		}
		out = append(out, toolInfo{Name: t.name, Title: t.title, Description: t.description, InputSchema: t.input, Annotations: ann})
	}
	return out
}

// tool finds the tool name among those the session offers.
func (s *server) tool(name string) (tool, bool) {
	i := slices.IndexFunc(tools, func(t tool) bool { return t.name == name })
	if i < 0 || (tools[i].write && s.opts.ReadOnly) {
		return tool{}, false
	}
	return tools[i], true
}

// decodeArgs decodes a tool's arguments into v, refusing unknown ones so a
// misspelt argument fails instead of being ignored.
func decodeArgs(raw json.RawMessage, v any) error {
	if len(bytes.TrimSpace(raw)) == 0 || string(bytes.TrimSpace(raw)) == "null" {
		raw = json.RawMessage("{}")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return argsError(err)
	}
	return nil
}

// encodeJSON encodes v as the CLI encodes its --json reports.
func encodeJSON(v any) []byte {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v) // the results are plain structs, maps and slices, which always encode
	return b.Bytes()
}

// load reads the project, refusing one whose gantry.yaml does not parse.
func (s *server) load() (*project.Project, error) {
	p, _, err := project.Load(s.fsys)
	if err != nil {
		return nil, err
	}
	if p == nil {
		return nil, failf("gantry.yaml does not parse; gantry_lint reports why: fix that, then retry")
	}
	return p, nil
}

// model is core's model of the project: its record files, and the first
// evidence.HeadSize bytes of each frame's blob, which is all core reads to
// tell a pulled blob from a Git LFS pointer.
func (s *server) model() (*project.Project, core.ModelResult, error) {
	p, err := s.load()
	if err != nil {
		return nil, core.ModelResult{}, err
	}
	files := core.Files{}
	for name, data := range p.Sources {
		files[name] = string(data)
	}
	for _, fr := range p.Manifest.Frames {
		blob := evidence.BlobPath(path.Clean(p.Config.Content), fr)
		head, err := readHead(s.fsys, blob)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			continue
		case err != nil:
			return nil, core.ModelResult{}, err
		}
		files[blob] = string(head)
	}
	m, err := core.Model(files) // the names are the project's own, so valid
	return p, m, err
}

// readHead is the first evidence.HeadSize bytes of name.
func readHead(fsys fs.FS, name string) ([]byte, error) {
	f, err := fsys.Open(name)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	return io.ReadAll(io.LimitReader(f, evidence.HeadSize))
}

// readAtMost reads name when it holds at most limit bytes. A larger file
// is not read past limit+1 bytes, and comes back as over, with no data.
func readAtMost(fsys fs.FS, name string, limit int) (data []byte, over bool, err error) {
	f, err := fsys.Open(name)
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = f.Close() }()
	data, err = io.ReadAll(io.LimitReader(f, int64(limit)+1))
	switch {
	case err != nil:
		return nil, false, err
	case len(data) > limit:
		return nil, true, nil
	}
	return data, false, nil
}

// required is the error for a missing required argument.
func required(name, what string) error {
	return failf("%s is required: %s", name, what)
}

func show(s *server, raw json.RawMessage) (toolResult, error) {
	var a struct {
		Ref string `json:"ref"`
	}
	if err := decodeArgs(raw, &a); err != nil {
		return toolResult{}, err
	}
	if a.Ref == "" {
		return toolResult{}, required("ref", "a record's ID or kind:id, such as safe-area or defect:D-0001")
	}
	p, err := s.load()
	if err != nil {
		return toolResult{}, err
	}
	r, found := query.Find(p, a.Ref)
	if !found {
		return toolResult{}, failf("no record %q; gantry_query lists the records", a.Ref)
	}
	return fencedJSON(encodeJSON(struct {
		query.Shown
		RecordVersion string `json:"recordVersion"`
	}{r.Shown(), recordVersion(p, r.File)})), nil
}

func queryTool(s *server, raw json.RawMessage) (toolResult, error) {
	var a struct {
		Expr string `json:"expr"`
	}
	if err := decodeArgs(raw, &a); err != nil {
		return toolResult{}, err
	}
	if a.Expr == "" {
		return toolResult{}, required("expr", "a kind and field=value terms, such as \"defects status=open\"")
	}
	p, err := s.load()
	if err != nil {
		return toolResult{}, err
	}
	got, err := query.Run(p, a.Expr) // never nil without an error
	if err != nil {
		return toolResult{}, queryError(a.Expr, err)
	}
	return fencedJSON(encodeJSON(struct {
		Records []any `json:"records"`
	}{got})), nil
}

// queryKinds are the kinds a query names.
var queryKinds = []string{"rulings", "defects", "passes", "frames"}

// queryError is the text for an expression query.Run refused, rebuilt
// from the caller's expression and the record schemas' field names only:
// query's own message for an unknown ruling field lists the profile fields
// of gantry.yaml's rulings.required, which are free text.
func queryError(expr string, err error) error {
	var fe *query.FieldError
	if errors.As(err, &fe) {
		msg := fmt.Sprintf("unknown field %q for %s; its fields are %s", fe.Field, fe.Kind, strings.Join(fe.Schema, ", "))
		if fe.Kind == "rulings" {
			msg += ", and the profile fields gantry.yaml's rulings.required adds (gantry_show on a ruling shows them)"
		}
		return toolError(msg)
	}
	words := strings.Fields(expr)
	switch {
	case len(words) == 0:
		return failf("expr is empty: write a kind and field=value terms, such as \"defects status=open\"")
	case !slices.Contains(queryKinds, words[0]):
		return failf("unknown kind %q; query rulings, defects, passes or frames", words[0])
	}
	for _, w := range words[1:] {
		if field, _, ok := strings.Cut(w, "="); !ok || field == "" {
			return failf("term %q is not field=value", w)
		}
	}
	return failf("invalid query; write a kind and field=value terms, such as \"defects status=open\"")
}

// primerResult is a platform's primer as gantry_ruling_for_platform
// returns it: its file, and the lines the ruling's defects bring.
type primerResult struct {
	File  string            `json:"file"`
	Lines []core.PrimerLine `json:"lines"`
}

// rulingForPlatform is gantry_ruling_for_platform's result.
type rulingForPlatform struct {
	Ruling        core.Ruling   `json:"ruling"`
	RecordVersion string        `json:"recordVersion"`
	Platform      string        `json:"platform"`
	Cell          *core.Cell    `json:"cell"`
	Value         string        `json:"value"`
	Primer        primerResult  `json:"primer"`
	OpenDefects   []core.Defect `json:"openDefects"`
}

// closedStatuses are the defect statuses that are not open: closed (the
// owes are discharged) and wontfix. open and fixed are both open.
var closedStatuses = []string{"closed", "wontfix"}

func rulingForPlatformTool(s *server, raw json.RawMessage) (toolResult, error) {
	var a struct {
		Ruling   string `json:"ruling"`
		Platform string `json:"platform"`
		App      string `json:"app"`
	}
	if err := decodeArgs(raw, &a); err != nil {
		return toolResult{}, err
	}
	switch {
	case a.Ruling == "":
		return toolResult{}, required("ruling", "the ruling ID, such as safe-area")
	case a.Platform == "":
		return toolResult{}, required("platform", "a platform gantry.yaml lists, such as ios")
	}
	p, m, err := s.model()
	if err != nil {
		return toolResult{}, err
	}
	i := slices.IndexFunc(m.Rulings, func(r core.Ruling) bool { return r.ID == a.Ruling })
	if i < 0 {
		// A ruling's ID must match ^[a-z0-9]+(-[a-z0-9]+)*$
		// (internal/schema/ruling.schema.json, properties.id.pattern), and
		// a ruling that fails its schema is not in the model; the filter
		// here keeps the list safe to show unfenced all the same.
		ids := []string{}
		for _, r := range m.Rulings {
			if kebab.MatchString(r.ID) {
				ids = append(ids, r.ID)
			}
		}
		slices.Sort(ids)
		return toolResult{}, failf("unknown ruling %q; the rulings are %s", a.Ruling, strings.Join(ids, ", "))
	}
	if !slices.Contains(m.Config.Platforms, a.Platform) {
		// Platform names are keys of gantry.yaml's platforms, which must
		// match ^[a-z][a-z0-9]*(-[a-z0-9]+)*$ (internal/schema/config.schema.json,
		// platforms.patternProperties, with additionalProperties false); a
		// gantry.yaml that breaks it does not load. Filtered all the same.
		known := slices.DeleteFunc(slices.Clone(m.Config.Platforms), func(pl string) bool { return !kebab.MatchString(pl) })
		return toolResult{}, failf("unknown platform %q; the platforms are %s", a.Platform, strings.Join(known, ", "))
	}
	if a.App != "" && !slices.Contains(m.Config.Apps, a.App) {
		// Apps are free text (config.schema.json: a stringList), so they
		// are not listed.
		return toolResult{}, failf("unknown app %q; gantry.yaml lists the apps", a.App)
	}
	r := m.Rulings[i]
	res := rulingForPlatform{
		Ruling: r, RecordVersion: recordVersion(p, r.File), Platform: a.Platform,
		Primer: primerResult{Lines: []core.PrimerLine{}}, OpenDefects: []core.Defect{},
	}
	if c, ok := r.Cells[a.Platform]; ok {
		res.Cell = &c
		res.Value = c.Default
		if v, ok := c.Apps[a.App]; ok && a.App != "" {
			res.Value = v
		}
	}
	var mine []core.Defect
	for _, d := range m.Defects {
		if !slices.Contains(d.Rulings, r.ID) {
			continue
		}
		mine = append(mine, d)
		if !slices.Contains(closedStatuses, d.Status) && (len(d.Platforms) == 0 || slices.Contains(d.Platforms, a.Platform)) {
			res.OpenDefects = append(res.OpenDefects, d)
		}
	}
	if j := slices.IndexFunc(m.Primers, func(pr core.Primer) bool { return pr.Platform == a.Platform }); j >= 0 {
		res.Primer.File = m.Primers[j].File
		for _, line := range m.Primers[j].Lines {
			if slices.ContainsFunc(mine, func(d core.Defect) bool { return brings(d, a.Platform, line) }) {
				res.Primer.Lines = append(res.Primer.Lines, line)
			}
		}
	}
	return fencedJSON(encodeJSON(res)), nil
}

// brings reports whether the defect d brings line of platform's primer:
// the line names d, or d owes it.
func brings(d core.Defect, platform string, line core.PrimerLine) bool {
	if line.Defect == d.ID {
		return true
	}
	return slices.ContainsFunc(d.Owes, func(o core.Owe) bool {
		return o.Primer != nil && o.Primer.Platform == platform && o.Primer.Line == line.ID
	})
}

// lintReport lints the project in fsys as gantry lint --json does and
// returns its report, its findings narrowed to files when any are given.
func lintReport(fsys fs.FS, files []string) ([]byte, error) {
	p, ds, err := project.Load(fsys)
	if err != nil {
		return nil, err
	}
	opts, err := lintrun.Options(p, ds, fsys, false)
	if err != nil {
		return nil, err
	}
	res := lint.Run(p, ds, opts)
	found := res.Diagnostics
	if len(files) > 0 {
		clean := make([]string, len(files))
		for i, f := range files {
			clean[i] = strings.TrimPrefix(path.Clean(f), "./")
		}
		found = slices.DeleteFunc(found, func(d diag.Diagnostic) bool { return !slices.Contains(clean, d.File) })
	}
	var b bytes.Buffer
	_ = diag.WriteJSON(&b, found, res.Tally) // a bytes.Buffer never fails a write
	return b.Bytes(), nil
}

func lintTool(s *server, raw json.RawMessage) (toolResult, error) {
	var a struct {
		Files []string `json:"files"`
	}
	if err := decodeArgs(raw, &a); err != nil {
		return toolResult{}, err
	}
	report, err := lintReport(s.fsys, a.Files)
	if err != nil {
		return toolResult{}, err
	}
	return fencedJSON(report), nil
}

func rules(_ *server, raw json.RawMessage) (toolResult, error) {
	if err := decodeArgs(raw, &struct{}{}); err != nil {
		return toolResult{}, err
	}
	var b bytes.Buffer
	_ = lint.WriteRulesJSON(&b) // a bytes.Buffer never fails a write
	return fencedJSON(b.Bytes()), nil
}

func evidenceList(s *server, raw json.RawMessage) (toolResult, error) {
	var a struct {
		Pass     string `json:"pass"`
		Platform string `json:"platform"`
	}
	if err := decodeArgs(raw, &a); err != nil {
		return toolResult{}, err
	}
	_, m, err := s.model()
	if err != nil {
		return toolResult{}, err
	}
	frames := slices.DeleteFunc(m.Frames, func(f core.Frame) bool {
		return a.Pass != "" && f.Pass != a.Pass || a.Platform != "" && f.Platform != a.Platform
	})
	return fencedJSON(encodeJSON(struct {
		Frames []core.Frame `json:"frames"`
	}{frames})), nil
}

// maxImageBytes is the largest blob gantry_evidence_get returns.
const maxImageBytes = 5 << 20

// kebab is a ruling ID or platform name that is safe to quote in an
// unfenced error: lowercase letters and digits in hyphenated words.
var kebab = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// plainID is a pass ID that is safe to quote in an unfenced error. Pass IDs
// are free text in the schema (pass.schema.json: id is any non-empty
// string), so one that is not plain is left out of the pull command.
var plainID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

// imageType is a MIME type MCP image content can carry.
var imageType = regexp.MustCompile(`^image/[a-z0-9][a-z0-9.+-]*$`)

// imageMIME reports whether mime is an image/* type.
func imageMIME(mime string) bool { return imageType.MatchString(mime) }

func evidenceGet(s *server, raw json.RawMessage) (toolResult, error) {
	var a struct {
		Frame string `json:"frame"`
	}
	if err := decodeArgs(raw, &a); err != nil {
		return toolResult{}, err
	}
	if a.Frame == "" {
		return toolResult{}, required("frame", "a frame ID, as gantry_evidence_list lists it")
	}
	p, m, err := s.model()
	if err != nil {
		return toolResult{}, err
	}
	i := slices.IndexFunc(m.Frames, func(f core.Frame) bool { return f.ID == a.Frame })
	if i < 0 {
		return toolResult{}, failf("unknown frame %q; gantry_evidence_list lists the frames", a.Frame)
	}
	meta := m.Frames[i]
	j := slices.IndexFunc(p.Manifest.Frames, func(f records.Frame) bool { return f.ID == a.Frame })
	if j < 0 { // the model is the manifest's frames, so this is belt and braces
		return toolResult{}, failf("unknown frame %q; gantry_evidence_list lists the frames", a.Frame)
	}
	blob := evidence.BlobPath(path.Clean(p.Config.Content), p.Manifest.Frames[j])
	// Only a pulled frame is served; every other state is refused.
	if state := evidence.State(meta.State); state != evidence.Pulled {
		switch state {
		case evidence.NotPulled:
			pull := "gantry evidence pull"
			if plainID.MatchString(meta.Pass) {
				pull += " --pass " + meta.Pass
			}
			return toolResult{}, failf("frame %q is a Git LFS pointer (state %s), not the image: run `%s`, then retry", a.Frame, state, pull)
		case evidence.Missing:
			return toolResult{}, failf("frame %q has no blob on disk (state %s); gantry_lint reports it", a.Frame, state)
		}
		return toolResult{}, failf("frame %q is not pulled, so it cannot be returned; gantry_evidence_list gives its state", a.Frame)
	}
	out := fencedJSON(encodeJSON(meta))
	if !imageMIME(meta.MIME) {
		out.Content = append(out.Content, content{Type: "text", Text: fmt.Sprintf("frame %q is not an image, so only its metadata is returned", a.Frame)})
		return out, nil
	}
	data, over, err := readAtMost(s.fsys, blob, maxImageBytes)
	switch {
	case err != nil:
		return toolResult{}, err
	case over:
		return toolResult{}, failf("frame %q is over the 5 MiB (%d bytes) an image result may carry", a.Frame, maxImageBytes)
	}
	// An image is pixels to the model, not text it could read as
	// instructions; the metadata before it is fenced.
	out.Content = append(out.Content, content{Type: "image", Data: base64.StdEncoding.EncodeToString(data), MimeType: meta.MIME})
	return out, nil
}
