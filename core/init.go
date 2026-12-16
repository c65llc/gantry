// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package core

import (
	"errors"
	"fmt"

	"github.com/c65llc/gantry/internal/profile"
	"github.com/c65llc/gantry/internal/project"
	"github.com/c65llc/gantry/internal/scaffold"
)

// ErrInitProfile means Init received a profile name it does not know. Test with errors.Is.
var ErrInitProfile = errors.New("unknown profile")

// InitProfiles are the profile names Init accepts, as gantry init --profile takes them.
var InitProfiles = profile.Names

// Init returns the files gantry init --profile writes into an empty folder:
// gantry.yaml, a .gitkeep per kind of record, .gitattributes and the
// generated pages. It touches no filesystem. An empty profile is "minimal".
// An unknown name returns no files and wraps ErrInitProfile. The caller picks
// the folder and refuses one that already holds files before writing.
//
// Example: files, err := core.Init("reference")
func Init(profileName string) (Files, error) {
	if profileName == "" {
		profileName = "minimal"
	}
	src, err := profile.Get(profileName)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInitProfile, err)
	}
	memory := project.MemFS{}
	files, err := scaffold.Init(memory, src)
	if err != nil {
		return nil, fmt.Errorf("could not create the project: %w", err)
	}
	for _, f := range files {
		memory[f.Name] = f.Data
	}
	pages, err := scaffold.InitPages(memory)
	if err != nil {
		return nil, fmt.Errorf("could not create the project: %w", err)
	}
	for _, f := range pages {
		memory[f.Name] = f.Data
	}
	out := make(Files, len(memory))
	for name, data := range memory {
		out[name] = string(data)
	}
	return out, nil
}
