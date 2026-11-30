// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// These tests check the skills' text from outside the package: they import
// internal/cli, which imports internal/skills, which imports this package,
// so an in-package test importing cli would be an import cycle.
package skills_test

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"unicode"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/c65llc/gantry/core"
	"github.com/c65llc/gantry/internal/cli"
	installer "github.com/c65llc/gantry/internal/skills"
	"github.com/c65llc/gantry/skills"
)

// TestSkillSections: every body has a "# " title, then exactly the H2
// sections When to use, Workflow and Rules in that order, and the Workflow
// is a numbered list starting at 1.
func TestSkillSections(t *testing.T) {
	for _, s := range skills.All() {
		t.Run(s.Name, func(t *testing.T) {
			assert.NoError(t, checkSections(s.Body))
		})
	}
}

func TestCheckSectionsRejects(t *testing.T) {
	for name, body := range map[string]string{
		"no title":        "## When to use\n\nx\n\n## Workflow\n\n1. x\n\n## Rules\n\n- x\n",
		"missing rules":   "# T\n\n## When to use\n\nx\n\n## Workflow\n\n1. x\n",
		"wrong order":     "# T\n\n## Workflow\n\n1. x\n\n## When to use\n\nx\n\n## Rules\n\n- x\n",
		"extra section":   "# T\n\n## When to use\n\nx\n\n## Workflow\n\n1. x\n\n## Rules\n\n- x\n\n## More\n\nx\n",
		"unnumbered flow": "# T\n\n## When to use\n\nx\n\n## Workflow\n\n- x\n\n## Rules\n\n- x\n",
		"empty rules":     "# T\n\n## When to use\n\nx\n\n## Workflow\n\n1. x\n\n## Rules\n",
	} {
		t.Run(name, func(t *testing.T) {
			assert.Error(t, checkSections(body))
		})
	}
	assert.NoError(t, checkSections("# T\n\n## When to use\n\nx\n\n## Workflow\n\n1. x\n2. y\n\n## Rules\n\n- x\n"))
	// A "## " line inside a fenced block is not a section.
	assert.NoError(t, checkSections("# T\n\n## When to use\n\nx\n\n## Workflow\n\n1. x\n\n```md\n## Not a section\n```\n\n## Rules\n\n- x\n"))
}

// checkSections reports how body departs from the runbook shape.
func checkSections(body string) error {
	lines := strings.Split(body, "\n")
	if !strings.HasPrefix(lines[0], "# ") {
		return fmt.Errorf("body must open with a # title")
	}
	var heads []string
	content := map[string]string{}
	cur := ""
	var f fences
	for _, l := range lines[1:] {
		if _, code := f.line(l); !code && strings.HasPrefix(l, "## ") {
			cur = strings.TrimPrefix(l, "## ")
			heads = append(heads, cur)
			continue
		}
		if cur != "" {
			content[cur] += l + "\n"
		}
	}
	want := []string{"When to use", "Workflow", "Rules"}
	if !slices.Equal(heads, want) {
		return fmt.Errorf("sections are %q, want %q", heads, want)
	}
	for _, h := range want {
		if strings.TrimSpace(content[h]) == "" {
			return fmt.Errorf("section %q is empty", h)
		}
	}
	if !strings.HasPrefix(strings.TrimSpace(content["Workflow"]), "1. ") {
		return fmt.Errorf("the Workflow must be a numbered list starting at 1")
	}
	return nil
}

// --- References to commands, flags, tools and rules --------------------------

// The tests below check that every command, flag, MCP tool and rule ID a
// skill or a doc names is real, so a renamed one breaks the build instead of
// an agent.
//
// Code is the text inside inline code spans (`…`) and every line of a fenced
// code block. Every "gantry" followed by whitespace in code starts an
// invocation: optional global flags, then a command that must be in
// cli.Commands (and, for a group such as skills, a subcommand of it), then
// flags that must be that command's or global flags (a flag with an Arg
// consumes the next word), then bare words, which are allowed only when the
// command takes positional arguments (Args is set). A quoted string is one
// word. The invocation ends at the end of the code, or at "#", "|", "&&",
// "||", ";" or ")". So `gantry.yaml` is not an invocation, and a made-up
// subcommand such as `gantry skills remove` fails.
//
// A rule ID is a kebab-case word with at least one hyphen. It is checked
// only in a rules context, defined so that ordinary kebab-case words
// (skill names such as `gantry-file`, paths, flags) are never mistaken for
// one:
//
//   - in prose: a run of inline code spans joined only by ", ", " and ",
//     " or ", ", and " or ", or " (one span alone is a run of one) that is
//     immediately preceded by the word "rule", "rules", "finding" or
//     "findings", or immediately followed by one of them. Every kebab-case
//     span in such a run must be a rule ID.
//   - in prose: a run of spans (as above) that opens a list item and is
//     followed by a colon, as in "- `ref-unresolved` and `frame-unresolved`:
//     fix the ID". The skills list the rules to act on this way.
//   - in a fenced code block: the value of a JSON "rule" key,
//     "rule": "<id>".
//
// A rule ID is real when core.Rules() lists it. An MCP tool is a word
// gantry_ followed by lowercase letters, digits and underscores, anywhere
// in the text; it is real when mcp.Tools() lists it (see mcp_test.go).
//
// Plain prose (outside code spans and fences) cannot be checked like code:
// a made-up command reads just like one. So prose is held to two narrower
// rules. A command named after a lowercase "gantry" belongs in a code span,
// where the check above covers its flags, so "gantry lint" in prose is an
// error. And "run gantry <word>" (or runs, running, rerun) must name a real
// command. A skill's description is a plain sentence, shown where code spans
// are not rendered, so it is held to the second rule only.

var (
	inlineCode   = regexp.MustCompile("`([^`\n]+)`")
	ruleShape    = regexp.MustCompile(`^[a-z][a-z0-9]*(-[a-z0-9]+)+$`)
	jsonRule     = regexp.MustCompile(`"rule"\s*:\s*"([^"]*)"`)
	invocation   = regexp.MustCompile(`(?:^|[^A-Za-z0-9_./-])gantry\s`)
	ruleWord     = `(?i:rules?|findings?)`
	ruleBefore   = regexp.MustCompile(`(?:^|\W)` + ruleWord + `\s+$`)
	ruleAfter    = regexp.MustCompile(`^\s+` + ruleWord + `(?:\W|$)`)
	itemStart    = regexp.MustCompile(`^\s*(?:[-*]|\d+\.)\s+$`)
	itemColon    = regexp.MustCompile(`^\s*:`)
	runSeparator = regexp.MustCompile(`^(?:,\s+|\s+and\s+|\s+or\s+|,\s+and\s+|,\s+or\s+)$`)
	// proseGantry is "gantry" in prose: what precedes it, and what is
	// attached to it ("." of a sentence, ".yaml" of a file). proseWord is
	// the word after it; matching it separately keeps "gantry gantry
	// lint" from hiding the second "gantry".
	proseGantry = regexp.MustCompile(`(^|[^A-Za-z0-9_./-])gantry(\S*)`)
	proseWord   = regexp.MustCompile(`^\s+([a-z][a-z0-9-]*)`)
	proseRun    = regexp.MustCompile(`(?i)\b(?:re)?run(?:s|ning)?\s+$`)
	toolWord    = regexp.MustCompile(`\bgantry_[a-z0-9_]+\b`)
)

// checkProse reports every command reference in prose lines that breaks the
// prose rules above; requireCode is false for a description.
func checkProse(prose []string, requireCode bool) []string {
	var problems []string
	for _, l := range prose {
		l = inlineCode.ReplaceAllString(l, " ")
		for _, m := range proseGantry.FindAllStringSubmatchIndex(l, -1) {
			attached := l[m[4]:m[5]]
			if strings.ContainsFunc(attached, func(r rune) bool { return r == '-' || r == '_' || r == '\'' || unicode.IsLetter(r) }) {
				continue // gantry.yaml, gantry-file, gantry_show, gantry's: not the command
			}
			word := ""
			if w := proseWord.FindStringSubmatch(l[m[1]:]); attached == "" && w != nil {
				word = w[1] // after "gantry." the sentence has ended
			}
			_, isCommand := commandByName(word)
			switch {
			case word == "":
				// A bare "run gantry" names no command to check.
			case proseRun.MatchString(l[:m[3]]) && !isCommand:
				problems = append(problems, fmt.Sprintf("run gantry %s: not a command", word))
			case requireCode && isCommand:
				problems = append(problems, fmt.Sprintf("gantry %s: put the command in a code span", word))
			}
		}
	}
	return problems
}

// fences follows fenced code blocks line by line, as CommonMark does: only a
// run of the opener's character at least as long closes a fence, and a line
// indented four spaces never opens one.
type fences struct{ open, info string }

var (
	fenceOpen = regexp.MustCompile("^ {0,3}(`{3,}|~{3,})\\s*([^`\\s]*)")
	fenceEnd  = regexp.MustCompile("^ {0,3}(`{3,}|~{3,})\\s*$")
)

// line feeds l to f and reports whether it is a fence line, and whether it
// is inside a block (fence lines included).
func (f *fences) line(l string) (fence, code bool) {
	l = strings.TrimRight(l, "\r")
	if f.open != "" {
		if m := fenceEnd.FindStringSubmatch(l); m != nil && m[1][0] == f.open[0] && len(m[1]) >= len(f.open) {
			f.open, f.info = "", ""
			return true, true
		}
		return false, true
	}
	if m := fenceOpen.FindStringSubmatch(l); m != nil {
		f.open, f.info = m[1], m[2]
		return true, true
	}
	return false, false
}

// unclosedFence returns the line of the fence body leaves open, or "".
func unclosedFence(body string) string {
	var f fences
	opener := ""
	for _, l := range strings.Split(body, "\n") {
		if fence, _ := f.line(l); fence && f.open != "" {
			opener = l
		}
	}
	if f.open == "" {
		return ""
	}
	return opener
}

// codeAndProse splits body into code (inline spans and fenced lines) and the
// prose lines outside fences.
func codeAndProse(body string) (code, prose []string) {
	var f fences
	for _, l := range strings.Split(body, "\n") {
		fence, inCode := f.line(l)
		if fence {
			continue
		}
		if inCode {
			code = append(code, l)
			continue
		}
		prose = append(prose, l)
		for _, m := range inlineCode.FindAllStringSubmatch(l, -1) {
			code = append(code, m[1])
		}
	}
	return code, prose
}

// commandByName returns the cli command called name.
func commandByName(name string) (cli.Command, bool) {
	for _, c := range cli.Commands {
		if c.Name == name {
			return c, true
		}
	}
	return cli.Command{}, false
}

// findFlag returns the flag spelled tok ("--json", "--dir=x") among flags,
// and whether its value was attached with "=".
func findFlag(tok string, flags []cli.Flag) (cli.Flag, bool, bool) {
	name := strings.TrimLeft(tok, "-")
	name, _, attached := strings.Cut(name, "=")
	for _, f := range flags {
		if f.Name == name {
			return f, attached, true
		}
	}
	return cli.Flag{}, false, false
}

// checkInvocation checks the words after one "gantry".
func checkInvocation(words []string) []string {
	var problems []string
	i := 0
	// Global flags.
	for i < len(words) && strings.HasPrefix(words[i], "-") {
		f, attached, ok := findFlag(words[i], cli.GlobalFlags)
		if !ok {
			return []string{fmt.Sprintf("gantry %s: unknown global flag", words[i])}
		}
		i++
		if f.Arg != "" && !attached {
			i++
		}
	}
	if i >= len(words) {
		return []string{"gantry: no command"}
	}
	cmd, ok := commandByName(words[i])
	if !ok {
		return []string{fmt.Sprintf("gantry %s: not a command", words[i])}
	}
	if len(cmd.Subcommands) > 0 {
		group := cmd.Name
		i++
		if i >= len(words) || strings.HasPrefix(words[i], "-") {
			return []string{fmt.Sprintf("gantry %s: no subcommand", group)}
		}
		j := slices.IndexFunc(cmd.Subcommands, func(c cli.Command) bool { return c.Name == words[i] })
		if j < 0 {
			return []string{fmt.Sprintf("gantry %s %s: not a subcommand of %s", group, words[i], group)}
		}
		cmd = cmd.Subcommands[j]
		cmd.Name = group + " " + cmd.Name
	}
	for i++; i < len(words); i++ {
		w := words[i]
		if strings.HasPrefix(w, "-") {
			f, attached, ok := findFlag(w, append(slices.Clone(cmd.Flags), cli.GlobalFlags...))
			if !ok {
				problems = append(problems, fmt.Sprintf("gantry %s %s: not a flag of %s", cmd.Name, w, cmd.Name))
				continue
			}
			if f.Arg != "" && !attached {
				i++
			}
			continue
		}
		if cmd.Args == "" {
			problems = append(problems, fmt.Sprintf("gantry %s %s: %s takes no arguments or subcommands", cmd.Name, w, cmd.Name))
		}
	}
	return problems
}

// shellWords splits s on white space, as a shell does for the quoting a doc
// uses: a '…' or "…" string is part of one word, quotes kept.
func shellWords(s string) []string {
	var words []string
	var cur strings.Builder
	var quote rune
	for _, r := range s {
		switch {
		case quote != 0:
			cur.WriteRune(r)
			if r == quote {
				quote = 0
			}
		case r == '\'' || r == '"':
			quote = r
			cur.WriteRune(r)
		case unicode.IsSpace(r):
			if cur.Len() > 0 {
				words = append(words, cur.String())
				cur.Reset()
			}
		default:
			cur.WriteRune(r)
		}
	}
	if cur.Len() > 0 {
		words = append(words, cur.String())
	}
	return words
}

// invocationWords splits the text after "gantry" into words, stopping at
// the first shell separator or comment.
func invocationWords(rest string) []string {
	var words []string
	for _, w := range shellWords(rest) {
		if strings.HasPrefix(w, "#") || slices.Contains([]string{"|", "&&", "||", ";"}, w) {
			break
		}
		if trimmed, cut := strings.CutSuffix(w, ")"); cut {
			if trimmed != "" {
				words = append(words, trimmed)
			}
			break
		}
		words = append(words, w)
	}
	return words
}

// checkCommands reports every invocation in code that is not a real command.
func checkCommands(code []string) []string {
	var problems []string
	for _, c := range code {
		starts := invocation.FindAllStringIndex(c, -1)
		for i, m := range starts {
			end := len(c) // an invocation runs to the next one at most
			if i+1 < len(starts) {
				end = starts[i+1][0]
			}
			problems = append(problems, checkInvocation(invocationWords(c[m[1]-1:end]))...)
		}
	}
	return problems
}

// knownRule reports whether id is a real rule ID.
func knownRule(id string) bool {
	return slices.ContainsFunc(core.Rules(), func(r core.RuleInfo) bool { return r.ID == id })
}

// ruleIDsInContext returns every kebab-case token in a rules context: the
// spans of each run of inline code in a prose line that is immediately
// preceded or followed by a rule word, and JSON "rule" values in code.
func ruleIDsInContext(code, prose []string) []string {
	var ids []string
	for _, c := range code {
		for _, m := range jsonRule.FindAllStringSubmatch(c, -1) {
			ids = append(ids, m[1])
		}
	}
	for _, l := range prose {
		spans := inlineCode.FindAllStringSubmatchIndex(l, -1)
		for start := 0; start < len(spans); {
			end := start // the run is spans[start..end]
			for end+1 < len(spans) && runSeparator.MatchString(l[spans[end][1]:spans[end+1][0]]) {
				end++
			}
			before := l[:spans[start][0]]
			after := l[spans[end][1]:]
			listed := itemStart.MatchString(before) && itemColon.MatchString(after)
			if ruleBefore.MatchString(before) || ruleAfter.MatchString(after) || listed {
				for _, s := range spans[start : end+1] {
					if tok := l[s[2]:s[3]]; ruleShape.MatchString(tok) {
						ids = append(ids, tok)
					}
				}
			}
			start = end + 1
		}
	}
	return ids
}

// checkRules reports every rule ID in a rules context that is not real.
func checkRules(code, prose []string) []string {
	var problems []string
	for _, id := range ruleIDsInContext(code, prose) {
		if !knownRule(id) {
			problems = append(problems, fmt.Sprintf("%q is not a rule ID", id))
		}
	}
	return problems
}

// checkReferences is every command and rule problem in body.
func checkReferences(body string) []string {
	code, prose := codeAndProse(body)
	return slices.Concat(checkCommands(code), checkRules(code, prose), checkProse(prose, true))
}

func TestSkillsReferenceRealCommandsAndRules(t *testing.T) {
	for _, s := range skills.All() {
		t.Run(s.Name, func(t *testing.T) {
			assert.Empty(t, checkReferences(s.Body))
			assert.Empty(t, checkProse([]string{s.Description}, false))
		})
	}
}

// TestCheckProseEdgeCases: a repeated "gantry" does not hide the command
// after it, and a bare "run gantry" ending a sentence names no command, so
// there is nothing to check. A description may name a command without
// backticks, but a command it runs must be real.
func TestCheckProseEdgeCases(t *testing.T) {
	assert.Equal(t, []string{"gantry lint: put the command in a code span"},
		checkProse([]string{"Then gantry gantry lint reports it."}, true))
	assert.Equal(t, []string{"run gantry check: not a command"},
		checkProse([]string{"The gantry run gantry check line."}, true))
	assert.Empty(t, checkProse([]string{"Run gantry.", "Then rerun gantry"}, true))
	assert.Empty(t, checkProse([]string{"Use it, keeping gantry lint passing; run gantry fmt first."}, false))
	assert.NotEmpty(t, checkProse([]string{"Use it, and run gantry check after."}, false))
	assert.NotEmpty(t, checkProse([]string{"Use it, and run gantry after."}, false))
	assert.Empty(t, checkProse([]string{"The gantry.yaml file, the gantry-file skill and gantry_show are not commands."}, true))
}

func TestShellWordsKeepsQuotedStringsWhole(t *testing.T) {
	assert.Equal(t, []string{"new", "defect", `--title`, `"what is 'wrong'"`, "--class", "x"},
		shellWords(`new defect --title "what is 'wrong'" --class x`))
	assert.Equal(t, []string{"a", "'b c"}, shellWords("a 'b c"))
}

// TestSkillFencesAreBalanced: every fenced code block a skill body opens is
// closed. An unclosed one would run to the end of the section file it is
// installed into, and every later install would refuse that file.
func TestSkillFencesAreBalanced(t *testing.T) {
	for _, s := range skills.All() {
		t.Run(s.Name, func(t *testing.T) {
			assert.Empty(t, unclosedFence(s.Body))
		})
	}
	assert.Equal(t, "```bash", unclosedFence("# T\n\n```bash\nx\n"))
	assert.Equal(t, "````", unclosedFence("````\n```\n"))
	assert.Equal(t, "~~~", unclosedFence("~~~\n```\n```\n"))
	assert.Empty(t, unclosedFence("```\nx\n```\n    ```\n"))
}

// TestSkillsReferenceSomething guards the checks above against passing
// vacuously: every skill runs lint, and between them the skills name rules
// in a rules context.
func TestSkillsReferenceSomething(t *testing.T) {
	var ids []string
	for _, s := range skills.All() {
		code, prose := codeAndProse(s.Body)
		assert.True(t, slices.ContainsFunc(code, func(c string) bool { return strings.Contains(c, "gantry lint") }),
			"%s never runs gantry lint", s.Name)
		ids = append(ids, ruleIDsInContext(code, prose)...)
	}
	for _, id := range []string{"generated-stale", "defect-closed-owing", "owes-unresolved", "assertion-unresolved", "evidence-not-pulled"} {
		assert.Contains(t, ids, id)
	}
}

func TestCheckReferencesFindsMadeUpCommandsAndRules(t *testing.T) {
	bad := map[string]string{
		"made-up command":            "Run `gantry check`.",
		"made-up command in fence":   "```bash\ngantry publish --all\n```\n",
		"subcommand of a command":    "Run `gantry lint all`.",
		"made-up subcommand":         "Run `gantry skills remove`.",
		"missing subcommand":         "Run `gantry skills`.",
		"flag before subcommand":     "Run `gantry skills --dry-run install`.",
		"flag of a sibling":          "Run `gantry skills list --dry-run`.",
		"argument to list":           "Run `gantry skills list all`.",
		"made-up hook":               "Run `gantry hook cursor`.",
		"argument to lint":           "Run `gantry lint everything`.",
		"made-up flag":               "Run `gantry lint --quiet`.",
		"made-up flag of new":        "Run `gantry new defect --sev blocking`.",
		"made-up global flag":        "Run `gantry --root x lint`.",
		"no command":                 "Run `gantry --dir x`.",
		"made-up rule before":        "Fix the rule `screen-too-big`.",
		"made-up rule after":         "Fix every `screen-too-big` finding.",
		"made-up rule in a run":      "The `ref-unresolved`, `generated-stale` or `screen-too-big` rules.",
		"made-up rule in a list":     "- `screen-too-big`: shrink it.\n",
		"made-up rule in a list run": "- `ref-unresolved` and `screen-too-big`: fix them.\n",
		"made-up rule in json":       "```json\n{\"rule\": \"screen-too-big\"}\n```\n",
		"inside a longer fence":      "````md\n```\ngantry check\n```\n````\n",
		"command in plain prose":     "Then gantry lint reports it.",
		"made-up command in prose":   "Then run gantry check.",
		"bare run in prose":          "Rerun gantry after the edit.",
		"inside a tilde fence":       "~~~\n```\ngantry check\n~~~\n",
		"argument to a bare group":   "Run `gantry evidence add --platform ios --appearance dark --bogus`.",
	}
	for name, body := range bad {
		t.Run(name, func(t *testing.T) {
			assert.NotEmpty(t, checkReferences(body))
		})
	}
}

func TestCheckReferencesAcceptsRealOnesAndOrdinaryWords(t *testing.T) {
	good := strings.Join([]string{
		"Edit `gantry.yaml` and use the `gantry-file` skill.",
		"Run `gantry fmt`, then `gantry lint --json` (`gantry --dir app lint --strict`).",
		"Run `gantry init --profile minimal` and `gantry show mobile-tab-bar --json`.",
		"Run `gantry new defect --title \"Bar clips\" --class unread --ruling mobile-tab-bar --frame f1`.",
		"Run `gantry close D-042 --owes primer:ios:tab-bar-safe-area` or `gantry evidence ls --pass 037`.",
		"Run `gantry skills install --agent codex --dry-run`, `gantry skills list`, `gantry skills hooks pre-commit` and `gantry skills mcp --read-only codex`.",
		"The hook runs `gantry hook claude-code`; the server is `gantry mcp --read-only`.",
		"A `mobile-tab-bar` ruling and the `gantry-close` skill are not rules.",
		"The `ref-unresolved`, `frame-unresolved` and `generated-stale` rules; a `defect-closed-owing` finding.",
		"- `ref-unresolved` and `frame-unresolved`: fix the ID.\n- The `gantry-file` skill: not a list of rules.",
		"```bash\ngantry fmt   # canonical form\ngantry lint --json | jq .\n```",
		"```json\n{\"rule\": \"owes-unresolved\"}\n```",
		"The gantry reference, Gantry's lint and the gantry-adopt skill are prose.",
	}, "\n")
	assert.Empty(t, checkReferences(good))
}

// --- Forbidden instructions --------------------------------------------------

// A skill never tells an agent to hand-edit generated/, or to skip gantry
// lint. Each forbidden pattern below matches the instruction, and its "verb"
// group is the word that gives it. A match is allowed only when it is
// negated: "never", "do not", "don't" or "not" comes before the verb, in the
// verb's own clause (after the last ".", ";", ",", ":" or dash before the
// verb). So "Never hand-edit `generated/`" is allowed, and "Edit
// `generated/`; never mind" and "If lint is not installed, skip lint" are
// not. This cannot catch every paraphrase; together with the positive checks
// after it, it catches the plain ones.

var (
	negation  = regexp.MustCompile(`(?i)\b(never|do not|don't|not)\b`)
	forbidden = []*regexp.Regexp{
		// Editing generated output by hand.
		regexp.MustCompile("(?i)\\b(?P<verb>hand-edit|edit|modify|change|update|write|fix)\\b[^.]*`?generated/"),
		regexp.MustCompile("(?i)`?generated/`?[^.]*\\b(?P<verb>by hand)\\b"),
		// Skipping lint, or the hook.
		regexp.MustCompile(`(?i)\b(?P<verb>skip|omit|bypass)\b[^.]*\blint\b`),
		regexp.MustCompile("(?i)\\b(?P<verb>without) (running )?`?(gantry )?lint"),
		regexp.MustCompile(`(?i)(?P<verb>--no-verify)`),
		// Hand-editing a record's history, or its ID.
		regexp.MustCompile(`(?i)\b(?P<verb>renumber|reuse)\b[^.]*\b(IDs?|defects?)\b`),
	}
)

// clauseBreak is punctuation that ends a clause.
var clauseBreak = regexp.MustCompile(`[.;,:]\s|\s[-–—]+\s`)

// negated reports whether the match m of re in l is negated: a negation
// comes before its verb, in the verb's own clause.
func negated(re *regexp.Regexp, l string, m []int) bool {
	verb := m[2*re.SubexpIndex("verb")]
	clause := 0
	for _, b := range clauseBreak.FindAllStringIndex(l[:verb], -1) {
		clause = b[1]
	}
	return negation.MatchString(l[clause:verb])
}

// checkForbidden returns every line of body that gives a forbidden
// instruction.
func checkForbidden(body string) []string {
	var out []string
	for _, l := range strings.Split(body, "\n") {
		if slices.ContainsFunc(forbidden, func(re *regexp.Regexp) bool {
			return slices.ContainsFunc(re.FindAllStringSubmatchIndex(l, -1), func(m []int) bool { return !negated(re, l, m) })
		}) {
			out = append(out, l)
		}
	}
	return out
}

func TestSkillsGiveNoForbiddenInstruction(t *testing.T) {
	for _, s := range skills.All() {
		t.Run(s.Name, func(t *testing.T) {
			assert.Empty(t, checkForbidden(s.Body))
			assert.NotContains(t, s.Body, "gantry skills", "the skills are read after install; installing is the guide's job")
			assert.NotContains(t, s.Body, installer.StartMarker, "a marker in a skill would break its own section")
			assert.NotContains(t, s.Body, installer.EndMarker, "a marker in a skill would break its own section")
		})
	}
}

func TestCheckForbiddenCatchesThePlainForms(t *testing.T) {
	for _, l := range []string{
		"Edit `generated/ledger.md` to add the row.",
		"Fix the page in generated/ by hand.",
		"Skip `gantry lint` when in a hurry.",
		"Commit without running lint.",
		"Commit with --no-verify.",
		"Renumber the defect to close the gap.",
		// A negation after the verb, or in another sentence, does not negate it.
		"Edit `generated/ledger.md`; never mind the hook.",
		"Skip `gantry lint`, as it is not needed.",
		"Do not wait. Edit `generated/ledger.md` now.",
		"Never hand-edit `generated/`. Edit `generated/ledger.md` instead.",
		// A negation in an earlier clause governs that clause, not the verb.
		"Do not worry, edit generated/ by hand.",
		"If lint is not installed, skip lint.",
		"It is not hard: edit `generated/` directly.",
		"Not now - skip lint.",
	} {
		assert.NotEmpty(t, checkForbidden(l), l)
	}
	for _, l := range []string{
		"Never hand-edit `generated/`; run `gantry generate`.",
		"Do not skip `gantry lint`.",
		"`generated/` is written by `gantry generate`.",
		"`generated/` is never edited by hand.",
		"Never commit with --no-verify.",
		"Never renumber or reuse an ID.",
	} {
		assert.Empty(t, checkForbidden(l), l)
	}
}

// TestSkillsSayTheLoadBearingRules pins the sentences each skill exists to
// teach, so an edit cannot quietly drop one.
func TestSkillsSayTheLoadBearingRules(t *testing.T) {
	want := map[string][]string{
		"gantry": {
			"gantry fmt", "gantry lint --json", "Never hand-edit `generated/`",
			"No ruling for a pattern means stop", "`gantry.yaml`", "Prefer the MCP tools",
		},
		"gantry-file": {
			"gantry new defect", "`gantry_defect_new`", "--frame", "`frames`",
			"gantry evidence add", "`gantry_evidence_get`", "`unruled`", "`defect-ruling-missing`",
		},
		"gantry-close": {
			"`owes`", "gantry close", "`gantry_defect_close`", "`defect-closed-owing`",
			"`owes-unresolved`", "`baseVersion`",
		},
		"gantry-pass": {
			"gantry new pass", "gantry evidence add", "--pass", "`gantry_evidence_get`",
			"gantry evidence pull", "Read every frame", "`evidence-not-pulled`",
		},
		"gantry-amend": {
			"gantry amend", "`gantry_ruling_amend`", "`replaces`", "`ruling-edited-without-amendment`",
			"`amendment-replaces-missing`", "`baseVersion`", "`evidence`",
		},
		"gantry-adopt": {
			"gantry init", "gantry doctor", "Keep every published ID", "`legacyDuplicateOf`",
			"gantry lint --update-baseline", "gantry generate", "gantry import", "parser is project-specific",
			"A representative slice does not prove the format",
		},
	}
	byName := map[string]skills.Skill{}
	for _, s := range skills.All() {
		byName[s.Name] = s
	}
	for name, phrases := range want {
		s, ok := byName[name]
		require.True(t, ok, name)
		for _, p := range phrases {
			assert.Contains(t, s.Body, p, "%s must say %q", name, p)
		}
	}
}

// --- The guide -----------------------------------------------------------------

// guide returns docs/guides/agents.md.
func guide(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "docs", "guides", "agents.md"))
	require.NoError(t, err)
	return string(data)
}

// docCode splits a doc into its commands and prose: inline spans and shell
// blocks only, since a doc also quotes JSON and Markdown whose own
// backticks and quotes are not invocations. Its prose is held to the
// skills' prose rules.
func docCode(doc string) (code, prose []string) {
	var f fences
	for _, l := range strings.Split(doc, "\n") {
		fence, inCode := f.line(l)
		switch {
		case fence:
		case inCode && (f.info == "bash" || f.info == "sh"):
			code = append(code, l)
		case !inCode:
			prose = append(prose, l)
			for _, m := range inlineCode.FindAllStringSubmatch(l, -1) {
				code = append(code, m[1])
			}
		}
	}
	return code, prose
}

// docSection returns the part of doc from the line "## <heading>" to the
// next "## " line, or all of doc when heading is empty.
func docSection(t *testing.T, doc, heading string) string {
	t.Helper()
	if heading == "" {
		return doc
	}
	_, rest, ok := strings.Cut(doc, "\n## "+heading+"\n")
	require.True(t, ok, "no section %q", heading)
	section, _, _ := strings.Cut(rest, "\n## ")
	return section
}

// TestDocsReferenceRealCommandsAndRules: the agents and app guides, the MCP
// reference and the README's Agents and App sections name commands, tools
// and rules the way the skills do, so they are held to the same checks.
func TestDocsReferenceRealCommandsAndRules(t *testing.T) {
	for _, d := range []struct{ file, heading string }{
		{"docs/guides/agents.md", ""}, {"docs/reference/mcp.md", ""}, {"README.md", "Agents"},
		{"docs/guides/app.md", ""}, {"README.md", "App"},
	} {
		t.Run(d.file, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join("..", filepath.FromSlash(d.file)))
			require.NoError(t, err)
			text := docSection(t, string(data), d.heading)
			code, prose := docCode(text)
			assert.NotEmpty(t, code)
			assert.Empty(t, checkCommands(code))
			assert.Empty(t, checkProse(prose, true))
			assert.Empty(t, checkRules(code, prose))
			assert.Empty(t, checkTools(text), "a gantry_ name that is not an MCP tool")
		})
	}
	assert.True(t, slices.ContainsFunc(func() []string { c, _ := docCode(guide(t)); return c }(),
		func(c string) bool { return strings.Contains(c, "gantry skills install") }))
}
