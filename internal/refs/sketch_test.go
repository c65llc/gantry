// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package refs

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSketchReferencePreservesProjectPathAndFrameName(t *testing.T) {
	address, err := ParseSketchAddress("@sketch:design/Review%20board.sketch#Probe%20Frame")
	require.NoError(t, err)
	require.Equal(t, "design/Review board.sketch", address.Document)
	require.Equal(t, "Probe Frame", address.Frame)
	require.Equal(t, "@sketch:design/Review%20board.sketch#Probe%20Frame", address.Ref())
	id, err := ParseSketchAddress("@sketch:docs/test.sketch#a69a15a6-03f2-5922-8f37-5e1e0fe54bb7")
	require.NoError(t, err)
	require.Equal(t, "A69A15A6-03F2-5922-8F37-5E1E0FE54BB7", id.Frame)
	special, err := ParseSketchAddress("@sketch:design/a%40b.sketch#Title%23A%2E%5F")
	require.NoError(t, err)
	require.Equal(t, "Title#A._", special.Frame)
	require.Equal(t, "@sketch:design/a%40b.sketch#Title%23A%2E%5F", special.Ref())
	canonical, err := ParseDesignAddress(address.Ref(), "")
	require.NoError(t, err)
	require.Equal(t, "sketch", canonical.Provider)
	require.Equal(t, address.Document, canonical.File)
	require.Equal(t, address.Frame, canonical.Shape)
	require.Equal(t, address.Ref(), canonical.Citation)
	refs := Find([]byte("Compare "+special.Ref()+". Also @sketch:broken. `@sketch:example.sketch#ignore`"), "")
	require.Len(t, refs, 2)
	require.Equal(t, "sketch", refs[0].Kind)
	require.Equal(t, "design/a%40b.sketch#Title%23A%2E%5F", refs[0].ID)
	require.Equal(t, "broken", refs[1].ID)
}

func TestSketchReferenceRejectsInvalidOrUnsafeCitationShapes(t *testing.T) {
	for _, value := range []string{"sketch:a.sketch#frame", "@sketch:a.zip#frame", "@sketch:../a.sketch#frame", "@sketch:%2Ftmp%2Fa.sketch#frame", "@sketch:dir/%2e%2e/a.sketch#frame", "@sketch:C%3A/a.sketch#frame", "@sketch:dir%5Ca.sketch#frame", "@sketch:a.sketch#", "@sketch:a.sketch#Two words", "@sketch:a.sketch#%00", "@sketch:a.sketch#%ZZ", "@sketch:a%ZZ.sketch#frame", "@sketch:a.sketch#one#two", "@sketch:a.sketch"} {
		result, err := ParseSketchAddress(value)
		require.Error(t, err, value)
		require.Empty(t, result.Document)
	}
	_, err := ParseDesignAddress("@sketch:../bad.sketch#frame", "")
	require.Error(t, err)
}
