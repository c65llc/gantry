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
	"github.com/c65llc/gantry/internal/mdlinks"
	"github.com/c65llc/gantry/internal/project"
)

const linkUnresolved = "link-unresolved"

func ruleLinkUnresolved(p *project.Project, ctx *Context) ([]diag.Diagnostic, int) {
	var out []diag.Diagnostic
	examined := 0
	content := path.Clean(p.Config.Content)
	for _, files := range []map[string][]byte{p.Sources, ctx.Generated} {
		for _, file := range slices.Sorted(maps.Keys(files)) {
			if path.Ext(file) != ".md" {
				continue
			}
			text := string(files[file])
			line, previous := 1, 0
			for _, d := range mdlinks.Find(text) {
				raw := text[d.Start:d.End]
				target, relative := mdlinks.Resolve(raw, file)
				if !relative {
					continue
				}
				examined++
				line += strings.Count(text[previous:d.Start], "\n")
				previous = d.Start
				if _, generated := ctx.Generated[target]; generated {
					continue
				}
				if fs.ValidPath(target) {
					if _, err := fs.Stat(p.FS, target); err == nil {
						continue
					}
					if ctx.ScopedFiles && content != "." && !strings.HasPrefix(target, content+"/") && target != content {
						continue
					}
					if ctx.ScopedFiles && strings.HasPrefix(target, path.Join(content, "evidence/blobs")+"/") {
						continue
					}
				}
				out = append(out, finding(linkUnresolved, file, raw, line, fmt.Sprintf("relative link points to %s, which does not exist in the project", target)))
			}
		}
	}
	return out, examined
}
