// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package project

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/c65llc/gantry/internal/config"
	"github.com/c65llc/gantry/internal/diag"
)

// Siblings is what Gantry found of the other tools in the family in the same
// repository. Screens maps each Starboard screen ID to the names of its
// regions; it is nil when there is no starboard.yaml, no screens.yaml, or the
// registry could not be read. Airframe is true when airframe.yaml exists.
// Tokens holds Airframe's token names and Components its component IDs; each
// is nil when there is no airframe.yaml or it could not be read, and non-nil,
// perhaps empty, once the reader ran: a project with airframe.yaml and no
// content directory has no tokens, which is not the same as not knowing.
type Siblings struct {
	Screens map[string]map[string]bool
	// Widgets maps each Starboard widget ID to the names of its regions;
	// it is set, perhaps empty, whenever Screens is.
	Widgets map[string]map[string]bool
	// ScreensFile is the Starboard registry Screens was read from, and
	// Comps the design comp of each of its screens that names one.
	ScreensFile string
	Comps       map[string]Comp
	// Statuses is each screen's status, as Starboard writes it, and Files
	// its source files by platform.
	Statuses map[string]Status
	Files    map[string]map[string][]string
	// States is each screen's states, in the order Starboard lists them
	// (the first is the one it opens in); empty for a screen with none.
	States map[string][]string
	// Interactions is, for each screen shipped on some platform, its
	// shipped regions that list on: interactions, in layout order.
	Interactions map[string][]Interaction
	// Titles is each titled screen and widget's title, by "screen:<id>" or "widget:<id>".
	Titles map[string]string

	Airframe   bool
	Tokens     map[string]bool
	Components map[string]bool
	// ComponentFacts is what each component file read says of its component.
	ComponentFacts map[string]ComponentFact
	// tokenValues is each token's $value on one line, by theme ("" outside
	// any), as TokenFacts reads it.
	tokenValues map[string]map[string]string
	// AirframeDirs are the content directories of the Airframe projects
	// whose airframe.yaml was read, in gantry.yaml's order, and AirframeDir
	// says them in a sentence ("design-system", or "design-system or
	// web/app/design-system"). AirframeWhy is what is wrong with the first
	// airframe.yaml that could not be read.
	AirframeDirs []string
	AirframeDir  string
	AirframeWhy  string
	// AirframeUnreadable is how many Airframe files were left out because
	// they could not be read, airframe.lock.json among them.
	AirframeUnreadable int
}

// AirframeLock is the lock Airframe's build writes beside airframe.yaml when
// it extends a base design system: the names of the base's
// tokens, which the app's own token files no longer hold.
const AirframeLock = "airframe.lock.json"

// airframeLockVersion is the lock format version this Gantry reads.
const airframeLockVersion = 1

// airframeContent is where Airframe keeps its design system when its
// airframe.yaml names no content directory.
const airframeContent = "design-system"

const (
	// maxTokenDepth is how deeply nested a token file may be: a file past it
	// is sibling-unreadable, so a hostile file cannot cost more than a bounded
	// walk.
	maxTokenDepth = 64
	// maxAirframeFile is the largest token or component file read.
	maxAirframeFile = 8 << 20
)

// starboardContent is where Starboard keeps screens.yaml when its
// starboard.yaml names no content directory.
const starboardContent = "docs/flows"

// loadSiblings detects the siblings. Starboard's registry and Airframe's
// names are decoded leniently, reading only names: a file that cannot be
// read is one sibling-unreadable info and no names from it, never a failure.
func (p *Project) loadSiblings() ([]diag.Diagnostic, error) {
	ds, err := p.loadStarboard()
	if err != nil {
		return nil, err
	}
	more, err := p.loadAirframe()
	if err != nil {
		return nil, err
	}
	return append(ds, more...), nil
}

// loadStarboard reads Starboard's screens registry, when there is one.
func (p *Project) loadStarboard() ([]diag.Diagnostic, error) {
	cfg, err := fs.ReadFile(p.FS, "starboard.yaml")
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	name, why := StarboardRegistry(cfg)
	if why != "" {
		return unreadable("starboard.yaml", "the Starboard registry", why), nil
	}
	data, err := fs.ReadFile(p.FS, name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	p.Sources[name] = data
	sc, err := parseScreens(data)
	if err != nil {
		return unreadable(name, "the Starboard registry", err.Error()), nil
	}
	p.Siblings.Screens, p.Siblings.Widgets, p.Siblings.ScreensFile = sc.regions, sc.widgets, name
	p.Siblings.Comps, p.Siblings.Statuses, p.Siblings.Files = sc.comps, sc.statuses, sc.files
	p.Siblings.States, p.Siblings.Interactions, p.Siblings.Titles = sc.states, sc.interactions, sc.titles
	return nil, nil
}

// loadAirframe reads Airframe's token names and component IDs from each
// Airframe project gantry.yaml names (the root's alone by default): the
// content directory its airframe.yaml names, and the base token names its
// lock lists. Each token file that cannot be read, each component file, and
// each lock, is one info naming it; its names are left out and the rest
// still load. A folder gantry.yaml names with no airframe.yaml is one too.
func (p *Project) loadAirframe() ([]diag.Diagnostic, error) {
	roots := []string{config.AirframeRoot}
	if p.Config != nil {
		roots = p.Config.AirframeRoots()
	}
	named := p.Config != nil && len(p.Config.Airframe) > 0
	var ds []diag.Diagnostic
	var tokens, components map[string]bool
	for _, root := range roots {
		more, t, c, err := p.loadAirframeAt(root, named)
		if err != nil {
			return nil, err
		}
		ds = append(ds, more...)
		if t != nil {
			tokens, components = union(tokens, t), union(components, c)
		}
	}
	p.Siblings.Tokens, p.Siblings.Components = tokens, components
	return ds, nil
}

// union adds b's keys to a, making a when it is nil.
func union(a, b map[string]bool) map[string]bool {
	if a == nil {
		a = map[string]bool{}
	}
	for k := range b {
		a[k] = true
	}
	return a
}

// loadAirframeAt reads the Airframe project in folder root: its tokens and
// components, nil when it has no airframe.yaml or that cannot be read.
// named is whether gantry.yaml names the folder, so that a missing
// airframe.yaml is worth an info.
func (p *Project) loadAirframeAt(root string, named bool) (ds []diag.Diagnostic, tokens, components map[string]bool, err error) {
	cfgName := path.Join(root, "airframe.yaml")
	cfg, err := fs.ReadFile(p.FS, cfgName)
	if errors.Is(err, fs.ErrNotExist) {
		if named {
			p.Siblings.AirframeUnreadable++
			return unreadable(cfgName, "the Airframe project gantry.yaml names", "there is no "+cfgName), nil, nil, nil
		}
		return nil, nil, nil, nil
	}
	if err != nil {
		return nil, nil, nil, err
	}
	p.Siblings.Airframe = true
	content, why := AirframeContent(cfg)
	if why != "" {
		p.Siblings.AirframeWhy = cmp.Or(p.Siblings.AirframeWhy, why)
		p.Siblings.AirframeUnreadable++
		return unreadable(cfgName, cfgName, why), nil, nil, nil
	}
	content = path.Join(root, content)
	p.Siblings.AirframeDirs = append(p.Siblings.AirframeDirs, content)
	p.Siblings.AirframeDir = strings.Join(p.Siblings.AirframeDirs, " or ")
	components, tokens = map[string]bool{}, map[string]bool{}
	// A read error below airframe.yaml is the file's (or directory's) own
	// sibling-unreadable, never a failed load.
	leave := func(name, why string) {
		ds = append(ds, unreadable(name, "the Airframe file", why)...)
		p.Siblings.AirframeUnreadable++
	}
	_ = fs.WalkDir(p.FS, content, func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			if name == content && errors.Is(err, fs.ErrNotExist) {
				return fs.SkipAll
			}
			leave(name, err.Error())
			if d == nil || !d.IsDir() {
				return fs.SkipAll // the root itself could not be read
			}
			return fs.SkipDir
		}
		if d.IsDir() {
			if d.Name() == ".git" || d.Name() == "node_modules" {
				return fs.SkipDir
			}
			return nil
		}
		isTokens, isComponent := airframeKind(content, name)
		if !isTokens && !isComponent {
			return nil
		}
		data, why := readAirframeFile(p.FS, name)
		if why == "" && isTokens {
			var values map[string]tokenValue
			values, why = tokenValues(data)
			for n := range values {
				tokens[n] = true
			}
			p.Siblings.setTokenValues(name, fileMode(data), values)
		} else if why == "" {
			var doc any
			if err := yaml.Unmarshal(data, &doc); err != nil {
				why = err.Error()
			} else {
				id := strings.TrimSuffix(path.Base(name), ".yaml")
				components[id] = true
				if _, ok := p.Siblings.ComponentFacts[id]; !ok {
					if p.Siblings.ComponentFacts == nil {
						p.Siblings.ComponentFacts = map[string]ComponentFact{}
					}
					fields, _ := doc.(map[string]any)
					noun, _ := fields["noun"].(string)
					description, _ := fields["description"].(string)
					p.Siblings.ComponentFacts[id] = ComponentFact{Noun: noun, Description: description}
				}
			}
		}
		if why != "" {
			leave(name, why)
		}
		return nil
	})
	lock := path.Join(root, AirframeLock)
	if names, comps, why, ok := lockNames(p.FS, lock); why != "" {
		ds = append(ds, unreadable(lock, "the Airframe lock", why)...)
		p.Siblings.AirframeUnreadable++
	} else if ok {
		for _, n := range names {
			tokens[n] = true
		}
		for _, c := range comps {
			components[c] = true
		}
	}
	return ds, tokens, components, nil
}

// lockNames is the name of every base token the lock at name lists, each
// a known token as an app token is: a retired one too, since a retired app
// token is still read; and the ID of every base component it lists, which
// Airframe writes when the base has components. ok is false when there is
// no lock. why says what is wrong when the lock cannot be read, is not the
// lock's JSON shape, or has a version this Gantry does not read; names and
// comps are then nil. Fields other than version, each token's name and
// components are not read, so a lock that adds some still loads.
func lockNames(fsys fs.FS, name string) (names, comps []string, why string, ok bool) {
	if _, err := fs.Stat(fsys, name); errors.Is(err, fs.ErrNotExist) {
		return nil, nil, "", false
	}
	data, why := readAirframeFile(fsys, name)
	if why != "" {
		return nil, nil, why, true
	}
	var lock struct {
		Version    int
		Tokens     []struct{ Name string }
		Components []string
	}
	dec := json.NewDecoder(bytes.NewReader(bytes.TrimPrefix(data, []byte("\xEF\xBB\xBF"))))
	if err := dec.Decode(&lock); err != nil {
		return nil, nil, err.Error(), true
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, nil, "unexpected data after the JSON object", true
	}
	if lock.Version != airframeLockVersion {
		return nil, nil, fmt.Sprintf("version %d is not supported; this Gantry reads version %d", lock.Version, airframeLockVersion), true
	}
	for _, t := range lock.Tokens {
		if t.Name != "" {
			names = append(names, t.Name)
		}
	}
	for _, c := range lock.Components {
		if c != "" {
			comps = append(comps, c)
		}
	}
	return names, comps, "", true
}

// readAirframeFile reads name unless it is over maxAirframeFile or cannot be
// read; why says so, and the size is checked before the bytes are read.
func readAirframeFile(fsys fs.FS, name string) (data []byte, why string) {
	info, err := fs.Stat(fsys, name)
	if err != nil {
		return nil, err.Error()
	}
	if info.Size() > maxAirframeFile {
		return nil, "larger than 8 MiB"
	}
	data, err = fs.ReadFile(fsys, name)
	if err != nil {
		return nil, err.Error()
	}
	return data, ""
}

// AirframeContent is the content directory the airframe.yaml cfg names
// (design-system when it names none), cleaned. why says what is wrong when
// cfg cannot be read or names an invalid directory; dir is then "".
func AirframeContent(cfg []byte) (dir, why string) {
	var af struct{ Content string }
	if err := yaml.Unmarshal(cfg, &af); err != nil {
		return "", err.Error()
	}
	content := airframeContent
	if af.Content != "" {
		content = path.Clean(af.Content)
	}
	if strings.Contains(content, `\`) || !fs.ValidPath(content) {
		return "", fmt.Sprintf("content %s must be a relative path inside the project", af.Content)
	}
	return content, ""
}

// IsAirframeSource reports whether name, a slash path, is a file the Airframe
// reader reads under the content directory content (as AirframeContent
// returns it): <content>/**/*.tokens.json, or <content>/components/*.yaml.
func IsAirframeSource(content, name string) bool {
	tokens, component := airframeKind(content, name)
	return tokens || component
}

// airframeKind says which kind of Airframe file name is under content, if
// either: a token file, or a component whose ID is its file stem.
func airframeKind(content, name string) (tokens, component bool) {
	if content != "." && !strings.HasPrefix(name, content+"/") {
		return false, false
	}
	// Like every host's listing, skip what a checkout holds but never reads.
	for _, seg := range strings.Split(path.Dir(name), "/") {
		if seg == ".git" || seg == "node_modules" {
			return false, false
		}
	}
	tokens = strings.HasSuffix(name, ".tokens.json")
	component = path.Dir(name) == path.Join(content, "components") &&
		strings.HasSuffix(name, ".yaml") && path.Base(name) != ".yaml"
	return tokens, component
}

// tokenValues is every token in the DTCG tokens file data, by name, with its
// value and those its modes give it (showValue). A name is the
// path of group keys down to each object with a $value, joined with "-" as
// Airframe names it (gray.50 in a file is the token gray-50). It does not
// enforce Airframe's name pattern: a name Airframe would reject is kept. Keys that
// start with $ are properties, not path segments, and a token's own contents
// are not searched. why is set, and values nil, when data is not a JSON
// object or nests deeper than maxTokenDepth.
func tokenValues(data []byte) (values map[string]tokenValue, why string) {
	dec := json.NewDecoder(bytes.NewReader(bytes.TrimPrefix(data, []byte("\xEF\xBB\xBF"))))
	if t, err := dec.Token(); err != nil {
		return nil, err.Error()
	} else if t != json.Delim('{') {
		return nil, "a tokens file must be a JSON object"
	}
	values = map[string]tokenValue{}
	if _, err := readGroup(dec, nil, 1, values); err != nil {
		return nil, err.Error()
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, "unexpected data after the JSON object"
	}
	return values, ""
}

// errTooDeep is a token file nested past maxTokenDepth.
var errTooDeep = fmt.Errorf("nested deeper than %d levels", maxTokenDepth)

// readGroup reads the members of the object at depth whose { is consumed,
// adding to values the tokens under it; at is the object's own names. held is
// what it added: a token takes the place of any inside it.
func readGroup(dec *json.Decoder, at []string, depth int, values map[string]tokenValue) (held []string, err error) {
	token, value := false, tokenValue{}
	for dec.More() {
		t, err := dec.Token()
		if err != nil {
			return nil, err
		}
		key, _ := t.(string)
		if strings.HasPrefix(key, "$") {
			v, err := readValue(dec, depth)
			if err != nil {
				return nil, err
			}
			switch key {
			case "$value":
				token, value.base = true, showValue(v)
			case "$extensions":
				value.modes = modeValues(v)
			}
			continue
		}
		next, err := dec.Token()
		if err != nil {
			return nil, err
		}
		switch next {
		case json.Delim('{'):
			if depth+1 > maxTokenDepth {
				return nil, errTooDeep
			}
			inner, err := readGroup(dec, append(at[:len(at):len(at)], key), depth+1, values)
			if err != nil {
				return nil, err
			}
			held = append(held, inner...)
		case json.Delim('['):
			if _, err := readOpened(dec, json.Delim('['), depth+1); err != nil {
				return nil, err
			}
		}
	}
	if _, err := dec.Token(); err != nil { // the closing }
		return nil, err
	}
	if token && len(at) > 0 {
		for _, name := range held {
			delete(values, name)
		}
		name := strings.Join(at, "-")
		values[name] = value
		held = []string{name}
	}
	return held, nil
}

// readValue reads the next value, which sits inside a container at depth.
func readValue(dec *json.Decoder, depth int) (any, error) {
	t, err := dec.Token()
	if err != nil {
		return nil, err
	}
	if d, ok := t.(json.Delim); ok {
		return readOpened(dec, d, depth+1)
	}
	return t, nil
}

// readOpened reads the rest of a container, whose opening delimiter is
// consumed and sits at depth.
func readOpened(dec *json.Decoder, opened json.Delim, depth int) (any, error) {
	if depth > maxTokenDepth {
		return nil, errTooDeep
	}
	object, list := map[string]any{}, []any{}
	for dec.More() {
		var key string
		if opened == '{' {
			t, err := dec.Token()
			if err != nil {
				return nil, err
			}
			key, _ = t.(string)
		}
		v, err := readValue(dec, depth)
		if err != nil {
			return nil, err
		}
		if opened == '{' {
			object[key] = v
		} else {
			list = append(list, v)
		}
	}
	if _, err := dec.Token(); err != nil { // the closing delimiter
		return nil, err
	}
	if opened == '{' {
		return object, nil
	}
	return list, nil
}

// StarboardRegistry is the path of the screens.yaml the starboard.yaml cfg
// names, under its content directory (docs/flows when it names none). why
// says what is wrong when cfg cannot be read or names an invalid directory;
// name is then "".
func StarboardRegistry(cfg []byte) (name, why string) {
	var sb struct{ Content string }
	if err := yaml.Unmarshal(cfg, &sb); err != nil {
		return "", err.Error()
	}
	content := starboardContent
	if sb.Content != "" {
		content = path.Clean(sb.Content)
	}
	if strings.Contains(content, `\`) || !fs.ValidPath(content) {
		return "", fmt.Sprintf("content %s must be a relative path inside the project", sb.Content)
	}
	return path.Join(content, "screens.yaml"), ""
}

// unreadable is the info that a sibling's file could not be read, and what
// is ignored because of it.
func unreadable(file, ignoring, why string) []diag.Diagnostic {
	d := problem("sibling-unreadable", file, "", "ignoring "+ignoring+": "+why)
	d.Severity = diag.Info
	return []diag.Diagnostic{d}
}

// region is the part of a Starboard layout region Gantry reads.
type region struct {
	Region   string
	Name     string // legacy spelling
	Status   *statusField
	On       []struct{ Trigger string }
	Children []region
	Item     *region
}

// Interaction is a Starboard region's on: interactions: the region's name
// and each entry's trigger (tap, swipe-left, key:escape, …), in order.
type Interaction struct {
	Region   string
	Triggers []string
}

// Comp is a Starboard screen's design comp: one file for every form factor
// (All), or one per form factor (Per), as project-relative slash paths. Area
// is the screen's area. Shipped is false when the screen's status is not
// shipped on any platform. Fidelity is the screen's recorded fidelity
// (matched, drifted or waived), if any.
type Comp struct {
	All      string
	Per      map[string]string
	Area     string
	Shipped  bool
	Fidelity string
}

// For is the comp for formFactor: Per[formFactor], else All.
func (c Comp) For(formFactor string) string {
	if f, ok := c.Per[formFactor]; ok {
		return f
	}
	return c.All
}

// compField is screens.yaml's comp: a path, or a form-factor mapping whose
// values are paths or source objects naming a committed file.
type compField struct {
	All string
	Per map[string]string
}

// UnmarshalYAML reads a scalar or a mapping.
func (c *compField) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		c.All = n.Value
		return nil
	}
	var entries map[string]yaml.Node
	if err := n.Decode(&entries); err != nil {
		return err
	}
	c.Per = make(map[string]string, len(entries))
	for formFactor, node := range entries {
		if node.Kind != yaml.MappingNode {
			var file string
			if err := node.Decode(&file); err != nil {
				return err
			}
			c.Per[formFactor] = file
			continue
		}
		var source struct{ File yaml.Node }
		if err := node.Decode(&source); err != nil {
			return err
		}
		if source.File.Kind != yaml.ScalarNode || source.File.Tag != "!!str" || source.File.Value == "" {
			return fmt.Errorf("comp.%s source must name a nonempty string file; fix comp.%s.file and retry", formFactor, formFactor)
		}
		c.Per[formFactor] = source.File.Value
	}
	return nil
}

// Shipped is the status of a screen that has shipped.
const Shipped = "shipped"

// Status is a Starboard screen's status: one value for every platform
// (All), or one per platform (Per).
type Status struct {
	All string
	Per map[string]string
}

// For is the status on platform, as Starboard reads it: Per[platform], else
// All, else shipped.
func (s Status) For(platform string) string {
	if v, ok := s.Per[platform]; ok {
		return v
	}
	if s.All != "" {
		return s.All
	}
	return Shipped
}

// statusField is screens.yaml's status: one value, or a mapping of platform
// to value. Shipped is whether any of them is shipped; no status is shipped.
type statusField struct {
	Status
	Shipped bool
}

// UnmarshalYAML reads a scalar or a mapping.
func (s *statusField) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		s.All = n.Value
		s.Shipped = n.Value == "" || n.Value == Shipped
		return nil
	}
	if err := n.Decode(&s.Per); err != nil {
		return err
	}
	s.Shipped = len(s.Per) == 0
	for _, v := range s.Per {
		s.Shipped = s.Shipped || v == Shipped
	}
	return nil
}

// parseScreens collects each screen's region names from screens.yaml: the
// default layout and every layouts override, recursively through children and
// list items. It also returns the comp of each screen that names one, its
// paths as written: relative to the project root, as Starboard reads them.
func parseScreens(data []byte) (starboardScreens, error) {
	var doc struct {
		Screens map[string]struct {
			Title    string
			Area     string
			Status   *statusField
			Comp     *compField
			Files    map[string][]string
			Fidelity string
			Layout   []region
			Layouts  map[string][]region
			States   yaml.Node
		}
		Widgets map[string]struct {
			Title  string
			Layout []region
		}
	}
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return starboardScreens{}, err
	}
	out := make(map[string]map[string]bool, len(doc.Screens))
	comps := map[string]Comp{}
	statuses := map[string]Status{}
	files := map[string]map[string][]string{}
	states := map[string][]string{}
	interactions := map[string][]Interaction{}
	titles := map[string]string{}
	for id, s := range doc.Screens {
		states[id] = stateNames(&s.States)
		if s.Title != "" {
			titles["screen:"+id] = s.Title
		}
		if s.Status == nil || s.Status.Shipped {
			var found []Interaction
			for _, l := range append([][]region{s.Layout}, sortedLayouts(s.Layouts)...) {
				found = collectInteractions(found, l)
			}
			if len(found) > 0 {
				interactions[id] = found
			}
		}
		names := map[string]bool{}
		collect(names, s.Layout)
		for _, l := range s.Layouts {
			collect(names, l)
		}
		out[id] = names
		if len(s.Files) > 0 {
			files[id] = s.Files
		}
		if s.Status != nil {
			statuses[id] = s.Status.Status
		} else {
			statuses[id] = Status{}
		}
		if s.Comp != nil && (s.Comp.All != "" || len(s.Comp.Per) > 0) {
			comps[id] = Comp{All: s.Comp.All, Per: s.Comp.Per, Area: s.Area, Shipped: s.Status == nil || s.Status.Shipped, Fidelity: s.Fidelity}
		}
	}
	widgets := make(map[string]map[string]bool, len(doc.Widgets))
	for id, w := range doc.Widgets {
		names := map[string]bool{}
		collect(names, w.Layout)
		widgets[id] = names
		if w.Title != "" {
			titles["widget:"+id] = w.Title
		}
	}
	return starboardScreens{out, widgets, comps, statuses, files, states, interactions, titles}, nil
}

// stateNames is the names a screen's states list holds, in order: its
// scalar entries. Anything else (no list, a mapping) names none, so an
// older or unusual registry still loads.
func stateNames(n *yaml.Node) []string {
	names := []string{}
	if n.Kind != yaml.SequenceNode {
		return names
	}
	for _, e := range n.Content {
		if e.Kind == yaml.ScalarNode {
			names = append(names, e.Value)
		}
	}
	return names
}

// starboardScreens is what Gantry reads of screens.yaml.
type starboardScreens struct {
	regions  map[string]map[string]bool
	widgets  map[string]map[string]bool
	comps    map[string]Comp
	statuses map[string]Status
	files    map[string]map[string][]string
	states   map[string][]string
	// interactions is each shipped screen's interactive regions.
	interactions map[string][]Interaction
	titles       map[string]string
}

// sortedLayouts is a screen's layouts overrides, by form factor.
func sortedLayouts(layouts map[string][]region) [][]region {
	out := make([][]region, 0, len(layouts))
	for _, ff := range slices.Sorted(maps.Keys(layouts)) {
		out = append(out, layouts[ff])
	}
	return out
}

// collectInteractions adds the named regions of rs, and of their children
// and items, that list on: interactions, unless the region or one it sits in
// is proposed. A region already found (an override repeats the default
// layout's names) gains the triggers it did not have.
func collectInteractions(found []Interaction, rs []region) []Interaction {
	for _, r := range rs {
		if r.Status != nil && !r.Status.Shipped {
			continue
		}
		if name := cmp.Or(r.Region, r.Name); name != "" && len(r.On) > 0 {
			at := slices.IndexFunc(found, func(i Interaction) bool { return i.Region == name })
			if at < 0 {
				found = append(found, Interaction{Region: name})
				at = len(found) - 1
			}
			for _, on := range r.On {
				if on.Trigger != "" && !slices.Contains(found[at].Triggers, on.Trigger) {
					found[at].Triggers = append(found[at].Triggers, on.Trigger)
				}
			}
		}
		found = collectInteractions(found, r.Children)
		if r.Item != nil {
			found = collectInteractions(found, []region{*r.Item})
		}
	}
	return found
}

// collect adds the named regions of rs, and of their children and items.
func collect(names map[string]bool, rs []region) {
	for _, r := range rs {
		if name := cmp.Or(r.Region, r.Name); name != "" {
			names[name] = true
		}
		collect(names, r.Children)
		if r.Item != nil {
			collect(names, []region{*r.Item})
		}
	}
}
