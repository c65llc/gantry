// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package motion

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
)

// Easing is a CSS easing function as a trace records it. Bezier is its
// cubic-bezier control points (x1, y1, x2, y2) when it has them, which
// Curve says: a keyword is its curve, and linear(…) stops and steps(…)
// have none to compare. Text is the function as written, trimmed.
type Easing struct {
	Text   string
	Bezier [4]float64
	Curve  bool
}

// keywords are the CSS easing keywords that are cubic-bezier curves.
var keywords = map[string][4]float64{
	"linear":      {0, 0, 1, 1},
	"ease":        {0.25, 0.1, 0.25, 1},
	"ease-in":     {0.42, 0, 1, 1},
	"ease-out":    {0, 0, 0.58, 1},
	"ease-in-out": {0.42, 0, 0.58, 1},
}

// ParseEasing reads a CSS easing function: a keyword, cubic-bezier(x1, y1,
// x2, y2) with both x in 0..1, linear(…), steps(…), step-start or step-end.
func ParseEasing(s string) (Easing, error) {
	text := strings.TrimSpace(s)
	lower := strings.ToLower(text)
	if b, ok := keywords[lower]; ok {
		return Easing{Text: text, Bezier: b, Curve: true}, nil
	}
	if lower == "step-start" || lower == "step-end" {
		return Easing{Text: text}, nil
	}
	name, args, ok := function(lower)
	switch {
	case text == "":
		return Easing{}, errors.New("is missing (a CSS easing function, such as cubic-bezier(0.2, 0, 0, 1))")
	case !ok:
		return Easing{}, fmt.Errorf("%q is not a CSS easing function", text)
	case name == "linear":
		if err := linearStops(args); err != nil {
			return Easing{}, fmt.Errorf("%q: %v", text, err)
		}
		return Easing{Text: text}, nil
	case name == "steps":
		if err := stepsArgs(args); err != nil {
			return Easing{}, fmt.Errorf("%q: %v", text, err)
		}
		return Easing{Text: text}, nil
	case name == "cubic-bezier":
		b, err := bezier(args)
		if err != nil {
			return Easing{}, fmt.Errorf("%q: %v", text, err)
		}
		return Easing{Text: text, Bezier: b, Curve: true}, nil
	}
	return Easing{}, fmt.Errorf("%q is not a CSS easing function", text)
}

// function splits name(args) into its name and the text between the
// parentheses.
func function(s string) (name, args string, ok bool) {
	open := strings.IndexByte(s, '(')
	if open <= 0 || !strings.HasSuffix(s, ")") {
		return "", "", false
	}
	return strings.TrimSpace(s[:open]), s[open+1 : len(s)-1], true
}

// bezier reads the four comma-separated numbers of cubic-bezier().
func bezier(args string) ([4]float64, error) {
	parts := strings.Split(args, ",")
	if len(parts) != 4 {
		return [4]float64{}, fmt.Errorf("cubic-bezier takes 4 numbers, not %d", len(parts))
	}
	var b [4]float64
	for i, p := range parts {
		v, err := strconv.ParseFloat(strings.TrimSpace(p), 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			return [4]float64{}, fmt.Errorf("%q is not a number", strings.TrimSpace(p))
		}
		b[i] = v
	}
	if b[0] < 0 || b[0] > 1 || b[2] < 0 || b[2] > 1 {
		return [4]float64{}, errors.New("both x control points must be from 0 to 1")
	}
	return b, nil
}

// linearStops checks linear()'s stops: at least two, each a number with at
// most two percentages after it, as in linear(0, 0.6 20%, 1).
func linearStops(args string) error {
	stops := strings.Split(args, ",")
	if len(stops) < 2 {
		return errors.New("linear() takes at least 2 stops")
	}
	for _, stop := range stops {
		parts := strings.Fields(stop)
		if len(parts) == 0 || len(parts) > 3 || !isNumber(parts[0]) {
			return fmt.Errorf("%q is not a stop (a number, then at most two percentages)", strings.TrimSpace(stop))
		}
		for _, pct := range parts[1:] {
			if !strings.HasSuffix(pct, "%") || !isNumber(strings.TrimSuffix(pct, "%")) {
				return fmt.Errorf("%q is not a stop (a number, then at most two percentages)", strings.TrimSpace(stop))
			}
		}
	}
	return nil
}

// stepPositions are the step positions steps() takes.
var stepPositions = []string{"jump-start", "jump-end", "jump-none", "jump-both", "start", "end"}

// stepsArgs checks steps(): a whole number of steps of at least 1 (2 with
// jump-none), and an optional position.
func stepsArgs(args string) error {
	parts := strings.Split(args, ",")
	if len(parts) > 2 {
		return errors.New("steps() takes a count and at most a position")
	}
	n, err := strconv.Atoi(strings.TrimSpace(parts[0]))
	if err != nil || n < 1 {
		return fmt.Errorf("%q is not a whole number of steps of at least 1", strings.TrimSpace(parts[0]))
	}
	if len(parts) == 2 {
		pos := strings.TrimSpace(parts[1])
		if !slices.Contains(stepPositions, pos) {
			return fmt.Errorf("%q is not a step position (%s)", pos, strings.Join(stepPositions, ", "))
		}
		if pos == "jump-none" && n < 2 {
			return errors.New("steps() with jump-none takes at least 2 steps")
		}
	}
	return nil
}

// isNumber reports whether s is a finite decimal number.
func isNumber(s string) bool {
	v, err := strconv.ParseFloat(s, 64)
	return err == nil && !math.IsNaN(v) && !math.IsInf(v, 0)
}
