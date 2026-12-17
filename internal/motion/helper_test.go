// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package motion

import (
	"fmt"
	"strings"
	"testing"
)

func TestHelperShouldWriteTheTraceVersionItIsReadAs(t *testing.T) {
	want := fmt.Sprintf("export const TRACE_VERSION = %d;", TraceVersion)
	if !strings.Contains(Helper, want) {
		t.Errorf("gantry-motion.mjs does not declare %q", want)
	}
	wantType := fmt.Sprintf("export declare const TRACE_VERSION: %d;", TraceVersion)
	if !strings.Contains(HelperTypes, wantType) {
		t.Errorf("gantry-motion.d.mts does not declare %q", wantType)
	}
	if !strings.Contains(HelperTypes, "export declare function traceMotion(") {
		t.Error("gantry-motion.d.mts does not declare traceMotion")
	}
}
