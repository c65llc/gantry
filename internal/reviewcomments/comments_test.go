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

func TestRedactorRemovesKnownAddressesAfterDelimiters(t *testing.T) {
	redactor := NewRedactor([]Profile{
		{DisplayName: "First", Email: "first@example.invalid"},
		{DisplayName: "Tagged", Email: "team=tagged@example.invalid"},
	})
	for message, want := range map[string]string{
		"email=first@example.invalid":                             "email=[email removed]",
		"https://example.test/?a=1&email=FIRST@example.invalid&b": "https://example.test/?a=1&email=[email removed]&b",
		"https://example.test/users/first@example.invalid":        "https://example.test/users/[email removed]",
		"?to%3Dfirst@example.invalid":                             "?to%3D[email removed]",
		"|first@example.invalid|":                                 "|[email removed]|",
		"to=**first@example.invalid**":                            "to=**[email removed]**",
		"cc=team=tagged@example.invalid":                          "cc=[email removed]",
		"team=tagged@example.invalid":                             "[email removed]",
		// Other people's addresses stay, however like a known one they end.
		"email=other@example.invalid":    "email=other@example.invalid",
		"tagged@example.invalid":         "tagged@example.invalid",
		"not-first@example.invalid":      "not-first@example.invalid",
		"not+first@example.invalid":      "not+first@example.invalid",
		"email=notfirst@example.invalid": "email=notfirst@example.invalid",
	} {
		require.Equal(t, want, redactor.Text(message), message)
	}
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
