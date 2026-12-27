// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package lint

import (
	"bytes"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/c65llc/gantry/internal/diag"
	"github.com/c65llc/gantry/internal/project"
	"github.com/c65llc/gantry/internal/records"
	"github.com/c65llc/gantry/internal/refs"
)

// refsRules are the refs rung's rules: does every cross-reference resolve.
var refsRules = []Rule{
	correctness(diag.RungRefs, primerSectionDuplicate, "Two headings in one primer declare the same section ID.", rulePrimerSectionDuplicate),
	correctness(diag.RungRefs, linkUnresolved, "A relative Markdown link in a record or generated page points at a path that does not exist.", ruleLinkUnresolved),
	correctness(diag.RungRefs, primerLineDrift, "A legacy ❌/✅ bullet in a primer body disagrees with a structured line whose wrong text matches.", rulePrimerLineDrift),
	correctness(diag.RungRefs, "ref-unresolved", "An @ruling, @defect (or bare defect ID), @pass, @evidence, @screen or @widget reference (in a body, or in front-matter prose: ruling cells, profile fields, amendment summaries, primer lines, defect and pass titles), or a rulings, refs, motion or supersededBy entry, names a record that does not exist, a @screen or @widget region its screen or widget lacks, or a @screen state (~state) its screen does not list. A malformed design provider node address or a design entry without a Figma or Penpot node, Sketch frame or a Starboard screen comp is also a finding.", ruleRefUnresolved),
	{
		ID: "figma-file-unknown", Rung: diag.RungRefs, Default: diag.Info, Run: ruleFigmaFileUnknown,
		Summary: "A Figma reference names a file key not listed in gantry.yaml's figma.files.",
	},
	{
		ID: "penpot-file-unknown", Rung: diag.RungRefs, Default: diag.Info, Run: rulePenpotFileUnknown,
		Summary: "A Penpot reference names a file UUID not listed in gantry.yaml's penpot.files.",
	},
	correctness(diag.RungRefs, "frame-unresolved", "A defect's frames or an amendment's evidence names a frame that is not in the evidence manifest.", ruleFrameUnresolved),
	correctness(diag.RungRefs, "defect-ruling-missing", "A defect cites no ruling, and its class is not unruled.", ruleDefectRulingMissing),
	correctness(diag.RungRefs, "unruled-without-stub", "An open defect of class unruled cites no ruling with status proposed, or a closed one cites no ruling.", ruleUnruledWithoutStub),
	correctness(diag.RungRefs, "primer-line-without-defect", "A primer line names no defect, a defect that does not exist, or one whose owes do not name that line.", rulePrimerLineWithoutDefect),
	correctness(diag.RungRefs, "cell-platform-unknown", "A ruling's cells name a platform that gantry.yaml does not configure.", ruleCellPlatformUnknown),
	{
		ID: "ruling-retired-referenced", Rung: diag.RungRefs, Default: diag.Warn, Run: ruleRetiredReferenced,
		Summary: "A live record cites a ruling that is retired or superseded.",
	},
	{
		ID: "sibling-unchecked", Rung: diag.RungRefs, Default: diag.Info, Run: ruleSiblingUnchecked,
		Summary: "References Gantry cannot check because a sibling tool’s config is unavailable or the host cannot read binary Sketch documents.",
	},
	{
		ID: "sibling-unlisted", Rung: diag.RungRefs, Default: diag.Warn, Run: ruleSiblingUnlisted,
		Summary: "@component or @token references go unchecked because the root has no airframe.yaml, while a folder of the project holds an Airframe project that gantry.yaml's airframe list does not name.",
	},
	{
		ID: "sibling-unreadable", Rung: diag.RungRefs, Default: diag.Info,
		Summary: "A sibling's file cannot be read: starboard.yaml or screens.yaml (so @screen references go unchecked), airframe.yaml (so @component and @token references go unchecked; for a folder gantry.yaml's airframe list names, also when it is missing), or one Airframe token or component file, or airframe.lock.json (its names are left out).",
	},
}

// cite is one cross-reference in a record: the reference, where it is
// written, and whether the record that writes it is live (not a retired or
// superseded ruling).
type cite struct {
	refs.Ref
	file, path string
	line       int
	live       bool
	// replaces marks an amendment's replaces.ruling: it names what the
	// amendment replaces, which may well be retired.
	replaces bool
	// design is a ruling design citation and invalid is a redacted parse failure.
	design  bool
	invalid string
}

// text is the reference as written.
func (c cite) text() string {
	if c.invalid != "" && c.ID == "" {
		switch c.Kind {
		case "figma":
			return "Figma URL"
		case "penpot":
			return "Penpot citation"
		case "sketch":
			return "Sketch citation"
		default:
			return "design citation"
		}
	}
	s := "@" + c.Kind + ":" + c.ID
	if c.State != "" {
		s += "~" + c.State
	}
	if c.Fragment != "" {
		s += "#" + c.Fragment
	}
	return s
}

// citations returns every cross-reference in p's records: the @kind:id
// references and bare defect IDs in each body and in a ruling's refs, and the
// ruling and defect IDs that front matter lists (as ruling and defect
// references). Records come in ID order, so the result is stable.
func citations(p *project.Project) []cite {
	var out []cite
	prefix := p.Config.DefectID.Prefix
	// Validate and redact malformed Penpot citations even in free prose.
	normalize := func(r refs.Ref) (refs.Ref, string) {
		if r.Kind == "penpot" {
			return penpotCite("@penpot:"+r.ID, p.Config.PenpotBaseURL)
		}
		if r.Kind == "sketch" {
			return sketchCite("@sketch:" + r.ID)
		}
		return r, ""
	}
	body := func(file string, text []byte, bodyLine int, live bool) {
		for _, r := range refs.Find(text, prefix) {
			line := bodyLine + bytes.Count(text[:r.Offset], []byte("\n"))
			r, invalid := normalize(r)
			out = append(out, cite{Ref: r, file: file, line: line, live: live, invalid: invalid})
		}
	}
	// prose collects the references in one front-matter string value, at its
	// own YAML path and line.
	prose := func(file, at, text string, lines map[string]int, live bool) {
		if refs.IsFigmaURL(text) || refs.IsPenpotURL(text) {
			r, invalid := designCite(text, p.Config.PenpotBaseURL)
			out = append(out, cite{Ref: r, file: file, path: at, line: lines[at], live: live, invalid: invalid})
			return
		}
		for _, r := range refs.Find([]byte(text), prefix) {
			r, invalid := normalize(r)
			out = append(out, cite{Ref: r, file: file, path: at, line: lines[at], live: live, invalid: invalid})
		}
	}
	list := func(kind, file string, ids []string, key string, lines map[string]int, live bool) {
		for i, id := range ids {
			at := fmt.Sprintf("%s[%d]", key, i)
			out = append(out, cite{Ref: refs.Ref{Kind: kind, ID: id}, file: file, path: at, line: lines[at], live: live})
		}
	}
	for _, r := range ownRulings(p) {
		live := isLive(r)
		for i, s := range r.Refs {
			at := fmt.Sprintf("refs[%d]", i)
			prose(r.File, at, s, r.Lines, live)
		}
		for i, value := range r.Design {
			at := fmt.Sprintf("design[%d]", i)
			ref, invalid := designCite(value, p.Config.PenpotBaseURL)
			out = append(out, cite{Ref: ref, file: r.File, path: at, line: r.Lines[at], live: live, design: true, invalid: invalid})
		}
		list("token", r.File, r.Motion, "motion", r.Lines, live)
		if r.SupersededBy != "" {
			out = append(out, cite{Ref: refs.Ref{Kind: "ruling", ID: r.SupersededBy}, file: r.File, path: "supersededBy", line: r.Lines["supersededBy"], live: live})
		}
		for _, pf := range slices.Sorted(maps.Keys(r.Cells)) {
			c := r.Cells[pf]
			at := "cells." + pf
			if _, mapped := r.Lines[at+".default"]; mapped {
				at += ".default"
			}
			prose(r.File, at, c.Default, r.Lines, live)
			for _, app := range slices.Sorted(maps.Keys(c.Apps)) {
				prose(r.File, "cells."+pf+".apps."+app, c.Apps[app], r.Lines, live)
			}
		}
		for _, key := range slices.Sorted(maps.Keys(r.Fields)) {
			walkStrings(key, r.Fields[key], func(at, s string) { prose(r.File, at, s, r.Lines, live) })
		}
		for a, am := range r.Amendments {
			prose(r.File, fmt.Sprintf("amendments[%d].summary", a), am.Summary, r.Lines, live)
			if am.Replaces.Ruling != "" {
				at := fmt.Sprintf("amendments[%d].replaces.ruling", a)
				out = append(out, cite{Ref: refs.Ref{Kind: "ruling", ID: am.Replaces.Ruling}, file: r.File, path: at, line: r.Lines[at], live: live, replaces: true})
			}
		}
		body(r.File, r.Body, r.BodyLine, live)
	}
	for _, d := range sortedDefects(p) {
		prose(d.File, "title", d.Title, d.Lines, true)
		list("ruling", d.File, d.Rulings, "rulings", d.Lines, true)
		body(d.File, d.Body, d.BodyLine, true)
	}
	for _, ps := range p.PassList {
		prose(ps.File, "title", ps.Title, ps.Lines, true)
		list("ruling", ps.File, ps.Rulings, "rulings", ps.Lines, true)
		list("defect", ps.File, ps.Defects, "defects", ps.Lines, true)
		body(ps.File, ps.Body, ps.BodyLine, true)
	}
	for _, pr := range sortedPrimers(p) {
		for i, l := range pr.Lines {
			for _, f := range []struct{ key, text string }{
				{"wrong", l.Wrong}, {"right", l.Right}, {"reference", l.Reference}, {"why", l.Why},
			} {
				prose(pr.File, fmt.Sprintf("lines[%d].%s", i, f.key), f.text, pr.Positions, true)
			}
		}
		body(pr.File, pr.Body, pr.BodyLine, true)
	}
	return out
}

// figmaCite retains a canonical identity or a safe diagnostic for a malformed URL.
func figmaCite(value string) (refs.Ref, string) {
	a, err := refs.ParseFigmaAddress(value)
	if err != nil {
		id, _ := strings.CutPrefix(value, "@figma:")
		if !strings.HasPrefix(value, "@figma:") {
			id = "" // A URL can contain credentials; leave it out of diagnostic text.
		}
		return refs.Ref{Kind: "figma", ID: id}, err.Error()
	}
	return refs.Ref{Kind: "figma", ID: a.FileKey + "/" + a.NodeID}, ""
}

func penpotCite(value, base string) (refs.Ref, string) {
	a, err := refs.ParseDesignAddress(value, base)
	if err != nil {
		return refs.Ref{Kind: "penpot"}, err.Error()
	}
	return refs.Ref{Kind: "penpot", ID: strings.TrimPrefix(a.Citation, "@penpot:")}, ""
}

func sketchCite(value string) (refs.Ref, string) {
	a, err := refs.ParseSketchAddress(value)
	if err != nil {
		return refs.Ref{Kind: "sketch"}, err.Error()
	}
	return refs.Ref{Kind: "sketch", ID: strings.TrimPrefix(a.Ref(), "@sketch:")}, ""
}

func designCite(value, penpotBase string) (refs.Ref, string) {
	if strings.HasPrefix(value, "@sketch:") {
		return sketchCite(value)
	}
	if strings.HasPrefix(value, "@figma:") || refs.IsFigmaURL(value) {
		return figmaCite(value)
	}
	if strings.HasPrefix(value, "@penpot:") || refs.IsPenpotURL(value) {
		return penpotCite(value, penpotBase)
	}
	for _, r := range refs.Find([]byte(value), "") {
		if r.Kind == "screen" && value == "@screen:"+r.ID && r.State == "" && r.Fragment == "" {
			return r, ""
		}
	}
	return refs.Ref{Kind: "design"}, "a design citation must name a Figma or Penpot node, Sketch frame or a Starboard screen comp"
}

// walkStrings calls fn with the YAML path and value of every string in v, a
// decoded front-matter value: maps by sorted key, lists by index.
func walkStrings(at string, v any, fn func(at, s string)) {
	switch v := v.(type) {
	case string:
		fn(at, v)
	case map[string]any:
		for _, k := range slices.Sorted(maps.Keys(v)) {
			walkStrings(at+"."+k, v[k], fn)
		}
	case []any:
		for i, e := range v {
			walkStrings(fmt.Sprintf("%s[%d]", at, i), e, fn)
		}
	}
}

// isLive reports whether a ruling is neither retired nor superseded.
func isLive(r *records.Ruling) bool { return r.Status != "retired" && r.Status != "superseded" }

// sortedPrimers returns p's primers sorted by platform.
func sortedPrimers(p *project.Project) []*records.Primer {
	out := make([]*records.Primer, 0, len(p.Primers))
	for _, pf := range slices.Sorted(maps.Keys(p.Primers)) {
		out = append(out, p.Primers[pf])
	}
	return out
}

// Sibling kinds a reference can belong to when it cannot be checked here.
const (
	siblingNone = iota
	siblingStarboard
	siblingAirframe
)

// sibling is which sibling tool owns c's kind.
func sibling(c cite) int {
	switch c.Kind {
	case "screen", "widget":
		return siblingStarboard
	case "component", "token":
		return siblingAirframe
	}
	return siblingNone
}

// unchecked reports whether c belongs to a sibling whose references gantry
// cannot check: no screens registry, or no Airframe tokens or components,
// which it has only when airframe.yaml was read.
func unchecked(p *project.Project, c cite) bool {
	switch sibling(c) {
	case siblingStarboard:
		return p.Siblings.Screens == nil
	case siblingAirframe:
		if c.Kind == "token" {
			return p.Siblings.Tokens == nil
		}
		return p.Siblings.Components == nil
	}
	return false
}

// missing says what c names that does not exist, or "" when it resolves.
// Callers pass only references that are not unchecked.
type sketchLookup func(refs.DesignAddress) string

func sketchRefUnchecked(c cite, ctx *Context) bool {
	return c.Kind == "sketch" && c.invalid == "" && (!nativeSketchReferences || ctx.ScopedFiles)
}

func missing(p *project.Project, c cite, lookup sketchLookup) string {
	if c.invalid != "" {
		return c.invalid
	}
	if c.State != "" && c.Kind != "screen" {
		return fmt.Sprintf("only a @screen reference names a state, and this @%s names ~%s", c.Kind, c.State)
	}
	switch c.Kind {
	case "ruling":
		if _, ok := p.Rulings[c.ID]; !ok {
			return "there is no ruling " + c.ID
		}
	case "defect":
		if _, ok := p.Defects[c.ID]; !ok {
			return "there is no defect " + c.ID
		}
	case "pass":
		if _, ok := p.Passes[c.ID]; !ok {
			return "there is no pass " + c.ID
		}
	case "figma", "penpot":
		if _, err := refs.ParseDesignAddress(c.text(), p.Config.PenpotBaseURL); err != nil {
			return err.Error()
		}
	case "sketch":
		a, err := refs.ParseDesignAddress(c.text(), p.Config.PenpotBaseURL)
		if err != nil {
			return err.Error()
		}
		return lookup(a)
	case "evidence":
		if !hasFrame(p, c.ID) {
			return "there is no frame " + c.ID + " in the evidence manifest"
		}
	case "token":
		if !p.Siblings.Tokens[c.ID] {
			why := fmt.Sprintf("there is no token %s in Airframe's %s", c.ID, p.Siblings.AirframeDir)
			// Airframe names a token by its path joined with "-"; a dotted ref is
			// the likely slip.
			if hyphen := strings.ReplaceAll(c.ID, ".", "-"); hyphen != c.ID && p.Siblings.Tokens[hyphen] {
				why += "; did you mean @token:" + hyphen + "?"
			}
			return why + airframeUnreadable(p)
		}
	case "component":
		if !p.Siblings.Components[c.ID] {
			return fmt.Sprintf("there is no component %s in Airframe's %s", c.ID, p.Siblings.AirframeDir) + airframeUnreadable(p)
		}
	case "screen":
		regions, ok := p.Siblings.Screens[c.ID]
		switch {
		case !ok:
			return "there is no screen " + c.ID
		case c.State != "" && !slices.Contains(p.Siblings.States[c.ID], c.State):
			return fmt.Sprintf("screen %s has no state ~%s%s", c.ID, c.State, stateList(p.Siblings.States[c.ID]))
		case c.Fragment != "" && !regions[c.Fragment]:
			return fmt.Sprintf("screen %s has no region #%s", c.ID, c.Fragment)
		case c.design && !hasDeclaredComp(p.Siblings.Comps[c.ID]):
			return "screen " + c.ID + " has no declared design comp"
		}
	case "widget":
		regions, ok := p.Siblings.Widgets[c.ID]
		switch {
		case !ok:
			return "there is no widget " + c.ID + " in Starboard's " + p.Siblings.ScreensFile
		case c.Fragment != "" && !regions[c.Fragment]:
			return fmt.Sprintf("widget %s has no region #%s", c.ID, c.Fragment)
		}
	}
	return ""
}

func hasDeclaredComp(comp project.Comp) bool {
	if comp.All != "" && comp.All != "pending" {
		return true
	}
	for _, file := range comp.Per {
		if file != "" && file != "pending" {
			return true
		}
	}
	return false
}

// airframeUnreadable is the note that some of Airframe's files were left
// out, which could be why a name is missing; "" when none were.
func airframeUnreadable(p *project.Project) string {
	switch n := p.Siblings.AirframeUnreadable; {
	case n == 1:
		return " (1 Airframe file unreadable)"
	case n > 1:
		return fmt.Sprintf(" (%d Airframe files unreadable)", n)
	}
	return ""
}

// hasFrame reports whether the manifest has a frame with this ID.
func hasFrame(p *project.Project, id string) bool {
	return slices.ContainsFunc(p.Manifest.Frames, func(f records.Frame) bool { return f.ID == id })
}

// ruleRefUnresolved reports each reference that checks and fails.
func ruleRefUnresolved(p *project.Project, ctx *Context) ([]diag.Diagnostic, int) {
	lookup := newSketchLookup(p)
	var out []diag.Diagnostic
	examined := 0
	for _, c := range citations(p) {
		if unchecked(p, c) || sketchRefUnchecked(c, ctx) {
			continue
		}
		examined++
		if why := missing(p, c, lookup); why != "" {
			ref := c.text()
			d := finding("ref-unresolved", c.file, c.path, c.line, ref+" does not resolve: "+why)
			d.Subject = ref
			out = append(out, d)
		}
	}
	return out, examined
}

func ruleFigmaFileUnknown(p *project.Project, _ *Context) ([]diag.Diagnostic, int) {
	return ruleDesignFileUnknown(p, "figma", "Figma file", "file key", p.Config.FigmaFiles)
}

func rulePenpotFileUnknown(p *project.Project, _ *Context) ([]diag.Diagnostic, int) {
	return ruleDesignFileUnknown(p, "penpot", "Penpot file", "file UUID", p.Config.PenpotFiles)
}

func ruleDesignFileUnknown(p *project.Project, provider, label, identity string, files []string) ([]diag.Diagnostic, int) {
	if len(files) == 0 {
		return nil, 0
	}
	var out []diag.Diagnostic
	examined := 0
	for _, c := range citations(p) {
		if c.Kind != provider || c.invalid != "" {
			continue
		}
		a, err := refs.ParseDesignAddress(c.text(), p.Config.PenpotBaseURL)
		if err != nil {
			continue // ref-unresolved reports malformed addresses.
		}
		examined++
		if !slices.Contains(files, a.File) {
			rule := provider + "-file-unknown"
			message := fmt.Sprintf("%s %s is not listed in gantry.yaml's %s.files; check the citation or add the %s", label, a.File, provider, identity)
			d := finding(rule, c.file, c.path, c.line, message)
			d.Subject = a.Citation
			out = append(out, d)
		}
	}
	return out, examined
}

// ruleSiblingUnchecked reports, once per sibling, how many references it
// could not check. It is info: the references are kept, never called clean.
func ruleSiblingUnchecked(p *project.Project, ctx *Context) ([]diag.Diagnostic, int) {
	var screens, widgets, airframe, sketch int
	for _, c := range citations(p) {
		if sketchRefUnchecked(c, ctx) {
			sketch++
			continue
		}
		if unchecked(p, c) {
			switch {
			case c.Kind == "widget":
				widgets++
			case sibling(c) == siblingStarboard:
				screens++
			default:
				airframe++
			}
		}
	}
	var out []diag.Diagnostic
	if screens+widgets > 0 {
		why := "no starboard.yaml"
		if exists(p, "starboard.yaml") {
			why = "no Starboard screens registry"
		}
		// A project citing no widget keeps the message it always had, so a
		// baseline entry for it still matches.
		kinds := "@screen"
		if widgets > 0 {
			kinds = "@screen/@widget"
		}
		d := finding("sibling-unchecked", "", "", 0, fmt.Sprintf("%d %s refs unchecked (%s)", screens+widgets, kinds, why))
		d.Subject = "starboard"
		out = append(out, d)
	}
	if airframe > 0 {
		why := "no airframe.yaml"
		if p.Siblings.Airframe {
			why = "airframe.yaml could not be read: " + p.Siblings.AirframeWhy
		}
		d := finding("sibling-unchecked", "", "", 0, fmt.Sprintf("%d @component/@token refs unchecked (%s)", airframe, why))
		d.Subject = "airframe"
		out = append(out, d)
	}
	if sketch > 0 {
		d := finding("sibling-unchecked", "", "", 0, fmt.Sprintf("%d @sketch refs unchecked (binary Sketch libraries require native gantry lint)", sketch))
		d.Subject = "sketch"
		out = append(out, d)
	}
	return out, screens + widgets + airframe + sketch
}

// ruleSiblingUnlisted names the Airframe projects in the project's folders
// when @component and @token references go unchecked for want of one at the
// root: moving a repository's airframe.yaml into a folder (a website/, say)
// otherwise leaves those references quietly unchecked, behind an info.
func ruleSiblingUnlisted(p *project.Project, _ *Context) ([]diag.Diagnostic, int) {
	if p.Siblings.Airframe || (p.Config != nil && len(p.Config.Airframe) > 0) {
		return nil, 0
	}
	refs := 0
	for _, c := range citations(p) {
		if sibling(c) == siblingAirframe && unchecked(p, c) {
			refs++
		}
	}
	if refs == 0 {
		return nil, 0
	}
	folders := airframeFolders(p)
	if len(folders) == 0 {
		return nil, 1
	}
	files := make([]string, len(folders))
	for i, f := range folders {
		files[i] = f + "/airframe.yaml"
	}
	what := files[0] + " is an Airframe project"
	if len(files) > 1 {
		what = strings.Join(files[:len(files)-1], ", ") + " and " + files[len(files)-1] + " are Airframe projects"
	}
	d := finding("sibling-unlisted", "", "", 0, fmt.Sprintf("%d @component/@token refs go unchecked, but %s: add `airframe: [%s]` to gantry.yaml", refs, what, strings.Join(folders, ", ")))
	d.Subject = "airframe"
	return []diag.Diagnostic{d}, 1
}

// airframeMaxDepth is how deep in the project airframeFolders looks: deep
// enough for website/ or web/app/, shallow enough to stay cheap.
const airframeMaxDepth = 3

// NestedAirframeConfig reports whether name is an airframe.yaml below the
// project root that sibling-unlisted looks for: at most airframeMaxDepth
// folders deep (deep enough for website/ or web/app/x/, shallow enough to
// stay cheap), and not under a dot folder (.git, a vendored .gantry/base)
// or node_modules. core.Scope keeps these for hosts that lint only the
// files it scopes.
func NestedAirframeConfig(name string) bool {
	if path.Base(name) != "airframe.yaml" || name == "airframe.yaml" || strings.Count(name, "/") > airframeMaxDepth {
		return false
	}
	for _, folder := range strings.Split(path.Dir(name), "/") {
		if strings.HasPrefix(folder, ".") || folder == "node_modules" {
			return false
		}
	}
	return true
}

// airframeFolders is the folders, sorted, holding a NestedAirframeConfig.
func airframeFolders(p *project.Project) []string {
	var out []string
	_ = fs.WalkDir(p.FS, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || name == "." {
			return nil
		}
		if d.IsDir() {
			base := path.Base(name)
			if strings.HasPrefix(base, ".") || base == "node_modules" || strings.Count(name, "/") >= airframeMaxDepth {
				return fs.SkipDir
			}
			return nil
		}
		if NestedAirframeConfig(name) {
			out = append(out, path.Dir(name))
		}
		return nil
	})
	slices.Sort(out)
	return out
}

// exists reports whether name is a file in the project.
func exists(p *project.Project, name string) bool {
	_, err := fs.Stat(p.FS, name)
	return err == nil
}

// ruleFrameUnresolved reports each defect frame and amendment evidence entry
// that is not in the manifest.
func ruleFrameUnresolved(p *project.Project, _ *Context) ([]diag.Diagnostic, int) {
	var out []diag.Diagnostic
	examined := 0
	check := func(file, at string, line int, id string) {
		examined++
		if !hasFrame(p, id) {
			out = append(out, finding("frame-unresolved", file, at, line,
				fmt.Sprintf("frame %s is not in the evidence manifest", id)))
		}
	}
	for _, r := range ownRulings(p) {
		for a, am := range r.Amendments {
			for i, id := range am.Evidence {
				at := fmt.Sprintf("amendments[%d].evidence[%d]", a, i)
				check(r.File, at, r.Lines[at], id)
			}
		}
	}
	for _, d := range sortedDefects(p) {
		for i, id := range d.Frames {
			at := fmt.Sprintf("frames[%d]", i)
			check(d.File, at, d.Lines[at], id)
		}
	}
	return out, examined
}

// ruleDefectRulingMissing reports each defect that cites no ruling, unless it
// is class unruled (which has no ruling yet, and ruleUnruledWithoutStub's own
// requirement).
func ruleDefectRulingMissing(p *project.Project, _ *Context) ([]diag.Diagnostic, int) {
	var out []diag.Diagnostic
	for _, d := range sortedDefects(p) {
		if len(d.Rulings) == 0 && d.Class != "unruled" {
			out = append(out, finding("defect-ruling-missing", d.File, "rulings", d.Lines["id"],
				"a defect cites the ruling it breaks in rulings; if none exists yet, give it class unruled and a proposed stub ruling"))
		}
	}
	return out, len(p.Defects)
}

// ruleUnruledWithoutStub reports each open unruled defect that cites no
// proposed ruling, and each closed one that cites no ruling at all. A closed
// unruled defect owes the amendment that answered its stub, so by then the
// stub is ruled and still proposed would be a contradiction.
func ruleUnruledWithoutStub(p *project.Project, _ *Context) ([]diag.Diagnostic, int) {
	var out []diag.Diagnostic
	examined := 0
	for _, d := range sortedDefects(p) {
		if d.Class != "unruled" {
			continue
		}
		examined++
		isClosed := d.Status == "closed"
		hasStub := slices.ContainsFunc(d.Rulings, func(id string) bool {
			r := p.Rulings[id]
			return r != nil && (isClosed || r.Status == "proposed")
		})
		switch {
		case hasStub:
		case isClosed:
			out = append(out, finding("unruled-without-stub", d.File, "class", d.Lines["class"],
				"a closed unruled defect cites the ruling that answered it in rulings"))
		default:
			out = append(out, finding("unruled-without-stub", d.File, "class", d.Lines["class"],
				"an unruled defect cites the stub ruling created for it, with status proposed, in rulings"))
		}
	}
	return out, examined
}

// ruleRetiredReferenced reports each live record's first citation of a
// retired or superseded ruling.
func ruleRetiredReferenced(p *project.Project, _ *Context) ([]diag.Diagnostic, int) {
	var out []diag.Diagnostic
	seen := map[[2]string]bool{}
	examined := 0
	for _, c := range citations(p) {
		r := p.Rulings[c.ID]
		if c.Kind != "ruling" || !c.live || c.path == "supersededBy" || c.replaces || r == nil {
			continue
		}
		examined++
		key := [2]string{c.file, c.ID}
		if isLive(r) || seen[key] {
			continue
		}
		seen[key] = true
		d := finding("ruling-retired-referenced", c.file, c.path, c.line,
			fmt.Sprintf("cites ruling %s, which is %s", c.ID, r.Status))
		d.Subject = c.ID
		out = append(out, d)
	}
	return out, examined
}

// rulePrimerLineWithoutDefect reports each primer line that does not name a
// defect that owes it: the defect must exist, and one of its owes must be
// this platform's line.
func rulePrimerLineWithoutDefect(p *project.Project, _ *Context) ([]diag.Diagnostic, int) {
	var out []diag.Diagnostic
	examined := 0
	for _, pr := range sortedPrimers(p) {
		for i, l := range pr.Lines {
			examined++
			at := fmt.Sprintf("lines[%d]", i)
			var msg string
			switch d := p.Defects[l.Defect]; {
			case l.Defect == "":
				msg = fmt.Sprintf("primer line %s names no defect; a line is admitted by the defect that owes it", l.ID)
			case d == nil:
				at += ".defect"
				msg = fmt.Sprintf("primer line %s: defect %s does not resolve", l.ID, l.Defect)
			case !owesLine(d, pr.Platform, l.ID):
				at += ".defect"
				msg = fmt.Sprintf("primer line %s: defect %s does not owe %s line %s", l.ID, l.Defect, pr.Platform, l.ID)
			default:
				continue
			}
			out = append(out, finding("primer-line-without-defect", pr.File, at, pr.Positions[at], msg))
		}
	}
	return out, examined
}

// owesLine reports whether d owes the primer line on platform.
func owesLine(d *records.Defect, platform, line string) bool {
	return slices.ContainsFunc(d.Owes, func(o records.Owe) bool {
		return o.Kind == "primer" && o.Primer != nil && *o.Primer == records.PrimerRef{Platform: platform, Line: line}
	})
}

// ruleCellPlatformUnknown reports each cell of a ruling whose platform
// gantry.yaml does not configure.
func ruleCellPlatformUnknown(p *project.Project, _ *Context) ([]diag.Diagnostic, int) {
	var out []diag.Diagnostic
	examined := 0
	for _, r := range ownRulings(p) {
		for _, pf := range slices.Sorted(maps.Keys(r.Cells)) {
			examined++
			if _, ok := p.Config.Platforms[pf]; !ok {
				at := "cells." + pf
				out = append(out, finding("cell-platform-unknown", r.File, at, r.Lines[at],
					fmt.Sprintf("%s is not a platform in gantry.yaml", pf)))
			}
		}
	}
	return out, examined
}

// stateList says which states a screen has, for a message: "; its states
// are a, b", or "; it lists no states".
func stateList(states []string) string {
	if len(states) == 0 {
		return "; it lists no states"
	}
	return "; its states are " + strings.Join(states, ", ")
}
