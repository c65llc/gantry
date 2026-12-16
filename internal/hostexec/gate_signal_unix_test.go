// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

//go:build !windows

package hostexec

import (
	"os"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/c65llc/gantry/internal/config"
)

// The desktop app's run timeout sends SIGTERM to gantry's process group; the
// gate runs in a group of its own, so RunGate must kill it before gantry ends.
func TestRunGateKillsTheGateWhenGantryIsTerminated(t *testing.T) {
	var got os.Signal
	original := reraise
	reraise = func(s os.Signal) { got = s }
	t.Cleanup(func() { reraise = original })
	go func() {
		time.Sleep(300 * time.Millisecond)
		_ = syscall.Kill(os.Getpid(), syscall.SIGTERM)
	}()
	start := time.Now()
	_, exit, err := RunGate(t.TempDir(), config.Gate{Run: "sleep 5 & sleep 5; echo done"})
	assert.ErrorIs(t, err, ErrInterrupted)
	assert.Equal(t, -1, exit)
	assert.Equal(t, syscall.SIGTERM, got)
	// The whole group was killed: the background sleep did not hold the pipe open.
	assert.Less(t, time.Since(start), 300*time.Millisecond+killDelay*9/10)
}
