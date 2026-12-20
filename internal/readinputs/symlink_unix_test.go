// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

//go:build unix

package readinputs_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/c65llc/gantry/internal/readinputs"
)

func TestNativeSymbolicEntryInfoRefusesTargetMetadata(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(root, "target"), []byte("owned target"), 0o600))
	for _, target := range []string{"target", "missing"} {
		t.Run(target, func(t *testing.T) {
			name := "link-" + target
			require.NoError(t, os.Symlink(target, filepath.Join(root, name)))
			view := readinputs.New(os.DirFS(root))
			entries, err := fs.ReadDir(view, ".")
			require.NoError(t, err)
			found := false
			for _, entry := range entries {
				if entry.Name() != name {
					continue
				}
				found = true
				assert.Equal(t, fs.ModeSymlink, entry.Type())
				_, err = entry.Info()
				require.ErrorIs(t, err, fs.ErrInvalid)
			}
			require.True(t, found)
			_, err = view.Seal()
			require.ErrorIs(t, err, fs.ErrInvalid)
		})
	}
}
