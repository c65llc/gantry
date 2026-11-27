// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package records

import (
	"github.com/c65llc/gantry/internal/diag"
	"github.com/c65llc/gantry/internal/schema"
)

// Pass is one design pass (passes/<id>-<slug>/pass.md). Its Body is the pass
// README; its frames are the evidence entries tagged with its ID.
type Pass struct {
	ID, Title, Date, Status                        string
	Apps, Platforms, Appearances, Rulings, Defects []string
	Body                                           []byte `yaml:"-"`
	File                                           string `yaml:"-"`
}

// ParsePass reads a pass.md. The Pass is nil when there are diagnostics.
func ParsePass(file string, src []byte) (*Pass, []diag.Diagnostic) {
	doc := loadMarkdown(file, src, schema.Pass())
	p, ds := decode[Pass](file, doc)
	if p != nil {
		p.Body, p.File = doc.body, file
	}
	return p, ds
}
