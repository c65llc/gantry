// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package scaffold

import (
	"errors"
	"io/fs"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/c65llc/gantry/internal/project"
)

const initProfile = "version: 1\nplatforms:\n  web: {}\n"

func initNames(files []InitFile) []string {
	names := make([]string, len(files))
	for i, f := range files {
		names[i] = f.Name
	}
	return names
}

func TestInitShouldPlanConfigKeepsAndAttributesInWriteOrder(t *testing.T) {
	files, err := Init(project.MemFS{}, []byte(initProfile))
	require.NoError(t, err)
	assert.Equal(t, []string{
		"gantry.yaml",
		"docs/design/rulings/.gitkeep",
		"docs/design/defects/.gitkeep",
		"docs/design/primers/.gitkeep",
		"docs/design/passes/.gitkeep",
		".gitattributes",
	}, initNames(files))
	assert.Equal(t, "* text=auto eol=lf\ndocs/design/generated/** -text\ndocs/design/evidence/blobs/** filter=lfs diff=lfs merge=lfs -text\n", string(files[5].Data))
}

func TestInitShouldKeepExistingKeepsAndAttributeLines(t *testing.T) {
	have := project.MemFS{
		"docs/design/rulings/.gitkeep": nil,
		".gitattributes":               []byte("*.png binary"),
	}
	files, err := Init(have, []byte(initProfile))
	require.NoError(t, err)
	assert.NotContains(t, initNames(files), "docs/design/rulings/.gitkeep")
	last := files[len(files)-1]
	assert.Equal(t, ".gitattributes", last.Name)
	assert.Equal(t, "*.png binary\n* text=auto eol=lf\ndocs/design/generated/** -text\ndocs/design/evidence/blobs/** filter=lfs diff=lfs merge=lfs -text\n", string(last.Data))
	assert.Equal(t, []byte("*.png binary"), have[".gitattributes"], "the folder is not changed")

	have[".gitattributes"] = last.Data
	files, err = Init(have, []byte(initProfile))
	require.NoError(t, err)
	assert.NotContains(t, initNames(files), ".gitattributes", "nothing missing, nothing rewritten")
}

func TestInitShouldRefuseAnExistingProjectAndAnInvalidProfile(t *testing.T) {
	_, err := Init(project.MemFS{"gantry.yaml": []byte(initProfile)}, []byte(initProfile))
	require.ErrorIs(t, err, ErrProjectExists)
	for _, src := range []string{"version: [\n", "version: 2\n"} {
		_, err = Init(project.MemFS{}, []byte(src))
		require.ErrorIs(t, err, ErrInvalidProfile, src)
	}
}

type unreadable struct{ project.MemFS }

func (unreadable) Open(string) (fs.File, error) { return nil, errors.New("unreadable") }

func TestInitPagesShouldGenerateTheWrittenProjectsPagesSorted(t *testing.T) {
	files, err := Init(project.MemFS{}, []byte(initProfile))
	require.NoError(t, err)
	written := project.MemFS{}
	for _, f := range files {
		written[f.Name] = f.Data
	}
	pages, err := InitPages(written)
	require.NoError(t, err)
	names := initNames(pages)
	assert.Contains(t, names, "docs/design/generated/ledger.md")
	assert.IsIncreasing(t, names)

	_, err = InitPages(unreadable{})
	require.ErrorIs(t, err, ErrInitLoad)
}
