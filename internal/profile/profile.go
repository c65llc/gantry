// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Package profile holds the starting gantry.yaml files `gantry init` writes.
package profile

import (
	"bytes"
	"embed"
	"fmt"
	"strings"
)

// Names are the profiles Get knows, sorted.
var Names = []string{"reference", "minimal"}

//go:embed reference.yaml minimal.yaml
var files embed.FS

// Get returns a copy of the named profile's gantry.yaml.
func Get(name string) ([]byte, error) {
	data, err := files.ReadFile(name + ".yaml")
	if err != nil {
		return nil, fmt.Errorf("unknown profile %q; choose one of %s", name, strings.Join(Names, ", "))
	}
	return bytes.Clone(data), nil
}
