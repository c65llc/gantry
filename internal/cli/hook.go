// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"path"
	"strings"

	"github.com/c65llc/gantry/internal/config"
	"github.com/c65llc/gantry/internal/diag"
	"github.com/c65llc/gantry/internal/lint"
	"github.com/c65llc/gantry/internal/lintrun"
	"github.com/c65llc/gantry/internal/mcp"
	"github.com/c65llc/gantry/internal/osfs"
	"github.com/c65llc/gantry/internal/project"
)

// maxHookInput is the most of Claude Code's hook input the hook reads; a
// larger input is not one an edit produced, and is passed unchecked.
const maxHookInput = 1 << 20

// hookInput is the part of Claude Code's PostToolUse input the hook reads.
type hookInput struct {
	Cwd       string `json:"cwd"`
	ToolInput struct {
		FilePath string `json:"file_path"`
	} `json:"tool_input"`
}

// runHookClaudeCode checks the file a Claude Code edit named. It exits 0,
// printing nothing, unless the file is gantry.yaml or lies under the
// project's content directory and the project's lint reports an error in
// that file; then it writes the findings in that file to stderr and exits 2,
// which Claude Code feeds back to the model. The project is the one holding
// the edited file, else the one holding the input's cwd (or --dir), against
// which a relative path is resolved. Input it cannot read or decode, no file
// and no project are not the hook's business: exit 0.
func runHookClaudeCode(inv *invocation) int {
	if !inv.noArgs() {
		return ExitUsage
	}
	data, err := io.ReadAll(io.LimitReader(inv.stdin, maxHookInput+1))
	var in hookInput
	if err != nil || len(data) > maxHookInput || json.Unmarshal(data, &in) != nil || in.ToolInput.FilePath == "" {
		return ExitOK
	}
	cwd := inv.dir
	if in.Cwd != "" {
		cwd = in.Cwd
	}
	root, rel, ok := osfs.ProjectFile(cwd, in.ToolInput.FilePath)
	if !ok {
		return ExitOK
	}
	d, err := osfs.Open(root)
	if err != nil {
		return ExitOK
	}
	defer func() { _ = d.Close() }()
	p, ds, err := project.Load(d)
	if err != nil || !isGantryFile(rel, p) {
		return ExitOK
	}
	opts, err := lintrun.Options(p, ds, d, false)
	if err != nil {
		return ExitOK
	}
	var mine []diag.Diagnostic
	for _, f := range lint.Run(p, ds, opts).Diagnostics {
		if f.File == rel {
			mine = append(mine, f)
		}
	}
	if !lintrun.HasErrors(mine) {
		return ExitOK
	}
	var found strings.Builder
	_, _ = fmt.Fprintf(&found, "gantry lint found problems in %s after this edit; fix them:\n", rel)
	diag.WriteText(&found, mine, nil)
	// The findings quote the edited file, which is the project's text.
	_, _ = io.WriteString(inv.stderr, mcp.FenceText(found.String()))
	return ExitUsage
}

// isGantryFile reports whether the project-relative path rel is gantry.yaml
// or, when the project loaded, a file under its content directory.
func isGantryFile(rel string, p *project.Project) bool {
	if rel == config.FileName {
		return true
	}
	if p == nil {
		return false
	}
	content := path.Clean(p.Config.Content)
	return content == "." || strings.HasPrefix(rel, content+"/")
}
