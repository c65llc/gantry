// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Package frontmatter splits a Markdown record into its YAML front matter and
// its body.
package frontmatter

import (
	"bytes"

	"go.yaml.in/yaml/v3"

	"github.com/c65llc/gantry/internal/yamlschema"
)

// Error is a front matter that cannot be read. Rule is the lint rule that
// reports it: frontmatter-invalid for a missing, unclosed or non-mapping
// block, yaml-syntax for YAML that does not parse. Line is the file's line.
type Error struct {
	Rule string
	Line int
	Msg  string
}

func (e *Error) Error() string { return e.Msg }

// Split reads src as a Markdown file that starts with a "---" fence, the YAML
// front matter and a closing "---" fence. It strips a leading BOM and turns
// CRLF into LF. The returned node is the front matter's root mapping, with
// every line number already the file's own. Body is everything after the
// closing fence, and line is the file's line on which the body starts.
// Failures are an *Error.
func Split(src []byte) (yamlNode *yaml.Node, body []byte, line int, err error) {
	text := bytes.ReplaceAll(bytes.TrimPrefix(src, []byte("\xef\xbb\xbf")), []byte("\r\n"), []byte("\n"))
	rest, ok := fenceLine(text)
	if !ok {
		return nil, nil, 0, &Error{"frontmatter-invalid", 1, "front matter is missing: the file must start with ---"}
	}
	var yamlText []byte
	n := 1 // lines consumed so far, counting the opening fence
	for {
		l, next, more := nextLine(rest)
		if _, isFence := fenceLine(l); isFence {
			body, line = next, n+2
			break
		}
		if !more {
			return nil, nil, 0, &Error{"frontmatter-invalid", 1, "front matter opened on line 1 is never closed with ---"}
		}
		yamlText = append(yamlText, l...)
		yamlText = append(yamlText, '\n')
		rest, n = next, n+1
	}
	var root yaml.Node
	if err := yaml.Unmarshal(yamlText, &root); err != nil {
		return nil, nil, 0, &Error{"yaml-syntax", yamlschema.Line(err) + 1, yamlschema.Message(err)}
	}
	node := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map", Line: 2}
	if root.Kind == yaml.DocumentNode && len(root.Content) > 0 {
		node = root.Content[0]
		yamlschema.Shift(node, 1)
	}
	if node.Kind != yaml.MappingNode {
		return nil, nil, 0, &Error{"frontmatter-invalid", node.Line, "front matter must be a mapping of keys to values"}
	}
	return node, body, line, nil
}

// fenceLine reports whether l (which may run on past its first line) starts
// with a line that is exactly "---", ignoring trailing blanks, and returns
// what follows that line.
func fenceLine(l []byte) (rest []byte, ok bool) {
	first, rest, _ := nextLine(l)
	return rest, bytes.Equal(bytes.TrimRight(first, " \t"), []byte("---"))
}

// nextLine splits b at its first newline. more is false when b held no
// newline: it was the last, unterminated line.
func nextLine(b []byte) (line, rest []byte, more bool) {
	i := bytes.IndexByte(b, '\n')
	if i < 0 {
		return b, nil, false
	}
	return b[:i], b[i+1:], true
}
