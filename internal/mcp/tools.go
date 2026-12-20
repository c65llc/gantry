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
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/c65llc/gantry/core"
	"github.com/c65llc/gantry/internal/capture"
	"github.com/c65llc/gantry/internal/diag"
	"github.com/c65llc/gantry/internal/evidence"
	"github.com/c65llc/gantry/internal/lint"
	"github.com/c65llc/gantry/internal/lintrun"
	"github.com/c65llc/gantry/internal/project"
	"github.com/c65llc/gantry/internal/query"
	"github.com/c65llc/gantry/internal/records"
	"github.com/c65llc/gantry/internal/scaffold"
	"github.com/c65llc/gantry/internal/textdiff"
)

// tool is one MCP tool. A write tool is left out in read-only mode; an
// idempotent one leaves the project as it was when called again with the
// same arguments.
type tool struct {
	name, title, description string
	input                    map[string]any // the JSON Schema of the arguments
	write, idempotent        bool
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

func strList(description string) map[string]any {
	return map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": description}
}

// writeProps are the arguments every write tool takes, with props added.
func writeProps(props map[string]any) map[string]any {
	props["preview"] = map[string]any{"type": "boolean", "description": "Write nothing; return what the call would write and the lint it would leave. Default false."}
	props["format"] = formatProperty
	return props
}

// baseVersionProperty is a write tool's baseVersion argument.
var baseVersionProperty = str("The recordVersion gantry_show or gantry_ruling_for_platform returned for the record. When it no longer matches, the call is a conflict and writes nothing. Default: no check.")

// writeResultDoc is the result every write tool describes.
const writeResultDoc = " Returns {version, preview, files, created, recordVersion, warnings, lint}: the files written (or a preview's that would be), the IDs created, the record's new recordVersion, and the lint report for those files. A preview also returns contents (each text file whole) or, with format \"diff\", diffs."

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
		description: "What a ruling says for one platform, and what has gone wrong with it there. Call it before you change that UI. Returns the ruling; its recordVersion; cell, the platform's cell (null when the ruling has none); value, the cell's text for app when it has an override for it, else its default; primer, the platform's primer file and the lines of it the ruling's defects bring: each line whose defect is one of the ruling's defects, or that one of them owes (a ruling cannot name a primer line itself); and openDefects, the ruling's defects that are not closed or wontfix and whose platforms include this one or are empty. A ruling whose base is set is a base ruling, read from the base gantry.yaml's extends pins: the project's own tests must hold it, it is read-only here, its source is its file in the vendored copy, and exempt, when present, gives the platforms the project does not follow it on (every one when empty) and why.",
		input: object([]string{"ruling", "platform"}, map[string]any{
			"ruling":        str("The ruling ID, such as safe-area."),
			"platform":      str("A platform gantry.yaml lists, such as ios."),
			"app":           str("An app gantry.yaml lists. Default: none, so value is the cell's default."),
			"includeInputs": map[string]any{"type": "boolean", "description": "Include versioned readInputs from the same observed model: files, consumed prefixes, discovery, optional absence and supported base providers. Refuses changed or incomplete inputs. Default false; recordVersion remains the ruling edit precondition."},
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
	{
		name: "gantry_ruling_new", title: "Start a ruling", write: true,
		description: "Start a ruling for a UI pattern, as gantry new ruling does: a draft with the project's platforms and an empty rule for each, ready to be filled in by amending it." + writeResultDoc,
		input: object([]string{"id", "noun"}, writeProps(map[string]any{
			"id":   str("The ruling ID, kebab-case, such as tab-bar."),
			"noun": str("What the pattern is called, such as Tab bar."),
		})),
		run: rulingNew,
	},
	{
		name: "gantry_defect_new", title: "File a defect", write: true,
		description: "File an open defect under the next ID, as gantry new defect does." + writeResultDoc,
		input: object([]string{"title"}, writeProps(map[string]any{
			"title":     str("What is wrong, in one line."),
			"class":     str("The root-cause class, one of gantry.yaml's defects.classes, such as unread."),
			"severity":  str("One of gantry.yaml's defects.severities, such as polish."),
			"rulings":   strList("The rulings it breaks, by ID."),
			"platforms": strList("The platforms it affects."),
			"apps":      strList("The apps it affects."),
			"frames":    strList("The evidence frames that show it, by ID (gantry_evidence_add records one)."),
		})),
		run: defectNew,
	},
	{
		name: "gantry_defect_close", title: "Close a defect", write: true, idempotent: true,
		description: "Close a defect, as gantry close does: set its status to closed and, when owes is given, replace what it owes. A defect that does not owe what its class needs is still closed, and lint reports defect-closed-owing." + writeResultDoc,
		input: object([]string{"defect"}, writeProps(map[string]any{
			"defect":      str("The defect ID, such as D-0001."),
			"owes":        strList("What the fix discharges, each one of assertion:<kind>:<platform>:<symbol>, primer:<platform>:<line-id>, gate:<gate>#<check> or amendment:<ruling>@<date>. Default: keep the defect's owes."),
			"baseVersion": baseVersionProperty,
		})),
		run: defectClose,
	},
	{
		name: "gantry_ruling_amend", title: "Amend a ruling", write: true,
		description: "Append an amendment to a ruling, dated today, as gantry amend does. A base ruling (one whose base is set: gantry.yaml's extends reads it from another project) is read-only here and is refused; it changes in the base's own repository." + writeResultDoc,
		input: object([]string{"ruling", "summary", "replaces"}, writeProps(map[string]any{
			"ruling":      str("The ruling ID, such as safe-area."),
			"summary":     str("What the amendment changes."),
			"replaces":    str("The <ruling:pass:section> it replaces, or none."),
			"change":      map[string]any{"type": "string", "enum": []string{"answer", "none", "scope"}, "description": "What kind of change it is."},
			"by":          str("Who ruled."),
			"pass":        str("The design pass it came from."),
			"assertions":  strList("Assertions that hold the new answer, each <kind>:<platform>:<symbol>."),
			"evidence":    strList("Evidence frame IDs that show the new answer; gantry_evidence_list lists them."),
			"baseVersion": baseVersionProperty,
		})),
		run: rulingAmend,
	},
	{
		name: "gantry_evidence_add", title: "Record a screenshot", write: true,
		description: "Record a file in the project as evidence, as gantry evidence add does: a screenshot (kind frame, the default), a recording of a transition (clip) or measured animation timings (trace). Its blob is stored under the content directory and an entry is appended to the manifest, stamped with the commit. Then cite the frame in a defect's frames." + writeResultDoc,
		input: object([]string{"path", "platform", "appearance"}, writeProps(map[string]any{
			"path":       str("The file, relative to the project directory and inside it, such as shots/home.png."),
			"platform":   str("The platform it was captured on, one gantry.yaml lists."),
			"appearance": str("The appearance, one of gantry.yaml's appearances, such as dark."),
			"pass":       str("The design pass it belongs to."),
			"device":     str("The device it was captured on."),
			"app":        str("The app, one gantry.yaml lists."),
			"label":      str("The frame ID, kebab-case. Default: <pass>-<platform>-<appearance>-<file name>."),
			"note":       str("A note on the frame."),
			"kind":       map[string]any{"type": "string", "enum": evidence.Kinds, "description": "frame (a screenshot, the default), clip (a WebM, MP4 or GIF of a transition) or trace (animation timings, as JSON in Gantry's trace format)."},
		})),
		run: evidenceAdd,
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
			ann["idempotentHint"] = t.idempotent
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
	p, _, err := loadFrom(s.fsys, project.DefaultBase)
	return p, err
}

func loadFrom(fsys fs.FS, base project.BaseSource) (*project.Project, []diag.Diagnostic, error) {
	p, ds, err := project.LoadWith(fsys, base)
	if err != nil {
		return nil, ds, err
	}
	if p == nil {
		return nil, ds, failf("gantry.yaml does not parse; gantry_lint reports why: fix that, then retry")
	}
	return p, ds, nil
}

// model is core's model of the project: its record files, and the first
// evidence.HeadSize bytes of each frame's blob, which is all core reads to
// tell a pulled blob from a Git LFS pointer.
func (s *server) model() (*project.Project, core.ModelResult, error) {
	return modelFrom(s.fsys, project.DefaultBase)
}

// modelFrom keeps project loading and evidence reads on the same supplied view.
func modelFrom(fsys fs.FS, base project.BaseSource) (*project.Project, core.ModelResult, error) {
	p, ds, err := loadFrom(fsys, base)
	if err != nil {
		return nil, core.ModelResult{}, err
	}
	return modelFor(p, fsys, ds)
}

// modelFor uses only the supplied loaded project and its matching evidence view.
func modelFor(p *project.Project, fsys fs.FS, ds []diag.Diagnostic) (*project.Project, core.ModelResult, error) {
	heads := core.Files{}
	for _, fr := range p.Manifest.Frames {
		blob := evidence.BlobPath(path.Clean(p.Config.Content), fr)
		head, err := readHead(fsys, blob)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			continue
		case err != nil:
			return nil, core.ModelResult{}, err
		}
		heads[blob] = string(head)
	}
	return p, core.ModelLoaded(p, ds, heads), nil
}

// readHead is the first evidence.HeadSize bytes of name.
func readHead(fsys fs.FS, name string) (data []byte, err error) {
	if observed, ok := fsys.(interface {
		ReadPrefix(string, int64) ([]byte, error)
	}); ok {
		return observed.ReadPrefix(name, evidence.HeadSize)
	}
	f, err := fsys.Open(name)
	if err != nil {
		return nil, err
	}
	defer func() {
		if closed := f.Close(); closed != nil {
			err = errors.Join(err, closed)
		}
	}()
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
	ReadInputs    *modelInputs  `json:"readInputs,omitempty"`
}

// closedStatuses are the defect statuses that are not open: closed (the
// owes are discharged) and wontfix. open and fixed are both open.
var closedStatuses = []string{"closed", "wontfix"}

func rulingForPlatformTool(s *server, raw json.RawMessage) (toolResult, error) {
	var a struct {
		Ruling        string `json:"ruling"`
		Platform      string `json:"platform"`
		App           string `json:"app"`
		IncludeInputs bool   `json:"includeInputs"`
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
	var p *project.Project
	var m core.ModelResult
	var inputs *modelInputs
	var err error
	if a.IncludeInputs {
		var observed modelInputs
		p, m, observed, err = modelWithInputs(s.fsys, project.DefaultBase)
		inputs = &observed
	} else {
		p, m, err = s.model()
	}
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
		Primer: primerResult{Lines: []core.PrimerLine{}}, OpenDefects: []core.Defect{}, ReadInputs: inputs,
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
	if res.ReadInputs != nil {
		res.ReadInputs.Context = &rulingReadContext{Ruling: a.Ruling, Platform: a.Platform, App: a.App}
		if len(encodeJSON(res.ReadInputs)) > maximumReadInputsJSONBytes {
			return toolResult{}, failf("the ruling input record exceeds the 8 MiB JSON limit; contact the Gantry maintainers to qualify a larger limit before retrying")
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

// ---- writes ----

// A preview's format: the files whole (the default) or as unified diffs.
const (
	formatFull = "full"
	formatDiff = "diff"
)

// formatProperty is the write tools' format argument.
var formatProperty = map[string]any{
	"type": "string", "enum": []string{formatFull, formatDiff},
	"description": "With preview: \"full\" (the default) returns each text file whole; \"diff\" returns a unified diff of each against the file as it is now (a new file against /dev/null).",
}

// checkFormat validates format: it is "full", "diff" or absent, and only
// with preview, which it shapes.
func checkFormat(preview bool, format string) error {
	switch {
	case format != "" && format != formatFull && format != formatDiff:
		return failf("format must be %q or %q, not %q", formatFull, formatDiff, format)
	case format != "" && !preview:
		return failf("format shapes a preview: pass preview: true with it, or leave format out")
	}
	return nil
}

// checkBase refuses an edit when the caller read the record at a version
// other than now. An empty base skips the check.
func checkBase(base, now, what string) error {
	if base == "" || base == now {
		return nil
	}
	if now == "" {
		return failf("conflict: %s no longer exists; read the project again before you edit it", what)
	}
	return failf("conflict: %s changed since you read it (baseVersion %q, now %s); read it again and redo your edit on what is there now", what, base, now)
}

// previewDiffs is a diff preview's diffs: for each text file the write
// would make, the unified diff (3 lines of context) from its current
// content, or from /dev/null for a new file, to the content it would have.
func previewDiffs(current core.Files, files map[string]string) map[string]string {
	diffs := map[string]string{}
	for name, next := range files {
		oldName, old := "a/"+name, current[name]
		if _, exists := current[name]; !exists {
			oldName = "/dev/null"
		}
		diffs[name] = textdiff.Unified(oldName, "b/"+name, old, next, 3)
	}
	return diffs
}

// sources is the project's record files, as core reads them.
func sources(p *project.Project) core.Files {
	files := core.Files{}
	for name, data := range p.Sources {
		files[name] = string(data)
	}
	// core reads a base from its vendored copy only; give it the base as
	// this server read it (with git, at the pin, in the CLI), and the lock
	// that copy needs.
	if b := p.Extends; b != nil {
		for rel, data := range b.Files {
			files[project.VendorPath(b.Name)+"/"+rel] = string(data)
		}
		files[project.LockFile] = string(project.Lock(b))
	}
	return files
}

// writeResult is every write tool's result.
type writeResult struct {
	Version       int               `json:"version"`
	Preview       bool              `json:"preview"`
	Files         []string          `json:"files"`
	Created       []string          `json:"created"`
	RecordVersion string            `json:"recordVersion"`
	Warnings      []string          `json:"warnings"`
	Contents      map[string]string `json:"contents,omitempty"` // a full preview's text files
	Diffs         map[string]string `json:"diffs,omitempty"`    // a diff preview's changes
	Lint          json.RawMessage   `json:"lint"`
}

// change is what a write made, or a preview would: the files, sorted; the
// text ones' new contents; the IDs created; the record file whose version
// the result reports; and the warnings to pass on.
type change struct {
	files    []string
	text     map[string]string
	created  []string
	record   string
	warnings []string
}

// report is the result for c: after is the project as the write leaves
// it, current the record files before it.
func (s *server) report(c change, after fs.FS, current core.Files, preview bool, format string) (toolResult, error) {
	done := audit{preview: preview}
	if !preview {
		done.written = c.files
	}
	lint, err := lintReport(after, c.files)
	if err != nil {
		return toolResult{audit: done}, err // the files may be written: the audit line says so
	}
	out := writeResult{
		Version: 1, Preview: preview, Files: c.files, Created: c.created,
		RecordVersion: hash([]byte(c.text[c.record])), Warnings: c.warnings, Lint: lint,
	}
	switch {
	case preview && format == formatDiff:
		out.Diffs = previewDiffs(current, c.text)
	case preview:
		out.Contents = c.text
	}
	res := fencedJSON(encodeJSON(out))
	res.audit = done
	return res, nil
}

// edit applies op to the project with core.Edit, which formats what it
// writes as gantry fmt does. With preview it writes nothing and reports
// the files as they would be; otherwise it writes them, sorted by name.
// what names the record for an error.
func (s *server) edit(p *project.Project, op core.EditOp, preview bool, format, what string) (toolResult, error) {
	current := sources(p)
	res, err := core.Edit(current, []core.EditOp{op})
	if err != nil {
		return toolResult{audit: audit{preview: preview}}, editError(err, what)
	}
	c := change{files: slices.Sorted(maps.Keys(res.Files)), text: res.Files, created: res.Created, warnings: []string{}}
	c.record = c.files[0] // every op writes exactly one file
	after := fs.FS(s.fsys)
	if preview {
		over := project.MemFS{}
		for name, data := range res.Files {
			over[name] = []byte(data)
		}
		after = overlay{base: s.fsys, files: over}
	} else {
		for _, name := range c.files {
			if err := s.fsys.WriteFile(name, []byte(res.Files[name])); err != nil {
				return toolResult{audit: audit{preview: preview}}, err
			}
		}
		if s.ops != nil {
			*s.ops = append(*s.ops, op)
		}
	}
	return s.report(c, after, current, preview, format)
}

// editError is the text for an error core.Edit returned, rebuilt from
// trusted parts: its own message is "op 0 (<op>): " and the cause, which
// can quote a record (a YAML parser's line, a file name under gantry.yaml's
// content directory).
func editError(err error, what string) error {
	switch {
	case errors.Is(err, core.ErrUnknownRecord):
		return failf("%s does not exist; gantry_query lists the records", what)
	case errors.Is(err, core.ErrInvalidPath):
		return failf("gantry.yaml's content directory is not inside the project, so nothing can be written there; fix content, then retry")
	case errors.Is(err, core.ErrNotLoaded):
		return toolError(core.ErrNotLoaded.Error())
	case errors.Is(err, core.ErrReadOnly):
		return failf("%s is read from the base gantry.yaml extends, and is read-only here; change it in the base's repository and move the pin with gantry extends update", what)
	}
	return failf("%s could not be edited; gantry_lint reports what is wrong with it: fix that, then retry", what)
}

// The scaffold parsers' errors quote only the caller's argument and the
// grammar, so they reach the model as they are.

func rulingNew(s *server, raw json.RawMessage) (toolResult, error) {
	var a struct {
		ID      string `json:"id"`
		Noun    string `json:"noun"`
		Preview bool   `json:"preview"`
		Format  string `json:"format"`
	}
	if err := decodeArgs(raw, &a); err != nil {
		return toolResult{}, err
	}
	if err := checkFormat(a.Preview, a.Format); err != nil {
		return toolResult{}, err
	}
	if strings.TrimSpace(a.ID) == "" {
		return toolResult{}, required("id", "the ruling's kebab-case ID")
	}
	if strings.TrimSpace(a.Noun) == "" {
		return toolResult{}, required("noun", "what the pattern is called")
	}
	p, err := s.load()
	if err != nil {
		return toolResult{}, err
	}
	if r := p.Rulings[a.ID]; r != nil && project.IsBase(r) {
		// Both names passed the ID pattern to load.
		return toolResult{}, failf("ruling %s is base %q's; to replace it, list it in gantry.yaml's extends.overrides with the reason, then write this project's own", r.ID, r.Base)
	}
	return s.edit(p, core.EditOp{Op: "new-ruling", ID: a.ID, Noun: a.Noun}, a.Preview, a.Format, "the new ruling")
}

func defectNew(s *server, raw json.RawMessage) (toolResult, error) {
	var a struct {
		Title     string   `json:"title"`
		Class     string   `json:"class"`
		Severity  string   `json:"severity"`
		Rulings   []string `json:"rulings"`
		Platforms []string `json:"platforms"`
		Apps      []string `json:"apps"`
		Frames    []string `json:"frames"`
		Preview   bool     `json:"preview"`
		Format    string   `json:"format"`
	}
	if err := decodeArgs(raw, &a); err != nil {
		return toolResult{}, err
	}
	if err := checkFormat(a.Preview, a.Format); err != nil {
		return toolResult{}, err
	}
	if strings.TrimSpace(a.Title) == "" {
		return toolResult{}, required("title", "what is wrong, in one line")
	}
	p, err := s.load()
	if err != nil {
		return toolResult{}, err
	}
	return s.edit(p, core.EditOp{
		Op: "new-defect", Title: a.Title, Class: a.Class, Severity: a.Severity,
		Rulings: a.Rulings, Platforms: a.Platforms, Apps: a.Apps, Frames: a.Frames,
	}, a.Preview, a.Format, "the new defect")
}

func defectClose(s *server, raw json.RawMessage) (toolResult, error) {
	var a struct {
		Defect      string   `json:"defect"`
		Owes        []string `json:"owes"`
		BaseVersion string   `json:"baseVersion"`
		Preview     bool     `json:"preview"`
		Format      string   `json:"format"`
	}
	if err := decodeArgs(raw, &a); err != nil {
		return toolResult{}, err
	}
	if err := checkFormat(a.Preview, a.Format); err != nil {
		return toolResult{}, err
	}
	if a.Defect == "" {
		return toolResult{}, required("defect", "the defect ID, such as D-0001")
	}
	for _, o := range a.Owes {
		if _, err := scaffold.ParseOwe(o); err != nil {
			return toolResult{}, failf("owes: %v", err)
		}
	}
	p, err := s.load()
	if err != nil {
		return toolResult{}, err
	}
	what := fmt.Sprintf("defect %q", a.Defect)
	if err := checkBase(a.BaseVersion, defectVersion(p, a.Defect), what); err != nil {
		return toolResult{}, err
	}
	return s.edit(p, core.EditOp{Op: "close", Defect: a.Defect, Owes: a.Owes}, a.Preview, a.Format, what)
}

// defectVersion is the version of the defect's file, or "" when there is
// no such defect.
func defectVersion(p *project.Project, id string) string {
	if d, ok := p.Defects[id]; ok {
		return recordVersion(p, d.File)
	}
	return ""
}

// amendChanges are the values an amendment's change may take.
var amendChanges = []string{"answer", "none", "scope"}

func rulingAmend(s *server, raw json.RawMessage) (toolResult, error) {
	var a struct {
		Ruling      string   `json:"ruling"`
		Summary     string   `json:"summary"`
		Replaces    string   `json:"replaces"`
		Change      string   `json:"change"`
		By          string   `json:"by"`
		Pass        string   `json:"pass"`
		Assertions  []string `json:"assertions"`
		Evidence    []string `json:"evidence"`
		BaseVersion string   `json:"baseVersion"`
		Preview     bool     `json:"preview"`
		Format      string   `json:"format"`
	}
	if err := decodeArgs(raw, &a); err != nil {
		return toolResult{}, err
	}
	if err := checkFormat(a.Preview, a.Format); err != nil {
		return toolResult{}, err
	}
	switch {
	case a.Ruling == "":
		return toolResult{}, required("ruling", "the ruling ID, such as safe-area")
	case a.Summary == "":
		return toolResult{}, required("summary", "what the amendment changes")
	case a.Replaces == "":
		return toolResult{}, required("replaces", "the <ruling:pass:section> it replaces, or none")
	case a.Change != "" && !slices.Contains(amendChanges, a.Change):
		return toolResult{}, failf("change must be answer, none or scope, not %q", a.Change)
	}
	if _, err := scaffold.ParseReplaces(a.Replaces); err != nil {
		return toolResult{}, failf("%v", err)
	}
	for _, as := range a.Assertions {
		if _, err := scaffold.ParseAssertion(as); err != nil {
			return toolResult{}, failf("assertion %q: %v", as, err)
		}
	}
	p, err := s.load()
	if err != nil {
		return toolResult{}, err
	}
	for _, id := range a.Evidence {
		if !slices.ContainsFunc(p.Manifest.Frames, func(f records.Frame) bool { return f.ID == id }) {
			return toolResult{}, failf("unknown evidence frame %q; gantry_evidence_list lists the frames", id)
		}
	}
	what := fmt.Sprintf("ruling %q", a.Ruling)
	version := ""
	if r, ok := p.Rulings[a.Ruling]; ok {
		if err := scaffold.ReadOnly(r); err != nil {
			return toolResult{}, failf("%v", err)
		}
		version = recordVersion(p, r.File)
	}
	if err := checkBase(a.BaseVersion, version, what); err != nil {
		return toolResult{}, err
	}
	return s.edit(p, core.EditOp{
		Op: "amend", Ruling: a.Ruling, Summary: a.Summary, Replaces: a.Replaces, Change: a.Change,
		By: a.By, Pass: a.Pass, Assertions: a.Assertions, Evidence: a.Evidence, Date: s.now().Format(time.DateOnly),
	}, a.Preview, a.Format, what)
}

// head is the commit a new frame is stamped with: Options.Head, or none.
func (s *server) head() (string, bool, error) {
	if s.opts.Head == nil {
		return "", false, evidence.ErrNotWorkTree
	}
	sha, dirty, err := s.opts.Head()
	if err != nil && !errors.Is(err, evidence.ErrNotWorkTree) && !errors.Is(err, evidence.ErrNoCommits) {
		err = headError{err}
	}
	return sha, dirty, err
}

// headError is a failure to read the commit a frame is stamped with. Its
// text is git's, so it never reaches the model; public gives a fixed one.
type headError struct{ err error }

func (e headError) Error() string { return e.err.Error() }
func (e headError) Unwrap() error { return e.err }

// maxEvidenceBytes is the largest file gantry_evidence_add reads.
const maxEvidenceBytes = capture.MaxBytes

// inGitDir reports whether any element of the slash path name is .git.
func inGitDir(name string) bool {
	return slices.ContainsFunc(strings.FieldsFunc(name, func(r rune) bool { return r == '/' || r == '\\' }), gitElement)
}

// shortGit is the 8.3 short name Windows may give .git.
var shortGit = regexp.MustCompile(`(?i)^git~[0-9]+$`)

// gitElement reports whether one path element names .git, or something
// Windows resolves to it or to an alternate data stream: a colon, trailing
// dots or spaces, or a short name.
func gitElement(e string) bool {
	if strings.Contains(e, ":") {
		return true
	}
	e = strings.TrimRight(e, ". ")
	return strings.EqualFold(e, ".git") || shortGit.MatchString(e)
}

// A disk-backed project gives the two helpers below; any other file
// system (the tests' in-memory one) opens with Open.
type diskFS interface {
	ResolvePath(name string) (string, error)
	InGitDir(name string) (bool, error)
	OpenRegular(name string) (fs.File, error)
}

// readEvidenceFile reads the file at name for gantry_evidence_add. It
// resolves links first, so a link into .git is refused as .git is, then
// opens once without blocking, and checks and reads that same handle:
// nothing swapped in after the check can be read or can block the open.
// The project file system refuses a link that leaves the project.
func readEvidenceFile(fsys fs.FS, name string) ([]byte, error) {
	open := fsys.Open
	if d, ok := fsys.(diskFS); ok {
		resolved, err := d.ResolvePath(name)
		if err != nil {
			return nil, failf("cannot read %q: it must be a file inside the project, not a directory or a link out of it", name)
		}
		same, err := d.InGitDir(resolved)
		if err != nil {
			return nil, failf("cannot read %q: it must be a file inside the project, not a directory or a link out of it", name)
		}
		if same || inGitDir(resolved) {
			return nil, failf("a file under .git cannot be recorded as evidence")
		}
		open = d.OpenRegular
	}
	f, err := open(name)
	if err != nil {
		return nil, failf("cannot read %q: it must be a file inside the project, not a directory or a link out of it", name)
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	switch {
	case err != nil:
		return nil, failf("cannot read %q: it must be a file inside the project, not a directory or a link out of it", name)
	case !info.Mode().IsRegular():
		return nil, failf("the path is not a regular file; give a file, not a directory, pipe or device")
	case info.Size() > maxEvidenceBytes:
		return nil, failf(errTooBig)
	}
	data, err := io.ReadAll(io.LimitReader(f, maxEvidenceBytes+1))
	switch {
	case err != nil:
		return nil, failf("cannot read %q: it must be a file inside the project, not a directory or a link out of it", name)
	case len(data) > maxEvidenceBytes:
		return nil, failf(errTooBig)
	}
	return data, nil
}

const errTooBig = capture.ErrTooBig

func evidenceAdd(s *server, raw json.RawMessage) (toolResult, error) {
	var a struct {
		Path       string `json:"path"`
		Platform   string `json:"platform"`
		Appearance string `json:"appearance"`
		Pass       string `json:"pass"`
		Device     string `json:"device"`
		App        string `json:"app"`
		Label      string `json:"label"`
		Note       string `json:"note"`
		Kind       string `json:"kind"`
		Preview    bool   `json:"preview"`
		Format     string `json:"format"`
	}
	if err := decodeArgs(raw, &a); err != nil {
		return toolResult{}, err
	}
	if err := checkFormat(a.Preview, a.Format); err != nil {
		return toolResult{}, err
	}
	switch {
	case a.Path == "":
		return toolResult{}, required("path", "the file, relative to the project directory, such as shots/home.png")
	case a.Platform == "":
		return toolResult{}, required("platform", "the platform it was captured on")
	case a.Appearance == "":
		return toolResult{}, required("appearance", "one of gantry.yaml's appearances, such as dark")
	case !fs.ValidPath(a.Path) || a.Path == "." || strings.Contains(a.Path, `\`):
		return toolResult{}, failf("path %q is not a file inside the project: give it relative to the project directory, written with /, without .. or a leading /", a.Path)
	case inGitDir(a.Path):
		return toolResult{}, failf("a file under .git cannot be recorded as evidence")
	}
	p, err := s.load()
	if err != nil {
		return toolResult{}, err
	}
	data, err := readEvidenceFile(s.fsys, a.Path)
	if err != nil {
		return toolResult{}, err
	}
	target := project.WriteFS(s.fsys)
	if a.Preview { // the same code runs, writing into an overlay
		target = overlay{base: s.fsys, files: project.MemFS{}}
	}
	res, err := capture.Add(target, s.head, []capture.Input{{Name: a.Path, Data: data}}, capture.Options{
		Platform: a.Platform, Appearance: a.Appearance, Pass: a.Pass,
		Device: a.Device, App: a.App, Label: a.Label, Note: a.Note, Kind: a.Kind,
	})
	if err != nil {
		return toolResult{audit: audit{preview: a.Preview}}, captureError(err)
	}
	after := fs.FS(target)
	manifest, err := fs.ReadFile(after, res.Manifest)
	if err != nil {
		return toolResult{audit: audit{preview: a.Preview, written: res.Written}}, err
	}
	c := change{
		files: slices.Sorted(slices.Values(res.Written)), text: map[string]string{res.Manifest: string(manifest)},
		record: res.Manifest, warnings: res.Warnings, created: []string{},
	}
	for _, f := range res.Frames {
		c.created = append(c.created, f.ID)
	}
	return s.report(c, after, sources(p), a.Preview, a.Format)
}

// captureError is the text for an error capture.Add returned, rebuilt from
// the caller's arguments: its own messages quote gantry.yaml's lists and a
// YAML parser's reading of the manifest.
func captureError(err error) error {
	var invalid *capture.InvalidError
	switch {
	case errors.Is(err, capture.ErrNotLoaded):
		return failf("gantry.yaml does not parse; gantry_lint reports why: fix that, then retry")
	case !errors.As(err, &invalid):
		return err
	}
	msgs := make([]string, 0, len(invalid.Problems))
	for _, pr := range invalid.Problems {
		switch pr.Kind {
		case capture.ManifestInvalid:
			msgs = append(msgs, "the evidence manifest does not load; gantry_lint reports why: fix that, then retry")
		case capture.UnknownPlatform:
			msgs = append(msgs, fmt.Sprintf("unknown platform %q; gantry.yaml lists the platforms", pr.Value))
		case capture.UnknownAppearance:
			msgs = append(msgs, fmt.Sprintf("unknown appearance %q; gantry.yaml lists the appearances", pr.Value))
		case capture.UnknownPass:
			msgs = append(msgs, fmt.Sprintf("unknown pass %q; gantry_query passes lists them", pr.Value))
		case capture.UnknownApp:
			msgs = append(msgs, fmt.Sprintf("unknown app %q; gantry.yaml lists the apps", pr.Value))
		case capture.UnknownKind, capture.NotAClip, capture.NotATrace:
			msgs = append(msgs, pr.String())
		case capture.LabelNotKebab:
			msgs = append(msgs, fmt.Sprintf("label %q is not kebab-case (lower-case words joined by -); pass label", pr.Value))
		default: // LabelTaken; LabelRepeated needs two files, and the tool takes one
			msgs = append(msgs, fmt.Sprintf("label %q is already a frame; pass another label", pr.Value))
		}
	}
	return toolError(strings.Join(msgs, "; "))
}
