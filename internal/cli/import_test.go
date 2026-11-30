// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package cli

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/c65llc/gantry/internal/importer"
)

func TestImportCommand(t *testing.T) {
	dir := t.TempDir()
	code, _, errs := run("--dir", dir, "init")
	require.Equal(t, ExitOK, code, errs)

	const oldFile, newFile = "old.md", "docs/design/rulings/tabs.md"
	const old = "The old ledger marks Tabs as a draft.\n"
	put(t, dir, oldFile, old)
	put(t, dir, "plan.json", fmt.Sprintf(`{
		"version":1,
		"sources":[{"file":%q,"sha256":"%x","destination":%q,"coverage":[{"start":0,"end":%d,"reason":"Converted ruling"}]}],
		"records":[{"file":%q,"source":%q,"fields":{"id":"tabs","noun":"Tabs"}}],
		"questions":[{"file":%q,"field":"/status"}]
	}`, oldFile, sha256.Sum256([]byte(old)), newFile, len(old), newFile, oldFile, newFile))
	put(t, dir, "overrides.json", fmt.Sprintf(`[
		{"file":%q,"field":"/status","value":"proposed","quote":"as a draft","reason":"Draft maps to proposed"}
	]`, newFile))
	args := []string{"--dir", dir, "import", "plan.json", "--overrides", "overrides.json"}
	code, out, errs := run(args...)
	require.Equal(t, ExitOK, code, errs)
	var report importer.Report
	require.NoError(t, json.Unmarshal([]byte(out), &report))
	assert.Equal(t, []string{newFile}, report.Records)
	assert.NoFileExists(t, filepath.Join(dir, filepath.FromSlash(newFile)))

	code, _, errs = run(append(args, "--apply")...)
	require.Equal(t, ExitOK, code, errs)
	assert.FileExists(t, filepath.Join(dir, filepath.FromSlash(newFile)))
	code, out, errs = run("--dir", dir, "lint", "--strict")
	assert.Equal(t, ExitOK, code, "%s%s", out, errs)

	code, _, errs = run(args...)
	assert.Equal(t, ExitUsage, code)
	assert.Contains(t, errs, "already a Gantry migration stub")
	code, _, _ = run("--dir", dir, "import")
	assert.Equal(t, ExitUsage, code)
	code, _, errs = run("--dir", dir, "import", "absent.json")
	assert.Equal(t, ExitUsage, code)
	assert.Contains(t, errs, "absent.json")
	put(t, dir, "bad.json", "bad")
	code, _, errs = run("--dir", dir, "import", "plan.json", "--overrides", "bad.json")
	assert.Equal(t, ExitUsage, code)
	assert.Contains(t, errs, "bad.json")
}
