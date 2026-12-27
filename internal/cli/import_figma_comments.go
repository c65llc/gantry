// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/c65llc/gantry/internal/diag"
	"github.com/c65llc/gantry/internal/figmaclient"
	"github.com/c65llc/gantry/internal/figmacomments"
	"github.com/c65llc/gantry/internal/hostexec"
	"github.com/c65llc/gantry/internal/project"
	"github.com/c65llc/gantry/internal/refs"
)

type figmaCommentImportOptions struct {
	file, filter  string
	since         time.Time
	dryRun, reply bool
}

type figmaCommentClient interface {
	Comments(context.Context, string) ([]byte, error)
	ReplyToComment(context.Context, string, string, string) error
}

type figmaCommentImportReport struct {
	DryRun  bool                          `json:"dryRun"`
	Defects []figmacomments.PlannedDefect `json:"defects"`
	Planned []string                      `json:"planned"`
	Written []string                      `json:"written,omitempty"`
	Replied []string                      `json:"replied,omitempty"`
}

func runImportFigmaComments(inv *invocation) int {
	if !inv.noArgs() {
		return ExitUsage
	}
	options := figmaCommentImportOptions{
		file: inv.value("file"), filter: inv.value("filter"), dryRun: *inv.bools["dry-run"], reply: *inv.bools["reply"],
	}
	if _, err := refs.ParseFigmaAddress("@figma:" + options.file + "/0:0"); err != nil {
		return inv.usageError("--file requires a valid Figma file key; use the key from the design URL")
	}
	if date := inv.value("since"); date != "" {
		var err error
		options.since, err = time.Parse(time.DateOnly, date)
		if err != nil {
			return inv.usageError("--since requires a UTC date in YYYY-MM-DD format")
		}
	}
	dir, err := inv.project()
	if err != nil {
		return inv.fail(err)
	}
	defer func() { _ = dir.Close() }()
	client, err := figmaclient.New(hostexec.FigmaToken(), nil)
	if err != nil {
		return inv.fail(err)
	}
	report, err := importFigmaComments(context.Background(), dir, client, options)
	if report.Defects != nil {
		encoder := json.NewEncoder(inv.stdout)
		encoder.SetIndent("", "  ")
		if outputErr := encoder.Encode(report); outputErr != nil {
			return inv.fail(outputErr)
		}
	}
	if err != nil {
		_, _ = fmt.Fprintf(inv.stderr, "gantry: %v\n", err)
		return ExitFindings
	}
	return ExitOK
}

func importFigmaComments(ctx context.Context, fsys figmacomments.RecordFS, client figmaCommentClient, options figmaCommentImportOptions) (figmaCommentImportReport, error) {
	report := figmaCommentImportReport{DryRun: options.dryRun}
	p, findings, err := project.Load(fsys)
	if err != nil {
		return report, fmt.Errorf("load the project for Figma comment import: %w", err)
	}
	for _, finding := range findings {
		if finding.Severity == diag.Error {
			return report, &figmacomments.PlanError{Reason: fmt.Sprintf("Project records do not load cleanly (%s in %s)", finding.Rule, finding.File)}
		}
	}
	if p == nil {
		return report, &figmacomments.PlanError{Reason: "The project has no readable configuration"}
	}
	data, err := client.Comments(ctx, options.file)
	if err != nil {
		return report, err
	}
	threads, err := figmacomments.SelectThreads(options.file, data, figmacomments.Selection{
		Tag: p.Config.FigmaCommentTag, Since: options.since, Filter: options.filter,
	})
	if err != nil {
		return report, err
	}
	reviewed, err := figmacomments.PrepareRecords(p, threads)
	if err != nil {
		return report, err
	}
	report.Defects = reviewed.Defects
	report.Planned = make([]string, 0, len(reviewed.Files))
	for _, file := range reviewed.Files {
		report.Planned = append(report.Planned, file.Name)
	}
	if options.dryRun || len(reviewed.Files) == 0 {
		return report, nil
	}
	report.Written, err = figmacomments.ApplyRecords(fsys, reviewed)
	if err != nil || !options.reply {
		return report, err
	}
	for _, entry := range reviewed.Defects {
		if entry.DefectID == "" {
			continue
		}
		message := "Imported into Gantry as " + entry.DefectID + "."
		if err := client.ReplyToComment(ctx, options.file, entry.Thread.Root.ID, message); err != nil {
			return report, fmt.Errorf("the defect %s was written before a Figma reply failed; check the comment and reply manually: %w", entry.DefectID, err)
		}
		report.Replied = append(report.Replied, entry.DefectID)
	}
	return report, nil
}
