// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package profile

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/c65llc/gantry/internal/config"
)

func TestProfilesLoadClean(t *testing.T) {
	for _, name := range Names {
		data, err := Get(name)
		require.NoError(t, err, name)
		cfg, ds := config.Load(data)
		require.Empty(t, ds, name)
		require.NotNil(t, cfg, name)
		assert.Len(t, cfg.Classes, 7, name)
		assert.Len(t, cfg.ClassOrder, 7, name)
	}
}

func TestReferenceProfile(t *testing.T) {
	data, err := Get("reference")
	require.NoError(t, err)
	cfg, ds := config.Load(data)
	require.Empty(t, ds)
	assert.Equal(t, []string{"web", "macos", "ios", "android", "windows"}, cfg.PlatformOrder)
	require.NotNil(t, cfg.Core)
	assert.Len(t, cfg.Apps, 6)
	assert.Subset(t, cfg.RequiredRulingFields, []string{"box", "states", "touch", "dark-edge", "tokens"})
	assert.Equal(t, config.IDFormat{Prefix: "D-", Width: 3}, cfg.DefectID)
	assert.Equal(t, "docs/design", cfg.Content)
	assert.Equal(t, []string{"pattern-has-row"}, cfg.Gates["chrome"].Checks)
}

func TestMinimalProfile(t *testing.T) {
	data, err := Get("minimal")
	require.NoError(t, err)
	cfg, ds := config.Load(data)
	require.Empty(t, ds)
	assert.Equal(t, []string{"web", "ios", "android"}, cfg.PlatformOrder)
	assert.Nil(t, cfg.Core)
	assert.Empty(t, cfg.Apps)
	assert.Equal(t, []string{"noun", "owner", "cells", "assertion"}, cfg.RequiredRulingFields)
}

func TestGetReturnsACopy(t *testing.T) {
	data, err := Get("minimal")
	require.NoError(t, err)
	data[0] = 'X'
	again, err := Get("minimal")
	require.NoError(t, err)
	assert.Equal(t, byte('#'), again[0])
}

func TestGetUnknown(t *testing.T) {
	_, err := Get("nope")
	require.Error(t, err)
	assert.Contains(t, err.Error(), `unknown profile "nope"`)
	assert.Contains(t, err.Error(), "reference, minimal")
}
