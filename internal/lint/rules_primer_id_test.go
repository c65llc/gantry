// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package lint

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/c65llc/gantry/internal/diag"
)

func TestPrimerIDLint(t *testing.T) {
	m := clean()
	m["docs/design/primers/ios.md"] = []byte("---\nplatform: ios\nlines:\n" +
		"  - {id: body-c, wrong: Body clips, right: w}\n" +
		"  - {id: x, wrong: Example, right: w}\n" +
		"  - {id: use-x, wrong: Use X, right: w}\n" +
		"  - {id: same, wrong: Same words, right: w}\n" +
		"  - {id: x, wrong: Different, right: w}\n---\n")
	m["docs/design/primers/web.md"] = []byte("---\nplatform: web\nlines:\n" +
		"  - {id: x, wrong: A web example, right: w}\n" +
		"  - {id: same, wrong: Same words, right: w}\n---\n")
	res := lintFS(t, m)
	dup := only(res, primerIDDuplicate)
	require.Len(t, dup, 1)
	assert.Equal(t, "lines[4].id", dup[0].Path)
	assert.Equal(t, diag.Error, dup[0].Severity)
	unclear := only(res, primerIDUnclear)
	require.Len(t, unclear, 2)
	assert.Contains(t, unclear[0].Message, "truncated word")
	assert.Contains(t, unclear[1].Message, "different guidance on ios")
	assert.Equal(t, diag.Warn, unclear[0].Severity)
}
