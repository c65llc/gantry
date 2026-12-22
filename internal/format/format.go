// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Package format gives each Gantry file (gantry.yaml, the Markdown records
// and the evidence manifest) its one canonical form, so editors, agents and
// people converge and diffs show only real changes. Formatting is
// idempotent: formatting a formatted file changes nothing. YAML comments are
// kept.
package format

import (
	"bytes"
	"errors"
	"path"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/c65llc/gantry/internal/config"
	"github.com/c65llc/gantry/internal/frontmatter"
	"github.com/c65llc/gantry/internal/refs"
)

// The canonical key orders. A key not listed keeps its place relative to the
// other unlisted keys, after the listed ones.
var (
	configKeys   = []string{"version", "base", "extends", "content", "platforms", "core", "appearances", "ids", "rulings", "defects", "apps", "gates", "evidence", "lint", "figma", "penpot"}
	platformKeys = []string{"label", "tests"}
	gateKeys     = []string{"run", "checks", "timeout"}
	extendsKeys  = []string{"name", "repo", "commit", "path", "overrides", "exempt"}
	baseEntry    = []string{"ruling", "platforms", "reason"}

	// rulingHead and rulingTail surround the profile fields in a ruling.
	rulingHead    = []string{"id", "noun", "status", "supersededBy", "apps", "owner", "cells"}
	rulingTail    = []string{"assertions", "refs", "design", "motion", "amendments"}
	cellKeys      = []string{"default", "apps"}
	amendmentKeys = []string{"date", "pass", "by", "summary", "change", "replaces", "assertions", "evidence", "accepts"}
	replacesKeys  = []string{"ruling", "pass", "section"}
	acceptsKeys   = []string{"screen", "score", "token", "duration", "delay", "curve"}
	assertionKeys = []string{"kind", "ref", "platform"}

	defectKeys = []string{"id", "title", "platforms", "apps", "rulings", "severity", "class", "status", "source", "legacyDuplicateOf", "wontfixReason", "frames", "issue", "owes"}
	owesKeys   = []string{"kind", "ref"}
	passKeys   = []string{"id", "title", "date", "status", "apps", "platforms", "appearances", "rulings", "defects"}
	primerKeys = []string{"platform", "lines"}
	lineKeys   = []string{"id", "wrong", "right", "reference", "why", "defect"}

	manifestKeys        = []string{"frames"}
	frameKeys           = []string{"id", "sha256", "bytes", "mime", "kind", "source", "figma", "width", "height", "platform", "device", "appearance", "app", "pass", "commit", "dirty", "note"}
	figmaProvenanceKeys = []string{"file", "node", "version", "scale"}

	// fixedRulingFields are the required-field names that are not profile
	// fields: they are keys of their own in rulingHead and rulingTail
	// ("assertion" names the assertions key).
	fixedRulingFields = []string{"noun", "owner", "cells", "assertion", "design"}
)

// File returns the canonical form of the file at path, which is slash-separated
// and relative to the project root: gantry.yaml, rulings/*.md, defects/*.md,
// primers/*.md, passes/*/pass.md or evidence/manifest.yaml (the last five under
// the content directory). cfg supplies the platform order of a ruling's cells
// and the profile fields' order; it may be nil only for gantry.yaml, and a nil
// cfg for a record means no platform order and no profile fields. An error says
// why the file cannot be formatted (it does not parse, or formatting would
// lose data or a comment); the file's own bytes are then the caller's to leave
// alone. A leading byte order mark and CRLF line endings are accepted and the
// result has neither.
func File(filePath string, src []byte, cfg *config.Config) ([]byte, error) {
	dir, base := path.Split(filePath)
	dir = path.Base(path.Clean(dir))
	switch {
	case filePath == config.FileName:
		return formatYAML(src, "yaml", configShape)
	case dir == "evidence" && base == "manifest.yaml":
		return formatYAML(src, "yaml", manifestShape)
	case dir == "rulings" && strings.HasSuffix(base, ".md"):
		return markdown(src, rulingShape(cfg))
	case dir == "defects" && strings.HasSuffix(base, ".md"):
		return markdown(src, defectShape(cfg))
	case dir == "primers" && strings.HasSuffix(base, ".md"):
		return markdown(src, primerShape(cfg))
	case base == "pass.md" && path.Base(path.Dir(path.Clean(filePath+"/.."))) == "passes":
		return markdown(src, passShape(cfg))
	}
	return nil, errors.New("not a record file gantry formats")
}

// Equal reports whether a and b are the same file once a leading byte order
// mark and CRLF line endings are ignored: a Windows checkout with
// core.autocrlf converts every line, and that is not a formatting difference.
func Equal(a, b []byte) bool {
	return bytes.Equal(normalize(a), normalize(b))
}

// normalize drops a leading byte order mark and turns CRLF into LF.
func normalize(src []byte) []byte {
	return bytes.ReplaceAll(bytes.TrimPrefix(src, []byte(bom)), []byte("\r\n"), []byte("\n"))
}

// markdown formats a record: its front matter by shape, then its body with
// trailing whitespace trimmed from every line and one final newline. The rest
// of the body is untouched.
func markdown(src []byte, shape shaper) ([]byte, error) {
	_, body, line, err := frontmatter.Split(src)
	if err != nil {
		return nil, err
	}
	// Split guarantees the closing fence is on line-1, so the front matter's
	// own lines are lines 2 through line-2.
	lines := strings.Split(string(normalize(src)), "\n")
	front, err := formatYAML([]byte(strings.Join(lines[1:line-2], "\n")), "front matter", shape)
	if err != nil {
		return nil, err
	}
	out := append([]byte("---\n"), front...)
	out = append(out, "---\n"...)
	return append(out, tidy(string(body))...), nil
}

// leaf marks n, when it is a mapping, as one that may be written in flow
// style.
func leaf(n *yaml.Node, leaves leafSet) {
	if n.Kind == yaml.MappingNode {
		leaves[n] = true
	}
}

// each calls fn on every value of key in m.
func each(m *yaml.Node, key string, fn func(*yaml.Node)) {
	for _, v := range values(m, key) {
		fn(v)
	}
}

// assertion puts an assertion's keys in order and lets it go on one line.
func assertion(n *yaml.Node, leaves leafSet) {
	reorder(n, assertionKeys)
	leaf(n, leaves)
}

func configShape(root *yaml.Node, _ leafSet) {
	reorder(root, configKeys)
	for _, platforms := range values(root, "platforms") {
		for _, p := range mapValues(platforms) {
			reorder(p, platformKeys)
		}
	}
	each(root, "core", func(n *yaml.Node) { reorder(n, platformKeys) })
	each(root, "gates", func(gates *yaml.Node) {
		for _, g := range mapValues(gates) {
			reorder(g, gateKeys)
		}
	})
	each(root, "extends", func(e *yaml.Node) {
		reorder(e, extendsKeys)
		for _, key := range []string{"overrides", "exempt"} {
			each(e, key, func(list *yaml.Node) {
				for _, it := range list.Content {
					reorder(it, baseEntry)
				}
			})
		}
	})
}

// normalizeDesignCitation converts only complete validated design citations.
// Mapping keys and unrelated prose are preserved.
func normalizeDesignCitation(cfg *config.Config) func(*yaml.Node) {
	base := ""
	if cfg != nil {
		base = cfg.PenpotBaseURL
	}
	var normalize func(*yaml.Node)
	normalize = func(n *yaml.Node) {
		switch n.Kind {
		case yaml.ScalarNode:
			if n.ShortTag() == "!!str" {
				if a, err := refs.ParseDesignAddress(n.Value, base); err == nil {
					n.Value = a.Citation
				}
			}
		case yaml.SequenceNode:
			for _, child := range seqItems(n) {
				normalize(child)
			}
		case yaml.MappingNode:
			for _, child := range mapValues(n) {
				normalize(child)
			}
		}
	}
	return normalize
}

func rulingShape(cfg *config.Config) shaper {
	normalize := normalizeDesignCitation(cfg)
	order := slices.Clone(rulingHead)
	var platforms []string
	if cfg != nil {
		platforms = cfg.PlatformOrder
		for _, f := range cfg.RequiredRulingFields {
			if !slices.Contains(fixedRulingFields, f) {
				order = append(order, f)
			}
		}
	}
	profile := slices.Clone(order[len(rulingHead):])
	order = append(order, rulingTail...)
	return func(root *yaml.Node, leaves leafSet) {
		reorder(root, order)
		for _, field := range []string{"refs", "design", "cells"} {
			each(root, field, normalize)
		}
		each(root, "cells", func(cells *yaml.Node) {
			reorder(cells, platforms)
			for _, c := range mapValues(cells) {
				reorder(c, cellKeys)
				leaf(c, leaves)
			}
		})
		for _, f := range profile {
			each(root, f, func(n *yaml.Node) { normalize(n); leaf(n, leaves) })
		}
		each(root, "assertions", func(as *yaml.Node) {
			for _, a := range seqItems(as) {
				assertion(a, leaves)
			}
		})
		each(root, "amendments", func(ams *yaml.Node) {
			for _, am := range seqItems(ams) {
				reorder(am, amendmentKeys)
				each(am, "summary", normalize)
				each(am, "replaces", func(r *yaml.Node) {
					reorder(r, replacesKeys)
					leaf(r, leaves)
				})
				each(am, "accepts", func(a *yaml.Node) {
					reorder(a, acceptsKeys)
					leaf(a, leaves)
				})
				each(am, "assertions", func(as *yaml.Node) {
					for _, a := range seqItems(as) {
						assertion(a, leaves)
					}
				})
			}
		})
	}
}

func defectShape(cfg *config.Config) shaper {
	normalize := normalizeDesignCitation(cfg)
	return func(root *yaml.Node, leaves leafSet) {
		reorder(root, defectKeys)
		each(root, "title", normalize)
		each(root, "owes", func(owes *yaml.Node) {
			for _, o := range seqItems(owes) {
				reorder(o, owesKeys)
				leaf(o, leaves)
				each(o, "ref", func(r *yaml.Node) { assertion(r, leaves) })
			}
		})
	}
}

func passShape(cfg *config.Config) shaper {
	normalize := normalizeDesignCitation(cfg)
	return func(root *yaml.Node, _ leafSet) {
		reorder(root, passKeys)
		each(root, "title", normalize)
	}
}

func primerShape(cfg *config.Config) shaper {
	normalize := normalizeDesignCitation(cfg)
	return func(root *yaml.Node, _ leafSet) {
		reorder(root, primerKeys)
		each(root, "lines", func(lines *yaml.Node) {
			for _, l := range seqItems(lines) {
				reorder(l, lineKeys)
				for _, field := range []string{"wrong", "right", "reference", "why"} {
					each(l, field, normalize)
				}
			}
		})
	}
}

// manifestShape orders the frames by id (a stable sort, so a repeated id keeps
// its order) and each frame's keys. Frames always go in block style: their
// hashes are too long for a line.
func manifestShape(root *yaml.Node, _ leafSet) {
	reorder(root, manifestKeys)
	each(root, "frames", func(frames *yaml.Node) {
		if frames.Kind != yaml.SequenceNode {
			return
		}
		slices.SortStableFunc(frames.Content, func(a, b *yaml.Node) int {
			return strings.Compare(frameID(a), frameID(b))
		})
		for _, f := range frames.Content {
			reorder(f, frameKeys)
			each(f, "figma", func(provenance *yaml.Node) { reorder(provenance, figmaProvenanceKeys) })
		}
	})
}

// frameID is a frame's id, or "" when it has none.
func frameID(f *yaml.Node) string {
	if ids := values(f, "id"); len(ids) > 0 {
		return ids[0].Value
	}
	return ""
}
