// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

//go:build windows

package hostexec

import (
	"os/exec"
	"strconv"
	"syscall"
)

// gateCommand is cmd /C run, in a new process group.
func gateCommand(run string) *exec.Cmd {
	cmd := exec.Command("cmd") //nolint:gosec // G204: running the project's own gate command is the point
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CmdLine:       windowsCmdLine(run),
		CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP,
	}
	return cmd
}

// killGate kills the gate and the processes it started: taskkill /T walks
// the process tree.
func killGate(cmd *exec.Cmd) {
	_ = exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(cmd.Process.Pid)).Run()
	_ = cmd.Process.Kill()
}
