// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package cli

import (
	"encoding/json"
	"fmt"
	"io/fs"

	"github.com/c65llc/gantry/internal/importer"
	"github.com/c65llc/gantry/internal/project"
)

func runImport(inv *invocation) int {
	name, ok := inv.oneArg()
	if !ok {
		return ExitUsage
	}
	return inv.withProject(func(fsys project.WriteFS) int {
		var plan importer.Plan
		if err := readImportFile(fsys, name, &plan); err != nil {
			return inv.fail(err)
		}
		var overrides []importer.Override
		if name := inv.value("overrides"); name != "" {
			if err := readImportFile(fsys, name, &overrides); err != nil {
				return inv.fail(err)
			}
		}
		m, err := importer.Prepare(fsys, plan, overrides)
		if err != nil {
			return inv.fail(err)
		}
		if *inv.bools["apply"] {
			if err := m.Apply(fsys); err != nil {
				return inv.fail(err)
			}
		}
		enc := json.NewEncoder(inv.stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(m.Report()); err != nil {
			return inv.fail(err)
		}
		return ExitOK
	})
}

func readImportFile(fsys fs.FS, name string, value any) error {
	file, err := fsys.Open(name)
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()
	if err := importer.Decode(file, value); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}
