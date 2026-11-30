// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package lint

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLegacyPrimerBodyDrift(t *testing.T) {
	const body = "~~~md\n- ❌ Same wrong ✅ fenced example\n~~~\n\n" +
		"- ❌ Same wrong\n  ✅ Right in the body **Reference** somewhere · **Why** wraps\n  over two lines.\n\n" +
		"- ❌ Another wrong\n  - ✅ The same right **Why** the same why\n\n" +
		"- ❌ Unrelated ✅ An unrelated example.\n- ❌ No matching answer.\n"
	m := clean()
	m["docs/design/primers/ios.md"] = []byte("---\nplatform: ios\nlines:\n" +
		"  - {id: first, wrong: Same wrong, right: A different right, why: A different why}\n" +
		"  - {id: another, wrong: Another wrong, right: The same right, why: the same why}\n---\n" + body)
	res := lintFS(t, m)
	got := only(res, primerLineDrift)
	require.Len(t, got, 1)
	assert.Equal(t, "lines.first", got[0].Path)
	assert.Equal(t, 11, got[0].Line)
	assert.Contains(t, got[0].Message, "right and why")
	assert.Equal(t, 2, row(t, res, primerLineDrift).Examined)
}

func TestLegacyPrimerPairs(t *testing.T) {
	got := legacyPrimerPairs("- ❌ Multi\n  line\n  ✅ Use the right fix. **Why** This helps.\n" +
		"- ❌ Second ✅ Next\n- ❌ Third\n" +
		"  ✅ Next **Why** Maybe. · **Reference** Elsewhere.\n")
	assert.Equal(t, []legacyPrimerPair{
		{wrong: "Multi line", right: "Use the right fix.", why: "This helps.", offset: 0},
		{wrong: "Second", right: "Next", offset: 3},
		{wrong: "Third", right: "Next", why: "Maybe.", offset: 4},
	}, got)
}

func TestLegacyPrimerPairWithNestedFence(t *testing.T) {
	got := legacyPrimerPairs("- ❌ First ✅ Right\n" +
		"  ~~~md\n  - ❌ First ✅ Example only\n  ~~~\n" +
		"- ❌ Second ✅ Next\n")
	assert.Equal(t, []legacyPrimerPair{
		{wrong: "First", right: "Right", offset: 0},
		{wrong: "Second", right: "Next", offset: 4},
	}, got)
}
