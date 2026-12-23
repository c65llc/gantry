// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Package scaffold writes records without hand-editing YAML: new rulings,
// defects and passes, an amendment appended to a ruling, and a defect
// closed with the owes that discharge it. Every function returns the file's
// project-relative path and its canonical bytes (they have been through
// format.File) and writes nothing: the caller writes, then re-lints. None
// reads the clock; a date is the caller's to supply.
package scaffold

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/c65llc/gantry/internal/config"
	"github.com/c65llc/gantry/internal/format"
	"github.com/c65llc/gantry/internal/frontmatter"
	"github.com/c65llc/gantry/internal/project"
	"github.com/c65llc/gantry/internal/records"
)

var (
	kebab        = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	assertKinds  = []string{"ui-test", "unit-test", "gate-check", "geometry-fn"}
	assertGrammr = "assertion:<kind>:<platform>:<symbol>"
)

// NewRuling is the stub of a ruling: status proposed, the noun, every
// configured platform's cell empty, and an empty value for each required
// field. A proposed ruling owes nothing, so the stub lints clean until it is
// ruled.
func NewRuling(p *project.Project, id, noun string) (file string, data []byte, err error) {
	if !kebab.MatchString(id) {
		return "", nil, fmt.Errorf("ruling id %q must be kebab-case: lower-case words joined by -", id)
	}
	file = path.Join(p.Config.Content, "rulings", id+".md")
	if r := p.Rulings[id]; r != nil && project.IsBase(r) {
		return "", nil, fmt.Errorf("ruling %s is base %q's; to replace it, list it in extends.overrides in %s with the reason, then write %s", id, r.Base, config.FileName, file)
	}
	if _, taken := p.Rulings[id]; taken || p.Sources[file] != nil {
		return "", nil, fmt.Errorf("ruling %s already exists", id)
	}
	front := mapping("id", str(id), "noun", str(noun), "status", str("proposed"))
	if slices.Contains(p.Config.RequiredRulingFields, "owner") {
		add(front, "owner", str(""))
	}
	cells := mapping()
	for _, pf := range p.Config.PlatformOrder {
		add(cells, pf, str(""))
	}
	add(front, "cells", cells)
	for _, field := range p.Config.RequiredRulingFields {
		switch field {
		case "noun", "owner", "cells":
		case "assertion":
			add(front, "assertions", &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq", Style: yaml.FlowStyle})
		default:
			add(front, field, str(""))
		}
	}
	data, err = render(p, file, front, nil)
	return file, data, err
}

// DefectOpts is what NewDefect writes.
type DefectOpts struct {
	Title, Class, Severity, Source   string
	Rulings, Platforms, Apps, Frames []string
	// Body is the account of what is wrong, as Markdown; nil writes none.
	Body *string
}

// NewDefect writes an open defect under the next ID: one more than the
// largest number any existing defect ID carries (a letter suffix such as
// D-249b counts as 249), zero-padded to the configured width. Existing IDs
// are never re-padded.
func NewDefect(p *project.Project, o DefectOpts) (id, file string, data []byte, err error) {
	// A file that did not parse, or whose id differs from its name, still
	// holds its number, so the next file is never one that exists.
	id = records.FormatDefectID(records.NextDefectNumber(p.DefectNames(), p.Config.DefectID), p.Config.DefectID)
	file, data, err = NewDefectWithID(p, id, o)
	if err != nil {
		return "", "", nil, err
	}
	return id, file, data, nil
}

// NewDefectWithID renders a new defect using an ID already reserved by the
// caller's batch planner. It refuses invalid or occupied canonical identities.
// The planner must reserve numbers across all existing and planned file names.
func NewDefectWithID(p *project.Project, id string, o DefectOpts) (file string, data []byte, err error) {
	if strings.TrimSpace(o.Title) == "" {
		return "", nil, errors.New("a defect needs a title")
	}
	number, suffix, valid := records.ParseDefectID(id, p.Config.DefectID)
	if !valid || number <= 0 || suffix != "" || records.FormatDefectID(number, p.Config.DefectID) != id {
		return "", nil, fmt.Errorf("defect identity %q is not a canonical new ID; allocate a current ID and retry", id)
	}
	file = path.Join(p.Config.Content, "defects", id+".md")
	_, recordExists := p.Defects[id]
	_, fileExists := p.Sources[file]
	if recordExists || fileExists {
		return "", nil, fmt.Errorf("defect %s already exists; allocate a current ID and retry", id)
	}
	front := mapping("id", str(id), "title", str(o.Title))
	addList(front, "platforms", o.Platforms)
	addList(front, "apps", o.Apps)
	addList(front, "rulings", o.Rulings)
	addIf(front, "severity", o.Severity)
	addIf(front, "class", o.Class)
	add(front, "status", str("open"))
	addIf(front, "source", o.Source)
	addList(front, "frames", o.Frames)
	var body []byte
	if o.Body != nil && strings.TrimSpace(*o.Body) != "" {
		body = []byte("\n" + strings.TrimSpace(*o.Body) + "\n")
	}
	data, err = render(p, file, front, body)
	return file, data, err
}

// PassChange is what EditPass sets: the whole of a pass's front matter but
// its ID, and its account when Body is given.
type PassChange struct {
	Title, Date, Status                            string
	Apps, Platforms, Appearances, Rulings, Defects []string
	Body                                           *string
}

// EditPass replaces what pass passID's file says of it: a list given empty
// is dropped, and an empty Date or Status keeps the one there was. Its
// directory keeps the slug it was made with.
func EditPass(p *project.Project, passID string, c PassChange) (file string, data []byte, err error) {
	pass, ok := p.Passes[passID]
	if !ok {
		return "", nil, fmt.Errorf("no pass %s", passID)
	}
	if strings.TrimSpace(c.Title) == "" {
		return "", nil, errors.New("a pass needs a title")
	}
	if c.Status != "" && c.Status != "open" && c.Status != "landed" {
		return "", nil, fmt.Errorf("status must be open or landed, not %s", c.Status)
	}
	data, err = editWithBody(p, pass.File, account(c.Body), func(root *yaml.Node) error {
		set(root, "title", str(c.Title))
		if c.Date != "" && c.Date != pass.Date {
			set(root, "date", str(c.Date))
		}
		set(root, "status", str(cmp.Or(c.Status, pass.Status)))
		setList(root, "apps", c.Apps)
		setList(root, "platforms", c.Platforms)
		setList(root, "appearances", c.Appearances)
		setList(root, "rulings", c.Rulings)
		setList(root, "defects", c.Defects)
		return nil
	})
	return pass.File, data, err
}

// account is a record's body as a form gives it, set off from the front
// matter by a blank line; nil when the form gives none.
func account(body *string) *string {
	if body == nil {
		return nil
	}
	text := strings.TrimSpace(*body)
	if text != "" {
		text = "\n" + text + "\n"
	}
	return &text
}

// NewPass writes an open pass dated date (YYYY-MM-DD) under the next
// number, padded to ids.pass.width, in the directory <id>-<slug>.
func NewPass(p *project.Project, slug, title, date string) (id, file string, data []byte, err error) {
	if !kebab.MatchString(slug) {
		return "", "", nil, fmt.Errorf("pass slug %q must be kebab-case: lower-case words joined by -", slug)
	}
	if strings.TrimSpace(title) == "" {
		return "", "", nil, errors.New("a pass needs a title")
	}
	// A pass.md that did not parse still holds the number its directory has.
	taken := slices.Collect(maps.Keys(p.Passes))
	for name := range p.Sources {
		if path.Base(name) == "pass.md" && path.Dir(path.Dir(name)) == path.Join(p.Config.Content, "passes") {
			num, _, _ := strings.Cut(path.Base(path.Dir(name)), "-")
			taken = append(taken, num)
		}
	}
	next := 1
	for _, existing := range taken {
		if n, err := strconv.Atoi(existing); err == nil && n >= next {
			next = n + 1
		}
	}
	id = strconv.Itoa(next)
	if pad := p.Config.PassWidth - len(id); pad > 0 {
		id = strings.Repeat("0", pad) + id
	}
	file = path.Join(p.Config.Content, "passes", id+"-"+slug, "pass.md")
	front := mapping("id", str(id), "title", str(title), "date", str(date), "status", str("open"))
	data, err = render(p, file, front, nil)
	return id, file, data, err
}

// ErrBaseRuling is returned for a change to a ruling read from the base:
// the base's rulings change in the base's own repository, and reach this
// project when its pin moves.
var ErrBaseRuling = errors.New("a base ruling is read-only here")

// ReadOnly is ErrBaseRuling, saying where to change it, when r was read from
// the base, and nil for the project's own ruling.
func ReadOnly(r *records.Ruling) error {
	if !project.IsBase(r) {
		return nil
	}
	return fmt.Errorf("%w: ruling %s is base %q's; amend it in the base's repository and move the pin with gantry extends update, or replace it here with extends.overrides", ErrBaseRuling, r.ID, r.Base)
}

// Amend appends a to the ruling's amendments. Empty optional fields are
// left out.
func Amend(p *project.Project, rulingID string, a records.Amendment) (file string, data []byte, err error) {
	return AmendContent(p, rulingID, a, nil, nil)
}

// AmendContent saves optional current-answer/cell changes with their amendment.
// It preserves omitted fields and returns ErrInvalidRulingChange for invalid
// configured targets/blank cell answers, or ErrBaseRuling for inherited rulings.
// Body nil preserves Markdown; a nil app value restores default inheritance.
func AmendContent(p *project.Project, rulingID string, a records.Amendment, body *string, cells map[string]*CellUpdate) (file string, data []byte, err error) {
	r, ok := p.Rulings[rulingID]
	if !ok {
		return "", nil, fmt.Errorf("no ruling %s", rulingID)
	}
	if err := ReadOnly(r); err != nil {
		return "", nil, err
	}
	if err := checkCellUpdates(p, r, cells); err != nil {
		return "", nil, err
	}
	for _, id := range a.Evidence {
		if !slices.ContainsFunc(p.Manifest.Frames, func(f records.Frame) bool { return f.ID == id }) {
			return "", nil, fmt.Errorf("unknown evidence frame %q", id)
		}
	}
	file = r.File
	node := mapping("date", str(a.Date))
	addIf(node, "pass", a.Pass)
	addIf(node, "by", a.By)
	add(node, "summary", str(a.Summary))
	addIf(node, "change", a.Change)
	switch {
	case a.Replaces.None:
		add(node, "replaces", str("none"))
	case a.Replaces != (records.Replaces{}):
		rep := mapping("ruling", str(a.Replaces.Ruling), "pass", str(a.Replaces.Pass))
		addIf(rep, "section", a.Replaces.Section)
		add(node, "replaces", rep)
	}
	if len(a.Assertions) > 0 {
		list := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
		for _, as := range a.Assertions {
			list.Content = append(list.Content, assertionNode(as))
		}
		add(node, "assertions", list)
	}
	addList(node, "evidence", a.Evidence)
	switch {
	case a.Accepts != nil && a.Accepts.Token != "":
		add(node, "accepts", acceptsToken(a.Accepts))
	case a.Accepts != nil:
		add(node, "accepts", mapping("screen", str(a.Accepts.Screen),
			"score", number(a.Accepts.Score)))
	}
	data, err = editWithBody(p, file, body, func(root *yaml.Node) error {
		applyCellUpdates(root, cells)
		return appendAmendment(root, node)
	})
	return file, data, err
}

// Close sets the defect's status to closed and replaces its owes with owes.
// A nil owes leaves the defect's existing owes alone.
func Close(p *project.Project, defectID string, owes []records.Owe) (file string, data []byte, err error) {
	d, ok := p.Defects[defectID]
	if !ok {
		return "", nil, fmt.Errorf("no defect %s", defectID)
	}
	file = d.File
	data, err = edit(p, file, func(root *yaml.Node) error {
		set(root, "status", str("closed"))
		if owes != nil {
			list := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
			for _, o := range owes {
				list.Content = append(list.Content, oweNode(o))
			}
			set(root, "owes", list)
		}
		return nil
	})
	return file, data, err
}

// DefectChange is what EditDefect writes over a defect: every field a filing
// form shows, so an empty list or string clears that one. Status is "open",
// "fixed" or "wontfix", which needs the WontfixReason; "" keeps the status
// the defect has.
type DefectChange struct {
	DefectOpts
	Status        string
	WontfixReason string
}

// EditDefect replaces defect defectID's title, class, severity, rulings,
// platforms, apps, frames and, when c.Body is given, its account. What it
// owes, its issue and every other field stay as they are, but for the
// reason a wontfix defect gives, which goes when Status reopens it. It does
// not close a defect: Close does, with the proof a close needs.
func EditDefect(p *project.Project, defectID string, c DefectChange) (file string, data []byte, err error) {
	d, ok := p.Defects[defectID]
	if !ok {
		return "", nil, fmt.Errorf("no defect %s", defectID)
	}
	if strings.TrimSpace(c.Title) == "" {
		return "", nil, errors.New("a defect needs a title")
	}
	reason := strings.TrimSpace(c.WontfixReason)
	switch c.Status {
	case "", "open", "fixed":
	case "wontfix":
		if reason == "" {
			return "", nil, errors.New("a defect that will not be fixed needs the reason why")
		}
	default:
		return "", nil, fmt.Errorf("status must be open, fixed or wontfix, not %s; close a defect with its proof instead", c.Status)
	}
	file = d.File
	data, err = editWithBody(p, file, account(c.Body), func(root *yaml.Node) error {
		set(root, "title", str(c.Title))
		setList(root, "platforms", c.Platforms)
		setList(root, "apps", c.Apps)
		setList(root, "rulings", c.Rulings)
		setText(root, "severity", c.Severity)
		setText(root, "class", c.Class)
		setText(root, "status", cmp.Or(c.Status, d.Status))
		if c.Status != "" {
			remove(root, "wontfixReason") // the reason goes with the status it explains
		}
		if c.Status == "wontfix" {
			set(root, "wontfixReason", str(reason))
		}
		setList(root, "frames", c.Frames)
		return nil
	})
	return file, data, err
}

// ParseOwe reads one --owes value: assertion:<kind>:<platform>:<symbol>,
// primer:<platform>:<line-id>, gate:<gate>#<check> or
// amendment:<ruling>@<date>.
func ParseOwe(s string) (records.Owe, error) {
	kind, rest, _ := strings.Cut(s, ":")
	switch kind {
	case "assertion":
		a, err := ParseAssertion(rest)
		if err != nil {
			return records.Owe{}, fmt.Errorf("owe %q is not %s: %w", s, assertGrammr, err)
		}
		return records.Owe{Kind: kind, Assertion: &a}, nil
	case "primer":
		parts := strings.Split(rest, ":")
		if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
			return records.Owe{}, fmt.Errorf("owe %q is not primer:<platform>:<line-id>", s)
		}
		return records.Owe{Kind: kind, Primer: &records.PrimerRef{Platform: parts[0], Line: parts[1]}}, nil
	case "gate":
		gate, check, ok := strings.Cut(rest, "#")
		if !ok || gate == "" || check == "" {
			return records.Owe{}, fmt.Errorf("owe %q is not gate:<gate>#<check>", s)
		}
		return records.Owe{Kind: kind, Gate: rest}, nil
	case "amendment":
		ruling, date, ok := strings.Cut(rest, "@")
		if !ok || ruling == "" || date == "" {
			return records.Owe{}, fmt.Errorf("owe %q is not amendment:<ruling>@<date>", s)
		}
		return records.Owe{Kind: kind, Amendment: rest}, nil
	}
	if !strings.Contains(s, ":") {
		return records.Owe{}, fmt.Errorf("unknown owe %q; use %s, primer:<platform>:<line-id>, gate:<gate>#<check> or amendment:<ruling>@<date>", s, assertGrammr)
	}
	return records.Owe{}, fmt.Errorf("unknown owe kind %s in %q; use assertion, primer, gate or amendment", kind, s)
}

// ParseAssertion reads <kind>:<platform>:<symbol>. The symbol may itself
// hold colons.
func ParseAssertion(s string) (records.Assertion, error) {
	parts := strings.SplitN(s, ":", 3)
	if len(parts) != 3 || parts[0] == "" || parts[1] == "" || parts[2] == "" {
		return records.Assertion{}, errors.New("an assertion is <kind>:<platform>:<symbol>")
	}
	if !slices.Contains(assertKinds, parts[0]) {
		return records.Assertion{}, fmt.Errorf("assertion kind %s is not one of %s", parts[0], strings.Join(assertKinds, ", "))
	}
	return records.Assertion{Kind: parts[0], Platform: parts[1], Ref: parts[2]}, nil
}

// ParseReplaces reads <ruling:pass:section> (the section is optional) or
// none.
func ParseReplaces(s string) (records.Replaces, error) {
	if s == "none" {
		return records.Replaces{None: true}, nil
	}
	parts := strings.Split(s, ":")
	if len(parts) < 2 || len(parts) > 3 || parts[0] == "" || parts[1] == "" || (len(parts) == 3 && parts[2] == "") {
		return records.Replaces{}, fmt.Errorf("replaces %q is not <ruling:pass:section> or none", s)
	}
	r := records.Replaces{Ruling: parts[0], Pass: parts[1]}
	if len(parts) == 3 {
		r.Section = parts[2]
	}
	return r, nil
}

// assertionNode is {kind, ref, platform}.
func assertionNode(a records.Assertion) *yaml.Node {
	return mapping("kind", str(a.Kind), "ref", str(a.Ref), "platform", str(a.Platform))
}

// oweNode is {kind, ref}.
func oweNode(o records.Owe) *yaml.Node {
	var ref *yaml.Node
	switch o.Kind {
	case "assertion":
		ref = assertionNode(*o.Assertion)
	case "primer":
		ref = mapping("platform", str(o.Primer.Platform), "line", str(o.Primer.Line))
	case "gate":
		ref = str(o.Gate)
	default:
		ref = str(o.Amendment)
	}
	return mapping("kind", str(o.Kind), "ref", ref)
}

// render encodes a new record's front matter, with body after it, in its
// canonical form.
func render(p *project.Project, file string, front *yaml.Node, body []byte) ([]byte, error) {
	src := append([]byte("---\n"), encode(front)...)
	src = append(src, "---\n"...)
	return format.File(file, append(src, body...), p.Config)
}

// edit applies change to the front matter of the record file, leaving its
// comments and body, and returns it in canonical form.
func edit(p *project.Project, file string, change func(root *yaml.Node) error) ([]byte, error) {
	return editWithBody(p, file, nil, change)
}

func editWithBody(p *project.Project, file string, replacement *string, change func(root *yaml.Node) error) ([]byte, error) {
	src := p.Sources[file]
	_, body, line, err := frontmatter.Split(src)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	// Split guarantees the closing fence is on line-1: the front matter is
	// lines 2 through line-2.
	text := strings.ReplaceAll(strings.TrimPrefix(string(src), "\xef\xbb\xbf"), "\r\n", "\n")
	lines := strings.Split(text, "\n")
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(strings.Join(lines[1:line-2], "\n")), &doc); err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	if err := change(doc.Content[0]); err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	res := append([]byte("---\n"), encode(&doc)...)
	res = append(res, "---\n"...)
	if replacement != nil {
		body = []byte(*replacement)
	}
	return format.File(file, append(res, body...), p.Config)
}

// encode is n as YAML. A node this package builds or reads always encodes;
// format.File, which every result goes through, sets the indentation.
func encode(n *yaml.Node) []byte {
	out, _ := yaml.Marshal(n)
	return out
}

// str is a string scalar, quoted when YAML would read it as another type.
func str(s string) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: s}
}

// mapping is a block mapping of alternating keys and values.
func mapping(kv ...any) *yaml.Node {
	m := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	for i := 0; i+1 < len(kv); i += 2 {
		add(m, kv[i].(string), kv[i+1].(*yaml.Node))
	}
	return m
}

func add(m *yaml.Node, key string, v *yaml.Node) {
	m.Content = append(m.Content, str(key), v)
}

func addIf(m *yaml.Node, key, v string) {
	if v != "" {
		add(m, key, str(v))
	}
}

func addList(m *yaml.Node, key string, l []string) {
	if len(l) == 0 {
		return
	}
	add(m, key, list(l))
}

// list is a sequence of string scalars.
func list(l []string) *yaml.Node {
	seq := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
	for _, s := range l {
		seq.Content = append(seq.Content, str(s))
	}
	return seq
}

// setList sets key to l, or drops the key when l is empty. A list that
// already reads as l is left as it is written, comments and all.
func setList(m *yaml.Node, key string, l []string) {
	if len(l) == 0 {
		remove(m, key)
		return
	}
	seq := list(l)
	if old := value(m, key); old != nil {
		var have []string
		if old.Decode(&have) == nil && slices.Equal(have, l) {
			return
		}
		seq.Style = old.Style // on one line, a comment after the list stays with it
	}
	set(m, key, seq)
}

// setText sets key to s, or drops the key when s is empty.
func setText(m *yaml.Node, key, s string) {
	if s == "" {
		remove(m, key)
		return
	}
	set(m, key, str(s))
}

// value is the value of key in the mapping m, or nil.
func value(m *yaml.Node, key string) *yaml.Node {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return m.Content[i+1]
		}
	}
	return nil
}

// set replaces the value of key, or adds the key; a replaced value's
// comments move to its successor.
func set(m *yaml.Node, key string, v *yaml.Node) {
	if old := value(m, key); old != nil {
		v.HeadComment, v.LineComment, v.FootComment = old.HeadComment, old.LineComment, old.FootComment
		*old = *v
		return
	}
	add(m, key, v)
}

// remove drops key and its value, when m has it.
func remove(m *yaml.Node, key string) {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			m.Content = slices.Delete(m.Content, i, i+2)
			return
		}
	}
}

// number is a float scalar, written as short as it reads back exactly.
func number(v float64) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Value: strconv.FormatFloat(v, 'f', -1, 64)}
}

// acceptsToken is a token's accepted motion drift: its name, and each of
// duration, delay and curve that is set.
func acceptsToken(a *records.Accepts) *yaml.Node {
	m := mapping("token", str(a.Token))
	for _, f := range []struct {
		key string
		v   *float64
	}{{"duration", a.Duration}, {"delay", a.Delay}, {"curve", a.Curve}} {
		if f.v != nil {
			add(m, f.key, number(*f.v))
		}
	}
	return m
}
