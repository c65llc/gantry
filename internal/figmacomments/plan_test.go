// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package figmacomments

import (
	"math"
	"testing"

	"github.com/c65llc/gantry/internal/config"
	"github.com/c65llc/gantry/internal/project"
	"github.com/c65llc/gantry/internal/records"
	"github.com/c65llc/gantry/internal/refs"
	"github.com/stretchr/testify/require"
)

func planningProject() *project.Project {
	return &project.Project{
		Config: &config.Config{Content: "docs/design", DefectID: config.IDFormat{Prefix: "D-", Width: 3}},
		Defects: map[string]*records.Defect{
			"D-002": {ID: "D-002", Status: "closed", Source: "figma-comment:root-3"},
			"D-004": {ID: "D-004", Status: "wontfix", Source: "figma-comment:previous"},
		},
		Rulings: map[string]*records.Ruling{
			"z-match":         {ID: "z-match", Status: "ruled", Design: []string{"@figma:DesignKey/12:34"}},
			"a-match":         {ID: "a-match", Status: "ruled", Design: []string{"https://www.figma.com/design/DesignKey/Test?node-id=12-34", "@figma:DesignKey/12:34"}, Base: "suite"},
			"other-file":      {ID: "other-file", Status: "ruled", Design: []string{"@figma:AnotherKey/12:34"}},
			"other-node":      {ID: "other-node", Status: "ruled", Design: []string{"@figma:DesignKey/12:345"}},
			"retired":         {ID: "retired", Status: "retired", Design: []string{"@figma:DesignKey/12:34"}},
			"superseded":      {ID: "superseded", Status: "superseded", Design: []string{"@figma:DesignKey/12:34"}},
			"proposed":        {ID: "proposed", Status: "proposed", Design: []string{"@figma:DesignKey/12:34"}},
			"figma-comment-8": {ID: "figma-comment-8", Status: "ruled"},
		},
		Sources: map[string][]byte{
			"docs/design/defects/D-006b.md":            []byte("unloaded file reserves its number"),
			"docs/design/rulings/figma-comment-8-2.md": []byte("unloaded ruling reserves its name"),
		},
	}
}

func TestBuildPlanShouldMatchExactRuledNodesAndReserveNewIDs(t *testing.T) {
	p := planningProject()
	threads, err := SelectThreads("DesignKey", []byte(recordedComments), Selection{})
	require.NoError(t, err)
	plan, err := BuildPlan(p, threads)
	require.NoError(t, err)
	require.Len(t, plan, 4)
	require.Equal(t, "D-002", plan[0].ExistingID)
	require.Empty(t, plan[0].DefectID)
	require.Equal(t, "D-007", plan[1].DefectID)
	require.Equal(t, []string{"a-match", "z-match"}, plan[1].Rulings)
	require.Empty(t, plan[1].StubRuling)
	require.Empty(t, plan[1].Class)
	require.Equal(t, "D-008", plan[2].DefectID)
	require.Equal(t, "figma-comment-8-3", plan[2].StubRuling)
	require.Equal(t, []string{"figma-comment-8-3"}, plan[2].Rulings)
	require.Equal(t, "unruled", plan[2].Class)
	require.Equal(t, "D-009", plan[3].DefectID)
	require.Equal(t, "figma-comment-9", plan[3].StubRuling)
	require.Len(t, p.Defects, 2)
	require.Len(t, p.Sources, 2)
	p.Defects["D-007"] = &records.Defect{ID: "D-007", Status: "open", Source: plan[1].Thread.Source}
	p.Defects["D-008"] = &records.Defect{ID: "D-008", Status: "fixed", Source: plan[2].Thread.Source}
	p.Defects["D-009"] = &records.Defect{ID: "D-009", Status: "wontfix", Source: plan[3].Thread.Source}
	replayed, err := BuildPlan(p, threads)
	require.NoError(t, err)
	for _, entry := range replayed {
		require.NotEmpty(t, entry.ExistingID)
		require.Empty(t, entry.DefectID)
		require.Empty(t, entry.StubRuling)
	}
}

func TestBuildPlanShouldRejectAmbiguousSourcesAndInvalidThreads(t *testing.T) {
	p := planningProject()
	p.Defects["D-005"] = &records.Defect{ID: "D-005", Status: "open", Source: "figma-comment:root-3"}
	plan, err := BuildPlan(p, nil)
	require.ErrorContains(t, err, "duplicate")
	require.Nil(t, plan)
	delete(p.Defects, "D-005")
	valid := Thread{Source: "figma-comment:new", Title: "Review design", Root: Comment{ID: "new"}}
	for _, test := range []struct {
		name    string
		threads []Thread
		want    string
	}{
		{"repeated", []Thread{valid, valid}, "duplicate"},
		{"mismatched source", []Thread{{Source: "figma-comment:existing", Title: "Review design", Root: Comment{ID: "new"}}}, "identity"},
		{"invalid identity", []Thread{{Source: "figma-comment:../new", Title: "Review design", Root: Comment{ID: "../new"}}}, "identity"},
		{"missing title", []Thread{{Source: "figma-comment:new", Root: Comment{ID: "new"}}}, "title"},
		{"invalid pin", []Thread{{Source: valid.Source, Title: valid.Title, Root: valid.Root, Pin: &refs.FigmaAddress{FileKey: "DesignKey", NodeID: "../2"}}}, "pin"},
	} {
		t.Run(test.name, func(t *testing.T) {
			plan, err := BuildPlan(p, test.threads)
			require.ErrorContains(t, err, test.want)
			require.Nil(t, plan)
		})
	}
	plan, err = BuildPlan(p, nil)
	require.NoError(t, err)
	require.Empty(t, plan)
}

func TestBuildPlanShouldRefuseExhaustedDefectNumbers(t *testing.T) {
	p := planningProject()
	highest := records.FormatDefectID(math.MaxInt, p.Config.DefectID)
	p.Defects[highest] = &records.Defect{ID: highest, Status: "open"}
	plan, err := BuildPlan(p, []Thread{{Source: "figma-comment:new", Title: "Review design", Root: Comment{ID: "new"}}})
	require.ErrorContains(t, err, "number")
	require.Nil(t, plan)
}
