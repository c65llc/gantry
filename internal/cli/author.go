// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	rulepages "github.com/c65llc/gantry/docs/rules"
	"github.com/c65llc/gantry/internal/diag"
	"github.com/c65llc/gantry/internal/lint"
	"github.com/c65llc/gantry/internal/lintrun"
	"github.com/c65llc/gantry/internal/osfs"
	"github.com/c65llc/gantry/internal/profile"
	"github.com/c65llc/gantry/internal/project"
	"github.com/c65llc/gantry/internal/query"
	"github.com/c65llc/gantry/internal/records"
	"github.com/c65llc/gantry/internal/scaffold"
	"github.com/c65llc/gantry/internal/schema"
)

// now is the host clock, which only the authoring commands read; a test
// replaces it.
var now = time.Now

// today is the date amendments and passes carry.
func today() string { return now().Format(time.DateOnly) }

// staleNote is printed after every write that can make the generated pages
// out of date.
const staleNote = "generated pages may be stale; run gantry generate\n"

// The flags the authoring commands share or repeat.
var (
	newDefectFlags = []Flag{
		{Name: "title", Arg: "T", Summary: "the defect's title (required)"},
		{Name: "body", Arg: "TEXT", Summary: "what is wrong, as Markdown; - reads it from standard input"},
		{Name: "class", Arg: "C", Summary: "the root-cause class"},
		{Name: "severity", Arg: "S", Summary: "the severity"},
		{Name: "ruling", Arg: "R", Repeat: true, Summary: "a ruling the defect breaks"},
		{Name: "platform", Arg: "P", Repeat: true, Summary: "a platform it affects"},
		{Name: "app", Arg: "A", Repeat: true, Summary: "an app it affects"},
		{Name: "frame", Arg: "F", Repeat: true, Summary: "an evidence frame that shows it"},
	}
	amendFlags = []Flag{
		{Name: "summary", Arg: "S", Summary: "what the amendment changes (required)"},
		{Name: "replaces", Arg: "R", Summary: "<ruling:pass:section> it replaces, or none (required)"},
		{Name: "change", Arg: "C", Summary: "answer, none or scope"},
		{Name: "by", Arg: "B", Summary: "who ruled"},
		{Name: "pass", Arg: "P", Summary: "the design pass it came from"},
		{Name: "assertion", Arg: "kind:platform:symbol", Repeat: true, Summary: "an assertion that holds the new answer"},
		{Name: "evidence", Arg: "frame", Repeat: true, Summary: "an evidence frame that shows the new answer"},
		{Name: "accepts", Arg: "SCREEN", Summary: "a Starboard screen whose drift from its comp this amendment accepts (with --score)"},
		{Name: "score", Arg: "SCORE", Summary: "the largest fidelity score accepted for --accepts, from 0 to 1"},
		{Name: "accepts-token", Arg: "TOKEN", Summary: "an Airframe transition token whose drift in motion traces this amendment accepts (with --duration, --delay, --curve)"},
		{Name: "duration", Arg: "MS", Summary: "the largest duration drift accepted for --accepts-token, in milliseconds"},
		{Name: "delay", Arg: "MS", Summary: "the largest delay drift accepted for --accepts-token, in milliseconds"},
		{Name: "curve", Arg: "D", Summary: "the largest control-point drift accepted for --accepts-token"},
	}
)

// oneArg is the command's one argument, or a usage error.
func (inv *invocation) oneArg() (string, bool) {
	if len(inv.args) != 1 {
		inv.usageError("%s takes one argument", inv.cmd.Name)
		return "", false
	}
	return inv.args[0], true
}

// project opens the project the command is run in. The caller closes the
// returned directory.
func (inv *invocation) project() (*osfs.Dir, error) {
	root, err := osfs.FindRoot(inv.dir)
	if err != nil {
		return nil, err
	}
	return osfs.Open(root)
}

// withProject runs fn over the project's directory, closing it after.
func (inv *invocation) withProject(fn func(project.WriteFS) int) int {
	dir, err := inv.project()
	if err != nil {
		return inv.fail(err)
	}
	defer func() { _ = dir.Close() }()
	return fn(dir)
}

// ---- init ----

func runInit(inv *invocation) int {
	if !inv.noArgs() {
		return ExitUsage
	}
	name := inv.value("profile")
	if name == "" {
		name = "minimal"
	}
	src, err := profile.Get(name)
	if err != nil {
		return inv.usageError("%v", err)
	}
	dir, err := osfs.Open(inv.dir)
	if err != nil {
		return inv.fail(err)
	}
	defer func() { _ = dir.Close() }()
	return initProject(dir, src, inv.stdout, inv.stderr)
}

// initProject writes a new project into fsys: gantry.yaml from the profile
// src, an empty directory for each kind of record (kept by a .gitkeep),
// the .gitattributes lines, and the generated pages (scaffold.Init and
// scaffold.InitPages plan them). It lists every file it writes, and returns
// 1 without writing anything when gantry.yaml exists, 2 when it cannot write.
func initProject(fsys project.WriteFS, src []byte, stdout, stderr io.Writer) int {
	write := func(files []scaffold.InitFile) bool {
		for _, f := range files {
			if err := fsys.WriteFile(f.Name, f.Data); err != nil {
				_, _ = fmt.Fprintf(stderr, "gantry: %v\n", err)
				return false
			}
			_, _ = fmt.Fprintln(stdout, f.Name)
		}
		return true
	}
	files, err := scaffold.Init(fsys, src)
	if errors.Is(err, scaffold.ErrProjectExists) {
		_, _ = fmt.Fprintf(stderr, "gantry: %v\n", err)
		return ExitFindings
	}
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "gantry: %v\n", err)
		return ExitUsage
	}
	if !write(files) {
		return ExitUsage
	}
	pages, err := scaffold.InitPages(fsys)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "gantry: %v\n", err)
		return ExitUsage
	}
	if !write(pages) {
		return ExitUsage
	}
	return ExitOK
}

// ---- writing and re-linting ----

// loadForWrite loads the project in fsys for a command that changes it. A
// nil project comes with the exit status to return: 1 when gantry.yaml does
// not load, 2 when the project cannot be read.
func loadForWrite(fsys fs.FS, stderr io.Writer) (*project.Project, int) {
	p, ds, err := project.Load(fsys)
	switch {
	case err != nil:
		_, _ = fmt.Fprintf(stderr, "gantry: %v\n", err)
		return nil, ExitUsage
	case p == nil:
		diag.WriteText(stderr, ds, nil)
		return nil, ExitFindings
	}
	return p, ExitOK
}

// writeAndReport writes file, lints the project as it now is, and prints the
// findings that are in file. It returns them, and the exit status 2 when the
// write or the lint could not run.
func writeAndReport(fsys project.WriteFS, file string, data []byte, stdout, stderr io.Writer) ([]diag.Diagnostic, int) {
	if err := fsys.WriteFile(file, data); err != nil {
		_, _ = fmt.Fprintf(stderr, "gantry: %v\n", err)
		return nil, ExitUsage
	}
	_, _ = fmt.Fprintf(stdout, "wrote %s\n", file)
	p, ds, err := project.Load(fsys)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "gantry: %v\n", err)
		return nil, ExitUsage
	}
	opts, err := lintrun.Options(p, ds, fsys, false)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "gantry: %v\n", err)
		return nil, ExitUsage
	}
	var found []diag.Diagnostic
	for _, d := range lint.Run(p, ds, opts).Diagnostics {
		if d.File == file {
			found = append(found, d)
		}
	}
	diag.WriteText(stdout, found, nil)
	_, _ = io.WriteString(stdout, staleNote)
	return found, ExitOK
}

// ---- new ----

func runNewRuling(inv *invocation) int {
	id, ok := inv.oneArg()
	if !ok {
		return ExitUsage
	}
	return inv.withProject(func(fsys project.WriteFS) int {
		return newRuling(fsys, id, inv.value("noun"), inv.stdout, inv.stderr)
	})
}

// newRuling writes the proposed stub of ruling id.
func newRuling(fsys project.WriteFS, id, noun string, stdout, stderr io.Writer) int {
	p, code := loadForWrite(fsys, stderr)
	if p == nil {
		return code
	}
	file, data, err := scaffold.NewRuling(p, id, noun)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "gantry: %v\n", err)
		return ExitUsage
	}
	_, code = writeAndReport(fsys, file, data, stdout, stderr)
	return code
}

func runNewDefect(inv *invocation) int {
	if !inv.noArgs() {
		return ExitUsage
	}
	opts := scaffold.DefectOpts{
		Title: inv.value("title"), Class: inv.value("class"), Severity: inv.value("severity"),
		Rulings: *inv.lists["ruling"], Platforms: *inv.lists["platform"],
		Apps: *inv.lists["app"], Frames: *inv.lists["frame"],
	}
	if body := inv.value("body"); body == "-" {
		read, err := io.ReadAll(inv.stdin)
		if err != nil {
			return inv.fail(fmt.Errorf("reading --body from standard input: %w", err))
		}
		body = string(read)
		opts.Body = &body
	} else if body != "" {
		opts.Body = &body
	}
	return inv.withProject(func(fsys project.WriteFS) int {
		return newDefect(fsys, opts, inv.stdout, inv.stderr)
	})
}

// newDefect writes an open defect under the next ID.
func newDefect(fsys project.WriteFS, opts scaffold.DefectOpts, stdout, stderr io.Writer) int {
	p, code := loadForWrite(fsys, stderr)
	if p == nil {
		return code
	}
	_, file, data, err := scaffold.NewDefect(p, opts)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "gantry: %v\n", err)
		return ExitUsage
	}
	_, code = writeAndReport(fsys, file, data, stdout, stderr)
	return code
}

func runNewPass(inv *invocation) int {
	slug, ok := inv.oneArg()
	if !ok {
		return ExitUsage
	}
	return inv.withProject(func(fsys project.WriteFS) int {
		return newPass(fsys, slug, inv.value("title"), today(), inv.stdout, inv.stderr)
	})
}

// newPass writes an open pass dated date under the next number.
func newPass(fsys project.WriteFS, slug, title, date string, stdout, stderr io.Writer) int {
	p, code := loadForWrite(fsys, stderr)
	if p == nil {
		return code
	}
	_, file, data, err := scaffold.NewPass(p, slug, title, date)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "gantry: %v\n", err)
		return ExitUsage
	}
	_, code = writeAndReport(fsys, file, data, stdout, stderr)
	return code
}

func runNewPrimerLine(inv *invocation) int {
	platform, ok := inv.oneArg()
	if !ok {
		return ExitUsage
	}
	line := records.PrimerLine{
		ID: inv.value("id"), Wrong: inv.value("wrong"), Right: inv.value("right"),
		Defect: inv.value("defect"), Reference: inv.value("reference"), Why: inv.value("why"),
	}
	return inv.withProject(func(fsys project.WriteFS) int {
		p, code := loadForWrite(fsys, inv.stderr)
		if p == nil {
			return code
		}
		file, data, err := scaffold.NewPrimerLine(p, platform, line)
		if err != nil {
			return inv.usageError("%v", err)
		}
		_, code = writeAndReport(fsys, file, data, inv.stdout, inv.stderr)
		return code
	})
}

// ---- amend and close ----

func runAmend(inv *invocation) int {
	ruling, ok := inv.oneArg()
	if !ok {
		return ExitUsage
	}
	if inv.value("summary") == "" || inv.value("replaces") == "" {
		return inv.usageError("--summary and --replaces are required")
	}
	if c := inv.value("change"); c != "" && !slices.Contains([]string{"answer", "none", "scope"}, c) {
		return inv.usageError("--change must be answer, none or scope, not %s", c)
	}
	replaces, err := scaffold.ParseReplaces(inv.value("replaces"))
	if err != nil {
		return inv.usageError("%v", err)
	}
	a := records.Amendment{
		Date: today(), Pass: inv.value("pass"), By: inv.value("by"), Summary: inv.value("summary"),
		Change: inv.value("change"), Replaces: replaces, Evidence: *inv.lists["evidence"],
	}
	switch screen, sc := inv.value("accepts"), inv.value("score"); {
	case screen == "" && sc == "":
	case screen == "" || sc == "":
		return inv.usageError("--accepts and --score go together")
	default:
		v, ok := score(sc)
		if !ok {
			return inv.usageError("--score must be a number from 0 to 1, not %s", sc)
		}
		a.Accepts = &records.Accepts{Screen: screen, Score: v}
	}
	if token := strings.TrimPrefix(inv.value("accepts-token"), "@token:"); token != "" || inv.value("duration")+inv.value("delay")+inv.value("curve") != "" {
		acc, why := acceptsToken(token, inv.value("duration"), inv.value("delay"), inv.value("curve"))
		switch {
		case why != "":
			return inv.usageError("%s", why)
		case a.Accepts != nil:
			return inv.usageError("an amendment accepts drift on a screen (--accepts) or a token (--accepts-token), not both")
		}
		a.Accepts = acc
	}
	for _, s := range *inv.lists["assertion"] {
		as, err := scaffold.ParseAssertion(s)
		if err != nil {
			return inv.usageError("--assertion %q: %v", s, err)
		}
		a.Assertions = append(a.Assertions, as)
	}
	return inv.withProject(func(fsys project.WriteFS) int {
		return amendRuling(fsys, ruling, a, inv.stdout, inv.stderr)
	})
}

// amendRuling appends a to the ruling's amendments.
func amendRuling(fsys project.WriteFS, ruling string, a records.Amendment, stdout, stderr io.Writer) int {
	p, code := loadForWrite(fsys, stderr)
	if p == nil {
		return code
	}
	file, data, err := scaffold.Amend(p, ruling, a)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "gantry: %v\n", err)
		return ExitUsage
	}
	_, code = writeAndReport(fsys, file, data, stdout, stderr)
	return code
}

func runRenameID(inv *invocation) int {
	if len(inv.args) != 2 {
		return inv.usageError("use rename-id primer:<platform>:<old-id> <new-id>")
	}
	platform, old, ok := scaffold.PrimerAddress(inv.args[0])
	if !ok {
		return inv.usageError("expected primer:<platform>:<old-id>, got %q", inv.args[0])
	}
	return inv.withProject(func(fsys project.WriteFS) int {
		p, code := loadForWrite(fsys, inv.stderr)
		if p == nil {
			return code
		}
		rename, err := scaffold.RenamePrimerLine(p, platform, old, inv.args[1])
		if err != nil {
			return inv.fail(err)
		}
		if *inv.bools["apply"] {
			if err := rename.Apply(fsys); err != nil {
				return inv.fail(err)
			}
		}
		for _, file := range rename.Files() {
			_, _ = fmt.Fprintln(inv.stdout, file)
		}
		return ExitOK
	})
}

func runClose(inv *invocation) int {
	defect, ok := inv.oneArg()
	if !ok {
		return ExitUsage
	}
	var owes []records.Owe
	for _, s := range *inv.lists["owes"] {
		o, err := scaffold.ParseOwe(s)
		if err != nil {
			return inv.usageError("--owes: %v", err)
		}
		owes = append(owes, o)
	}
	return inv.withProject(func(fsys project.WriteFS) int {
		code := closeDefect(fsys, defect, owes, inv.stdout, inv.stderr)
		if code == ExitOK {
			cautionGates(owes, inv.stderr)
		}
		return code
	})
}

// cautionGates says of a close that named gate checks that it ran none of
// them: a check that fails holds nothing closed.
func cautionGates(owes []records.Owe, stderr io.Writer) {
	var gates []string
	for _, o := range owes {
		if name, _, ok := strings.Cut(o.Gate, "#"); o.Kind == "gate" && ok && !slices.Contains(gates, name) {
			gates = append(gates, name)
		}
	}
	for _, name := range gates {
		_, _ = fmt.Fprintf(stderr, "note: close does not run checks; run gantry sweep --gate %s to see that this one passes\n", name)
	}
}

// closeDefect closes the defect and writes it even when it does not owe
// enough; it then returns 1, naming what is missing. Without owes it keeps
// the owes the defect has.
func closeDefect(fsys project.WriteFS, defect string, owes []records.Owe, stdout, stderr io.Writer) int {
	p, code := loadForWrite(fsys, stderr)
	if p == nil {
		return code
	}
	file, data, err := scaffold.Close(p, defect, owes)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "gantry: %v\n", err)
		return ExitUsage
	}
	found, code := writeAndReport(fsys, file, data, stdout, stderr)
	for _, d := range found {
		if code == ExitOK && (d.Rule == "defect-closed-owing" || d.Rule == "owes-unresolved") {
			code = ExitFindings
		}
	}
	return code
}

// ---- show, query, explain, schema ----

func runShow(inv *invocation) int {
	ref, ok := inv.oneArg()
	if !ok {
		return ExitUsage
	}
	return inv.withProject(func(fsys project.WriteFS) int {
		return showRecord(fsys, ref, *inv.bools["json"], inv.stdout, inv.stderr)
	})
}

// showRecord prints the record ref names: its file, or with asJSON an object
// of its kind, ID, file, front matter and body.
func showRecord(fsys fs.FS, ref string, asJSON bool, stdout, stderr io.Writer) int {
	p, code := loadForWrite(fsys, stderr)
	if p == nil {
		return code
	}
	r, ok := query.Find(p, ref)
	if !ok {
		_, _ = fmt.Fprintf(stderr, "gantry: no record %s\n", ref)
		return ExitUsage
	}
	if !asJSON {
		_, _ = stdout.Write(r.Source)
		return ExitOK
	}
	writeJSON(stdout, r.Shown())
	return ExitOK
}

// writeJSON writes v as indented JSON.
func writeJSON(w io.Writer, v any) {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v) // a write error is Run's to report
}

func runQuery(inv *invocation) int {
	if len(inv.args) == 0 {
		return inv.usageError("query takes an expression")
	}
	expr := strings.Join(inv.args, " ")
	return inv.withProject(func(fsys project.WriteFS) int {
		return queryProject(fsys, expr, *inv.bools["json"], inv.stdout, inv.stderr)
	})
}

// queryProject prints the records expr selects: one ID per line, or with
// asJSON their front matter as an array.
func queryProject(fsys fs.FS, expr string, asJSON bool, stdout, stderr io.Writer) int {
	p, code := loadForWrite(fsys, stderr)
	if p == nil {
		return code
	}
	got, err := query.Run(p, expr)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "gantry: %v\n", err)
		return ExitUsage
	}
	if asJSON {
		writeJSON(stdout, got)
		return ExitOK
	}
	for _, r := range got {
		_, _ = fmt.Fprintln(stdout, r.(map[string]any)["id"])
	}
	return ExitOK
}

func runExplain(inv *invocation) int {
	arg, ok := inv.oneArg()
	if !ok {
		return ExitUsage
	}
	all := lint.Listed()
	if i := slices.IndexFunc(all, func(r lint.Rule) bool { return r.ID == arg }); i >= 0 {
		r := all[i]
		_, _ = fmt.Fprintf(inv.stdout, "%s (%s, %s, default %s)\n\n", r.ID, r.Rung, r.Kind(), r.Default)
		if page, ok := rulepages.Page(r.ID); ok {
			_, _ = fmt.Fprintf(inv.stdout, "%s\n\n", strings.TrimRight(string(pageBody(page)), "\n"))
		} else {
			_, _ = fmt.Fprintf(inv.stdout, "%s\n\n", r.Summary)
		}
		_, _ = fmt.Fprintf(inv.stdout, "Docs: %s\n", diag.DocsURL(r.ID))
		return ExitOK
	}
	return inv.withProject(func(fsys project.WriteFS) int {
		return explainRecord(fsys, arg, inv.stdout, inv.stderr)
	})
}

// pageBody is a rule page without its front matter and its title line,
// which `explain` replaces with its own heading.
func pageBody(page []byte) []byte {
	if rest, ok := bytes.CutPrefix(page, []byte("---\n")); ok {
		if _, body, ok := bytes.Cut(rest, []byte("\n---\n")); ok {
			page = bytes.TrimLeft(body, "\n")
		}
	}
	if _, body, ok := bytes.Cut(page, []byte("\n")); ok && bytes.HasPrefix(page, []byte("# ")) {
		return bytes.TrimLeft(body, "\n")
	}
	return page
}

// explainRecord prints the record ref names and every record that cites it.
func explainRecord(fsys fs.FS, ref string, stdout, stderr io.Writer) int {
	p, code := loadForWrite(fsys, stderr)
	if p == nil {
		return code
	}
	r, ok := query.Find(p, ref)
	if !ok {
		_, _ = fmt.Fprintf(stderr, "gantry: %s is neither a lint rule nor a record\n", ref)
		return ExitUsage
	}
	_, _ = fmt.Fprintf(stdout, "%s %s (%s)\n\n%s\n", r.Kind, r.ID, r.File, strings.TrimRight(string(r.Source), "\n"))
	cited := query.CitedBy(p, r)
	if len(cited) == 0 {
		_, _ = fmt.Fprintf(stdout, "\nNo record cites %s %s.\n", r.Kind, r.ID)
		return ExitOK
	}
	_, _ = fmt.Fprintf(stdout, "\nCited by:\n")
	for _, c := range cited {
		_, _ = fmt.Fprintf(stdout, "  %s %s (%s)\n", c.Kind, c.ID, c.File)
	}
	return ExitOK
}

func runSchema(inv *invocation) int {
	kind, ok := inv.oneArg()
	if !ok {
		return ExitUsage
	}
	data, err := schema.Print(kind)
	if err != nil {
		return inv.usageError("%v", err)
	}
	_, _ = inv.stdout.Write(data)
	return ExitOK
}

// acceptsToken is the motion drift --accepts-token accepts, or why the
// flags do not make one: a token, and at least one of duration, delay
// (milliseconds) and curve, each a number of at least 0.
func acceptsToken(token, duration, delay, curve string) (*records.Accepts, string) {
	if token == "" {
		return nil, "--duration, --delay and --curve go with --accepts-token"
	}
	if duration+delay+curve == "" {
		return nil, "--accepts-token needs the drift it accepts: --duration, --delay or --curve"
	}
	acc := &records.Accepts{Token: token}
	for _, f := range []struct {
		flag, value string
		into        **float64
	}{{"duration", duration, &acc.Duration}, {"delay", delay, &acc.Delay}, {"curve", curve, &acc.Curve}} {
		if f.value == "" {
			continue
		}
		v, err := strconv.ParseFloat(f.value, 64)
		if err != nil || v < 0 || math.IsNaN(v) || math.IsInf(v, 0) {
			return nil, fmt.Sprintf("--%s must be a number of at least 0, not %s", f.flag, f.value)
		}
		*f.into = &v
	}
	return acc, ""
}
