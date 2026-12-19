// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package refs

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseFigmaAddressCanonicalizesOpaqueIdentity(t *testing.T) {
	for _, text := range []string{
		"@figma:ExampleKey/01:002",
		"https://www.figma.com/design/ExampleKey/Plans?node-id=01-002&t=share",
		"https://figma.com/file/ExampleKey/Plans?node-id=01%3A002",
		"https://www.figma.com/design/ExampleKey?node-id=01:002",
		"https://www.figma.com/design/ExampleKey/Plans%2Fmobile?node-id=01-002",
	} {
		t.Run(text, func(t *testing.T) {
			a, err := ParseFigmaAddress(text)
			require.NoError(t, err)
			assert.Equal(t, "ExampleKey", a.FileKey)
			assert.Equal(t, "01:002", a.NodeID)
			assert.Equal(t, "@figma:ExampleKey/01:002", a.Ref())
			assert.Equal(t, "https://www.figma.com/design/ExampleKey?node-id=01-002", a.URL())
		})
	}
}

func TestParseFigmaAddressRefusesMalformedAndCredentialedInput(t *testing.T) {
	for _, text := range []string{
		"", "@figma:", "@figma:Key/1", "@figma:Key/1-2", "@figma:Key/1:2:3", "@figma:Key/1:2#part",
		"@figma:Ke-y/1:2", "@figma:/1:2", "@figma:Key/１:2", "@figma:Key/1:2/3",
		"http://www.figma.com/design/Key?node-id=1-2", "https://figma.com.example.invalid/design/Key?node-id=1-2",
		"https://www.figma.com:443/design/Key?node-id=1-2", "https://www.figma.com/proto/Key?node-id=1-2",
		"https://www.figma.com/design/Key%2Fother?node-id=1-2", "https://www.figma.com/design/Key/Name/Extra?node-id=1-2",
		"https://www.figma.com/design/Key?node-id=1-2&node-id=4-5", "https://www.figma.com/design/Key?node-id=1-",
		"https://fixture-private-value@www.figma.com/design/Key?node-id=1-2",
		"https://www.figma.com/design/Key?node-id=1-2&token=fixture-private-value",
		"https://www.figma.com/design/Key?node-id=1-2#fixture-private-value",
		"https://www.figma.com/design/Key?node-id=%fixture-private-value",
	} {
		t.Run(text, func(t *testing.T) {
			_, err := ParseFigmaAddress(text)
			require.Error(t, err)
			var invalid *InvalidFigmaAddressError
			assert.ErrorAs(t, err, &invalid)
			assert.NotContains(t, err.Error(), "fixture-private-value")
		})
	}
}

func TestIsFigmaURLCandidate(t *testing.T) {
	for _, text := range []string{"https://www.figma.com/design/Key?node-id=1-2", "https://user@figma.com/design/Key?node-id=1-2", "https://figma.com/design/Key%bad%"} {
		assert.True(t, IsFigmaURL(text), text)
	}
	for _, text := range []string{"ordinary prose", "@figma:Key/1:2", "https://www.figma.com.example.invalid/design/Key?node-id=1-2", "https://example.invalid/%bad%"} {
		assert.False(t, IsFigmaURL(text), text)
	}
}

func TestFigmaAddressRequiresAStandaloneURL(t *testing.T) {
	for _, separator := range []string{" ", "\t", "\n", "\u00a0"} {
		prose := "https://figma.com/design/Key?node-id=1-2&t=compare" + separator + "@ruling:missing before shipping"
		assert.False(t, IsFigmaURL(prose))
		_, err := ParseFigmaAddress(prose)
		require.Error(t, err)
	}
	encoded := "https://figma.com/design/Key?node-id=1-2&t=compare%20text"
	assert.True(t, IsFigmaURL(encoded))
	_, err := ParseFigmaAddress(encoded)
	require.NoError(t, err)
}
