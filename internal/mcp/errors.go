// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package mcp

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/c65llc/gantry/internal/project"
)

// Error results are not fenced, so their text must never carry project
// content: a defect title, a frame note or a YAML parser's quote of a line
// could hold instructions. Only messages the server wrote, which quote at
// most the caller's own arguments and names gantry.yaml's schema
// constrains (ruling IDs and platforms), reach the model as they are; every
// other error is replaced by a fixed sentence for its kind. The audit line
// keeps the original, for the person reading the log.

// toolError is a message the server wrote for the caller.
type toolError string

func (e toolError) Error() string { return string(e) }

// failf is a toolError.
func failf(format string, args ...any) error { return toolError(fmt.Sprintf(format, args...)) }

// public is the text of err that may go to the model.
func public(err error) string {
	var te toolError
	var he headError
	switch {
	case errors.As(err, &he):
		return "could not read the git commit for the frame"
	case errors.As(err, &te):
		return te.Error()
	case errors.Is(err, project.ErrNoProject):
		return "no gantry.yaml found in the project directory; run `gantry init` there, then restart the server"
	}
	return "the server could not read the project's files; check that the project directory is readable, then retry"
}

// argsError is the text for arguments that do not decode: the argument
// named, never Go's type names.
func argsError(err error) error {
	var typeErr *json.UnmarshalTypeError
	msg := err.Error()
	switch {
	case errors.As(err, &typeErr) && typeErr.Field != "":
		return failf("invalid arguments: %s has the wrong type; tools/list gives each tool's input schema", typeErr.Field)
	case strings.HasPrefix(msg, "json: unknown field "):
		return failf("invalid arguments: unknown argument %s; tools/list gives each tool's input schema", strings.TrimPrefix(msg, "json: unknown field "))
	}
	return failf("invalid arguments: they must be a JSON object; tools/list gives each tool's input schema")
}
