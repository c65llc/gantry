// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package lint

import (
	"fmt"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/c65llc/gantry/internal/diag"
	"github.com/c65llc/gantry/internal/frontmatter"
	"github.com/c65llc/gantry/internal/mdlinks"
	"github.com/c65llc/gantry/internal/project"
	"github.com/c65llc/gantry/internal/yamlschema"
)

const linkUnresolved = "link-unresolved"

func ruleLinkUnresolved(p *project.Project, ctx *Context) ([]diag.Diagnostic, int) {
	scan := linkScan{project: p, ctx: ctx, content: path.Clean(p.Config.Content)}
	for _, file := range slices.Sorted(maps.Keys(p.Sources)) {
		if path.Ext(file) == ".md" {
			scan.record(file, p.Sources[file])
		}
	}
	for _, file := range slices.Sorted(maps.Keys(ctx.Generated)) {
		scan.markdown(file, "", string(ctx.Generated[file]), 1)
	}
	return scan.findings, scan.examined
}

type linkScan struct {
	project  *project.Project
	ctx      *Context
	content  string
	findings []diag.Diagnostic
	examined int
}

func (s *linkScan) record(file string, source []byte) {
	root, body, line, err := frontmatter.Split(source)
	if err != nil {
		return // the loader already reports malformed Markdown records
	}
	var front map[string]any
	if err := root.Decode(&front); err == nil {
		lines := yamlschema.Lines(root)
		for _, key := range slices.Sorted(maps.Keys(front)) {
			walkStrings(key, front[key], func(field, text string) {
				s.markdown(file, field, text, lines[field])
			})
		}
	}
	s.markdown(file, "", string(body), line)
}

func (s *linkScan) markdown(file, field, text string, line int) {
	previous := 0
	for _, d := range mdlinks.Find(text) {
		raw := text[d.Start:d.End]
		target, relative := mdlinks.Resolve(raw, file)
		if !relative {
			continue
		}
		s.examined++
		at := field
		if field == "" {
			line += strings.Count(text[previous:d.Start], "\n")
			previous = d.Start
			at = raw
		}
		if !s.exists(target) {
			issue := finding(linkUnresolved, file, at, line, fmt.Sprintf("relative link points to %s, which does not exist in the project", target))
			issue.Subject = target
			s.findings = append(s.findings, issue)
		}
	}
}

func (s *linkScan) exists(target string) bool {
	if _, generated := s.ctx.Generated[target]; generated {
		return true
	}
	if !fs.ValidPath(target) {
		return false
	}
	if _, err := fs.Stat(s.project.FS, target); err == nil {
		return true
	}
	if s.ctx.LinkPaths != nil {
		return s.ctx.LinkPaths[target]
	}
	outsideContent := s.content != "." && !strings.HasPrefix(target, s.content+"/") && target != s.content
	blob := strings.HasPrefix(target, path.Join(s.content, "evidence/blobs")+"/")
	return s.ctx.ScopedFiles && (outsideContent || blob)
}
