// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package lint

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/c65llc/gantry/internal/config"
	"github.com/c65llc/gantry/internal/diag"
	"github.com/c65llc/gantry/internal/format"
	"github.com/c65llc/gantry/internal/generate"
	"github.com/c65llc/gantry/internal/project"
	"github.com/c65llc/gantry/internal/records"
)

// schemaRules are the schema rung's rules: is every file well-formed, and
// does every value name something the configuration defines.
var schemaRules = []Rule{
	loaded("config-invalid", "gantry.yaml breaks the config schema, such as a missing version, an unknown key or a value of the wrong type, or lint.rules names an unknown rule or sets a correctness rule."),
	loaded("yaml-syntax", "gantry.yaml, a record's front matter or the evidence manifest cannot be read as one YAML document."),
	loaded("yaml-alias-not-allowed", "A YAML file or a record's front matter uses an anchor, an alias or a merge key."),
	loaded("frontmatter-invalid", "A Markdown record's front matter is missing or never closed."),
	loaded("schema-invalid", "A record breaks its schema, such as a missing required field, an unknown key or a value of the wrong type."),
	loaded("record-file-mismatch", "A ruling's or a defect's id is not its file name."),
	loaded("defect-id-invalid", "A defect's id is not the configured prefix followed by a number."),
	loaded("content-missing", "The content directory gantry.yaml names does not exist."),
	loaded("path-invalid", "The content directory in gantry.yaml is not a relative path inside the project."),
	loaded("unknown-platform", "A primer is named for a platform that gantry.yaml does not configure."),
	loaded(config.ExtendsInvalid, "gantry.yaml's extends block is malformed, an override or exemption names no base ruling, or the base it pins cannot be used: no gantry.yaml or folder there, or a base file that does not load."),
	loaded(project.ExtendsUnavailable, "The base gantry.yaml extends cannot be fetched or read at its pinned commit."),
	loaded(project.ExtendsUnsupported, "This build of Gantry has no git, and the project has no vendored copy of its base to read instead."),
	loaded(project.ExtendsVendorStale, "The vendored copy of the base in .gantry/base/<name>/ is not the base at the pin: it differs from the pinned commit, or from the digest gantry.lock.json records."),
	loaded(project.ExtendsOverrideMissing, "A ruling of the project has the ID of a base ruling, and extends.overrides does not list it."),
	{ID: project.ExtendsLocal, Rung: diag.RungSchema, Default: diag.Warn,
		Summary: "The base is read from a working tree, not from its pinned commit."},
	correctness(diag.RungSchema, "not-formatted", "gantry.yaml or a record is not in the canonical form gantry fmt writes.", ruleNotFormatted),
	correctness(diag.RungSchema, "generated-stale", "A file gantry generate owns is out of date or missing.", ruleGeneratedStale),
	correctness(diag.RungSchema, "ruling-duplicate-noun", "Two rulings name the same pattern: their nouns match, ignoring case and surrounding space.", ruleDuplicateNoun),
	correctness(diag.RungSchema, "ruling-field-missing", "A ruled ruling lacks a field rulings.required lists (the pattern box).", ruleFieldMissing),
	correctness(diag.RungSchema, "ruling-cell-blank", "A ruled ruling's cell for a configured platform is blank, an n/a has no reason, or a per-app value names an app that is not configured.", ruleCellBlank),
	correctness(diag.RungSchema, "unknown-app", "A ruling, defect or pass names an app that gantry.yaml does not list.", ruleUnknownApp),
	correctness(diag.RungSchema, "record-platform-unknown", "A defect or pass names a platform that gantry.yaml does not configure.", ruleRecordPlatformUnknown),
	correctness(diag.RungSchema, "unknown-class", "A defect's class is not one of defects.classes.", ruleUnknownClass),
	correctness(diag.RungSchema, "unknown-severity", "A defect's severity is not one of defects.severities.", ruleUnknownSeverity),
	correctness(diag.RungSchema, "unknown-owner", "A ruling's owner is not one of rulings.owners.", ruleUnknownOwner),
	correctness(diag.RungSchema, "superseded-without-successor", "A superseded ruling does not name the ruling that replaced it in supersededBy.", ruleSupersededWithoutSuccessor),
	correctness(diag.RungSchema, "pass-dir-mismatch", "A pass's directory is not named <id>-<slug>, or a second pass has the same id.", rulePassDirMismatch),
}

// configRules are the loaded rules that read gantry.yaml, which still run
// when it does not load.
var configRules = map[string]bool{"config-invalid": true, "yaml-syntax": true, "yaml-alias-not-allowed": true}

// loadedExamined is how many files the loader looked at for the loaded rule
// id. p is nil when gantry.yaml did not load, and only gantry.yaml was read.
func loadedExamined(p *project.Project, id string) int {
	if p == nil {
		return 1
	}
	files := p.RecordFiles()
	under := func(dir string) int {
		prefix := path.Join(path.Clean(p.Config.Content), dir) + "/"
		return len(slices.DeleteFunc(slices.Clone(files), func(f string) bool { return !strings.HasPrefix(f, prefix) }))
	}
	switch id {
	case "yaml-syntax", "yaml-alias-not-allowed":
		return 1 + len(files)
	case "schema-invalid":
		return len(files)
	case "frontmatter-invalid":
		return len(slices.DeleteFunc(files, func(f string) bool { return !strings.HasSuffix(f, ".md") }))
	case "record-file-mismatch":
		return under("rulings") + under("defects")
	case "defect-id-invalid":
		return under("defects")
	case "unknown-platform":
		return under("primers")
	case "sibling-unreadable":
		if _, err := fs.Stat(p.FS, "starboard.yaml"); err == nil {
			return 1
		}
		return 0
	}
	return 1 // config-invalid, content-missing and path-invalid read gantry.yaml
}

// finding is a diagnostic of rule at the YAML path at in file, on line.
func finding(rule, file, at string, line int, msg string) diag.Diagnostic {
	return diag.Diagnostic{Rule: rule, File: file, Path: at, Line: line, Message: msg}
}

// sortedRulings returns p's rulings sorted by ID.
func sortedRulings(p *project.Project) []*records.Ruling {
	out := make([]*records.Ruling, 0, len(p.Rulings))
	for _, id := range slices.Sorted(maps.Keys(p.Rulings)) {
		out = append(out, p.Rulings[id])
	}
	return out
}

// ownRulings returns p's own rulings, the base's left out, sorted by ID. A
// base ruling is read-only here: its shape, owners, apps and history are
// the base's own checks' to hold.
func ownRulings(p *project.Project) []*records.Ruling {
	return slices.DeleteFunc(sortedRulings(p), project.IsBase)
}

// sortedDefects returns p's defects in records.CompareDefectIDs order.
func sortedDefects(p *project.Project) []*records.Defect {
	out := make([]*records.Defect, 0, len(p.Defects))
	for _, id := range slices.SortedFunc(maps.Keys(p.Defects), func(a, b string) int {
		return records.CompareDefectIDs(a, b, p.Config.DefectID)
	}) {
		out = append(out, p.Defects[id])
	}
	return out
}

// loadedFiles is gantry.yaml and the file of every record that loaded, sorted.
// A file that did not load has a finding of its own saying why.
func loadedFiles(p *project.Project) []string {
	out := []string{config.FileName}
	for _, r := range ownRulings(p) {
		out = append(out, r.File)
	}
	for _, d := range p.Defects {
		out = append(out, d.File)
	}
	for _, pr := range p.Primers {
		out = append(out, pr.File)
	}
	for _, ps := range p.PassList {
		out = append(out, ps.File)
	}
	if p.Manifest.File != "" {
		out = append(out, p.Manifest.File)
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// ruleNotFormatted reports each loaded file whose canonical form differs from
// its bytes, and each the formatter refuses. A CRLF-only difference counts as
// formatted.
func ruleNotFormatted(p *project.Project, _ *Context) ([]diag.Diagnostic, int) {
	files := loadedFiles(p)
	var out []diag.Diagnostic
	for _, name := range files {
		src := p.Sources[name]
		got, err := format.File(name, src, p.Config)
		switch {
		case err != nil:
			out = append(out, finding("not-formatted", name, "", 0, "cannot be formatted: "+err.Error()))
		case !format.Equal(got, src):
			d := finding("not-formatted", name, "", 0, name+" is not in canonical form")
			d.Fix = &diag.Fix{Description: "run gantry fmt"}
			out = append(out, d)
		}
	}
	return out, len(files)
}

// ruleGeneratedStale reports each file in Context.Generated that is missing
// or differs from what generate would write, and each file under
// <content>/generated/ that generate would not write (an orphan). A
// CRLF-only difference is not stale.
func ruleGeneratedStale(p *project.Project, c *Context) ([]diag.Diagnostic, int) {
	var out []diag.Diagnostic
	for _, name := range slices.Sorted(maps.Keys(c.Generated)) {
		have, err := fs.ReadFile(p.FS, name)
		var msg string
		switch {
		case errors.Is(err, fs.ErrNotExist):
			msg = name + " is missing"
		case err != nil:
			msg = "cannot read " + name + ": " + err.Error()
		case !format.Equal(have, c.Generated[name]):
			msg = name + " is out of date"
		default:
			continue
		}
		d := finding("generated-stale", name, "", 0, msg)
		d.Fix = &diag.Fix{Description: "run gantry generate"}
		out = append(out, d)
	}
	orphans := generate.Orphans(p, c.Generated)
	for _, name := range orphans {
		d := finding("generated-stale", name, "", 0, name+" is not written by gantry generate")
		d.Fix = &diag.Fix{Description: "run gantry generate"}
		out = append(out, d)
	}
	return out, len(c.Generated) + len(orphans)
}

// ruleDuplicateNoun reports every ruling whose noun, trimmed and folded to
// lower case, an earlier ruling (by ID) already has.
func ruleDuplicateNoun(p *project.Project, _ *Context) ([]diag.Diagnostic, int) {
	first := map[string]string{}
	var out []diag.Diagnostic
	// The base's rulings come first, so a project ruling that repeats one
	// is the finding; two of the base's are the base's to fix.
	all := sortedRulings(p)
	slices.SortStableFunc(all, func(a, b *records.Ruling) int {
		return cmp.Compare(boolInt(!project.IsBase(a)), boolInt(!project.IsBase(b)))
	})
	for _, r := range all {
		key := strings.ToLower(strings.TrimSpace(r.Noun))
		if key == "" {
			continue
		}
		if id, taken := first[key]; taken && !project.IsBase(r) {
			out = append(out, finding("ruling-duplicate-noun", r.File, "noun", r.Lines["noun"],
				fmt.Sprintf("noun %q is ruling %s's; one ruling per pattern (amend %s instead)", strings.TrimSpace(r.Noun), id, id)))
			continue
		}
		first[key] = r.ID
	}
	return out, len(p.Rulings)
}

// boolInt is 1 for true, 0 for false.
func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// ruleFieldMissing reports, for every ruled ruling, each RequiredRulingFields
// entry it lacks. cells and assertion are the cells and assertions keys; a
// key whose value is null or a blank string counts as missing.
func ruleFieldMissing(p *project.Project, _ *Context) ([]diag.Diagnostic, int) {
	var out []diag.Diagnostic
	examined := 0
	for _, r := range ownRulings(p) {
		if r.Status != "ruled" {
			continue
		}
		examined++
		for _, field := range p.Config.RequiredRulingFields {
			if field == "assertion" || field == "assertions" {
				// ruling-assertion-missing owns a missing assertions key,
				// however rulings.required spells it.
				continue
			}
			key := field
			line, present := r.Lines[key]
			switch key {
			case "noun":
				present = present && strings.TrimSpace(r.Noun) != ""
			case "owner":
				present = present && strings.TrimSpace(r.Owner) != ""
			case "cells":
			case "design":
				present = present && len(r.Design) > 0
			default:
				switch v := r.Fields[key].(type) {
				case nil:
					present = false
				case string:
					present = present && strings.TrimSpace(v) != ""
				}
			}
			if !present {
				out = append(out, finding("ruling-field-missing", r.File, field, line,
					fmt.Sprintf("a ruled ruling needs %s (rulings.required in %s)", key, config.FileName)))
			}
		}
	}
	return out, examined
}

// ruleCellBlank checks every ruled ruling with cells: each configured
// platform has an answer or "n/a: <reason>", and each per-app value is not
// blank and names a configured app. A proposed stub, or a superseded or
// retired ruling, is not checked. A base ruling is checked for this
// project's platforms, but the ones extends.exempt lists, and its per-app
// values, which name the base's apps, are not.
func ruleCellBlank(p *project.Project, _ *Context) ([]diag.Diagnostic, int) {
	var out []diag.Diagnostic
	examined := 0
	add := func(r *records.Ruling, at, msg string) {
		d := finding("ruling-cell-blank", r.File, at, r.Lines[at], msg)
		if d.Line == 0 {
			d.Line = r.Lines["cells"]
			d.Path = "cells"
			d.Subject = at
		}
		out = append(out, d)
	}
	for _, r := range sortedRulings(p) {
		if r.Status != "ruled" {
			continue
		}
		if _, ok := r.Lines["cells"]; !ok {
			continue // ruling-field-missing's concern when cells is required
		}
		examined++
		for _, pf := range p.Config.PlatformOrder {
			if p.Exempted(r, pf) {
				continue
			}
			at := "cells." + pf
			cell, ok := r.Cells[pf]
			if !ok && project.IsBase(r) {
				add(r, at, fmt.Sprintf("base ruling %s has no cell for %s, a platform of this project; rule it in base %q, or exempt %s in extends.exempt", r.ID, pf, r.Base, pf))
				continue
			}
			if !ok {
				add(r, at, fmt.Sprintf("no cell for %s; write the answer, or n/a: <reason>", pf))
				continue
			}
			if msg := blank(cell.Default); msg != "" {
				add(r, at, fmt.Sprintf("cells.%s %s", pf, msg))
			}
			if project.IsBase(r) {
				continue
			}
			for _, app := range slices.Sorted(maps.Keys(cell.Apps)) {
				appAt := at + ".apps." + app
				if !slices.Contains(p.Config.Apps, app) {
					add(r, appAt, fmt.Sprintf("%s is not an app in %s", app, config.FileName))
				} else if msg := blank(cell.Apps[app]); msg != "" {
					add(r, appAt, fmt.Sprintf("%s %s", appAt, msg))
				}
			}
		}
	}
	return out, examined
}

// blank says what is wrong with a cell's value, or "" when it is an answer
// or an n/a with a reason.
func blank(v string) string {
	v = strings.TrimSpace(v)
	if v == "" {
		return "is blank; write the answer, or n/a: <reason>"
	}
	if strings.HasPrefix(v, "n/a") && (!strings.HasPrefix(v, "n/a:") || strings.TrimSpace(v[len("n/a:"):]) == "") {
		return "is n/a without a reason; write n/a: <reason>"
	}
	return ""
}

// ruleUnknownApp reports each app a ruling, defect or pass names that
// gantry.yaml does not list.
func ruleUnknownApp(p *project.Project, _ *Context) ([]diag.Diagnostic, int) {
	var out []diag.Diagnostic
	check := func(file string, apps []string, lines map[string]int) {
		for i, app := range apps {
			if !slices.Contains(p.Config.Apps, app) {
				at := fmt.Sprintf("apps[%d]", i)
				out = append(out, finding("unknown-app", file, at, lines[at],
					fmt.Sprintf("%s is not an app in %s", app, config.FileName)))
			}
		}
	}
	for _, r := range ownRulings(p) {
		check(r.File, r.Apps, r.Lines)
	}
	for _, d := range sortedDefects(p) {
		check(d.File, d.Apps, d.Lines)
	}
	for _, ps := range p.PassList {
		check(ps.File, ps.Apps, ps.Lines)
	}
	return out, len(ownRulings(p)) + len(p.Defects) + len(p.PassList)
}

// ruleRecordPlatformUnknown reports each defect or pass platform that is not
// configured. Such a record would drop out of every per-platform page.
func ruleRecordPlatformUnknown(p *project.Project, _ *Context) ([]diag.Diagnostic, int) {
	var out []diag.Diagnostic
	check := func(file string, platforms []string, lines map[string]int) {
		for i, name := range platforms {
			if _, ok := p.Config.Platforms[name]; !ok {
				at := fmt.Sprintf("platforms[%d]", i)
				out = append(out, finding("record-platform-unknown", file, at, lines[at],
					fmt.Sprintf("%s is not a platform in %s", name, config.FileName)))
			}
		}
	}
	for _, d := range sortedDefects(p) {
		check(d.File, d.Platforms, d.Lines)
	}
	for _, ps := range p.PassList {
		check(ps.File, ps.Platforms, ps.Lines)
	}
	return out, len(p.Defects) + len(p.PassList)
}

// ruleUnknownClass reports each defect whose class is not configured.
func ruleUnknownClass(p *project.Project, _ *Context) ([]diag.Diagnostic, int) {
	return defectValue(p, "unknown-class", "class", "defects.classes", p.Config.ClassOrder,
		func(d *records.Defect) string { return d.Class })
}

// ruleUnknownSeverity reports each defect whose severity is not configured.
func ruleUnknownSeverity(p *project.Project, _ *Context) ([]diag.Diagnostic, int) {
	return defectValue(p, "unknown-severity", "severity", "defects.severities", p.Config.Severities,
		func(d *records.Defect) string { return d.Severity })
}

// defectValue reports each defect whose field (read by get) is set to a
// value not in allowed. It examines the defects that set it.
func defectValue(p *project.Project, rule, field, key string, allowed []string, get func(*records.Defect) string) ([]diag.Diagnostic, int) {
	var out []diag.Diagnostic
	examined := 0
	for _, d := range sortedDefects(p) {
		v := get(d)
		if v == "" {
			continue
		}
		examined++
		if !slices.Contains(allowed, v) {
			out = append(out, finding(rule, d.File, field, d.Lines[field], unknown(field, v, key, allowed)))
		}
	}
	return out, examined
}

// unknown is the message for a value v of field that is not one of allowed,
// which gantry.yaml sets under key.
func unknown(field, v, key string, allowed []string) string {
	if len(allowed) == 0 {
		return fmt.Sprintf("%s %s is not allowed: %s in %s is empty", field, v, key, config.FileName)
	}
	return fmt.Sprintf("%s %s is not one of %s (%s in %s)", field, v, orList(allowed), key, config.FileName)
}

// orList joins names as "a, b or c".
func orList(names []string) string {
	if len(names) == 1 {
		return names[0]
	}
	return strings.Join(names[:len(names)-1], ", ") + " or " + names[len(names)-1]
}

// ruleUnknownOwner reports each ruling whose owner is not configured.
func ruleUnknownOwner(p *project.Project, _ *Context) ([]diag.Diagnostic, int) {
	var out []diag.Diagnostic
	examined := 0
	for _, r := range ownRulings(p) {
		if r.Owner == "" {
			continue
		}
		examined++
		if !slices.Contains(p.Config.Owners, r.Owner) {
			out = append(out, finding("unknown-owner", r.File, "owner", r.Lines["owner"],
				unknown("owner", r.Owner, "rulings.owners", p.Config.Owners)))
		}
	}
	return out, examined
}

// ruleSupersededWithoutSuccessor reports each superseded ruling with no
// supersededBy. Whether supersededBy resolves is ref-unresolved's concern.
func ruleSupersededWithoutSuccessor(p *project.Project, _ *Context) ([]diag.Diagnostic, int) {
	var out []diag.Diagnostic
	examined := 0
	for _, r := range ownRulings(p) {
		if r.Status != "superseded" {
			continue
		}
		examined++
		if r.SupersededBy == "" {
			out = append(out, finding("superseded-without-successor", r.File, "status", r.Lines["status"],
				"a superseded ruling names the ruling that replaced it in supersededBy; a change to the same pattern is an amendment"))
		}
	}
	return out, examined
}

// rulePassDirMismatch reports each pass whose directory is not <id>-<slug>,
// and each pass whose id an earlier directory already has.
func rulePassDirMismatch(p *project.Project, _ *Context) ([]diag.Diagnostic, int) {
	var out []diag.Diagnostic
	first := map[string]string{}
	for _, ps := range p.PassList {
		line := ps.Lines["id"]
		if file, taken := first[ps.ID]; taken {
			out = append(out, finding("pass-dir-mismatch", ps.File, "id", line,
				fmt.Sprintf("pass %s is already %s; give this pass the next id", ps.ID, file)))
			continue
		}
		first[ps.ID] = ps.File
		dir := path.Base(path.Dir(ps.File))
		if slug, ok := strings.CutPrefix(dir, ps.ID+"-"); !ok || slug == "" {
			out = append(out, finding("pass-dir-mismatch", ps.File, "id", line,
				fmt.Sprintf("pass %s's directory %s must be named %s-<slug>", ps.ID, dir, ps.ID)))
		}
	}
	return out, len(p.PassList)
}
