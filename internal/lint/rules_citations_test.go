// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package lint

import (
	"errors"
	"io/fs"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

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
