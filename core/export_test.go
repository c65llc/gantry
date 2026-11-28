// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package core

// PlainForTest exposes plain to the external tests.
func PlainForTest(v any) any { return plain(v) }
