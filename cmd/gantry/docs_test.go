// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v3"

	rulepages "github.com/c65llc/gantry/docs/rules"
	"github.com/c65llc/gantry/internal/lint"
)

// documented is every finding ID that needs a page: the registered rules and
// the findings the CLI reports itself.
func documented() []lint.Rule {
	return append(lint.Rules(), lint.CLIFindings...)
}

func rulesDir() string { return filepath.Join("..", "..", "docs", "rules") }

func TestEveryRuleHasAPage(t *testing.T) {
	entries, err := os.ReadDir(rulesDir())
	require.NoError(t, err)
	var stems []string
	for _, e := range entries {
		if s, ok := strings.CutSuffix(e.Name(), ".md"); ok {
			stems = append(stems, s)
		}
	}
	var ids []string
	for _, r := range documented() {
		ids = append(ids, r.ID)
	}
	slices.Sort(stems)
	slices.Sort(ids)
	assert.Equal(t, ids, stems, "docs/rules/*.md and the rule IDs must match, both ways")
}

type pageFront struct {
	ID      string `yaml:"id"`
	Rung    string `yaml:"rung"`
	Kind    string `yaml:"kind"`
	Default string `yaml:"default"`
}

// splitPage returns a page's front matter and body.
func splitPage(t *testing.T, name string, data []byte) (pageFront, string) {
	t.Helper()
	rest, ok := strings.CutPrefix(string(data), "---\n")
	require.True(t, ok, name)
	fm, body, ok := strings.Cut(rest, "\n---\n")
	require.True(t, ok, name)
	var f pageFront
	require.NoError(t, yaml.Unmarshal([]byte(fm), &f), name)
	return f, body
}

func TestRulePageMatchesRegistry(t *testing.T) {
	for _, r := range documented() {
		data, err := os.ReadFile(filepath.Join(rulesDir(), r.ID+".md")) //nolint:gosec // a fixed docs path
		require.NoError(t, err, r.ID)
		f, body := splitPage(t, r.ID, data)
		assert.Equal(t, r.ID, f.ID, r.ID)
		assert.Equal(t, string(r.Rung), f.Rung, r.ID)
		assert.Equal(t, r.Kind(), f.Kind, r.ID)
		assert.Equal(t, string(r.Default), f.Default, r.ID)

		// The sections, in order, each present once.
		last := -1
		for _, h := range []string{"## What it catches", "## Why", "## Fix", "## Example"} {
			assert.Equal(t, 1, strings.Count(body, "\n"+h+"\n")+boolInt(strings.HasPrefix(body, h+"\n")), "%s: %s", r.ID, h)
			i := strings.Index(body, h)
			assert.Greater(t, i, last, "%s: %s out of order", r.ID, h)
			last = i
		}
	}
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func TestEmbeddedPagesAreThePagesOnDisk(t *testing.T) {
	for _, r := range documented() {
		disk, err := os.ReadFile(filepath.Join(rulesDir(), r.ID+".md")) //nolint:gosec // a fixed docs path
		require.NoError(t, err, r.ID)
		got, ok := rulepages.Page(r.ID)
		require.True(t, ok, r.ID)
		assert.Equal(t, string(disk), string(got), r.ID)
	}
	_, ok := rulepages.Page("not-a-rule")
	assert.False(t, ok)
}
