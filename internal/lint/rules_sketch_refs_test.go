// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package lint

import (
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSketchReferencesResolveCommittedNativeFrameAndReportMissing(t *testing.T) {
	m := clean()
	raw, err := os.ReadFile("../sketchref/testdata/native-197.sketch")
	require.NoError(t, err)
	m["design/review.sketch"] = raw
	m["docs/design/rulings/tab-bar.md"] = []byte(withBody("tab-bar", "Native @sketch:design/review.sketch#Probe%20Frame and @sketch:design/review.sketch#A69A15A6-03F2-5922-8F37-5E1E0FE54BB7.\nMissing @sketch:design/review.sketch#Absent and @sketch:design/no.sketch#Frame.\nBad @sketch:../outside.sketch#Frame.\n"))
	result := lintFS(t, m)
	findings := only(result, "ref-unresolved")
	require.Len(t, findings, 3)
	messages := []string{findings[0].Message, findings[1].Message, findings[2].Message}
	combined := strings.Join(messages, "\n")
	require.Contains(t, combined, "no frame named or identified by")
	require.Contains(t, combined, "design/no.sketch")
	require.Contains(t, combined, "valid path under the project root")
	require.NotContains(t, combined, "Probe%20Frame")
}

func TestSketchReferencesReportUnexaminedWhenHostOnlySuppliesText(t *testing.T) {
	m := clean()
	m["docs/design/rulings/tab-bar.md"] = []byte(withBody("tab-bar", "See @sketch:design/review.sketch#Probe%20Frame and @sketch:../bad.sketch#Frame.\n"))
	p, ds := load(t, m)
	result := Run(p, ds, Options{ScopedFiles: true})
	require.Len(t, only(result, "ref-unresolved"), 1)
	info := only(result, "sibling-unchecked")
	require.Len(t, info, 1)
	require.Contains(t, info[0].Message, "@sketch refs unchecked")
}
