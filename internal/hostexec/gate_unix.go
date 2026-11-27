// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

//go:build !windows

package hostexec

import (
	"os/exec"
	"syscall"
)

// gateCommand is sh -c run, started in a process group of its own so a
// timeout can kill everything the gate spawned.
func gateCommand(run string) *exec.Cmd {
	cmd := exec.Command("sh", "-c", run) //nolint:gosec // G204: running the project's own gate command is the point
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	return cmd
}

// killGate kills the gate's whole process group.
func killGate(cmd *exec.Cmd) {
	_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
}
