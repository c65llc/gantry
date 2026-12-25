// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package cli

import (
	"fmt"
	"io"
	"io/fs"
	"maps"
	"slices"
	"strings"
	"text/tabwriter"

	"github.com/c65llc/gantry/internal/baseline"
	"github.com/c65llc/gantry/internal/diag"
	"github.com/c65llc/gantry/internal/format"
	"github.com/c65llc/gantry/internal/generate"
	"github.com/c65llc/gantry/internal/hostexec"
	"github.com/c65llc/gantry/internal/lint"
	"github.com/c65llc/gantry/internal/lintrun"
	"github.com/c65llc/gantry/internal/mcp"
	"github.com/c65llc/gantry/internal/osfs"
	"github.com/c65llc/gantry/internal/project"
	"github.com/c65llc/gantry/internal/schema"
	"github.com/c65llc/gantry/internal/symbols"
	"github.com/c65llc/gantry/internal/version"
)

// Commands is every command, in the order the usage lists them. Each later
// command is appended here and given a handler below.
var Commands = []Command{
	{
		Name:    "version",
		Summary: "Print gantry's version.",
	},
	{
		Name:    "fmt",
		Summary: "Rewrite gantry.yaml and the records into their canonical form.",
		Flags: []Flag{
			{Name: "check", Summary: "write nothing; list the files that are not formatted and exit 1"},
		},
	},
	{
		Name:    "lint",
		Summary: "Check the project and report its findings, then what each rule examined.",
		Flags: []Flag{
			{Name: "json", Summary: "print the report as versioned JSON (the same as --format json)"},
			{Name: "format", Arg: "text|json|github", Summary: "print the report as text (the default), json, or github annotations and a summary table"},
			{Name: "base", Arg: "REF", Summary: "also run the history rules against the project at git ref REF"},
			{Name: "strict", Summary: "exit 1 on warnings as well as errors"},
			{Name: "update-baseline", Summary: "write the current findings to " + baseline.File + " and exit 0; the history rules are not run, and load failures and generated-stale are never baselined"},
		},
	},
	{
		Name:    "sweep",
		Summary: "Run the project's gates and fail on any that finds something, reads nothing or cannot prove itself.",
		Flags: []Flag{
			{Name: "gate", Arg: "ID", Repeat: true, Summary: "run only this gate (default: every gate, in ID order)"},
			{Name: "json", Summary: "print the report as versioned JSON (the same as --format json)"},
			{Name: "format", Arg: "text|json|github", Summary: "print the report as text (the default), json, or github annotations and a summary table"},
		},
	},
	{
		Name:    "fidelity",
		Summary: "Compare a pass's screen captures with their Starboard comps and print a gate report; run it as a gate.",
		Flags: []Flag{
			{Name: "pass", Arg: "ID", Summary: "the pass whose captures to compare (default: the latest pass)"},
			{Name: "gate", Arg: "ID", Summary: "the gate ID to report as, as gantry.yaml declares it (default: fidelity)"},
			{Name: "threshold", Arg: "SCORE", Summary: "the largest drift that passes, from 0 to 1 (default: 0.15)"},
			{Name: "area", Arg: "AREA=SCORE", Repeat: true, Summary: "the threshold for the screens of one Starboard area"},
			{Name: "out", Arg: "DIR", Summary: "where to write the side-by-sides (default: " + DefaultFidelityOut + ")"},
			{Name: "record", Summary: "also record each side-by-side as an evidence frame in the pass"},
			{Name: "file-defects", Summary: "file an open defect for each screen over its threshold, unless one is open already"},
			{Name: "class", Arg: "C", Summary: "the class of the defects --file-defects files"},
			{Name: "severity", Arg: "S", Summary: "the severity of the defects --file-defects files"},
			{Name: "ruling", Arg: "R", Repeat: true, Summary: "a ruling the defects --file-defects files break (needed unless --class unruled)"},
			gateJSONFlag,
		},
	},
	{
		Name:    "motion",
		Summary: "Hold a pass's motion traces to their Airframe transition tokens and print a gate report; run it as a gate.",
		Flags: []Flag{
			{Name: "pass", Arg: "ID", Summary: "the pass whose traces to check (default: the latest pass)"},
			{Name: "gate", Arg: "ID", Summary: "the gate ID to report as, as gantry.yaml declares it (default: motion)"},
			{Name: "tokens", Arg: "FILE", Summary: "the token contract (tokens.json) to hold traces to (default: each Airframe project's, as its airframe.yaml names it)"},
			{Name: "file-defects", Summary: "file an open defect for each token an animation plays off, unless one is open already"},
			{Name: "class", Arg: "C", Summary: "the class of the defects --file-defects files"},
			{Name: "severity", Arg: "S", Summary: "the severity of the defects --file-defects files"},
			{Name: "ruling", Arg: "R", Repeat: true, Summary: "a ruling the defects --file-defects files break (needed unless --class unruled)"},
			gateJSONFlag,
		},
	},
	{
		Name:    "motion-helper",
		Summary: "Print gantry-motion.mjs, the module a Playwright test imports to trace the animations an action starts.",
		Flags:   []Flag{{Name: "types", Summary: "print its TypeScript declarations (gantry-motion.d.mts) instead"}},
	},
	{
		Name:    "pr-evidence",
		Summary: "Print a Markdown table, for a pull request's body, of each screen the change touches beside its comp.",
		Flags: []Flag{
			{Name: "base", Arg: "REF", Summary: "the branch the pull request merges into, such as origin/main (required)"},
			{Name: "pass", Arg: "ID", Summary: "the pass whose captures to show (default: the latest pass)"},
			{Name: "threshold", Arg: "SCORE", Summary: "the largest drift that passes, from 0 to 1 (default: 0.15)"},
			{Name: "link-base", Arg: "URL", Summary: "link the comps and captures under this URL, such as https://github.com/OWNER/REPO/blob/SHA"},
			{Name: "tokens", Arg: "FILE", Summary: "the token contract (tokens.json) the pass's motion traces are held to (default: each Airframe project's)"},
		},
	},
	{
		Name:    "generate",
		Summary: "Write the generated ledger, defects and per-platform pages; refuse, writing nothing, while the project has load errors.",
		Flags: []Flag{
			{Name: "check", Summary: "write nothing; list the generated files that are stale and exit 1"},
		},
	},
	{
		Name:    "rules",
		Summary: "List every lint rule: its ID, rung, kind, default severity and summary.",
		Flags:   []Flag{{Name: "json", Summary: "print the rules as versioned JSON, each with its documentation page"}},
	},
	{
		Name:    "init",
		Summary: "Write gantry.yaml from a profile, the content directories and .gitattributes, then the generated pages.",
		Flags:   []Flag{{Name: "profile", Arg: "reference|minimal", Summary: "the starting gantry.yaml (default: minimal)"}},
	},
	{
		Name: "import", Args: "<plan.json>",
		Summary: "Validate a migration plan and print a coverage report.",
		Flags: []Flag{
			{Name: "overrides", Arg: "FILE", Summary: "answers to the parser's migration questions"},
			{Name: "apply", Summary: "write records, generated pages, the baseline and pointer stubs"},
		},
		Subcommands: []Command{{
			Name: "figma-comments", Summary: "Import tagged Figma comments as open defects.",
			Flags: []Flag{
				{Name: "file", Arg: "KEY", Summary: "the source Figma file key (required)"},
				{Name: "since", Arg: "YYYY-MM-DD", Summary: "include comments from this UTC date"},
				{Name: "filter", Arg: "TEXT", Summary: "match text in tagged root comments"},
				{Name: "dry-run", Summary: "review the planned records without writing or replying"},
				{Name: "reply", Summary: "post a reply with each newly written defect ID"},
			},
		}},
	},
	{
		Name:    "new",
		Summary: "Write a new ruling stub, defect, pass or primer line.",
		Subcommands: []Command{
			{Name: "ruling", Args: "<id>", Summary: "Write a proposed ruling stub.", Flags: []Flag{{Name: "noun", Arg: "N", Summary: "the pattern's name"}}},
			{Name: "defect", Summary: "Write an open defect under the next ID.", Flags: newDefectFlags},
			{Name: "primer-line", Args: "<platform>", Summary: "Add a line to the platform's primer.", Flags: []Flag{
				{Name: "id", Arg: "ID", Summary: "a stable kebab-case ID (default: from the wrong text)"},
				{Name: "wrong", Arg: "TEXT", Summary: "what went wrong (required)"},
				{Name: "right", Arg: "TEXT", Summary: "the correct approach (required)"},
				{Name: "defect", Arg: "ID", Summary: "the defect that motivates this line (required)"},
				{Name: "reference", Arg: "TEXT", Summary: "where to find the ruling or implementation"},
				{Name: "why", Arg: "TEXT", Summary: "the reason for the guidance"},
			}},
			{Name: "pass", Args: "<slug>", Summary: "Write an open design pass under the next number.", Flags: []Flag{{Name: "title", Arg: "T", Summary: "the pass's title (required)"}}},
		},
	},
	{
		Name:    "amend",
		Args:    "<ruling>",
		Summary: "Append an amendment, dated today, to a ruling.",
		Flags:   amendFlags,
	},
	{
		Name: "rename-id", Args: "primer:<platform>:<old-id> <new-id>",
		Summary: "Preview a primer line rename and the citations it updates.",
		Flags:   []Flag{{Name: "apply", Summary: "write the rename and regenerate the affected pages"}},
	},
	{
		Name:    "close",
		Args:    "<defect>",
		Summary: "Close a defect with the owes that discharge it; exit 1 when they are not enough.",
		Flags: []Flag{{Name: "owes", Arg: "OWE", Repeat: true,
			Summary: "assertion:<kind>:<platform>:<symbol>, primer:<platform>:<line-id>, gate:<gate>#<check> or amendment:<ruling>@<date>"}},
	},
	{
		Name:    "show",
		Args:    "<ref>",
		Summary: "Print a ruling, defect, pass, primer or evidence frame.",
		Flags:   []Flag{{Name: "json", Summary: "print an object with the record's kind, file, front matter and body"}},
	},
	{
		Name:    "query",
		Args:    "'<rulings|defects|passes|frames> [field=value]...'",
		Summary: "List the IDs of the records that match; a list field matches by membership, and an unknown field is an error.",
		Flags:   []Flag{{Name: "json", Summary: "print the records' front matter as a JSON array"}},
	},
	{
		Name:    "explain",
		Args:    "<rule-id|ref>",
		Summary: "Say what a lint rule checks, or print a record and every record that cites it.",
	},
	{
		Name:    "evidence",
		Summary: "Record, list, pull and verify evidence frames.",
		Subcommands: []Command{
			{
				Name:    "add",
				Args:    "<file>...",
				Summary: "Hash each screenshot, clip or trace into the content-addressed store and list it in the manifest.",
				Flags: []Flag{
					{Name: "kind", Arg: "K", Summary: "frame (a screenshot, the default), clip (a WebM, MP4 or GIF of a transition) or trace (animation timings, as JSON)"},
					{Name: "platform", Arg: "P", Summary: "the platform it was captured on (required)"},
					{Name: "appearance", Arg: "A", Summary: "the appearance it shows (required)"},
					{Name: "pass", Arg: "ID", Summary: "the design pass it belongs to"},
					{Name: "device", Arg: "D", Summary: "the device it was captured on"},
					{Name: "app", Arg: "APP", Summary: "the app it shows"},
					{Name: "label", Arg: "L", Summary: "the frame's id, for a single file (default: <pass>-<platform>-<appearance>-<file name>)"},
					{Name: "note", Arg: "N", Summary: "a note on the frame"},
				},
			},
			{
				Name:    "add-figma",
				Args:    "<url|@figma:ref>...",
				Summary: "Render pinned Figma nodes and record them as design evidence.",
				Flags: []Flag{
					{Name: "pass", Arg: "ID", Summary: "the design pass (required)"},
					{Name: "label", Arg: "L", Repeat: true, Summary: "one evidence frame ID per selected node (required)"},
					{Name: "appearance", Arg: "A", Summary: "optional design appearance"},
					{Name: "scale", Arg: "N", Summary: "PNG export scale (0.01 to 4, default 2)"},
					{Name: "note", Arg: "N", Summary: "a note on the design frames"},
				},
			},
			{
				Name:    "ls",
				Summary: "List the frames: id, state, platform/appearance, pass and size.",
				Flags: []Flag{
					{Name: "pass", Arg: "ID", Summary: "only the frames of this pass"},
					{Name: "json", Summary: "print an array of frames, with their state"},
				},
			},
			{
				Name:    "pull",
				Summary: "Fetch the blobs of frames that are still Git LFS pointers.",
				Flags:   []Flag{{Name: "pass", Arg: "ID", Summary: "only the frames of this pass"}},
			},
			{
				Name:    "verify",
				Summary: "Re-hash the pulled frames against the manifest and check the pointers; exit 1 on any mismatch.",
				Flags: []Flag{
					{Name: "pass", Arg: "ID", Summary: "only the frames of this pass"},
					{Name: "json", Summary: "print the report as JSON"},
					{Name: "format", Arg: "text|json|github", Summary: "print the report as text (the default), json, or github annotations and a summary table"},
				},
			},
		},
	},
	extendsCommand,
	{
		Name:    "doctor",
		Summary: "Check the environment: git, the work tree, gantry.yaml, .gitattributes and git-lfs.",
	},
	{
		Name:    "mcp",
		Summary: "Serve the project to coding agents over MCP on stdin and stdout.",
		Flags:   []Flag{{Name: "read-only", Summary: "leave out the tools that write files"}},
	},
	{
		Name:    "skills",
		Summary: "Install Gantry's agent skills and print hook and MCP configuration.",
		Subcommands: []Command{
			{
				Name:    "install",
				Summary: "Install the skills for each agent the project uses, or each --agent.",
				Flags: []Flag{
					{
						Name: "agent", Arg: "A", Repeat: true,
						Summary: "install for agent A: claude-code, cursor, copilot, codex, gemini or aider",
					},
					{Name: "dry-run", Summary: "list what install would write or stage, and change nothing"},
				},
			},
			{Name: "list", Summary: "List the skills this release carries."},
			{
				Name:    "hooks",
				Args:    "<agent|pre-commit>",
				Summary: "Print configuration that runs fmt and lint after edits; edits nothing.",
			},
			{
				Name:    "mcp",
				Args:    "<agent>",
				Summary: "Print MCP client configuration that starts gantry mcp; edits nothing.",
				Flags:   []Flag{{Name: "read-only", Summary: "start the server with --read-only"}},
			},
		},
	},
	{
		Name:    "hook",
		Summary: "Run an agent's hook.",
		Hidden:  true,
		Subcommands: []Command{
			{Name: "claude-code", Summary: "Lint the file a Claude Code edit named; read the hook input on stdin, exit 2 on errors."},
		},
	},
	{
		Name:    "schema",
		Args:    "<" + strings.Join(schema.Kinds, "|") + ">",
		Summary: "Print the JSON Schema of a file kind.",
	},
}

// handlers run each command by name.
var handlers = map[string]func(*invocation) int{
	"version":               runVersion,
	"fmt":                   runFmt,
	"lint":                  runLint,
	"sweep":                 runSweep,
	"fidelity":              runFidelity,
	"motion":                runMotion,
	"motion-helper":         runMotionHelper,
	"pr-evidence":           runPREvidence,
	"generate":              runGenerate,
	"rules":                 runRules,
	"init":                  runInit,
	"import":                runImport,
	"import figma-comments": runImportFigmaComments,
	"new ruling":            runNewRuling,
	"new defect":            runNewDefect,
	"new pass":              runNewPass,
	"new primer-line":       runNewPrimerLine,
	"amend":                 runAmend,
	"close":                 runClose,
	"rename-id":             runRenameID,
	"show":                  runShow,
	"query":                 runQuery,
	"explain":               runExplain,
	"schema":                runSchema,
	"doctor":                runDoctor,
	"evidence add":          runEvidenceAdd,
	"evidence add-figma":    runEvidenceAddFigma,
	"evidence ls":           runEvidenceLs,
	"evidence verify":       runEvidenceVerify,
	"evidence pull":         runEvidencePull,
	"extends status":        runExtendsStatus,
	"extends fetch":         runExtendsFetch,
	"extends vendor":        runExtendsVendor,
	"extends update":        runExtendsUpdate,
	"skills install":        runSkillsInstall,
	"skills list":           runSkillsList,
	"skills hooks":          runSkillsHooks,
	"skills mcp":            runSkillsMCP,
	"mcp":                   runMCP,
	"hook claude-code":      runHookClaudeCode,
}

// runMCP serves the project over MCP until stdin ends. The protocol owns
// stdout; stderr gets one line naming the project, then one per tool call.
func runMCP(inv *invocation) int {
	if !inv.noArgs() {
		return ExitUsage
	}
	root, err := osfs.FindRoot(inv.dir)
	if err != nil {
		return inv.fail(err)
	}
	dir, err := osfs.Open(root)
	if err != nil {
		return inv.fail(err)
	}
	defer func() { _ = dir.Close() }()
	readOnly := *inv.bools["read-only"]
	mode := ""
	if readOnly {
		mode = " (read-only)"
	}
	_, _ = fmt.Fprintf(inv.stderr, "gantry mcp: serving %s%s\n", root, mode)
	if err := mcp.Serve(inv.stdin, inv.stdout, inv.stderr, dir, mcp.Options{
		ReadOnly: readOnly, Version: version.String(),
		Head: func() (string, bool, error) { return hostexec.Head(root) }, Now: now,
	}); err != nil {
		return inv.fail(err)
	}
	return ExitOK
}

// runDoctor prints one line per environment check, "ok   <name>  <detail>" or
// "FAIL <name>  <detail>", and exits 1 when any check failed.
func runDoctor(inv *invocation) int {
	if !inv.noArgs() {
		return ExitUsage
	}
	status := ExitOK
	for _, c := range hostexec.Doctor(inv.dir) {
		mark := "ok  "
		if !c.OK {
			mark, status = "FAIL", ExitFindings
		}
		_, _ = fmt.Fprintf(inv.stdout, "%s %s  %s\n", mark, c.Name, c.Detail)
	}
	return status
}

func runVersion(inv *invocation) int {
	if !inv.noArgs() {
		return ExitUsage
	}
	_, _ = fmt.Fprintf(inv.stdout, "gantry %s\n", version.String())
	return ExitOK
}

// runFmt formats the project the command is run in.
func runFmt(inv *invocation) int {
	if !inv.noArgs() {
		return ExitUsage
	}
	root, err := osfs.FindRoot(inv.dir)
	if err != nil {
		return inv.fail(err)
	}
	dir, err := osfs.Open(root)
	if err != nil {
		return inv.fail(err)
	}
	defer func() { _ = dir.Close() }()
	return formatProject(dir, *inv.bools["check"], inv.stdout, inv.stderr)
}

// formatProject formats gantry.yaml and every record file of the project in
// fsys and returns the exit status: 0 when every file is formatted (or has
// been rewritten), 1 when a file is not formatted and check is set or when a
// file cannot be formatted, and 2 when the project cannot be read or written.
// Each file that is, or was, not formatted is listed on stdout. A file that
// cannot be formatted is named on stderr with the reason, and is never
// rewritten. A CRLF-only or BOM-only difference counts as formatted.
func formatProject(fsys project.WriteFS, check bool, stdout, stderr io.Writer) int {
	p, ds, err := project.Load(fsys)
	switch {
	case err != nil:
		_, _ = fmt.Fprintf(stderr, "gantry: %v\n", err)
		return ExitUsage
	case p == nil: // gantry.yaml does not parse, so the records cannot be located
		diag.WriteText(stderr, ds, nil)
		return ExitFindings
	}
	status := ExitOK
	for _, name := range append([]string{"gantry.yaml"}, p.RecordFiles()...) {
		src := p.Sources[name]
		got, err := format.File(name, src, p.Config)
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "%s: %v\n", name, err)
			status = ExitFindings
			continue
		}
		if format.Equal(got, src) {
			continue
		}
		_, _ = fmt.Fprintln(stdout, name)
		switch {
		case check:
			status = ExitFindings
		default:
			if err := fsys.WriteFile(name, got); err != nil {
				_, _ = fmt.Fprintf(stderr, "gantry: %v\n", err)
				return ExitUsage
			}
		}
	}
	return status
}

// runGenerate generates the pages of the project the command is run in.
func runGenerate(inv *invocation) int {
	if !inv.noArgs() {
		return ExitUsage
	}
	root, err := osfs.FindRoot(inv.dir)
	if err != nil {
		return inv.fail(err)
	}
	dir, err := osfs.Open(root)
	if err != nil {
		return inv.fail(err)
	}
	defer func() { _ = dir.Close() }()
	return generateProject(dir, *inv.bools["check"], inv.stdout, inv.stderr)
}

// errLoadErrors is why generate refuses a project with load errors.
const errLoadErrors = "the project has load errors; run gantry lint, fix them, then generate"

// loadErrors is the error-severity findings of ds, the ones that make
// generate refuse.
func loadErrors(ds []diag.Diagnostic) []diag.Diagnostic {
	var out []diag.Diagnostic
	for _, d := range ds {
		if d.Severity == diag.Error {
			out = append(out, d)
		}
	}
	return out
}

// generateProject writes the generated pages of the project in fsys, and
// removes the files under generated/ that generate would not write. Each
// file written (or, with check, found stale: missing, different or orphaned)
// is listed on stdout, and a removed file as "removed <path>". A project with
// a load error is refused, writing and removing nothing: its error findings
// go to stderr, then the refusal. It returns 0 when
// nothing is stale or everything has been written, 1 when check finds a
// stale file or the project does not load cleanly, and 2 when the project cannot be
// read or written. A CRLF-only difference is current.
func generateProject(fsys project.WriteFS, check bool, stdout, stderr io.Writer) int {
	p, ds, err := project.Load(fsys)
	switch {
	case err != nil:
		_, _ = fmt.Fprintf(stderr, "gantry: %v\n", err)
		return ExitUsage
	case p == nil: // gantry.yaml does not parse
		diag.WriteText(stderr, ds, nil)
		return ExitFindings
	case lintrun.HasErrors(ds): // generating from a partly read project would drop its pages
		diag.WriteText(stderr, loadErrors(ds), nil)
		_, _ = fmt.Fprintln(stderr, "gantry: "+errLoadErrors)
		return ExitFindings
	}
	files := generate.All(p) // never nil: an invalid content root is a load error
	status := ExitOK
	for _, name := range slices.Sorted(maps.Keys(files)) {
		if have, err := fs.ReadFile(fsys, name); err == nil && format.Equal(have, files[name]) {
			continue
		}
		_, _ = fmt.Fprintln(stdout, name)
		if check {
			status = ExitFindings
		} else if err := fsys.WriteFile(name, files[name]); err != nil {
			_, _ = fmt.Fprintf(stderr, "gantry: %v\n", err)
			return ExitUsage
		}
	}
	for _, name := range generate.Orphans(p, files) {
		switch {
		case check:
			_, _ = fmt.Fprintln(stdout, name)
			status = ExitFindings
		default:
			if err := fsys.Remove(name); err != nil {
				_, _ = fmt.Fprintf(stderr, "gantry: %v\n", err)
				return ExitUsage
			}
			_, _ = fmt.Fprintf(stdout, "removed %s\n", name)
		}
	}
	return status
}

// runLint lints the project the command is run in.
func runLint(inv *invocation) int {
	if !inv.noArgs() {
		return ExitUsage
	}
	form, status := inv.reportForm()
	if status != ExitOK {
		return status
	}
	update := *inv.bools["update-baseline"]
	if update && inv.value("base") != "" {
		return inv.usageError("--update-baseline cannot be combined with --base: the baseline records the findings of the working tree")
	}
	root, err := osfs.FindRoot(inv.dir)
	if err != nil {
		return inv.fail(err)
	}
	dir, err := osfs.Open(root)
	if err != nil {
		return inv.fail(err)
	}
	defer func() { _ = dir.Close() }()
	if update {
		return updateBaseline(dir, inv.stdout, inv.stderr)
	}
	var base baseLoader
	if ref := inv.value("base"); ref != "" {
		base = gitBase(root, ref)
	}
	return lintProject(dir, form, *inv.bools["strict"], base, inv.stdout, inv.stderr)
}

// reportForm is the report format the --json and --format flags ask for:
// text, json or github. A usage error is reported, and its status returned.
func (inv *invocation) reportForm() (string, int) {
	form := inv.value("format")
	switch {
	case *inv.bools["json"] && form != "" && form != "json":
		return "", inv.usageError("--json and --format %s disagree", form)
	case *inv.bools["json"]:
		form = "json"
	case form == "":
		form = "text"
	case form != "text" && form != "json" && form != "github":
		return "", inv.usageError("--format must be text, json or github, not %s", form)
	}
	return form, ExitOK
}

// writeReport writes ds and the tally in form, as lint and sweep both do.
func writeReport(stdout io.Writer, form string, ds []diag.Diagnostic, tally []diag.TallyRow, errs, warns, infos int) {
	switch form {
	case "json":
		_ = diag.WriteJSON(stdout, ds, tally) // a write error is Run's to report
	case "github":
		diag.WriteGitHub(stdout, ds, tally)
	default:
		diag.WriteText(stdout, ds, tally)
		_, _ = fmt.Fprintf(stdout, "%s, %s, %s\n", plural(errs, "error"), plural(warns, "warning"), plural(infos, "info"))
	}
}

// lintProject lints the project in fsys and writes the report to stdout in
// form (text, json or github). A non-nil base loads the --base project for
// the history rules. It returns 1 when there is an error, or a warning and
// strict is set; 2 when the project cannot be read; else 0.
func lintProject(fsys fs.FS, form string, strict bool, base baseLoader, stdout, stderr io.Writer) int {
	p, ds, err := project.Load(fsys)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "gantry: %v\n", err)
		return ExitUsage
	}
	opts, err := lintrun.Options(p, ds, fsys, strict)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "gantry: %v\n", err)
		return ExitUsage
	}
	opts.BaseRequested = base != nil
	if p != nil && base != nil {
		info := base(p)
		opts.Base, opts.Ancestor, opts.BaseEmpty = info.Base, info.Ancestor, info.Empty
		ds = append(ds, info.Diags...)
		if msg, failed := baseFailed(info.Diags); failed {
			_, _ = fmt.Fprintf(stderr, "gantry: %s\n", msg)
		}
	}
	res := lint.Run(p, ds, opts)
	writeReport(stdout, form, res.Diagnostics, res.Tally, res.Errors, res.Warnings, res.Infos)
	if res.Errors > 0 || (strict && res.Warnings > 0) {
		return ExitFindings
	}
	return ExitOK
}

// updateBaseline lints the project in fsys, without --base and without the
// current baseline, and writes every finding to the baseline file but those
// of a lint.NeverBaselined rule, which it lists on stderr: lint still fails
// on them. It returns 0 once written, 1
// when gantry.yaml does not load (there is nothing to baseline), and 2 when
// the project cannot be read or the file cannot be written.
func updateBaseline(fsys project.WriteFS, stdout, stderr io.Writer) int {
	p, ds, err := project.Load(fsys)
	switch {
	case err != nil:
		_, _ = fmt.Fprintf(stderr, "gantry: %v\n", err)
		return ExitUsage
	case p == nil:
		diag.WriteText(stderr, ds, nil)
		return ExitFindings
	}
	opts := lint.Options{}
	if opts.Symbols, err = symbols.Build(fsys, lintrun.TestGlobs(p.Config)); err != nil {
		_, _ = fmt.Fprintf(stderr, "gantry: %v\n", err)
		return ExitUsage
	}
	res := lint.Run(p, ds, opts)
	var kept, live []diag.Diagnostic
	for _, d := range res.Diagnostics {
		if lint.NeverBaselined(d.Rule) {
			live = append(live, d)
		} else {
			kept = append(kept, d)
		}
	}
	if err := fsys.WriteFile(baseline.File, baseline.Encode(kept)); err != nil {
		_, _ = fmt.Fprintf(stderr, "gantry: %v\n", err)
		return ExitUsage
	}
	_, _ = fmt.Fprintf(stdout, "wrote %s\n", baseline.File)
	if len(live) > 0 {
		_, _ = fmt.Fprintf(stderr, "gantry: %s never baselined; lint still reports:\n", plural(len(live), "finding"))
		diag.WriteText(stderr, live, nil)
	}
	return ExitOK
}

// plural is "1 error" or "n errors".
func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

// runRules lists every lint rule and CLI finding (lint.Listed), by rung then ID, as a table or, with
// --json, as {"version":1,"rules":[…]}. It needs no project.
func runRules(inv *invocation) int {
	if !inv.noArgs() {
		return ExitUsage
	}
	if *inv.bools["json"] {
		_ = lint.WriteRulesJSON(inv.stdout) // a write error is Run's to report
		return ExitOK
	}
	rules := lint.Listed()
	tw := tabwriter.NewWriter(inv.stdout, 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "RULE\tRUNG\tKIND\tDEFAULT\tSUMMARY")
	for _, r := range rules {
		_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n", r.ID, r.Rung, r.Kind(), r.Default, r.Summary)
	}
	_ = tw.Flush()
	return ExitOK
}
