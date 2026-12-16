// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package hostexec

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"time"

	"github.com/c65llc/gantry/internal/config"
	"github.com/c65llc/gantry/internal/gate"
)

// ErrTimeout is returned by RunGate when the gate outlived its timeout and
// its process group was killed. It is gate's, so gate can judge a timeout
// without importing hostexec, which does not build for the browser.
var ErrTimeout = gate.ErrTimeout

// killDelay bounds how long RunGate waits for a killed gate's output pipes
// to close.
const killDelay = time.Second

// RunGate runs the gate's command through the host shell (sh -c, or cmd /C on
// Windows) with dir as its working directory, and returns what it printed on
// stdout and its exit status. Its stderr passes through to this process's, so
// a gate's own diagnostics stay visible. A gate that outlives g.Timeout (when
// positive) has its whole process group killed and RunGate returns
// ErrTimeout. A gate that exits non-zero is not an error: the status is
// returned for the caller to judge. An error means it could not be run.
func RunGate(dir string, g config.Gate) (stdout []byte, exit int, err error) {
	cmd := gateCommand(g.Run)
	cmd.Dir = dir
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, os.Stderr
	cmd.WaitDelay = killDelay
	if err := cmd.Start(); err != nil {
		return nil, 0, fmt.Errorf("running gate: %w", err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	var expired <-chan time.Time
	if g.Timeout > 0 {
		timer := time.NewTimer(g.Timeout)
		defer timer.Stop()
		expired = timer.C
	}
	select {
	case err = <-done:
	case <-expired:
		killGate(cmd)
		<-done //nolint:errcheck // the kill makes Wait return an error that says only that
		return out.Bytes(), -1, ErrTimeout
	}
	var ee *exec.ExitError
	switch {
	case err == nil:
		return out.Bytes(), 0, nil
	case errors.As(err, &ee):
		return out.Bytes(), ee.ExitCode(), nil
	default:
		return out.Bytes(), 0, fmt.Errorf("running gate: %w", err)
	}
}

// windowsCmdLine is the full command line Windows starts a gate with: Go uses
// SysProcAttr.CmdLine verbatim, so it must begin with the program.
func windowsCmdLine(run string) string { return "cmd /C " + run }
