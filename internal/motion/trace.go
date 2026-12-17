// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Package motion holds the pure logic for motion evidence: the trace format
// a test writes when it measures the animations an interaction plays, and
// the CSS easing functions those animations name. It touches no files.
package motion

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

// TraceVersion is the trace format version this Gantry reads and writes.
const TraceVersion = 1

// TraceMIME is the media type a trace is recorded under.
const TraceMIME = "application/json"

// Trace is one measured interaction: whether reduced motion was on, what
// was on screen (Starboard's screen ID and state, when the test knows
// them), and every animation the interaction played.
type Trace struct {
	Version       int         `json:"version"`
	ReducedMotion bool        `json:"reducedMotion"`
	Screen        string      `json:"screen,omitempty"`
	State         string      `json:"state,omitempty"`
	Animations    []Animation `json:"animations"`
}

// Animation is one observed animation. Target is what the test saw, for
// people; Region and Token are what the build says it is (a Starboard
// region, an Airframe transition token), when it says. Type is transition
// or animation, and Property the CSS property or animation name. Duration
// and Delay are milliseconds; Easing is a CSS easing function.
type Animation struct {
	Target   string   `json:"target"`
	Region   string   `json:"region,omitempty"`
	Token    string   `json:"token,omitempty"`
	Type     string   `json:"type,omitempty"`
	Property string   `json:"property,omitempty"`
	Duration *float64 `json:"duration"`
	Delay    *float64 `json:"delay"`
	Easing   string   `json:"easing"`
}

// ParseTrace reads a version 1 trace. Unknown keys, a missing version or
// animations list, and an animation without a target, duration, delay or
// a CSS easing function are refused, every problem in one error.
func ParseTrace(data []byte) (Trace, error) {
	dec := json.NewDecoder(bytes.NewReader(bytes.TrimPrefix(data, []byte("\xEF\xBB\xBF"))))
	dec.DisallowUnknownFields()
	var raw struct {
		Version    *int         `json:"version"`
		Reduced    bool         `json:"reducedMotion"`
		Screen     string       `json:"screen"`
		State      string       `json:"state"`
		Animations *[]Animation `json:"animations"`
	}
	if err := dec.Decode(&raw); err != nil {
		return Trace{}, fmt.Errorf("not a trace: %v", err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return Trace{}, errors.New("not a trace: unexpected data after the JSON object")
	}
	var bad []string
	switch {
	case raw.Version == nil:
		bad = append(bad, "version is missing (it is 1)")
	case *raw.Version != TraceVersion:
		bad = append(bad, fmt.Sprintf("version %d is not one this Gantry reads (it reads 1)", *raw.Version))
	}
	if raw.Animations == nil {
		bad = append(bad, "animations is missing (a list, empty when nothing animated)")
	}
	t := Trace{ReducedMotion: raw.Reduced, Screen: raw.Screen, State: raw.State, Animations: []Animation{}}
	if raw.Version != nil {
		t.Version = *raw.Version
	}
	if raw.Animations != nil {
		t.Animations = *raw.Animations
	}
	for i, a := range t.Animations {
		at := fmt.Sprintf("animations[%d]", i)
		if strings.TrimSpace(a.Target) == "" {
			bad = append(bad, at+".target is missing")
		}
		bad = append(bad, checkMillis(at+".duration", a.Duration)...)
		bad = append(bad, checkMillis(at+".delay", a.Delay)...)
		if a.Type != "" && a.Type != "transition" && a.Type != "animation" {
			bad = append(bad, fmt.Sprintf("%s.type is %q, not transition or animation", at, a.Type))
		}
		if _, err := ParseEasing(a.Easing); err != nil {
			bad = append(bad, fmt.Sprintf("%s.easing: %v", at, err))
		}
	}
	if len(bad) > 0 {
		return Trace{}, errors.New("not a valid trace: " + strings.Join(bad, "; "))
	}
	return t, nil
}

func checkMillis(at string, v *float64) []string {
	switch {
	case v == nil:
		return []string{at + " is missing (milliseconds)"}
	case *v < 0:
		return []string{fmt.Sprintf("%s is %v, not a number of milliseconds of at least 0", at, *v)}
	}
	return nil
}
