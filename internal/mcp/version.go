// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package mcp

import (
	"crypto/sha256"
	"encoding/hex"

	"github.com/c65llc/gantry/internal/project"
)

// A record version is a content hash of the file that holds a record: a
// ruling, defect, pass or primer file, or the evidence manifest for a
// frame. The read tools return it as recordVersion, and the write tools
// will take it back as baseVersion, so an edit made on a stale read is
// refused instead of overwriting someone else's change.

// hash is the version of text: "sha256:" and its hex SHA-256.
func hash(text []byte) string {
	sum := sha256.Sum256(text)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// recordVersion is the version of the project file named file, or "" when
// the project did not read it.
func recordVersion(p *project.Project, file string) string {
	src := p.Source(file) // a base ruling's, from the base
	if src == nil {
		return ""
	}
	return hash(src)
}
