// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package reviewcomments

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestRedactorPreservesDisplayNamesAndRemovesKnownAuthorAddresses(t *testing.T) {
	redactor := NewRedactor([]Profile{
		{DisplayName: "First first@example.invalid", Email: "first@example.invalid"},
		{DisplayName: "Second", Email: "_second@example.invalid"},
		{DisplayName: "O'Connor", Email: "o'connor@example.invalid"},
		{DisplayName: "José", Email: "josé@example.invalid"},
	})
	require.Equal(t, "First", redactor.Name("  First first@example.invalid  ", "Reviewer"))
	require.Equal(t, "Reviewer", redactor.Name("o'connor@example.invalid", "Reviewer"))
	text := redactor.Text("**FIRST@example.invalid** and _second@example.invalid; keep second@example.invalid and otherfirst@example.invalid; o'connor@example.invalid and JOSÉ@example.invalid")
	for _, email := range []string{"FIRST@example.invalid", "_second@example.invalid", "o'connor@example.invalid", "JOSÉ@example.invalid"} {
		require.NotContains(t, text, email)
	}
	require.Contains(t, text, "keep second@example.invalid and otherfirst@example.invalid")
	require.Equal(t, 4, strings.Count(text, "[email removed]"))
}

func TestReviewTagTitleAndChronologicalOrder(t *testing.T) {
	selector, err := Tag("")
	require.NoError(t, err)
	require.True(t, selector.MatchString("Review (#GANTRY)"))
	require.False(t, selector.MatchString("Review #gantryish"))
	_, err = Tag("#review team")
	require.Error(t, err)
	require.Equal(t, "Review", Title("\n  Review\nFollow-up"))
	a := Comment{ID: "a", CreatedAt: time.Unix(2, 0)}
	b := Comment{ID: "b", CreatedAt: a.CreatedAt}
	require.Negative(t, Compare(a, b))
	b.CreatedAt = time.Unix(1, 0)
	require.Positive(t, Compare(a, b))
}
