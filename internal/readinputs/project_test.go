// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package readinputs_test

import (
	"io/fs"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/c65llc/gantry/internal/project"
	"github.com/c65llc/gantry/internal/readinputs"
)

// These are actual project-loader reads, including sibling configuration that
// Project.Sources does not retain. They are not inferred from the loaded map.
func TestActualLoaderRetainsSiblingConfigurationAndDiscovery(t *testing.T) {
	files := fstest.MapFS{
		"gantry.yaml":                       {Data: []byte("version: 1\nplatforms: {macos: {}, android: {}}\n")},
		"docs/design/rulings/row.md":        {Data: []byte("---\nid: row\nnoun: Row\nstatus: proposed\ncells: {macos: Native., android: Native.}\n---\n")},
		"starboard.yaml":                    {Data: []byte("version: 1\ncontent: flows\n")},
		"flows/screens.yaml":                {Data: []byte("screens: {}\n")},
		"airframe.yaml":                     {Data: []byte("version: 1\ncontent: design-system\n")},
		"design-system/components/row.yaml": {Data: []byte("name: Row\n")},
	}
	view := readinputs.New(files)
	loaded, _, err := project.LoadWith(view, project.Vendored{})
	require.NoError(t, err)
	require.NotNil(t, loaded)
	require.Contains(t, loaded.Rulings, "row")
	assert.NotContains(t, loaded.Sources, "starboard.yaml")
	assert.NotContains(t, loaded.Sources, "airframe.yaml")
	snapshot, err := view.Seal()
	require.NoError(t, err)
	for _, name := range []string{"starboard.yaml", "airframe.yaml", "flows/screens.yaml", "design-system/components/row.yaml"} {
		assert.Contains(t, observationKinds(snapshot, "file"), name)
	}
	assert.Contains(t, observationKinds(snapshot, "directory"), "docs/design/rulings")
	assert.Contains(t, observationKinds(snapshot, "directory"), "design-system/components")
	assert.Contains(t, observationKinds(snapshot, "stat"), "design-system/components/row.yaml")
	files["starboard.yaml"].Data = []byte("version: 1\ncontent: newer-flows\n")
	_, err = view.Seal()
	require.ErrorContains(t, err, "changed")
}

func observationKinds(snapshot readinputs.Snapshot, kind string) []string {
	paths := []string{}
	for _, observation := range snapshot.Observations {
		if observation.Kind == kind {
			paths = append(paths, observation.Path)
		}
	}
	return paths
}

func TestActualLoaderOptionalSiblingAbsenceCannotBecomeAnUntrackedInput(t *testing.T) {
	files := fstest.MapFS{
		"gantry.yaml": {Data: []byte("version: 1\nplatforms: {macos: {}, android: {}}\n")},
		"docs/design": {Mode: fs.ModeDir},
	}
	view := readinputs.New(files)
	loaded, _, err := project.LoadWith(view, project.Vendored{})
	require.NoError(t, err)
	require.NotNil(t, loaded)
	snapshot, err := view.Seal()
	require.NoError(t, err)
	assert.Contains(t, observationKinds(snapshot, "missing"), "starboard.yaml")
	assert.Contains(t, observationKinds(snapshot, "missing"), "airframe.yaml")
	files["airframe.yaml"] = &fstest.MapFile{Data: []byte("version: 1\n")}
	_, err = view.Seal()
	require.ErrorContains(t, err, "changed")
}
