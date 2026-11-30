// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package lint

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/c65llc/gantry/internal/osfs"
	"github.com/c65llc/gantry/internal/project"
)

func TestCitationScan(t *testing.T) {
	m := clean()
	m["gantry.yaml"] = []byte(cleanConfig + "lint:\n  citations: ['src/**/*.go', 'src/main.go', 'README.md']\n")
	m["docs/design/primers/ios.md"] = []byte("---\nplatform: ios\nlines:\n  - {id: safe-area, wrong: a, right: b}\n---\n")
	m["docs/design/defects/D-1.md"] = []byte("---\nid: D-1\ntitle: One\nstatus: open\n---\n")
	m["src/main.go"] = []byte("// ruling:tab-bar, @defect:D-1, primer:ios:safe-area.\n// primer:ios:missing and ruling:missing:\n")
	m["README.md"] = []byte("See `ruling:tab-bar` and `defect:D-2`. Ignore myruling:no and https://ex.test/defect:D-3.\n")
	res := lintFS(t, m)
	assert.Empty(t, only(res, citationScanFailed))
	assert.Equal(t, 3, row(t, res, citationScanFailed).Examined)
	assert.Equal(t, 7, row(t, res, citationUnresolved).Examined)
	got := only(res, citationUnresolved)
	require.Len(t, got, 3)
	assert.Equal(t, "defect:D-2", got[0].Path)
	assert.Equal(t, "primer:ios:missing", got[1].Path)
	assert.Equal(t, "ruling:missing", got[2].Path)
	assert.Equal(t, 2, got[1].Line)
}

func TestCitationEmptyScansFail(t *testing.T) {
	m := clean()
	m["gantry.yaml"] = []byte(cleanConfig + "lint:\n  citations: ['missing/**', '[', '**/*.bin', 'docs/design/generated/**', '.git/**']\n")
	m["binary.bin"] = []byte("ruling:missing\x00")
	m["docs/design/generated/one.md"] = []byte("ruling:missing")
	m[".git/example"] = []byte("ruling:missing")
	res := lintFS(t, m)
	assert.Empty(t, only(res, citationUnresolved))
	got := only(res, citationScanFailed)
	require.Len(t, got, 5)
	assert.Contains(t, got[0].Message, "matched no eligible text files")
	assert.Contains(t, got[1].Message, "could not scan")
	assert.True(t, NeverBaselined(citationScanFailed))
	assert.Equal(t, "no lint.citations globs configured", row(t, lintFS(t, clean()), citationScanFailed).Skipped)
}

type unreadableCitationFS struct{ project.MemFS }

func (f unreadableCitationFS) ReadFile(name string) ([]byte, error) {
	if name == "src/unreadable.go" {
		return nil, errors.New("cannot read file")
	}
	return fs.ReadFile(f.MemFS, name)
}

func TestCitationUnreadableFileFailsScan(t *testing.T) {
	m := clean()
	m["gantry.yaml"] = []byte(cleanConfig + "lint:\n  citations: ['src/*.go']\n")
	m["src/readable.go"] = []byte("// no addresses")
	m["src/unreadable.go"] = []byte("// ruling:missing")
	p, ds, err := project.Load(unreadableCitationFS{m})
	require.NoError(t, err)
	got := only(Run(p, ds, Options{}), citationScanFailed)
	require.Len(t, got, 1)
	assert.Equal(t, "src/unreadable.go", got[0].File)
	assert.Contains(t, got[0].Message, "cannot read file")
}

func TestRetiredPathScan(t *testing.T) {
	const old = "docs/design/idioms/ios.md"
	const replacement = "docs/design/primers/ios.md"
	m := clean()
	m["gantry.yaml"] = []byte(cleanConfig + "lint:\n  retiredPaths: {" + old + ": " + replacement + "}\n")
	m[old] = []byte("Stub for " + old)
	m["docs/design/generated/ledger.md"] = []byte(old)
	m["docs/design/rulings/tab-bar.md"] = []byte(cleanRuling + old)
	m["README.md"] = []byte("[Old](/" + old + "#intro)\n\nSee " + old + ".")
	m["src/main.go"] = []byte("// use " + old + "\n// ignore unrelated x" + old)
	m[".gantry/other.json"] = []byte(old)
	res := lintFS(t, m)
	assert.Empty(t, only(res, citationScanFailed))
	assert.Empty(t, only(res, citationUnresolved))
	got := only(res, retiredPathCited)
	require.Len(t, got, 3)
	assert.Equal(t, "README.md", got[0].File)
	assert.Equal(t, 3, got[1].Line)
	assert.Equal(t, "src/main.go", got[2].File)
	assert.Equal(t, old, got[2].Path)
	assert.Contains(t, got[2].Message, replacement)
	assert.Equal(t, 2, row(t, res, retiredPathCited).Examined)

	m["gantry.yaml"] = append(m["gantry.yaml"], []byte("  citations: ['src/*.go']\n")...)
	require.Len(t, only(lintFS(t, m), retiredPathCited), 1)
}

func TestRetiredPathBoundaries(t *testing.T) {
	const old = "docs/old.md"
	for _, text := range []string{"Use " + old, "../" + old + "#part", "'" + old + "'", old + "."} {
		assert.True(t, citesRetiredPath(text, old), text)
	}
	for _, text := range []string{"prefix-" + old, old + "-other", "prefix-" + old + " prefix-" + old, "[Backup](" + old + ".bak)", old + "/child"} {
		assert.False(t, citesRetiredPath(text, old), text)
	}
}

func TestDefaultRetiredPathScanPrunesBuildAndIgnoredTrees(t *testing.T) {
	m := clean()
	m["gantry.yaml"] = []byte(cleanConfig + "lint:\n  retiredPaths: {old.md: new.md}\n")
	m[".gitignore"] = []byte("/scratch/\nwork/**\n!work/keep.md\ncache-*/**\n!cache-a/keep.md\nliteral{a,b}\nname\\ \n\\#private/\n")
	m["src/.gitignore"] = []byte("*.md\n!live.md\n")
	m["read.md"] = []byte("old.md")
	m["src/live.md"] = []byte("old.md")
	m["src/note.md"] = []byte("old.md")
	m["src/scratch/keep.go"] = []byte("old.md")
	m["scratch/copy.go"] = []byte("old.md")
	m["work/keep.md"] = []byte("old.md")
	m["work/out/copy.go"] = []byte("old.md")
	m["cache-a/keep.md"] = []byte("old.md")
	m["cache-a/out/copy.go"] = []byte("old.md")
	m["literal{a,b}"] = []byte("old.md")
	m["name "] = []byte("old.md")
	m["#private/copy.go"] = []byte("old.md")
	m["unusual/.gitignore/copy.go"] = []byte("old.md")
	m["pkg/node_modules/p/copy.go"] = []byte("old.md")
	m["pkg/build/copy.go"] = []byte("old.md")
	m["pkg/.git/copy.go"] = []byte("old.md")
	res := lintFS(t, m)
	assert.Empty(t, only(res, citationScanFailed))
	var files []string
	for _, d := range only(res, retiredPathCited) {
		files = append(files, d.File)
	}
	assert.Equal(t, []string{"cache-a/keep.md", "read.md", "src/live.md", "src/scratch/keep.go", "unusual/.gitignore/copy.go", "work/keep.md"}, files)

	m["gantry.yaml"] = append(m["gantry.yaml"], []byte("  citations: ['pkg/build/*.go', 'scratch/*.go']\n")...)
	selected := only(lintFS(t, m), retiredPathCited)
	require.Len(t, selected, 2)
	assert.Equal(t, "pkg/build/copy.go", selected[0].File)
	assert.Equal(t, "scratch/copy.go", selected[1].File)
}

func TestIgnoreCharacterClasses(t *testing.T) {
	inventory := NewDefaultCitationInventory(func(name string) (string, error) {
		if name != ".gitignore" {
			return "", fs.ErrNotExist
		}
		return "[[:digit:]]-scratch/\n[![:alpha:]_]-temp/\n[[:punct:]]-output/\n" +
			"**/p[![:digit:]]q/compiler/\n[[:unknown:]]-work/\n\\[[:digit:]\\]-literal/\n" +
			"/[x/y].md\nescaped\\/path/\n", nil
	})
	for name, included := range map[string]bool{
		"7-scratch/file.md": false, "a-scratch/file.md": true,
		"4-temp/file.md": false, "a-temp/file.md": true, "_-temp/file.md": true,
		"!-output/file.md": false, "]-output/file.md": false, "a-output/file.md": true,
		"app/p_q/compiler/file.md": false, "app/p/q/compiler/file.md": true,
		"7-work/file.md": true, "[d]-literal/file.md": false,
		"x.md": false, "nested/x.md": true, "escaped/path/file.md": false,
	} {
		got, err := inventory.Includes(name, false)
		require.NoError(t, err)
		assert.Equal(t, included, got, name)
	}
}

func TestDefaultCitationFilesSkipSymlinkedIgnoreRules(t *testing.T) {
	root := t.TempDir()
	dir, err := osfs.Open(root)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, dir.Close()) })
	require.NoError(t, dir.WriteFile("rules.txt", []byte("src/\n")))
	require.NoError(t, dir.WriteFile("src/live.md", []byte("old.md\n")))
	if err := os.Symlink("rules.txt", filepath.Join(root, ".gitignore")); err != nil {
		if runtime.GOOS == "windows" {
			t.Skipf("creating symlinks needs a privilege on Windows: %v", err)
		}
		require.NoError(t, err)
	}
	info, err := fs.Lstat(dir, ".gitignore")
	require.NoError(t, err)
	assert.NotZero(t, info.Mode()&fs.ModeSymlink)
	target, err := fs.ReadLink(dir, ".gitignore")
	require.NoError(t, err)
	assert.Equal(t, "rules.txt", target)
	files, err := defaultCitationFiles(dir, "kb")
	require.NoError(t, err)
	assert.Equal(t, []string{"rules.txt", "src/live.md"}, files)
}
