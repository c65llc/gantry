// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/c65llc/gantry/internal/baseline"
	"github.com/c65llc/gantry/internal/format"
	"github.com/c65llc/gantry/internal/lint"
	"github.com/c65llc/gantry/internal/project"
	"github.com/c65llc/gantry/internal/records"
	"github.com/c65llc/gantry/internal/scaffold"
)

// authorFS is a small project with generated pages that are current, so the
// findings an authoring command prints are its own.
func authorFS() project.MemFS {
	fsys := lintFS()
	cfg, err := format.File("gantry.yaml", []byte(lintConfig+"defects:\n  classes:\n    contested: {owes: {anyOf: [amendment]}}\n    unruled: {owes: {anyOf: [amendment]}}\n    unseen: {owes: {anyOf: [assertion], assertionKinds: [ui-test]}}\n"), nil)
	if err != nil {
		panic(err)
	}
	fsys["gantry.yaml"] = cfg
	fsys["docs/design/defects/D-1.md"] = []byte("---\nid: D-1\ntitle: One\nrulings: [x]\nclass: contested\nstatus: open\n---\n")
	refreshGenerated(fsys)
	return fsys
}

func TestInitWritesAProjectThatLintsClean(t *testing.T) {
	for _, name := range []string{"minimal", "reference"} {
		dir := t.TempDir()
		code, out, errs := run("--dir", dir, "init", "--profile", name)
		require.Equal(t, ExitOK, code, errs)
		assert.Contains(t, out, "gantry.yaml\n")
		assert.Contains(t, out, "docs/design/rulings/.gitkeep\n")
		assert.NoDirExists(t, filepath.Join(dir, "docs", "design", "evidence", "blobs"))
		assert.Contains(t, out, ".gitattributes\n")
		assert.Contains(t, out, "docs/design/generated/ledger.md\n")

		code, out, _ = run("--dir", dir, "lint")
		assert.Equal(t, ExitOK, code, out)
		code, out, _ = run("--dir", dir, "fmt", "--check")
		assert.Equal(t, ExitOK, code, out)
		code, out, _ = run("--dir", dir, "generate", "--check")
		assert.Equal(t, ExitOK, code, out)

		code, _, errs = run("--dir", dir, "init", "--profile", name)
		assert.Equal(t, ExitFindings, code)
		assert.Contains(t, errs, "gantry.yaml already exists")
	}
}

func TestInitGitattributes(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, ".gitattributes"), []byte("*.png binary\n* text=auto eol=lf"), 0o600))
	code, _, errs := run("--dir", dir, "init")
	require.Equal(t, ExitOK, code, errs)
	got, err := os.ReadFile(filepath.Join(dir, ".gitattributes")) //nolint:gosec // G304: a file in the test's own temp dir
	require.NoError(t, err)
	assert.Equal(t, "*.png binary\n* text=auto eol=lf\ndocs/design/generated/** -text\ndocs/design/evidence/blobs/** filter=lfs diff=lfs merge=lfs -text\n", string(got), "existing lines are kept and not repeated")

	// Nothing is missing, so nothing is rewritten.
	fsys := project.MemFS{".gitattributes": got}
	assert.Empty(t, scaffold.MissingAttributes(fsys, "docs/design"))
}

func TestInitErrors(t *testing.T) {
	code, _, errs := run("--dir", t.TempDir(), "init", "--profile", "nope")
	assert.Equal(t, ExitUsage, code)
	assert.Contains(t, errs, `unknown profile "nope"`)
	code, _, _ = run("--dir", filepath.Join(t.TempDir(), "missing"), "init")
	assert.Equal(t, ExitUsage, code)
	code, _, errs = run("init", "extra")
	assert.Equal(t, ExitUsage, code)
	assert.Contains(t, errs, "takes no arguments")

	var out, errb bytes.Buffer
	assert.Equal(t, ExitUsage, initProject(project.MemFS{}, []byte("version: [\n"), &out, &errb))
	assert.Contains(t, errb.String(), "not a valid gantry.yaml")
	errb.Reset()
	assert.Equal(t, ExitUsage, initProject(project.MemFS{}, []byte("version: 2\n"), &out, &errb))
	assert.Contains(t, errb.String(), "not a valid gantry.yaml")
	errb.Reset()
	assert.Equal(t, ExitUsage, initProject(brokenReads{project.MemFS{}}, []byte("version: 1\nplatforms:\n  web: {}\n"), &out, &errb))
	assert.Contains(t, errb.String(), "does not load")
}

// failAfter is a project file system whose nth write, counting from 0, and
// every write after it, fails.
type failAfter struct {
	project.MemFS
	n *int
}

func (f failAfter) WriteFile(name string, data []byte) error {
	if *f.n <= 0 {
		return errors.New("disk full")
	}
	*f.n--
	return f.MemFS.WriteFile(name, data)
}

func TestInitStopsWhenAWriteFails(t *testing.T) {
	ok := 0
	for n := 0; ; n++ {
		left := n
		var out, errb bytes.Buffer
		code := initProject(failAfter{project.MemFS{}, &left}, []byte("version: 1\nplatforms:\n  web: {}\n"), &out, &errb)
		if code == ExitOK {
			ok = n
			break
		}
		assert.Equal(t, ExitUsage, code, "write %d", n)
		assert.Contains(t, errb.String(), "disk full")
	}
	assert.GreaterOrEqual(t, ok, 8, "gantry.yaml, four .gitkeep files, .gitattributes and the pages were written")
}

// brokenReads is a file system that cannot be read.
type brokenReads struct{ project.MemFS }

func (brokenReads) Open(string) (fs.File, error) { return nil, errors.New("unreadable") }

func TestWritersNeedAProject(t *testing.T) {
	var out, errb bytes.Buffer
	assert.Equal(t, ExitUsage, newRuling(project.MemFS{}, "x", "X", &out, &errb), "no gantry.yaml")
	assert.Contains(t, errb.String(), "no gantry.yaml found")
	errb.Reset()
	assert.Equal(t, ExitFindings, newRuling(project.MemFS{"gantry.yaml": []byte("version: [\n")}, "x", "X", &out, &errb), "gantry.yaml does not parse")
	assert.Contains(t, errb.String(), "gantry.yaml")
	assert.Empty(t, out.String())
}

func TestNewRulingThenLintIsClean(t *testing.T) {
	fsys := authorFS()
	var out, errb bytes.Buffer
	code := newRuling(fsys, "tab-bar", "Tab bar", &out, &errb)
	assert.Equal(t, ExitOK, code, errb.String())
	assert.Equal(t, "wrote docs/design/rulings/tab-bar.md\n"+staleNote, out.String(), "a stub has no findings")
	assert.Contains(t, string(fsys["docs/design/rulings/tab-bar.md"]), "status: proposed\n")

	// A proposed stub owes nothing, so the whole project still lints clean
	// once the generated pages are brought up to date.
	code, lintOut, _ := lintRun(fsys, "text", true)
	assert.Equal(t, ExitOK, code, lintOut)
	assert.True(t, strings.HasSuffix(lintOut, "0 errors, 0 warnings, 0 infos\n"), lintOut)

	out.Reset()
	assert.Equal(t, ExitUsage, newRuling(fsys, "tab-bar", "Tab bar", &out, &errb), "it exists now")
	assert.Contains(t, errb.String(), "already exists")
}

func TestWriteFailuresAreReported(t *testing.T) {
	var out, errb bytes.Buffer
	assert.Equal(t, ExitUsage, newRuling(failWrite{authorFS()}, "tab-bar", "Tab bar", &out, &errb))
	assert.Contains(t, errb.String(), "disk full")
	assert.Empty(t, out.String())
}

// readsFailAfterWrite cannot be read once a file has been written.
type readsFailAfterWrite struct {
	project.MemFS
	written *bool
}

func (r readsFailAfterWrite) Open(name string) (fs.File, error) {
	if *r.written {
		return nil, errors.New("unreadable")
	}
	return r.MemFS.Open(name)
}

func (r readsFailAfterWrite) WriteFile(name string, data []byte) error {
	*r.written = true
	return r.MemFS.WriteFile(name, data)
}

func TestWriteThenUnreadableProject(t *testing.T) {
	var out, errb bytes.Buffer
	written := false
	assert.Equal(t, ExitUsage, newRuling(readsFailAfterWrite{authorFS(), &written}, "tab-bar", "Tab bar", &out, &errb))
	assert.Contains(t, errb.String(), "unreadable")
	assert.Contains(t, out.String(), "wrote docs/design/rulings/tab-bar.md")
}

func TestWriteThenBrokenBaseline(t *testing.T) {
	fsys := authorFS()
	fsys[baseline.File] = []byte("{ not json")
	var out, errb bytes.Buffer
	assert.Equal(t, ExitUsage, newRuling(fsys, "tab-bar", "Tab bar", &out, &errb))
	assert.NotEmpty(t, errb.String())
}

func TestNewDefectAndPass(t *testing.T) {
	fsys := authorFS()
	var out, errb bytes.Buffer
	code := newDefect(fsys, scaffold.DefectOpts{Title: "Clips", Class: "nope", Platforms: []string{"ios"}}, &out, &errb)
	assert.Equal(t, ExitOK, code, errb.String())
	assert.Contains(t, out.String(), "wrote docs/design/defects/D-0002.md\n", "next to D-1, at the configured width")
	assert.Contains(t, out.String(), "docs/design/defects/D-0002.md:", "the new record's findings are printed")
	assert.Contains(t, out.String(), "unknown-class", "and do not change the exit status")

	out.Reset()
	assert.Equal(t, ExitUsage, newDefect(fsys, scaffold.DefectOpts{}, &out, &errb))
	assert.Contains(t, errb.String(), "needs a title")

	out.Reset()
	assert.Equal(t, ExitOK, newPass(fsys, "first", "First", "2026-11-27", &out, &errb))
	assert.Contains(t, out.String(), "wrote docs/design/passes/001-first/pass.md\n")
	assert.Equal(t, ExitUsage, newPass(fsys, "Bad Slug", "T", "2026-11-27", &out, &errb))
}

func TestAmendAndClose(t *testing.T) {
	fsys := authorFS()
	var out, errb bytes.Buffer
	a := records.Amendment{Date: "2026-11-27", Summary: "ios is 49pt", Replaces: records.Replaces{None: true}}
	require.Equal(t, ExitOK, amendRuling(fsys, "x", a, &out, &errb), errb.String())
	assert.Contains(t, string(fsys["docs/design/rulings/x.md"]), "summary: ios is 49pt")
	assert.Equal(t, ExitUsage, amendRuling(fsys, "missing", a, &out, &errb))
	assert.Contains(t, errb.String(), "no ruling missing")
	a.Evidence = []string{"nope"}
	assert.Equal(t, ExitUsage, amendRuling(fsys, "x", a, &out, &errb))
	assert.Contains(t, errb.String(), `unknown evidence frame "nope"`)
	a.Evidence = nil

	// Closing with an owe that discharges the class passes...
	out.Reset()
	owe := records.Owe{Kind: "amendment", Amendment: "x@2026-11-27"}
	fsys["docs/design/defects/D-1.md"] = []byte("---\nid: D-1\ntitle: One\nclass: unruled\nstatus: open\n---\n")
	assert.Equal(t, ExitOK, closeDefect(fsys, "D-1", []records.Owe{owe}, &out, &errb), out.String())
	assert.Contains(t, string(fsys["docs/design/defects/D-1.md"]), "status: closed\n")

	// ...and one that does not still writes the file, then exits 1.
	out.Reset()
	fsys["docs/design/defects/D-1.md"] = []byte("---\nid: D-1\ntitle: One\nclass: unseen\nstatus: open\n---\n")
	code := closeDefect(fsys, "D-1", []records.Owe{owe}, &out, &errb)
	assert.Equal(t, ExitFindings, code)
	assert.Contains(t, out.String(), "error defect-closed-owing")
	assert.Contains(t, string(fsys["docs/design/defects/D-1.md"]), "status: closed\n", "written all the same")

	// An owe that names nothing is owes-unresolved.
	out.Reset()
	fsys["docs/design/defects/D-1.md"] = []byte("---\nid: D-1\ntitle: One\nclass: unruled\nstatus: open\n---\n")
	bad := records.Owe{Kind: "amendment", Amendment: "x@1999-01-01"}
	assert.Equal(t, ExitFindings, closeDefect(fsys, "D-1", []records.Owe{bad}, &out, &errb))
	assert.Contains(t, out.String(), "error owes-unresolved")

	assert.Equal(t, ExitUsage, closeDefect(fsys, "D-99", nil, &out, &errb))
	assert.Equal(t, ExitUsage, closeDefect(failWrite{fsys}, "D-1", nil, &out, &errb))
}

func TestCloseUnseenWithPrimerExits1(t *testing.T) {
	fsys := authorFS()
	fsys["docs/design/defects/D-1.md"] = []byte("---\nid: D-1\ntitle: One\nrulings: [x]\nclass: unseen\nstatus: open\n---\n")
	fsys["docs/design/primers/ios.md"] = []byte("---\nplatform: ios\nlines:\n  - {id: l1, wrong: a, right: b}\n---\n")
	var out, errb bytes.Buffer
	owe, err := scaffold.ParseOwe("primer:ios:l1")
	require.NoError(t, err)
	assert.Equal(t, ExitFindings, closeDefect(fsys, "D-1", []records.Owe{owe}, &out, &errb))
	assert.Contains(t, out.String(), "error defect-closed-owing")
	assert.Contains(t, string(fsys["docs/design/defects/D-1.md"]), "status: closed\n", "the file is written")
}

func TestShowQueryExplain(t *testing.T) {
	fsys := authorFS()
	fsys["docs/design/defects/D-2.md"] = []byte("---\nid: D-2\ntitle: Two\nstatus: closed\nplatforms: [ios]\nrulings: [x]\n---\nSee @ruling:x.\n")
	var out, errb bytes.Buffer

	require.Equal(t, ExitOK, showRecord(fsys, "D-2", false, &out, &errb))
	assert.Equal(t, string(fsys["docs/design/defects/D-2.md"]), out.String())

	out.Reset()
	require.Equal(t, ExitOK, showRecord(fsys, "@defect:D-2", true, &out, &errb))
	var shown struct {
		Kind, ID, File, Body string
		Front                map[string]any
	}
	require.NoError(t, json.Unmarshal(out.Bytes(), &shown))
	assert.Equal(t, "defect", shown.Kind)
	assert.Equal(t, "D-2", shown.ID)
	assert.Equal(t, "docs/design/defects/D-2.md", shown.File)
	assert.Equal(t, "See @ruling:x.\n", shown.Body)
	assert.Equal(t, "Two", shown.Front["title"])

	assert.Equal(t, ExitUsage, showRecord(fsys, "nope", false, &out, &errb))
	assert.Contains(t, errb.String(), "no record nope")

	out.Reset()
	require.Equal(t, ExitOK, queryProject(fsys, "defects status=closed platforms=ios", false, &out, &errb))
	assert.Equal(t, "D-2\n", out.String())
	out.Reset()
	require.Equal(t, ExitOK, queryProject(fsys, "defects", true, &out, &errb))
	var all []map[string]any
	require.NoError(t, json.Unmarshal(out.Bytes(), &all))
	assert.Len(t, all, 2)
	out.Reset()
	require.Equal(t, ExitOK, queryProject(fsys, "rulings status=nope", true, &out, &errb))
	assert.Equal(t, "[]\n", out.String())
	assert.Equal(t, ExitUsage, queryProject(fsys, "widgets", false, &out, &errb))

	out.Reset()
	require.Equal(t, ExitOK, explainRecord(fsys, "x", &out, &errb))
	assert.Contains(t, out.String(), "ruling x (docs/design/rulings/x.md)\n")
	assert.Contains(t, out.String(), "Cited by:\n  defect D-1 (docs/design/defects/D-1.md)\n  defect D-2 (docs/design/defects/D-2.md)\n")
	out.Reset()
	require.Equal(t, ExitOK, explainRecord(fsys, "D-1", &out, &errb))
	assert.Contains(t, out.String(), "No record cites defect D-1.\n")
	assert.Equal(t, ExitUsage, explainRecord(fsys, "nope", &out, &errb))
	assert.Contains(t, errb.String(), "nope is neither a lint rule nor a record")

	// None of them can run without a project.
	for _, call := range []func() int{
		func() int { return showRecord(project.MemFS{}, "x", false, &out, &errb) },
		func() int { return queryProject(project.MemFS{}, "defects", false, &out, &errb) },
		func() int { return explainRecord(project.MemFS{}, "x", &out, &errb) },
	} {
		assert.Equal(t, ExitUsage, call())
	}
}

// The commands, end to end on a real directory, with the clock fixed.
func TestAuthoringCommands(t *testing.T) {
	old := now
	t.Cleanup(func() { now = old })
	now = func() time.Time { return time.Date(2026, 11, 27, 23, 0, 0, 0, time.UTC) }

	dir := t.TempDir()
	step := func(want int, args ...string) string {
		t.Helper()
		code, out, errs := run(append([]string{"--dir", dir}, args...)...)
		require.Equal(t, want, code, "%v\n%s%s", args, out, errs)
		return out + errs
	}
	step(ExitOK, "init")
	step(ExitOK, "new", "ruling", "tab-bar", "--noun", "Tab bar")
	out := step(ExitOK, "new", "defect", "--title", "Clips", "--class", "unruled", "--severity", "blocking",
		"--ruling", "tab-bar", "--platform", "ios", "--platform", "web", "--app", "x", "--frame", "f1")
	assert.Contains(t, out, "wrote docs/design/defects/D-0001.md\n")
	assert.Contains(t, step(ExitOK, "new", "pass", "first", "--title", "First"), "wrote docs/design/passes/001-first/pass.md\n")
	pass, err := os.ReadFile(filepath.Join(dir, "docs/design/passes/001-first/pass.md")) //nolint:gosec // G304: a file in the test's own temp dir
	require.NoError(t, err)
	assert.Contains(t, string(pass), "date: \"2026-11-27\"", "the date is the host clock's")

	step(ExitOK, "amend", "tab-bar", "--summary", "49pt", "--replaces", "none", "--change", "answer",
		"--by", "reviewer", "--pass", "001", "--assertion", "ui-test:ios:T.testBar")
	ruling, err := os.ReadFile(filepath.Join(dir, "docs/design/rulings/tab-bar.md")) //nolint:gosec // G304: a file in the test's own temp dir
	require.NoError(t, err)
	assert.Contains(t, string(ruling), "- date: \"2026-11-27\"\n    pass: \"001\"\n    by: reviewer\n")

	step(ExitOK, "close", "D-0001", "--owes", "amendment:tab-bar@2026-11-27")
	step(ExitFindings, "close", "D-0001", "--owes", "gate:chrome#nope")
	assert.Equal(t, "D-0001\n", step(ExitOK, "query", "defects", "status=closed"))
	assert.Contains(t, step(ExitOK, "show", "D-0001", "--json"), `"kind": "defect"`)
	assert.Contains(t, step(ExitOK, "explain", "tab-bar"), "Cited by:\n  defect D-0001")
	assert.Contains(t, step(ExitOK, "schema", "ruling"), `"https://gantry.uijig.com/schema/v1/ruling.json"`)
}

func TestAuthoringUsageErrors(t *testing.T) {
	dir := t.TempDir()
	_, _, _ = run("--dir", dir, "init")
	for name, args := range map[string][]string{
		"new ruling without an id":     {"new", "ruling"},
		"new ruling with two":          {"new", "ruling", "a", "b"},
		"new defect with an argument":  {"new", "defect", "x", "--title", "T"},
		"new pass without a slug":      {"new", "pass"},
		"amend without a ruling":       {"amend"},
		"amend without a summary":      {"amend", "x", "--replaces", "none"},
		"amend without replaces":       {"amend", "x", "--summary", "s"},
		"amend with a bad change":      {"amend", "x", "--summary", "s", "--replaces", "none", "--change", "huge"},
		"amend with bad replaces":      {"amend", "x", "--summary", "s", "--replaces", "x"},
		"amend with a bad assertion":   {"amend", "x", "--summary", "s", "--replaces", "none", "--assertion", "x"},
		"amend with an unknown frame":  {"amend", "x", "--summary", "s", "--replaces", "none", "--evidence", "nope"},
		"close without a defect":       {"close"},
		"close with a bad owe":         {"close", "D-1", "--owes", "gate:chrome"},
		"show without a ref":           {"show"},
		"query without an expression":  {"query"},
		"explain without an argument":  {"explain"},
		"schema without a kind":        {"schema"},
		"schema of an unknown kind":    {"schema", "nope"},
		"a project that is not there":  {"--dir", filepath.Join(dir, "missing"), "show", "x"},
		"a subcommand that is missing": {"new"},
	} {
		args := append([]string{"--dir", dir}, args...)
		if args[2] == "--dir" { // the case sets its own directory
			args = args[2:]
		}
		code, _, errs := run(args...)
		assert.Equal(t, ExitUsage, code, "%s: %s", name, errs)
		assert.NotEmpty(t, errs, name)
	}
}

func TestExplainRule(t *testing.T) {
	code, out, errs := run("explain", "ruling-cell-blank") // needs no project
	require.Equal(t, ExitOK, code, errs)
	var summary string
	for _, r := range lint.Rules() {
		if r.ID == "ruling-cell-blank" {
			summary = r.Summary
		}
	}
	require.NotEmpty(t, summary)
	assert.Contains(t, out, "ruling-cell-blank (schema, correctness, default error)\n")
	assert.Contains(t, out, summary)
	assert.Contains(t, out, "Docs: https://gantry.uijig.com/rules/ruling-cell-blank/\n")
}

func TestSchemaPrintsEveryKind(t *testing.T) {
	for _, kind := range []string{"config", "ruling", "defect", "primer", "pass", "manifest"} {
		code, out, errs := run("schema", kind)
		require.Equal(t, ExitOK, code, errs)
		assert.True(t, json.Valid([]byte(out)), kind)
	}
}

func TestToday(t *testing.T) {
	old := now
	t.Cleanup(func() { now = old })
	now = func() time.Time { return time.Date(2027, 1, 2, 3, 4, 5, 0, time.UTC) }
	assert.Equal(t, "2027-01-02", today())
}

func TestNewPrimerLineCommand(t *testing.T) {
	dir := t.TempDir()
	code, _, errs := run("--dir", dir, "init")
	require.Equal(t, ExitOK, code, errs)
	put(t, dir, "docs/design/defects/D-1.md", "---\nid: D-1\ntitle: T\nstatus: open\n---\n")

	code, _, _ = run("--dir", dir, "new", "primer-line")
	assert.Equal(t, ExitUsage, code)
	code, _, errs = run("--dir", dir, "new", "primer-line", "ios", "--wrong", "Too close", "--right", "Inset", "--defect", "D-1", "--id", "123")
	assert.Equal(t, ExitUsage, code)
	assert.Contains(t, errs, "start with a letter")
	code, out, errs := run("--dir", dir, "new", "primer-line", "ios", "--wrong", "Too close", "--right", "Inset", "--defect", "D-1", "--id", "use-inset")
	require.Equal(t, ExitOK, code, errs)
	assert.Contains(t, out, "wrote docs/design/primers/ios.md")
	data, err := os.ReadFile(filepath.Join(dir, "docs", "design", "primers", "ios.md")) //nolint:gosec // G304: a file in the test’s temp dir
	require.NoError(t, err)
	assert.Contains(t, string(data), "id: use-inset")
}

func TestRenamePrimerLineCommand(t *testing.T) {
	dir := t.TempDir()
	code, _, errs := run("--dir", dir, "init")
	require.Equal(t, ExitOK, code, errs)
	put(t, dir, "docs/design/primers/ios.md", "---\nplatform: ios\nlines:\n  - {id: edge, wrong: Too close, right: Inset}\n---\n")
	code, _, _ = run("--dir", dir, "rename-id")
	assert.Equal(t, ExitUsage, code)
	code, _, _ = run("--dir", dir, "rename-id", "ios:edge", "gap")
	assert.Equal(t, ExitUsage, code)
	code, _, _ = run("--dir", dir, "rename-id", "primer:ios:missing", "gap")
	assert.Equal(t, ExitUsage, code)
	args := []string{"--dir", dir, "rename-id", "primer:ios:edge", "gap"}
	code, out, errs := run(args...)
	require.Equal(t, ExitOK, code, errs)
	assert.Contains(t, out, "docs/design/primers/ios.md")
	assert.Contains(t, out, "docs/design/generated/platforms/ios.md")
	code, _, errs = run(append(args, "--apply")...)
	require.Equal(t, ExitOK, code, errs)
	code, _, errs = run(args...)
	assert.Equal(t, ExitUsage, code)
	assert.Contains(t, errs, "already exists")
}

func TestNewDefectShouldTakeItsAccountFromAFlagOrStandardInput(t *testing.T) {
	dir := t.TempDir()
	for name, data := range authorFS() {
		full := filepath.Join(dir, filepath.FromSlash(name))
		require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o750))
		require.NoError(t, os.WriteFile(full, data, 0o600))
	}
	file := func(stdin string, args ...string) string {
		t.Helper()
		before, err := filepath.Glob(filepath.Join(dir, "docs/design/defects/*.md"))
		require.NoError(t, err)
		var out, errb bytes.Buffer
		code := Run(append([]string{"--dir", dir, "new", "defect", "--title", "Clips"}, args...), strings.NewReader(stdin), &out, &errb)
		require.Equal(t, ExitOK, code, out.String()+errb.String())
		after, err := filepath.Glob(filepath.Join(dir, "docs/design/defects/*.md"))
		require.NoError(t, err)
		for _, f := range after {
			if !slices.Contains(before, f) {
				data, err := os.ReadFile(f) //nolint:gosec // a test's own file
				require.NoError(t, err)
				return string(data)
			}
		}
		t.Fatal("no defect was written")
		return ""
	}
	assert.Contains(t, file("", "--body", "The label is cut."), "---\n\nThe label is cut.\n")
	assert.Contains(t, file("Read from a pipe.\n", "--body", "-"), "---\n\nRead from a pipe.\n")
	assert.NotContains(t, file("ignored"), "ignored")
}

func TestCautionGatesShouldNameEachGateOnce(t *testing.T) {
	var errb bytes.Buffer
	cautionGates([]records.Owe{
		{Kind: "gate", Gate: "chrome#grey"}, {Kind: "gate", Gate: "chrome#ring"}, {Kind: "amendment", Amendment: "x@2026-01-01"},
	}, &errb)
	assert.Equal(t, "note: close does not run checks; run gantry sweep --gate chrome to see that this one passes\n", errb.String())
}
