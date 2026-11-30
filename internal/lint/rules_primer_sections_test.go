// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package lint

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPrimerSectionCitations(t *testing.T) {
	m := clean()
	m["gantry.yaml"] = []byte(cleanConfig + "lint:\n  citations: ['src/*.go']\n")
	m["src/main.go"] = []byte("// primer:ios#floors and primer:ios#missing\n")
	m["docs/design/primers/ios.md"] = []byte("---\nplatform: ios\n---\n" +
		"<!-- gantry:section floors -->\n### Floored\n\n" +
		"<!-- gantry:section floors -->\n### Duplicate\n")
	res := lintFS(t, m)
	unresolved := only(res, citationUnresolved)
	require.Len(t, unresolved, 1)
	assert.Equal(t, "primer:ios#missing", unresolved[0].Path)
	duplicate := only(res, primerSectionDuplicate)
	require.Len(t, duplicate, 1)
	assert.Equal(t, "floors", duplicate[0].Path)
	assert.Equal(t, 7, duplicate[0].Line)
}
