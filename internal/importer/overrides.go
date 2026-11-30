// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package importer

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"strconv"
	"strings"
)

func applyOverrides(records map[string]Record, sources map[string][]byte, questions []Question, overrides []Override) error {
	pending := map[Question]bool{}
	for _, q := range questions {
		if pending[q] || records[q.File].Fields == nil {
			return fmt.Errorf("invalid or repeated question for %s %s", q.File, q.Field)
		}
		pending[q] = true
	}
	for _, o := range overrides {
		q := Question{File: o.File, Field: o.Field}
		if !pending[q] {
			return fmt.Errorf("override has no unanswered question for %s %s", o.File, o.Field)
		}
		r := records[o.File]
		if strings.TrimSpace(o.Reason) == "" || strings.TrimSpace(o.Quote) == "" ||
			!bytes.Contains(sources[r.Source], []byte(o.Quote)) {
			return fmt.Errorf("override for %s %s needs a reason and a quote from %s", o.File, o.Field, r.Source)
		}
		var value any
		if err := json.Unmarshal(o.Value, &value); err != nil {
			return fmt.Errorf("override for %s %s: %w", o.File, o.Field, err)
		}
		if err := setField(r.Fields, o.Field, value); err != nil {
			return fmt.Errorf("override for %s %s: %w", o.File, o.Field, err)
		}
		delete(pending, q)
	}
	for _, q := range questions {
		if pending[q] {
			return fmt.Errorf("unanswered question for %s %s", q.File, q.Field)
		}
	}
	return nil
}

func setField(fields map[string]any, pointer string, value any) error {
	trimmed, ok := strings.CutPrefix(pointer, "/")
	if !ok || trimmed == "" {
		return fmt.Errorf("field needs a JSON pointer such as /status")
	}
	parts := strings.Split(trimmed, "/")
	var current any = fields
	for i, part := range parts {
		if strings.Contains(strings.ReplaceAll(strings.ReplaceAll(part, "~0", ""), "~1", ""), "~") {
			return fmt.Errorf("invalid JSON pointer escape in %q", part)
		}
		key := strings.ReplaceAll(strings.ReplaceAll(part, "~1", "/"), "~0", "~")
		last := i == len(parts)-1
		switch node := current.(type) {
		case map[string]any:
			if last {
				node[key] = value
				return nil
			}
			current = cloneField(node[key])
			node[key] = current
		case []any:
			idx, err := strconv.Atoi(key)
			if err != nil || idx < 0 || idx >= len(node) || strconv.Itoa(idx) != key {
				return fmt.Errorf("invalid array index %q", key)
			}
			if last {
				node[idx] = value
				return nil
			}
			current = cloneField(node[idx])
			node[idx] = current
		default:
			return fmt.Errorf("parent of %q is not an object or array", key)
		}
	}
	return nil
}

func cloneField(value any) any {
	switch node := value.(type) {
	case map[string]any:
		return maps.Clone(node)
	case []any:
		return append([]any(nil), node...)
	default:
		return node
	}
}
