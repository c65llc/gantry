// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package hostexec

import (
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/c65llc/gantry/internal/config"
)

// Gates run under sh -c on Unix and cmd /C on Windows, so a test that writes a
// gate command writes it in that platform's shell.
func TestRunGateCapturesStdoutAndExit(t *testing.T) {
	dir := t.TempDir()
	run := "pwd; echo err >&2; exit 3"
	if runtime.GOOS == "windows" {
		run = "cd & echo err 1>&2 & exit 3"
	}
	out, exit, err := RunGate(dir, config.Gate{Run: run, Timeout: 5 * time.Second})
	require.NoError(t, err)
	assert.Equal(t, 3, exit)
	assert.Contains(t, string(out), filepath.Base(dir), "stdout is the gate's working directory")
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
	// cmd's echo ends lines with CRLF; the gate's bytes are passed through as-is.
	want := "hi\n"
	if runtime.GOOS == "windows" {
		want = "hi\r\n"
	}
	assert.Equal(t, want, string(out))
}

func TestRunGateMissingDir(t *testing.T) {
	_, _, err := RunGate("/nonexistent-gantry-dir", config.Gate{Run: "true", Timeout: time.Second})
	assert.Error(t, err)
}
