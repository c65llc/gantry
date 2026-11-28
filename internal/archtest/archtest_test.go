// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Package archtest holds architecture tests: rules about how the module's
// packages may depend on each other, checked by parsing the source and by
// go list -deps.
package archtest

import (
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// forbiddenImports may appear only in the allowlisted packages, the ones
// that touch the operating system.
var forbiddenImports = map[string]bool{
	"os":      true,
	"os/exec": true,
}

// allowed are the packages, relative to internal/, that may import os or
// os/exec: osfs reads and writes files, hostexec runs git and gate commands.
var allowed = []string{"osfs", "hostexec"}

// coreDir is the public core package, which compiles to js/wasm and so may
// not touch the OS either.
var coreDir = filepath.Join("..", "..", "core")

// wasmDir is the WebAssembly command, which runs in a browser: it has no
// OS to touch.
var wasmDir = filepath.Join("..", "..", "cmd", "gantry-wasm")

// TestNoOSImports fails if any non-test Go file under internal/, other than
// the allowlisted packages, or under core/ or cmd/gantry-wasm/ imports os or
// os/exec. Build tags are ignored, so the js/wasm-only main is checked.
func TestNoOSImports(t *testing.T) {
	for _, dir := range []string{"..", coreDir, wasmDir} {
		checkNoOSImports(t, dir)
	}
}

// TestCoreDirExists guards the walk above against passing vacuously if
// core/ or cmd/gantry-wasm/ is ever moved.
func TestCoreDirExists(t *testing.T) {
	if _, err := os.Stat(filepath.Join(coreDir, "core.go")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(wasmDir, "main.go")); err != nil {
		t.Fatal(err)
	}
}

// isAllowed reports whether path is one of the allowlisted directories.
func isAllowed(root, path string) bool {
	for _, a := range allowed {
		if filepath.Clean(path) == filepath.Clean(filepath.Join(root, a)) {
			return true
		}
	}
	return false
}

// checkNoOSImports walks root for non-test Go files that import a
// forbidden package, skipping the allowlisted directories.
func checkNoOSImports(t *testing.T, root string) {
	t.Helper()
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if isAllowed(root, path) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, imp := range file.Imports {
			p, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				return err
			}
			if forbiddenImports[p] {
				t.Errorf("%s imports %q; only internal/osfs and internal/hostexec may touch the OS", filepath.ToSlash(path), p)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walking %s: %v", root, err)
	}
}

// TestInternalDirExists guards the walk above against passing vacuously if
// the test is ever moved and ".." no longer names internal/.
func TestInternalDirExists(t *testing.T) {
	abs, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(abs) != "internal" {
		t.Fatalf("archtest must live directly under internal/, found parent %s", abs)
	}
	if _, err := os.Stat(abs); err != nil {
		t.Fatal(err)
	}
}
