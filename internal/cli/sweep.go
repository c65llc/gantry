// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package cli

import (
	"fmt"
	"io"
	"io/fs"
	"maps"
	"slices"

	"github.com/c65llc/gantry/internal/config"
	"github.com/c65llc/gantry/internal/diag"
	"github.com/c65llc/gantry/internal/gate"
	"github.com/c65llc/gantry/internal/hostexec"
	"github.com/c65llc/gantry/internal/osfs"
	"github.com/c65llc/gantry/internal/project"
)

// gateRunner runs a gate's command in dir; hostexec.RunGate is the real one.
type gateRunner func(dir string, g config.Gate) (stdout []byte, exit int, err error)

// runSweep runs the project's gates, or those named by --gate.
func runSweep(inv *invocation) int {
	if !inv.noArgs() {
		return ExitUsage
	}
	form, status := inv.reportForm()
	if status != ExitOK {
		return status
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
	return sweepProject(dir, root, *inv.lists["gate"], form, hostexec.RunGate, inv.stdout, inv.stderr)
}

// sweepProject runs the gates of the project in fsys, whose root directory is
// root, one after the other in ID order (gantry.yaml's map loses its written
// order), or only those in ids. Each is judged by gate.Judge and reported in
// form. It returns 1 when any gate has a finding or cannot be believed,
// when there are no gates to run, or when gantry.yaml does not load, and 2
// when the project cannot be read or a named gate does not exist.
func sweepProject(fsys fs.FS, root string, ids []string, form string, run gateRunner, stdout, stderr io.Writer) int {
	p, ds, err := project.Load(fsys)
	switch {
	case err != nil:
		_, _ = fmt.Fprintf(stderr, "gantry: %v\n", err)
		return ExitUsage
	case p == nil: // gantry.yaml does not parse
		diag.WriteText(stderr, ds, nil)
		return ExitFindings
	}
	gates := p.Config.Gates
	for _, id := range ids {
		if _, ok := gates[id]; !ok {
			_, _ = fmt.Fprintf(stderr, "gantry: no gate %s in %s; its gates are %s\n", id, config.FileName, orList(slices.Sorted(maps.Keys(gates))))
			return ExitUsage
		}
	}
	if len(ids) == 0 {
		ids = slices.Sorted(maps.Keys(gates))
	}
	if len(ids) == 0 {
		// A sweep with nothing to run checked nothing; that is not clean.
		empty := []diag.Diagnostic{{
			Rule: gate.RuleEmptyScan, Severity: diag.Error, File: config.FileName, Path: "gates",
			Message: "no gates configured: sweep checked nothing", Docs: diag.DocsURL(gate.RuleEmptyScan),
		}}
		writeReport(stdout, form, empty, []diag.TallyRow{}, 1, 0, 0)
		return ExitFindings
	}
	ids = slices.Compact(slices.Sorted(slices.Values(ids)))
	var found []diag.Diagnostic
	tally := []diag.TallyRow{}
	for _, id := range ids {
		g := gates[id]
		out, exit, err := run(root, g)
		gds, row := gate.Judge(id, g, out, exit, err)
		found = append(found, gds...)
		tally = append(tally, row)
	}
	diag.Sort(found)
	writeReport(stdout, form, found, tally, len(found), 0, 0)
	if len(found) > 0 {
		return ExitFindings
	}
	return ExitOK
}
