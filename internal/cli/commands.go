// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package cli

import (
	"fmt"

	"github.com/c65llc/gantry/internal/version"
)

// Commands is every command, in the order the usage lists them. Each later
// command is appended here and given a handler below.
var Commands = []Command{
	{
		Name:    "version",
		Summary: "Print gantry's version.",
	},
}

// handlers run each command by name.
var handlers = map[string]func(*invocation) int{
	"version": runVersion,
}

func runVersion(inv *invocation) int {
	if !inv.noArgs() {
		return ExitUsage
	}
	_, _ = fmt.Fprintf(inv.stdout, "gantry %s\n", version.String())
	return ExitOK
}
