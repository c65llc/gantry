// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package cli

import (
	"errors"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"

	"github.com/c65llc/gantry/internal/osfs"
	"github.com/c65llc/gantry/internal/skills"
	skillsfs "github.com/c65llc/gantry/skills"
)

// root opens the project the command is run in: the directory holding
// gantry.yaml, found from --dir upward. The caller closes it.
func (inv *invocation) root() (*osfs.Dir, error) {
	root, err := osfs.FindRoot(inv.dir)
	if err != nil {
		return nil, err
	}
	return osfs.Open(root)
}

func runSkillsList(inv *invocation) int {
	if !inv.noArgs() {
		return ExitUsage
	}
	tw := tabwriter.NewWriter(inv.stdout, 0, 0, 2, ' ', 0)
	for _, s := range skillsfs.All() {
		_, _ = fmt.Fprintf(tw, "%s\t%s\n", s.Name, s.Description)
	}
	_ = tw.Flush()
	return ExitOK
}
func runSkillsHooks(inv *invocation) int {
	if len(inv.args) != 1 {
		return inv.usageError("skills hooks takes one argument")
	}
	text, err := skills.Hooks(inv.args[0])
	if err != nil {
		return inv.usageError("%v", err)
	}
	_, _ = io.WriteString(inv.stdout, text)
	_, _ = fmt.Fprintln(inv.stderr, skills.HookNote(inv.args[0]))
	return ExitOK
}
func runSkillsInstall(inv *invocation) int {
	if !inv.noArgs() {
		return ExitUsage
	}
	var agents []skills.Agent
	for _, name := range *inv.lists["agent"] {
		a, err := skills.ParseAgent(name)
		if err != nil {
			return inv.usageError("%v", err)
		}
		agents = append(agents, a)
	}
	d, err := inv.root()
	if err != nil {
		return inv.fail(err)
	}
	defer func() { _ = d.Close() }()
	if len(agents) == 0 {
		agents = skills.Detect(d)
		if len(agents) == 0 {
			return inv.fail(errors.New("no agents detected: pass --agent"))
		}
		names := make([]string, len(agents))
		for i, a := range agents {
			names[i] = string(a)
		}
		_, _ = fmt.Fprintf(inv.stdout, "agents: %s (detected)\n", strings.Join(names, ", "))
	}
	dry := *inv.bools["dry-run"]
	res, err := skills.Install(d, agents, skillsfs.All(), dry)
	if err != nil {
		return inv.fail(err)
	}
	wrote, staged := "wrote", "staged"
	if dry {
		wrote, staged = "would write", "would stage"
	}
	for _, p := range res.Written {
		_, _ = fmt.Fprintln(inv.stdout, wrote, p)
	}
	for _, p := range res.Staged {
		_, _ = fmt.Fprintf(inv.stdout, "%s %s as %s/%s\n", staged, p, skills.PendingDir, p)
	}
	removed := "removed"
	if dry {
		removed = "would remove"
	}
	for _, p := range res.Removed {
		_, _ = fmt.Fprintf(inv.stdout, "%s %s (no longer shipped)\n", removed, p)
	}
	for _, p := range res.Retired {
		_, _ = fmt.Fprintf(inv.stdout, "no longer shipped: %s (edited; delete it yourself)\n", p)
	}
	line := fmt.Sprintf("%d written, %d unchanged, %d staged", len(res.Written), len(res.Unchanged), len(res.Staged))
	if n := len(res.Removed); n > 0 {
		line += fmt.Sprintf(", %d removed", n)
	}
	if dry {
		line += " (dry run)"
	}
	_, _ = fmt.Fprintln(inv.stdout, line)
	if n := len(res.Staged); n > 0 {
		subject := "1 file was"
		if n > 1 {
			subject = fmt.Sprintf("%d files were", n)
		}
		_, _ = fmt.Fprintf(inv.stderr, "warning: %s edited or not installed by Gantry, so it was kept; "+
			"merge its new version from %s/ by hand\n", subject, skills.PendingDir)
	}
	return ExitOK
}
