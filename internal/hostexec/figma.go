// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package hostexec

import "os"

// FigmaToken reads the current host credential for authenticated Figma API
// requests. The caller passes it directly to the client without logging it.
func FigmaToken() string { return os.Getenv("FIGMA_TOKEN") }
