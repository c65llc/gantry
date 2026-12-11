// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package core_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	. "github.com/c65llc/gantry/core" //nolint:revive // the tests read as core's own
	"github.com/c65llc/gantry/internal/project"
)

const pin = "254d15f0c1e2a9b8d7c6e5f4a3b2c1d0e9f8a7b6"

// vendored is a project that extends base suite, which core reads from
// its vendored copy whatever host it runs in (this test binary links the
// CLI, whose own loads read the pin with git), with one base ruling exempt on ios.
func vendored() Files {
	base := map[string][]byte{
		"gantry.yaml":                      []byte("version: 1\nplatforms: {web: {}, ios: {}}\n"),
		"docs/design/rulings/no-accent.md": []byte("---\nid: no-accent\nnoun: No accent\nstatus: proposed\n---\n"),
		"docs/design/rulings/no-footer.md": []byte("---\nid: no-footer\nnoun: No footer\nstatus: proposed\n---\n"),
	}
	f := Files{
		"gantry.yaml": "version: 1\nextends:\n  name: suite\n  repo: https://example.com/suite.git\n  commit: " + pin + "\n" +
			"  exempt:\n    - {ruling: no-footer, platforms: [ios], reason: The system draws it.}\n" +
			"platforms: {web: {}, ios: {}}\n",
		"docs/design/rulings/own.md": "---\nid: own\nnoun: Own\nstatus: proposed\n---\n",
		project.LockFile:             string(project.Lock(&project.BaseInfo{Name: "suite", Repo: "https://example.com/suite.git", Commit: pin, Digest: project.BaseDigest(base)})),
		"unrelated.txt":              "",
	}
	for name, data := range base {
		f[project.VendorPath("suite")+"/"+name] = string(data)
	}
	return f
}

func TestScopeReadsTheVendoredBase(t *testing.T) {
	res, err := Scope(vendored())
	require.NoError(t, err)
	assert.Equal(t, []string{
		".gantry/base/suite/docs/design/rulings/no-accent.md",
		".gantry/base/suite/docs/design/rulings/no-footer.md",
		".gantry/base/suite/gantry.yaml",
		"docs/design/rulings/own.md",
		"gantry.lock.json",
		"gantry.yaml",
	}, res.Read)
}

func TestModelBaseRulings(t *testing.T) {
	m, err := Model(vendored())
	require.NoError(t, err)
	assert.Zero(t, m.LoadErrors)
	require.NotNil(t, m.Config.Extends)
	assert.Equal(t, Extends{Name: "suite", Repo: "https://example.com/suite.git", Commit: pin}, *m.Config.Extends)
	byID := map[string]Ruling{}
	for _, r := range m.Rulings {
		byID[r.ID] = r
	}
	require.Len(t, byID, 3)
	assert.Equal(t, "", byID["own"].Base)
	assert.Equal(t, "suite", byID["no-accent"].Base)
	assert.Equal(t, "extends/suite/docs/design/rulings/no-accent.md", byID["no-accent"].File)
	assert.Equal(t, ".gantry/base/suite/docs/design/rulings/no-accent.md", byID["no-accent"].Source)
	assert.Nil(t, byID["no-accent"].Exempt)
	require.NotNil(t, byID["no-footer"].Exempt)
	assert.Equal(t, Exemption{Platforms: []string{"ios"}, Reason: "The system draws it."}, *byID["no-footer"].Exempt)
}

func TestLintChecksTheVendoredCopy(t *testing.T) {
	f := vendored()
	f[".gantry/base/suite/docs/design/rulings/no-accent.md"] += "Edited.\n"
	res, err := Lint(f, LintOptions{})
	require.NoError(t, err)
	var rules []string
	for _, d := range res.Diagnostics {
		rules = append(rules, d.Rule)
	}
	assert.Contains(t, rules, "extends-vendor-stale")

	// With no copy, the apps cannot read the base.
	f = vendored()
	for name := range f {
		if project.InVendor(name) {
			delete(f, name)
		}
	}
	res, err = Lint(f, LintOptions{})
	require.NoError(t, err)
	rules = nil
	for _, d := range res.Diagnostics {
		rules = append(rules, d.Rule)
	}
	assert.Contains(t, rules, "extends-unsupported")
}

func TestEditRefusesBaseRulings(t *testing.T) {
	_, err := Edit(vendored(), []EditOp{{Op: "amend", Ruling: "no-accent", Summary: "s", Change: "answer", By: "r", Pass: "001", Date: "2026-12-01"}})
	require.ErrorIs(t, err, ErrReadOnly)
	assert.ErrorContains(t, err, `base "suite"`)
	_, err = Edit(vendored(), []EditOp{{Op: "new-ruling", ID: "no-accent", Noun: "N"}})
	assert.ErrorContains(t, err, "extends.overrides")
}
