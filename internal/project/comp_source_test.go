// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package project

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStarboardSourceCompsShouldUseCommittedFilesOffline(t *testing.T) {
	files := base()
	files["starboard.yaml"] = []byte("version: 1\n")
	files["docs/flows/screens.yaml"] = []byte(`screens:
  plans.home:
    comp:
      phone: {figma: 'https://www.figma.com/design/ExampleKey/Plans?node-id=1-2', file: comps/phone.png, version: "opaque"}
      web-wide: comps/web.png
`)
	p, ds, err := Load(files)
	require.NoError(t, err)
	require.Empty(t, ds)
	assert.Equal(t, map[string]string{"phone": "comps/phone.png", "web-wide": "comps/web.png"}, p.Siblings.Comps["plans.home"].Per)
	assert.Equal(t, "comps/phone.png", p.Siblings.Comps["plans.home"].For("phone"))
}

func TestStarboardSourceCompsShouldRejectMalformedFiles(t *testing.T) {
	for _, value := range []string{"{}", "{figma: fixture-value}", "{file: ''}", "{file: [comps/a.png]}", "{file: 123}", "{file: comps/a.png, file: comps/b.png}", "[comps/a.png]"} {
		t.Run(value, func(t *testing.T) {
			files := base()
			files["starboard.yaml"] = []byte("version: 1\n")
			files["docs/flows/screens.yaml"] = []byte("screens:\n  plans.home:\n    comp:\n      phone: " + value + "\n")
			p, ds, err := Load(files)
			require.NoError(t, err)
			require.Len(t, ds, 1)
			assert.Equal(t, "sibling-unreadable", ds[0].Rule)
			assert.Nil(t, p.Siblings.Comps)
			assert.NotContains(t, ds[0].Message, "fixture-value")
		})
	}
}
