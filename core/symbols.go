// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package core

import "github.com/c65llc/gantry/internal/symbols"

// Symbol is one test declared in a test file: Name is the symbol a ruling
// assertion or a defect owe names it by, fully scoped (a Swift test in
// class T is T.testX, a describe block's test is "suite › test"), and Line
// is the 0-based line its name is on.
type Symbol struct {
	Name string `json:"name"`
	// Bare is the test's own name, without its scope: what an assertion may
	// name it by when it names no scope. It is exact where Name cannot be
	// split (a Kotlin name with a dot in backticks, a title with " › ").
	Bare string `json:"bare"`
	Line int    `json:"line"`
}

// Symbols returns the tests declared in text, the contents of the test
// file at path, so an editor can place what names them. platform is the
// platform whose test globs matched path; an empty one, a file no
// platform's globs claim, gives []. The declarations are found exactly as
// lint's symbol index finds them, with the matcher of path's language (by
// extension: .swift, .kt, .ts, .tsx, .js, .cs or .rs), so a name here is a
// name an assertion on that platform resolves to. An extension no language
// claims, a text over 2 MiB, or one that is not valid UTF-8 gives [], as
// lint skips that file. It never fails.
func Symbols(path, text, platform string) []Symbol {
	out := []Symbol{}
	if platform == "" {
		return out
	}
	for _, d := range symbols.Declarations(path, text) {
		out = append(out, Symbol{Name: d.Name, Bare: d.Bare, Line: d.Line})
	}
	return out
}
