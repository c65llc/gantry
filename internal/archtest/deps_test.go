// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package archtest

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const module = "github.com/c65llc/gantry"

// pure are the packages that run without an OS, in a browser.
var pure = []string{module + "/core", module + "/cmd/gantry-wasm", module + "/internal/wasmbridge"}

// osPackages are the allowlisted packages that touch the OS.
var osPackages = []string{module + "/internal/osfs", module + "/internal/hostexec"}

// TestPureDepsAvoidOSPackages fails if core, cmd/gantry-wasm or
// internal/wasmbridge depends on internal/osfs or internal/hostexec, even
// through another package: TestNoOSImports sees only direct imports of os,
// and an allowlisted package would bring the OS in with it. It lists
// the dependencies as js/wasm builds them, and core's and the bridge's on
// the host too, so a dependency behind a build tag is not missed.
func TestPureDepsAvoidOSPackages(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	for _, build := range []struct {
		env  []string
		pkgs []string
	}{
		{[]string{"GOOS=js", "GOARCH=wasm"}, pure},
		{nil, []string{pure[0], pure[2]}},
	} {
		deps := goListDeps(t, root, build.env, build.pkgs)
		for _, p := range build.pkgs {
			if !slices.Contains(deps, p) { // not vacuous: the packages were listed
				t.Fatalf("go list -deps %v did not list %s", build.pkgs, p)
			}
		}
		for _, bad := range osPackages {
			if slices.Contains(deps, bad) {
				t.Errorf("%v (env %v) depends on %s; core, cmd/gantry-wasm and internal/wasmbridge may not touch the OS", build.pkgs, build.env, bad)
			}
		}
	}
}

// goListDeps runs go list -deps on pkgs in root with env added and returns
// every package it names.
func goListDeps(t *testing.T, root string, env, pkgs []string) []string {
	t.Helper()
	cmd := exec.Command("go", append([]string{"list", "-deps"}, pkgs...)...) //nolint:gosec // the test's own package list
	cmd.Dir = root
	cmd.Env = append(os.Environ(), env...)
	out, err := cmd.Output()
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			t.Fatalf("go list -deps: %v\n%s", err, ee.Stderr)
		}
		t.Fatalf("go list -deps: %v", err)
	}
	return strings.Fields(string(out))
}
