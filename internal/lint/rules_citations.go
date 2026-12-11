// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package lint

import (
	"bytes"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/bmatcuk/doublestar/v4"

	"github.com/c65llc/gantry/internal/config"
	"github.com/c65llc/gantry/internal/diag"
	"github.com/c65llc/gantry/internal/project"
	"github.com/c65llc/gantry/internal/records"
)

const (
	citationUnresolved = "citation-unresolved"
	citationScanFailed = "citation-scan-failed"
	retiredPathCited   = "retired-path-cited"
)

var citationRules = []Rule{
	correctness(diag.RungRefs, citationUnresolved, "A Gantry record address in a file matched by lint.citations does not resolve.", ruleCitationUnresolved),
	correctness(diag.RungRefs, citationScanFailed, "A configured citation or retired-path scan failed or matched no eligible text files.", ruleCitationScanFailed),
	correctness(diag.RungRefs, retiredPathCited, "A repository file points at a path retired during a Gantry migration.", ruleRetiredPathCited),
}

type citationScan struct {
	unresolved, failed, retired []diag.Diagnostic
	examined, retiredFiles      int
	retiredPaths                []string
}

func ruleCitationUnresolved(p *project.Project, ctx *Context) ([]diag.Diagnostic, int) {
	scan := scanCitations(p, ctx)
	return scan.unresolved, scan.examined
}

func ruleCitationScanFailed(p *project.Project, ctx *Context) ([]diag.Diagnostic, int) {
	scan := scanCitations(p, ctx)
	return scan.failed, len(CitationGlobs(p.Config))
}

func ruleRetiredPathCited(p *project.Project, ctx *Context) ([]diag.Diagnostic, int) {
	scan := scanCitations(p, ctx)
	return scan.retired, scan.retiredFiles
}

// CitationGlobs selects source files for citation checks. Retired paths
// are scanned across the repository by default, with the same optional
// file selection as canonical citations.
func CitationGlobs(cfg *config.Config) []string {
	if len(cfg.Citations) == 0 && len(cfg.RetiredPaths) > 0 {
		return []string{"**/*"}
	}
	return cfg.Citations
}

// IsCitationSource excludes Gantry output, evidence blobs, Git metadata
// and the vendored copies of a base even when a broad citation glob
// selects them.
func IsCitationSource(content, name string) bool {
	tree := "/" + name + "/"
	return !strings.Contains(strings.ToLower(tree), "/.git/") && !project.InVendor(name) &&
		!strings.HasPrefix(name+"/", path.Join(content, "generated")+"/") &&
		!strings.HasPrefix(name+"/", path.Join(content, "evidence/blobs")+"/")
}

func scanCitations(p *project.Project, ctx *Context) *citationScan {
	if ctx.citations != nil {
		return ctx.citations
	}
	scan := &citationScan{retiredPaths: slices.Sorted(maps.Keys(p.Config.RetiredPaths))}
	ctx.citations = scan
	// The bool remembers whether a previously encountered file is text.
	seen := map[string]bool{}
	for i, glob := range CitationGlobs(p.Config) {
		at := "lint.retiredPaths"
		var files []string
		var err error
		if len(p.Config.Citations) == 0 {
			files, err = defaultCitationFiles(p.FS, p.Config.Content)
		} else {
			at = fmt.Sprintf("lint.citations[%d]", i)
			files, err = doublestar.Glob(p.FS, glob, doublestar.WithFilesOnly(), doublestar.WithFailOnIOErrors(), doublestar.WithNoFollow())
		}
		if err != nil {
			scan.failed = append(scan.failed, finding(citationScanFailed, config.FileName, at, 0, fmt.Sprintf("could not scan %q: %v", glob, err)))
			continue
		}
		textFiles := 0
		for _, file := range files {
			if IsCitationSource(p.Config.Content, file) && scan.read(p, file, seen) {
				textFiles++
			}
		}
		if textFiles == 0 {
			scan.failed = append(scan.failed, finding(citationScanFailed, config.FileName, at, 0, fmt.Sprintf("%q matched no eligible text files", glob)))
		}
	}
	return scan
}

func (scan *citationScan) read(p *project.Project, file string, seen map[string]bool) bool {
	if text, ok := seen[file]; ok {
		return text
	}
	seen[file] = false
	data, err := fs.ReadFile(p.FS, file)
	if err != nil {
		scan.failed = append(scan.failed, finding(citationScanFailed, file, "", 0, err.Error()))
		return false
	}
	if !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
		return false
	}
	seen[file] = true
	_, isRecord := p.Sources[file]
	_, isStub := p.Config.RetiredPaths[file]
	checkRetired := len(scan.retiredPaths) > 0 && !isRecord && !isStub &&
		file != config.FileName && !strings.HasPrefix(file, ".gantry/")
	if checkRetired {
		scan.retiredFiles++
	}
	line := 1
	for text := range bytes.SplitSeq(data, []byte("\n")) {
		if len(p.Config.Citations) > 0 {
			scan.checkLine(p, file, line, text)
		}
		if checkRetired {
			scan.checkRetired(p, file, line, string(text))
		}
		line++
	}
	return true
}

// A record ID starts and ends with an alphanumeric or underscore. This
// leaves trailing sentence punctuation out of a citation.
const citationID = `[A-Za-z0-9_](?:[A-Za-z0-9._-]*[A-Za-z0-9_])?`

var citationAddress = regexp.MustCompile(`@?(?:(?:ruling|defect):` + citationID + `|primer:` + citationID + `[:#]` + citationID + `)`)

func (scan *citationScan) checkLine(p *project.Project, file string, line int, text []byte) {
	for _, m := range citationAddress.FindAllIndex(text, -1) {
		start, end := m[0], m[1]
		// Ignore a substring of another identifier, a URL path, or an address
		// that the regex could only match in part.
		if start > 0 && citationPrefixByte(text[start-1]) {
			continue
		}
		ref := strings.TrimPrefix(string(text[start:end]), "@")
		if end < len(text) && text[end] == '#' && strings.HasPrefix(ref, "primer:") {
			continue
		}
		scan.examined++
		if !hasCitation(p, ref) {
			scan.unresolved = append(scan.unresolved, finding(citationUnresolved, file, ref, line, ref+" does not name a record or primer line"))
		}
	}
}

func citationPrefixByte(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' ||
		strings.ContainsRune("_./:@-", rune(c))
}

func hasCitation(p *project.Project, ref string) bool {
	kind, id, _ := strings.Cut(ref, ":")
	switch kind {
	case "ruling":
		return p.Rulings[id] != nil
	case "defect":
		return p.Defects[id] != nil
	default:
		if platform, section, ok := strings.Cut(id, "#"); ok {
			pr := p.Primers[platform]
			return pr != nil && slices.ContainsFunc(records.PrimerSections(string(pr.Body)), func(s records.PrimerSection) bool { return s.ID == section })
		}
		platform, line, _ := strings.Cut(id, ":")
		pr := p.Primers[platform]
		return pr != nil && slices.ContainsFunc(pr.Lines, func(l records.PrimerLine) bool { return l.ID == line })
	}
}

func (scan *citationScan) checkRetired(p *project.Project, file string, line int, text string) {
	for _, old := range scan.retiredPaths {
		if citesRetiredPath(text, old) {
			scan.retired = append(scan.retired, finding(retiredPathCited, file, old, line,
				fmt.Sprintf("%s was retired during migration; use %s", old, p.Config.RetiredPaths[old])))
		}
	}
}

func citesRetiredPath(text, old string) bool {
	for offset := 0; offset < len(text); {
		found := strings.Index(text[offset:], old)
		if found < 0 {
			return false
		}
		start := offset + found
		end := start + len(old)
		if (start == 0 || !retiredWordByte(text[start-1])) && !continuesFilename(text, end) {
			return true
		}
		offset = end
	}
	return false
}

func continuesFilename(text string, end int) bool {
	if end == len(text) {
		return false
	}
	next := text[end]
	return retiredWordByte(next) || next == '/' ||
		(next == '.' && end+1 < len(text) && retiredWordByte(text[end+1]))
}

func retiredWordByte(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' ||
		strings.ContainsRune("_-", rune(c))
}
