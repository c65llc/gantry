// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Package lint runs Gantry's rules over a loaded project. Each rule is a
// small function registered by ID on a rung of the verification ladder. Run
// merges their findings with the load diagnostics, applies the configured
// severities, sorts the result, and keeps a tally of what every rule
// examined and found, so a rule that checked nothing is visible by name.
package lint

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/c65llc/gantry/internal/baseline"
	"github.com/c65llc/gantry/internal/config"
	"github.com/c65llc/gantry/internal/diag"
	"github.com/c65llc/gantry/internal/project"
	"github.com/c65llc/gantry/internal/symbols"
	"github.com/c65llc/gantry/internal/yamlschema"
)

// Context is what every rule receives besides the project.
type Context struct {
	// Base is the project at the --base ref; nil when there is no --base.
	Base *project.Project
	// Ancestor is the project at the merge-base of --base and HEAD, what the
	// branch started from; nil is the same as an empty project.
	Ancestor *project.Project
	// Generated is every file generate would write, as Options gives it.
	Generated map[string][]byte
	// Symbols is the test-symbol index of every platform's test globs; nil
	// when the caller built none.
	Symbols     symbols.Index
	ScopedFiles bool
	LinkPaths   map[string]bool

	// evidence is the evidence rules' look at every blob, made by the first
	// of them to run.
	evidence  *evidenceScan
	citations *citationScan
}

// Rule is one registered check on one rung. A correctness rule is always an
// error; a quality rule has Default severity unless lint.rules says
// otherwise. Summary is one sentence saying what it catches, as `gantry
// rules` and the rule's page give it. Run returns the rule's findings and how
// many records or references it examined; Run sets their severities, so a
// rule need not. A rule with no Run is found while loading the project and
// reaches lint as a load diagnostic. A NeedsBase rule runs only against a
// --base project, and a rule with Skip set does not run at all: Skip is the
// reason its tally row gives. CLI marks a finding the CLI reports itself
// (CLIFindings), with no rule behind it: Listed lists it, lint never runs it.
type Rule struct {
	ID          string
	Rung        diag.Rung
	Correctness bool
	Default     diag.Severity
	Summary     string
	Run         func(*project.Project, *Context) (findings []diag.Diagnostic, examined int)
	NeedsBase   bool
	Skip        string
	CLI         bool
}

// Kind is "correctness" or "quality".
func (r Rule) Kind() string {
	if r.Correctness {
		return "correctness"
	}
	return "quality"
}

// Options adjust a lint run. Base is the --base project, and BaseRequested
// says --base was given, so that a base that could not be loaded is not
// mistaken for no --base. Generated is the freshly generated output that
// generated-stale compares against; when it is nil that rule is skipped.
// Symbols is the test-symbol index that assertion-unresolved resolves
// against; when it is nil that rule and test-globs-empty are skipped.
// Baseline holds the entries of the project's lint baseline.
// Strict is for the caller, which treats warnings as failures; it does not
// change severities.
type Options struct {
	Base          *project.Project
	BaseRequested bool
	// Ancestor is the project at the merge-base of the base and HEAD.
	Ancestor *project.Project
	// BaseEmpty says the base holds no gantry project: a new project's first PR.
	BaseEmpty bool
	Generated map[string][]byte
	// LoadErrors says the project loaded with errors, so nothing was
	// generated from it and generated-stale is skipped with that reason.
	LoadErrors bool
	Symbols    symbols.Index
	// ScopedFiles indicates the caller supplied only the project files it reads.
	ScopedFiles bool
	LinkPaths   map[string]bool
	Strict      bool
	// Baseline is the findings to suppress: the project's lint baseline.
	// A NeverBaselined rule's findings are never suppressed.
	Baseline []baseline.Entry
}

// Result is a lint run's sorted diagnostics, one tally row per rule, and
// how many findings are errors, warnings and infos.
type Result struct {
	Diagnostics             []diag.Diagnostic
	Tally                   []diag.TallyRow
	Errors, Warnings, Infos int
}

// The reasons a tally row gives for a rule that did not run.
const (
	skipNoBase    = "no --base"
	skipBaseError = "--base did not load"
	skipNoConfig  = "gantry.yaml did not load"
	skipOff       = "off in lint.rules"
)

// allRules is every rule, in no particular order; Rules sorts it.
var allRules = slices.Concat(schemaRules, refsRules, assertionsRules, owesRules, historyRules, gatesRules, evidenceRules, citationRules, primerIDRules)

// correctness registers a correctness rule on rung.
func correctness(rung diag.Rung, id, summary string, run func(*project.Project, *Context) ([]diag.Diagnostic, int)) Rule {
	return Rule{ID: id, Rung: rung, Correctness: true, Default: diag.Error, Summary: summary, Run: run}
}

// loaded registers a correctness rule of the schema rung that the project
// loader reports.
func loaded(id, summary string) Rule {
	return Rule{ID: id, Rung: diag.RungSchema, Correctness: true, Default: diag.Error, Summary: summary}
}

// rungIndex is r's place in diag.RungOrder; an unknown rung sorts last.
func rungIndex(r diag.Rung) int {
	if i := slices.Index(diag.RungOrder, r); i >= 0 {
		return i
	}
	return len(diag.RungOrder)
}

// Rules returns every rule, the ones the loader reports included, sorted by
// rung in diag.RungOrder, then by ID.
func Rules() []Rule {
	out := slices.Clone(allRules)
	slices.SortFunc(out, func(a, b Rule) int {
		return cmp.Or(cmp.Compare(rungIndex(a.Rung), rungIndex(b.Rung)), strings.Compare(a.ID, b.ID))
	})
	return out
}

// Listed is every finding ID a user can meet, in Rules order: the rules
// lint runs and the CLIFindings. It is what `gantry rules` lists, so that
// every finding a run can print is in the listing and has a page.
func Listed() []Rule {
	out := append(Rules(), CLIFindings...)
	slices.SortFunc(out, func(a, b Rule) int {
		return cmp.Or(cmp.Compare(rungIndex(a.Rung), rungIndex(b.Rung)), strings.Compare(a.ID, b.ID))
	})
	return out
}

// Rule IDs of the findings the CLI reports itself while loading --base.
const (
	BaseUnavailable = "base-unavailable"
	BaseEmpty       = "base-empty"
)

// CLIFindings are the findings the CLI reports without a lint rule behind
// them: the history rules could not run, or ran against an empty base. They
// are not in Rules, which lint runs; Listed adds them for `gantry rules`.
var CLIFindings = []Rule{
	{ID: BaseUnavailable, Rung: diag.RungHistory, Correctness: true, Default: diag.Error, CLI: true,
		Summary: "The --base ref cannot be read, so the history rules cannot run."},
	{ID: BaseEmpty, Rung: diag.RungHistory, Default: diag.Info, CLI: true,
		Summary: "The --base ref holds no gantry project, so the history rules compared against an empty base."},
}

// NeverBaselined says findings of the rule id are always reported, whatever
// the baseline records, and lint --update-baseline never writes them: a
// history finding, generated-stale, and every correctness rule the loader
// reports (a file that does not parse, a broken gantry.yaml, a content
// directory that is missing or outside the project). A baselined load
// failure would be a clean lint of a project gantry could not read.
func NeverBaselined(id string) bool {
	i := slices.IndexFunc(allRules, func(r Rule) bool { return r.ID == id })
	if i < 0 {
		return false
	}
	r := allRules[i]
	return r.Rung == diag.RungHistory || r.ID == "generated-stale" || r.ID == citationScanFailed || (r.Correctness && r.Run == nil)
}

// Run lints p. It merges loadDiags (the diagnostics project.Load returned)
// with every rule's findings, gives each finding its effective severity
// (error for a correctness rule, lint.rules or the default for a quality
// rule), drops those that are off, links each to its rule's page, sorts, and
// counts. It also checks lint.rules itself: naming an unknown rule, or
// setting a correctness rule, is config-invalid. When p is nil
// (gantry.yaml did not load) only loadDiags are reported.
func Run(p *project.Project, loadDiags []diag.Diagnostic, opts Options) Result {
	return run(p, loadDiags, Rules(), opts)
}

func run(p *project.Project, loadDiags []diag.Diagnostic, rules []Rule, opts Options) Result {
	byID := map[string]Rule{}
	for _, r := range rules {
		byID[r.ID] = r
	}
	all := slices.Clone(loadDiags)
	if p != nil {
		all = append(all, checkRuleConfig(p, byID)...)
	}
	// Load diagnostics take their rule's configured severity.
	for i, d := range all {
		if r, ok := byID[d.Rule]; ok && p != nil {
			all[i].Severity = severity(p, r)
		}
	}

	res := Result{Diagnostics: []diag.Diagnostic{}, Tally: []diag.TallyRow{}}
	ctx := &Context{Base: opts.Base, Ancestor: opts.Ancestor, Generated: opts.Generated, Symbols: opts.Symbols, ScopedFiles: opts.ScopedFiles, LinkPaths: opts.LinkPaths}
	for _, r := range rules {
		row := diag.TallyRow{Rung: r.Rung, Rule: r.ID, Skipped: skipReason(p, r, opts)}
		switch {
		case row.Skipped != "":
		case r.Run == nil:
			row.Examined = loadedExamined(p, r.ID)
		default:
			found, examined := r.Run(p, ctx)
			sev := severity(p, r)
			for _, d := range found {
				d.Severity = sev
				all = append(all, d)
			}
			row.Examined = examined
			if r.ID == "assertion-unresolved" && p.Config.Base {
				row.Note = baseNote
			}
		}
		res.Tally = append(res.Tally, row)
	}

	// A finding the baseline records is counted but not reported. Findings
	// of a NeverBaselined rule and of no known rule are always reported.
	var live, baselinable []diag.Diagnostic
	for _, d := range all {
		switch _, known := byID[d.Rule]; {
		case d.Severity == diag.Off:
		case known && !NeverBaselined(d.Rule):
			baselinable = append(baselinable, d)
		default:
			live = append(live, d)
		}
	}
	kept, _ := baseline.Apply(baselinable, opts.Baseline)
	findings, baselined := map[string]int{}, map[string]int{}
	for _, d := range baselinable {
		baselined[d.Rule]++
	}
	for _, d := range kept {
		baselined[d.Rule]--
	}
	for _, d := range append(live, kept...) {
		switch d.Severity {
		case diag.Error:
			res.Errors++
		case diag.Warn:
			res.Warnings++
		case diag.Info:
			res.Infos++
		}
		findings[d.Rule]++
		d.Docs = diag.DocsURL(d.Rule)
		res.Diagnostics = append(res.Diagnostics, d)
	}
	for i := range res.Tally {
		res.Tally[i].Findings = findings[res.Tally[i].Rule]
		res.Tally[i].Baselined = baselined[res.Tally[i].Rule]
	}
	diag.Sort(res.Diagnostics)
	return res
}

// skipReason is why r does not run, or "" when it does. A loaded rule that
// reads gantry.yaml itself still counts when gantry.yaml did not load.
func skipReason(p *project.Project, r Rule, opts Options) string {
	switch {
	case r.Skip != "":
		return r.Skip
	case p == nil && !configRules[r.ID]:
		return skipNoConfig
	case r.ID == citationUnresolved && len(p.Config.Citations) == 0:
		return "no lint.citations globs configured"
	case r.ID == citationScanFailed && len(CitationGlobs(p.Config)) == 0:
		return "no lint.citations globs configured"
	case r.ID == retiredPathCited && len(p.Config.RetiredPaths) == 0:
		return "no lint.retiredPaths configured"
	case p != nil && severity(p, r) == diag.Off:
		return skipOff
	case r.NeedsBase && opts.Base == nil && opts.BaseRequested:
		return skipBaseError
	case r.NeedsBase && opts.Base == nil:
		return skipNoBase
	}
	if dyn := dynamicSkip[r.ID]; dyn != nil {
		return dyn(opts)
	}
	return ""
}

// dynamicSkip gives, by rule ID, a reason a rule does not run that depends
// on the options.
var dynamicSkip = map[string]func(Options) string{
	"assertion-unresolved": noSymbols,
	"owes-unresolved":      noSymbols,
	"test-globs-empty":     noSymbols,
	"defect-id-suffix-new": func(o Options) string {
		if o.BaseEmpty {
			return "base has no gantry project"
		}
		return ""
	},
	"baseline-grew": func(o Options) string {
		if o.BaseEmpty {
			return "base has no gantry project"
		}
		return ""
	},
	"generated-stale": func(o Options) string {
		if o.LoadErrors {
			return SkipLoadErrors
		}
		if o.Generated == nil {
			return "no generated output to compare"
		}
		return ""
	},
}

// SkipLoadErrors is why generated-stale does not run on a project that
// loaded with errors: generating from a partly read project would drop the
// pages of whatever was not read, as gantry generate refuses to.
const SkipLoadErrors = "the project has load errors; fix them first"

// noSymbols is the skip reason of a rule that needs the test-symbol index.
func noSymbols(o Options) string {
	if o.Symbols == nil {
		return skipNoSymbols
	}
	return ""
}

// RuleSeverity is the effective severity of the rule id in p, as lint
// would report it: a correctness rule is always an error, and a quality
// rule takes lint.rules, then its default. An unknown id is Error.
func RuleSeverity(p *project.Project, id string) diag.Severity {
	for _, r := range allRules {
		if r.ID == id {
			return severity(p, r)
		}
	}
	return diag.Error
}

// severity is r's effective severity in p.
func severity(p *project.Project, r Rule) diag.Severity {
	if r.Correctness {
		return diag.Error
	}
	if s, ok := p.Config.Rules[r.ID]; ok {
		return s
	}
	return r.Default
}

// checkRuleConfig reports each lint.rules entry that names a rule not in
// byID, or a correctness rule, whose severity cannot be changed.
func checkRuleConfig(p *project.Project, byID map[string]Rule) []diag.Diagnostic {
	var out []diag.Diagnostic
	var root *yaml.Node
	for _, id := range slices.Sorted(maps.Keys(p.Config.Rules)) {
		var msg string
		switch r, ok := byID[id]; {
		case !ok && slices.ContainsFunc(CLIFindings, func(f Rule) bool { return f.ID == id && f.CLI }):
			msg = fmt.Sprintf("%s is reported by the CLI while reading --base, not by a lint rule; its severity cannot be set", id)
		case !ok:
			msg = fmt.Sprintf("unknown rule %s; `gantry rules` lists them", id)
		case r.Correctness:
			msg = fmt.Sprintf("%s is a correctness rule, always an error; only a quality rule's severity can be set", id)
		default:
			continue
		}
		if root == nil {
			// gantry.yaml parsed, or p would be nil.
			root, _ = yamlschema.Decode(config.FileName, p.Sources[config.FileName])
		}
		path, line := yamlschema.LocateKey(root, []string{"lint", "rules"}, id)
		out = append(out, yamlschema.Problem("config-invalid", config.FileName, line, path, path+": "+msg))
	}
	return out
}
