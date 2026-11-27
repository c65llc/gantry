// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package cli

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/c65llc/gantry/internal/config"
	"github.com/c65llc/gantry/internal/project"
)

const sweepConfig = "version: 1\nplatforms:\n  web: {}\ngates:\n  b: { run: \"b\", checks: [x] }\n  a: { run: \"a\", checks: [x] }\n"

func report(id string) []byte {
	return []byte(`{"gate":"` + id + `","checks":[{"id":"x","scanned":1}],"selftest":{"flagged":1,"ok":true},"scanned":{"items":1}}`)
}

func sweepRun(cfg string, ids []string, run gateRunner) (int, string, string) {
	var out, errb bytes.Buffer
	fs := project.MemFS{"gantry.yaml": []byte(cfg)}
	code := sweepProject(fs, "/root", ids, "text", run, &out, &errb)
	return code, out.String(), errb.String()
}

func TestSweepRunsGatesInIDOrder(t *testing.T) {
	var ran []string
	code, out, _ := sweepRun(sweepConfig, nil, func(dir string, g config.Gate) ([]byte, int, error) {
		assert.Equal(t, "/root", dir)
		ran = append(ran, g.Run)
		return report(g.Run), 0, nil
	})
	assert.Equal(t, ExitOK, code)
	assert.Equal(t, []string{"a", "b"}, ran)
	assert.Contains(t, out, "gates a: examined 1, findings 0")
}

func TestSweepNamedGatesOnce(t *testing.T) {
	var ran []string
	code, _, _ := sweepRun(sweepConfig, []string{"b", "b"}, func(_ string, g config.Gate) ([]byte, int, error) {
		ran = append(ran, g.Run)
		return report(g.Run), 0, nil
	})
	assert.Equal(t, ExitOK, code)
	assert.Equal(t, []string{"b"}, ran)
}

func TestSweepFailures(t *testing.T) {
	boom := func(string, config.Gate) ([]byte, int, error) { return nil, 0, errors.New("boom") }
	code, out, _ := sweepRun(sweepConfig, nil, boom)
	assert.Equal(t, ExitFindings, code)
	assert.Contains(t, out, "gate-failed")

	code, _, errs := sweepRun(sweepConfig, []string{"zzz"}, boom)
	assert.Equal(t, ExitUsage, code)
	assert.Contains(t, errs, "no gate zzz in gantry.yaml; its gates are a or b")

	code, _, errs = sweepRun("version: [", nil, boom)
	assert.Equal(t, ExitFindings, code)
	assert.Contains(t, errs, "gantry.yaml")

	var sout, serr bytes.Buffer
	code = sweepProject(brokenReads{}, "/root", nil, "text", boom, &sout, &serr)
	assert.Equal(t, ExitUsage, code)
}

func TestSweepCommand(t *testing.T) {
	dir := t.TempDir()
	// The gate's JSON comes from a script, not an inline `echo '…'`: gates run
	// under cmd /C on Windows, which keeps the single quotes.
	cfg := "version: 1\nplatforms:\n  web: {}\ngates:\n  g: { run: \"sh g.sh\", checks: [x] }\n"
	require.NoError(t, os.WriteFile(filepath.Join(dir, "gantry.yaml"), []byte(cfg), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "g.sh"), []byte("echo '{\"gate\":\"g\"}'\n"), 0o600))
	code, out, _ := run("--dir", dir, "sweep", "--json")
	assert.Equal(t, ExitFindings, code)
	assert.Contains(t, out, "gate-empty-scan")

	code, _, _ = run("--dir", dir, "sweep", "--json", "--format", "github")
	assert.Equal(t, ExitUsage, code)
	code, _, _ = run("--dir", dir, "sweep", "extra")
	assert.Equal(t, ExitUsage, code)
	code, _, _ = run("--dir", t.TempDir(), "sweep")
	assert.Equal(t, ExitUsage, code)
}

func TestSweepWithNoGatesConfiguredChecksNothing(t *testing.T) {
	code, out, _ := sweepRun("version: 1\nplatforms:\n  web: {}\n", nil, nil)
	assert.Equal(t, ExitFindings, code)
	assert.Contains(t, out, "gantry.yaml: error gate-empty-scan: no gates configured: sweep checked nothing (gates)\n")
	assert.Contains(t, out, "1 error")
}
