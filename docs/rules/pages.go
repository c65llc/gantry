// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Package rulepages embeds the rule documentation pages, so that `gantry
// explain <rule>` can print the page that gantry.c65llc.com/rules/<id>/
// serves.
package rulepages

import "embed"

// FS holds one <rule-id>.md page for every rule and CLI finding.
//
//go:embed *.md
var FS embed.FS

// Page returns the Markdown of the page for the rule with the given ID.
func Page(id string) ([]byte, bool) {
	data, err := FS.ReadFile(id + ".md")
	return data, err == nil
}
