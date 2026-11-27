// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package records

import (
	"github.com/c65llc/gantry/internal/diag"
	"github.com/c65llc/gantry/internal/schema"
	"github.com/c65llc/gantry/internal/yamlschema"
)

// Pass is one design pass (passes/<id>-<slug>/pass.md). Its Body is the pass
// README; its frames are the evidence entries tagged with its ID. Lines maps
// a YAML path (apps[0]) to its line in File.
type Pass struct {
	ID, Title, Date, Status                        string
	Apps, Platforms, Appearances, Rulings, Defects []string
	Body                                           []byte         `yaml:"-"`
	BodyLine                                       int            `yaml:"-"` // the file line Body starts on
	File                                           string         `yaml:"-"`
	Lines                                          map[string]int `yaml:"-"`
}

// ParsePass reads a pass.md. The Pass is nil when there are diagnostics.
func ParsePass(file string, src []byte) (*Pass, []diag.Diagnostic) {
	doc := loadMarkdown(file, src, schema.Pass())
	p, ds := decode[Pass](file, doc)
	if p != nil {
		p.Body, p.BodyLine, p.File, p.Lines = doc.body, doc.bodyLine, file, yamlschema.Lines(doc.root)
	}
	return p, ds
}
