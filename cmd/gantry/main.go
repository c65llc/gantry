// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Command gantry keeps an app's design rulings, defects and the evidence
// that backs them: it lints the records and runs the gates that hold them.
package main

import (
	"os"

	"github.com/c65llc/gantry/internal/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
