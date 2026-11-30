// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package lint

import (
	"fmt"
	"strings"

	"github.com/c65llc/gantry/internal/diag"
	"github.com/c65llc/gantry/internal/project"
	"github.com/c65llc/gantry/internal/records"
	"github.com/c65llc/gantry/internal/refs"
)

const primerLineDrift = "primer-line-drift"

func rulePrimerLineDrift(p *project.Project, _ *Context) ([]diag.Diagnostic, int) {
	var out []diag.Diagnostic
	examined := 0
	for _, pr := range sortedPrimers(p) {
		byWrong := map[string][]records.PrimerLine{}
		for _, line := range pr.Lines {
			wrong := foldSpaces(line.Wrong)
			byWrong[wrong] = append(byWrong[wrong], line)
		}
		for _, pair := range legacyPrimerPairs(string(pr.Body)) {
			for _, line := range byWrong[pair.wrong] {
				examined++
				var changed []string
				if pair.right != foldSpaces(line.Right) {
					changed = append(changed, "right")
				}
				if pair.why != foldSpaces(line.Why) {
					changed = append(changed, "why")
				}
				if len(changed) > 0 {
					out = append(out, finding(primerLineDrift, pr.File, "lines."+line.ID, pr.BodyLine+pair.offset,
						fmt.Sprintf("the body’s ❌/✅ bullet disagrees with %s on %s", line.ID, strings.Join(changed, " and "))))
				}
			}
		}
	}
	return out, examined
}

type legacyPrimerPair struct {
	wrong, right, why string
	offset            int
}

// legacyPrimerPairs reads the legacy Markdown convention: a ❌ list item
// with a ✅ answer on the same line or in its indented continuation. The
// continuation may also hold **Reference** and **Why** annotations.
func legacyPrimerPairs(body string) []legacyPrimerPair {
	var pairs []legacyPrimerPair
	lines := strings.Split(body, "\n")
	var fence byte
	var fenceLen int
	for i := 0; i < len(lines); i++ {
		raw := lines[i]
		trimmed := strings.TrimSpace(raw)
		fenceLine := raw
		if fence != 0 {
			fenceLine = trimmed
		}
		ch, n := refs.FenceOf([]byte(fenceLine))
		switch {
		case fence != 0:
			if ch == fence && n >= fenceLen && strings.Trim(trimmed, string(ch)) == "" {
				fence = 0
			}
			continue
		case ch != 0:
			fence, fenceLen = ch, n
			continue
		}
		wrong, ok := legacyWrong(trimmed)
		if !ok {
			continue
		}
		offset := i
		indent := len(raw) - len(strings.TrimLeft(raw, " "))
		var text strings.Builder
		text.WriteString(wrong)
		for i+1 < len(lines) {
			next := lines[i+1]
			continuation := strings.TrimSpace(next)
			if continuation == "" || len(next)-len(strings.TrimLeft(next, " ")) <= indent {
				break
			}
			if ch, n := refs.FenceOf([]byte(continuation)); ch != 0 {
				fence, fenceLen = ch, n
				i++
				break
			}
			if _, startsPair := legacyWrong(continuation); startsPair {
				break
			}
			text.WriteByte(' ')
			if strings.HasPrefix(continuation, "- ✅ ") {
				continuation = strings.TrimPrefix(continuation, "- ")
			}
			text.WriteString(continuation)
			i++
		}
		if pair, ok := splitLegacyPair(text.String(), offset); ok {
			pairs = append(pairs, pair)
		}
	}
	return pairs
}

func legacyWrong(line string) (string, bool) {
	for _, marker := range []string{"- ❌ ", "* ❌ ", "+ ❌ "} {
		if text, ok := strings.CutPrefix(line, marker); ok {
			return text, true
		}
	}
	return "", false
}

func splitLegacyPair(text string, offset int) (legacyPrimerPair, bool) {
	wrong, answer, ok := strings.Cut(foldSpaces(text), " ✅ ")
	if !ok {
		return legacyPrimerPair{}, false
	}
	right, why, _ := strings.Cut(answer, "**Why**")
	right, _, _ = strings.Cut(right, "**Reference**")
	why, _, _ = strings.Cut(why, "**Reference**")
	return legacyPrimerPair{wrong: wrong, right: trimAnnotation(right), why: trimAnnotation(why), offset: offset}, true
}

func trimAnnotation(text string) string {
	return strings.TrimSpace(strings.Trim(strings.TrimSpace(text), "·"))
}

func foldSpaces(text string) string {
	return strings.Join(strings.Fields(text), " ")
}
