// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package core

import (
	"encoding/json"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/c65llc/gantry/internal/diag"
)

// readDir reads every file under dir into Files, keyed by slash path.
func readDir(t *testing.T, dir string) Files {
	t.Helper()
	f := Files{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(p) //nolint:gosec // test helper reads fixture dirs
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		f[filepath.ToSlash(rel)] = string(data)
		return nil
	})
	require.NoError(t, err)
	return f
}

func TestFilesRejectsBadPaths(t *testing.T) {
	for _, key := range []string{"/abs", "a/../b", `a\b`, "C:x", "a/b:stream", "a/C:x", "a\x00b", "./a", "a/", ""} {
		t.Run(key, func(t *testing.T) {
			_, _, _, err := load(Files{key: "x"})
			require.ErrorIs(t, err, ErrInvalidPath)
			assert.Contains(t, err.Error(), strconv.Quote(key))
		})
	}
}

func TestNoProject(t *testing.T) {
	_, _, _, err := load(Files{"README.md": "x"})
	require.ErrorIs(t, err, ErrNoProject)
}

func TestLoadMinimal(t *testing.T) {
	f := readDir(t, filepath.Join("..", "examples", "minimal"))
	fsys, p, ds, err := load(f)
	require.NoError(t, err)
	require.NotNil(t, p)
	assert.NotEmpty(t, fsys)
	assert.Empty(t, ds)

	_, p, err = loadClean(f)
	require.NoError(t, err)
	assert.NotNil(t, p)
}

func TestLoadCleanRefusesLoadErrors(t *testing.T) {
	_, _, err := loadClean(Files{"gantry.yaml": ": : not yaml ["})
	require.ErrorIs(t, err, ErrNotLoaded)
	_, _, err = loadClean(Files{"bad\\name": "x"})
	require.ErrorIs(t, err, ErrInvalidPath)
}

// minimal is examples/minimal as Files.
func minimal(t *testing.T) Files {
	t.Helper()
	return readDir(t, filepath.Join("..", "examples", "minimal"))
}

// emptyProject is the smallest project that loads: gantry.yaml and an
// empty content directory.
func emptyProject() Files {
	return Files{"gantry.yaml": "version: 1\nplatforms:\n  web: {label: Web, tests: []}\n", "docs/design/.gitkeep": ""}
}

func TestLoadNamesTheSameBadKeyEveryRun(t *testing.T) {
	f := Files{"gantry.yaml": "version: 1\n"}
	for _, k := range []string{"/z", "/a", "/m", "/b", "/y"} {
		f[k] = ""
	}
	for range 20 {
		_, _, _, err := load(f)
		require.ErrorIs(t, err, ErrInvalidPath)
		assert.Contains(t, err.Error(), `"/a"`)
	}
}

func TestLintUnreadableConfig(t *testing.T) {
	res, err := Lint(Files{"gantry.yaml": "version: ["}, LintOptions{})
	require.NoError(t, err)
	assert.False(t, res.Passed)
	assert.Positive(t, res.Errors)
	assert.True(t, slices.ContainsFunc(res.Diagnostics, func(d diag.Diagnostic) bool {
		return d.Rule == "config-invalid" || d.Rule == "yaml-syntax"
	}), "%v", res.Diagnostics)
}

func TestLintErrors(t *testing.T) {
	_, err := Lint(Files{"README.md": ""}, LintOptions{})
	require.ErrorIs(t, err, ErrNoProject)
	_, err = Lint(Files{"gantry.yaml": "version: 1\n", ".gantry/lint.baseline.json": "{"}, LintOptions{})
	require.Error(t, err, "an unreadable baseline stops lint, as in the CLI")
	_, err = Lint(minimal(t), LintOptions{Base: Files{`a\b`: ""}})
	require.ErrorIs(t, err, ErrInvalidPath)
	_, err = Lint(minimal(t), LintOptions{Base: minimal(t), Ancestor: Files{"/x": ""}})
	require.ErrorIs(t, err, ErrInvalidPath)
}

func TestLintIgnoresUnscopedFiles(t *testing.T) {
	f := minimal(t)
	want, err := Lint(f, LintOptions{})
	require.NoError(t, err)
	f["node_modules/x/a.md"] = "# not a record\n"
	f["docs/design/evidence/blobs/ab/cd.png"] = "\x89PNG\r\n\x1a\n\x00\x00\xff\xfe"
	got, err := Lint(f, LintOptions{})
	require.NoError(t, err)
	assert.Equal(t, want, got)
	assert.True(t, got.Passed)
}

func TestLintStrict(t *testing.T) {
	f := minimal(t)
	// A ruled cell with no assertion is a warning, cell-unasserted, once the
	// generated pages follow the edit.
	f["docs/design/rulings/tabs.md"] = strings.Replace(f["docs/design/rulings/tabs.md"],
		"  - {kind: unit-test, ref: \"tabs › shows the selected tab\", platform: web}\n", "", 1)
	gen, err := Generate(f)
	require.NoError(t, err)
	maps.Copy(f, gen.Write)
	res, err := Lint(f, LintOptions{})
	require.NoError(t, err)
	require.Zero(t, res.Errors, "%v", res.Diagnostics)
	require.Positive(t, res.Warnings, "%v", res.Diagnostics)
	assert.True(t, res.Passed)
	res, err = Lint(f, LintOptions{Strict: true})
	require.NoError(t, err)
	assert.False(t, res.Passed)
}

// historyRows are the tally rows of the history rules.
func historyRows(res LintResult) []diag.TallyRow {
	var out []diag.TallyRow
	for _, r := range res.Tally {
		if r.Rung == diag.RungHistory {
			out = append(out, r)
		}
	}
	return out
}

func TestLintHistoryNeedsBase(t *testing.T) {
	f := minimal(t)
	res, err := Lint(f, LintOptions{})
	require.NoError(t, err)
	rows := historyRows(res)
	require.Len(t, rows, 5)
	for _, r := range rows {
		assert.Equal(t, "no --base", r.Skipped, r.Rule)
	}

	for _, anc := range []Files{nil, f} {
		res, err = Lint(f, LintOptions{Base: f, Ancestor: anc})
		require.NoError(t, err)
		rows = historyRows(res)
		require.Len(t, rows, 5)
		for _, r := range rows {
			assert.Empty(t, r.Skipped, r.Rule)
			assert.Zero(t, r.Findings, r.Rule)
		}
		assert.True(t, res.Passed, "%v", res.Diagnostics)
	}
}

func TestLintEmptyBase(t *testing.T) {
	f := minimal(t)
	for _, base := range []Files{{}, {"gantry.yaml": "version: ["}} {
		res, err := Lint(f, LintOptions{Base: base, Ancestor: Files{}})
		require.NoError(t, err)
		assert.True(t, slices.ContainsFunc(res.Diagnostics, func(d diag.Diagnostic) bool {
			return d.Rule == "base-empty" && d.Severity == diag.Info
		}), "%v", res.Diagnostics)
		for _, r := range historyRows(res) {
			if r.Rule == "defect-id-suffix-new" || r.Rule == "baseline-grew" {
				assert.Equal(t, "base has no gantry project", r.Skipped)
			}
		}
		assert.True(t, res.Passed)
	}
}

func TestLintHistoryFindsRemovedDefect(t *testing.T) {
	base := minimal(t)
	head := maps.Clone(base)
	delete(head, "docs/design/defects/D-0001.md")
	res, err := Lint(head, LintOptions{Base: base})
	require.NoError(t, err)
	assert.True(t, slices.ContainsFunc(res.Diagnostics, func(d diag.Diagnostic) bool {
		return d.Rule == "defect-id-removed"
	}), "%v", res.Diagnostics)
	assert.False(t, res.Passed)
}

func TestFormat(t *testing.T) {
	out, err := Format(minimal(t))
	require.NoError(t, err)
	assert.Empty(t, out)
	assert.NotNil(t, out)

	out, err = Format(Files{"gantry.yaml": "version: ["})
	require.NoError(t, err)
	assert.Equal(t, map[string]string{}, out)

	_, err = Format(Files{"x": ""})
	require.ErrorIs(t, err, ErrNoProject)

	f := minimal(t)
	f["docs/design/rulings/broken.md"] = "---\nid: [\n---\n"
	f["gantry.yaml"] = strings.Replace(f["gantry.yaml"], "version: 1\n", "version:    1\n", 1)
	out, err = Format(f)
	require.NoError(t, err)
	assert.Contains(t, out, "gantry.yaml")
	assert.NotContains(t, out, "docs/design/rulings/broken.md", "a file that does not parse is left alone")
}

func TestGenerateWritesAndRemoves(t *testing.T) {
	f := minimal(t)
	res, err := Generate(f)
	require.NoError(t, err)
	assert.Equal(t, `{"write":{},"remove":[]}`, marshal(t, res))

	f["docs/design/generated/ledger.md"] = "stale\n"
	f["docs/design/generated/x.md"] = "orphan\n"
	delete(f, "docs/design/generated/defects.md")
	res, err = Generate(f)
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"docs/design/generated/ledger.md", "docs/design/generated/defects.md"}, slices.Collect(maps.Keys(res.Write)))
	assert.Equal(t, []string{"docs/design/generated/x.md"}, res.Remove)

	_, err = Generate(Files{"gantry.yaml": "version: ["})
	require.ErrorIs(t, err, ErrNotLoaded)
}

func TestJSONHasNoNulls(t *testing.T) {
	f := emptyProject()
	lr, err := Lint(f, LintOptions{})
	require.NoError(t, err)
	fr, err := Format(f)
	require.NoError(t, err)
	gr, err := Generate(f)
	require.NoError(t, err)
	sr, err := Scope(f)
	require.NoError(t, err)
	for _, v := range []any{lr, fr, gr, sr} {
		assert.NotContains(t, marshal(t, v), "null")
	}
	assert.Contains(t, marshal(t, lr), `"diagnostics":`)
	assert.Contains(t, marshal(t, lr), `"tally":`)
}

func TestLintOptionsJSON(t *testing.T) {
	var o LintOptions
	require.NoError(t, json.Unmarshal([]byte(`{"strict":true,"base":{"gantry.yaml":"x"},"ancestor":{}}`), &o))
	assert.Equal(t, LintOptions{Strict: true, Base: Files{"gantry.yaml": "x"}, Ancestor: Files{}}, o)
}

func marshal(t *testing.T, v any) string {
	t.Helper()
	data, err := json.Marshal(v)
	require.NoError(t, err)
	return string(data)
}

func TestLintBaseWithoutAncestorTreatsBaseAsTheForkPoint(t *testing.T) {
	base := minimal(t)
	head := maps.Clone(base)
	d1 := "docs/design/defects/D-0001.md"
	head[d1] = strings.Replace(head[d1], "title: The tab bar clips under the home indicator", "title: The tab bar is clipped", 1)
	require.NotEqual(t, base[d1], head[d1])
	collides := func(res LintResult) bool {
		return slices.ContainsFunc(res.Diagnostics, func(d diag.Diagnostic) bool { return d.Rule == "defect-id-collision" })
	}

	res, err := Lint(head, LintOptions{Base: base})
	require.NoError(t, err)
	assert.False(t, collides(res), "%v", res.Diagnostics)

	res, err = Lint(head, LintOptions{Base: base, Ancestor: Files{"gantry.yaml": base["gantry.yaml"]}})
	require.NoError(t, err)
	assert.True(t, collides(res), "an empty merge-base makes the retitle a collision: %v", res.Diagnostics)
}

func TestLintInventoryChecksUnreadLinkTargets(t *testing.T) {
	files := Files{
		"gantry.yaml": "version: 1\ncontent: kb\nplatforms: {web: {}}\n",
		"kb/rulings/tabs.md": "---\nid: tabs\nnoun: Tabs\nstatus: proposed\n---\n" +
			"[Guide](../../outside/guide.md), [Folder](../../outside/), " +
			"[Missing](../../outside/missing.md), [Picture](../evidence/blobs/present.png), " +
			"[Missing picture](../evidence/blobs/absent.png).\n",
	}
	got, err := Lint(files, LintOptions{Paths: []string{"outside/guide.md", "kb/evidence/blobs/present.png", "bad:file"}})
	require.NoError(t, err)
	var messages []string
	for _, d := range got.Diagnostics {
		if d.Rule == "link-unresolved" {
			messages = append(messages, d.Message)
		}
	}
	require.Len(t, messages, 2)
	assert.Contains(t, messages[0], "outside/missing.md")
	assert.Contains(t, messages[1], "kb/evidence/blobs/absent.png")

	got, err = Lint(files, LintOptions{Paths: []string{}})
	require.NoError(t, err)
	var count int
	for _, d := range got.Diagnostics {
		if d.Rule == "link-unresolved" {
			count++
		}
	}
	assert.Equal(t, 5, count, "an empty known listing is authoritative")
}
