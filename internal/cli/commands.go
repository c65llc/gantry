// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package cli

import (
	"fmt"
	"io"

	"github.com/c65llc/gantry/internal/diag"
	"github.com/c65llc/gantry/internal/format"
	"github.com/c65llc/gantry/internal/osfs"
	"github.com/c65llc/gantry/internal/project"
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
}

// handlers run each command by name.
var handlers = map[string]func(*invocation) int{
	"version": runVersion,
	"fmt":     runFmt,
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
