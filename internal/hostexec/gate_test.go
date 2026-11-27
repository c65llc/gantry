// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package hostexec

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/c65llc/gantry/internal/config"
)

func TestRunGateCapturesStdoutAndExit(t *testing.T) {
	dir := t.TempDir()
	out, exit, err := RunGate(dir, config.Gate{Run: "pwd; echo err >&2; exit 3", Timeout: 5 * time.Second})
	require.NoError(t, err)
	assert.Equal(t, 3, exit)
	assert.Contains(t, string(out), "/")
	assert.NotContains(t, string(out), "err")
}

func TestRunGateTimeout(t *testing.T) {
	start := time.Now()
	_, _, err := RunGate(t.TempDir(), config.Gate{Run: "sleep 5", Timeout: 100 * time.Millisecond})
	assert.ErrorIs(t, err, ErrTimeout)
	assert.Less(t, time.Since(start), 2*time.Second)
}

func TestRunGateTimeoutKillsChildren(t *testing.T) {
	start := time.Now()
	_, _, err := RunGate(t.TempDir(), config.Gate{Run: "sleep 5 & sleep 5; echo done", Timeout: 100 * time.Millisecond})
	assert.ErrorIs(t, err, ErrTimeout)
	// Killing only the shell would leave the background sleep holding the
	// stdout pipe until WaitDelay (1s); a group kill returns at once.
	assert.Less(t, time.Since(start), killDelay*9/10)
}

func TestWindowsCmdLineNamesTheProgram(t *testing.T) {
	assert.Equal(t, "cmd /C echo hi", windowsCmdLine("echo hi"))
}

func TestRunGateNoTimeout(t *testing.T) {
	out, exit, err := RunGate(t.TempDir(), config.Gate{Run: "echo hi"})
	require.NoError(t, err)
	assert.Zero(t, exit)
	assert.Equal(t, "hi\n", string(out))
}

func TestRunGateMissingDir(t *testing.T) {
	_, _, err := RunGate("/nonexistent-gantry-dir", config.Gate{Run: "true", Timeout: time.Second})
	assert.Error(t, err)
}
