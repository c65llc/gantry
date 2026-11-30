// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package lint

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRelativeLinkLint(t *testing.T) {
	m := clean()
	m["docs/design/rulings/tab-bar.md"] = append(m["docs/design/rulings/tab-bar.md"],
		[]byte("\n[good](../../notes/good.md#idea) [bad](../../notes/bad.md) [page](../generated/ledger.md)\n"+
			"[outside](../../../../escape.md)\n")...)
	m["docs/notes/good.md"] = []byte("Good.")
	p, ds := load(t, m)
	generated := map[string][]byte{
		"docs/design/generated/ledger.md": []byte("[bad](../../notes/bad.md) [good](../../notes/good.md)"),
	}
	got := only(Run(p, ds, Options{Generated: generated}), linkUnresolved)
	require.Len(t, got, 3)
	assert.Equal(t, "docs/design/generated/ledger.md", got[0].File)
	assert.Contains(t, got[1].Message, "docs/notes/bad.md")
	assert.Equal(t, 14, got[1].Line)
	assert.Contains(t, got[2].Message, "../escape.md")
	scoped := only(Run(p, ds, Options{Generated: generated, ScopedFiles: true}), linkUnresolved)
	require.Len(t, scoped, 1)
	assert.Contains(t, scoped[0].Message, "../escape.md")
}
