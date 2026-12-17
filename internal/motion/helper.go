// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package motion

import _ "embed"

// Helper is gantry-motion.mjs, the ES module a web test imports to trace the
// animations an action starts (traceMotion), as `gantry motion-helper`
// prints it. It ships in the binary, not as a package, so that each release
// carries the helper that writes the trace format it reads.
//
//go:embed gantry-motion.mjs
var Helper string

// HelperTypes is gantry-motion.d.mts, the helper's TypeScript declarations,
// as `gantry motion-helper --types` prints them.
//
//go:embed gantry-motion.d.mts
var HelperTypes string
