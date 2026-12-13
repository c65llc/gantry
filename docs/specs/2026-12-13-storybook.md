# Storybook integration contract

- **Status:** Verified local contract; implementation pending
- **Date:** 2026-12-13
- **Related:** [#111](https://github.com/c65llc/gantry/issues/111), [epic #110](https://github.com/c65llc/gantry/issues/110)

## Observed baseline

The acceptance fixture uses Storybook 10.6.10, Node 24.18.0, React 19.2.8,
Vite 7.3.8 and native custom elements rendered through the web-components-vite
framework. All direct versions predate the three-day dependency age cutoff.
React and web-component static builds both pass with CSF 3 and CSF factories.
A headless Chromium probe rendered all ten stories, checked disabled states,
and verified light/dark globals change computed CSS token colors, with no page
errors. No personal browser profile, hosted service or production app was used.

This specification records observed format capabilities. It does not claim any
of the later generators, assertions, addon, drift rule or capture commands exist.

## Story source and identity

Airframe component metadata adds `storybook.framework`, `storybook.component`
and `storybook.stories`: framework renderer, exported component/tag name, and
project-relative generated story path. Supported initial framework spellings are
`react`, `web-components`, `vue3`, and `svelte`; this probe verifies the first two
only. Other renderers require a real build before generator support is claimed.

CSF 3 remains the default. CSF factories are explicit: import a typed preview,
call `preview.meta(...)`, and export `meta.story(...)` results. Both forms
actually build and render in the recorded version. Contract defaults become args;
enum values become select options, booleans toggles, integers numeric controls
with minimum constraints, state presets named exports, and events `fn()` actions
from `storybook/test`. Generated markers and edited-copy staging must reuse the
suite's existing emitted-file ownership rules.

In the observed `index.json` version 5, each `type: story` entry carries `id`,
`title`, `name`, `importPath`, `exportName` and tags. Docs entries are excluded
from capture/assertion matching. A named `Disabled` export with
`name: 'Unavailable action'` retains an ID ending `--disabled`; the display name
must not replace the export name when resolving assertions. Factories behave the
same way. An explicit meta `id: 'stable-button'` produced `stable-button--primary`
for export `Primary` despite display name `Friendly label`. `includeStories`
restricted that file to `Primary`; excluded exports and helper objects were not
indexed. An untitled `Auto.stories.tsx` under the plain configured glob produced
`auto--playable`, title `Auto`, and its play function completed in the browser.
The fixture captures these exact source/index pairs. Re-exports, title-prefix
configurations, exclusion regexes and dynamic expressions require separate
capability tests before their offline parser support is claimed. Unsupported source must produce a located diagnostic,
never a fabricated successful resolution. Lint reads committed CSF only and
never starts Storybook or a network client. Gantry's assertion syntax is
`{kind: story, ref: <id>, platform: web}` and defect references use `@story:<id>`.
The optional require-play mode checks a statically resolved story/meta play
function; unknown imported/dynamic inheritance reports unresolved rather than
executing code. Starboard's widget/region `story` field shares these ID fixtures.

## Modes and capture

One toolbar global per Airframe axis carries the configured values and base
value. A decorator translates a selected value using its configured web spelling.
The real probe verifies an attribute spelling on `document.documentElement`;
other selector forms and media emulation require their own generated-output tests.
The implementation must remove its previous mode's own attributes/classes without
erasing unrelated document state. Arbitrary CSS selectors cannot be treated as
attribute names or executed as JavaScript. Unsupported selectors/media forms
must report their limitations explicitly. Browser color-scheme emulation belongs
to the capture recipe when CSS uses a media query that a decorator cannot force.

Capture consumes a built index and a named story ID, applies the requested globals,
waits for story/play readiness, then records pixels. Storybook URLs and asset
paths are validated at the capture boundary; CI never targets production.
Provenance includes story ID, component identity when resolved, source/build
revision or content hashes, globals/mode, viewport, scale, browser and capture
recipe. Device-only fields stay optional for story evidence. A capture must not
claim a source revision it did not observe.

## Manifest capabilities and drift

React 10.6.10 emits `/manifests/components.json` with `v: 0`, a `components` map,
and metadata. An entry includes ID, story source path, stories, description and
`reactDocgen.props`. Observed props describe string, boolean, union literals,
number and function signatures. Defaults are source-like strings plus `computed`;
parse only safe literal forms and never evaluate source expressions. A contract
integer is compatible with a numeric prop, with integer/minimum validation still
owned by the contract. Unknown fields are tolerated; absent or unsupported prop
metadata means drift did not run, not that it passed.

The same web-component static build does **not** emit this React manifest.
This is a capability difference, not an empty set of accepted props. The separately generated standard custom-elements manifest has
`schemaVersion: '1.0.0'`, `modules[].declarations[]`, `tagName`, typed attributes
and custom-element-definition exports. The real native element exposes string
`label` and boolean `disabled` attributes there, and the built preview accepts
it through `setCustomElementsManifest`. The reader explicitly detects this
format and matches the tag name; it does not guess React fields. Missing default
metadata remains unknown, not a default mismatch or successful comparison. Manifest snapshots are committed inputs for
lint. Missing/unreadable/unsupported snapshots produce a visible did-not-run
finding and a next step naming the needed export/configuration. Live Storybook
fetching does not belong in lint.

## Component comps and fidelity

An explicit Airframe component `comp:` is the primary component comp. If absent,
a uniquely linked implementing Starboard widget may supply it. Conflicting or
multiple widget candidates report ambiguity rather than selecting arbitrarily.
Existing screen fidelity remains unchanged. Pair captures by resolved component
and mode, and report separate missing-component, missing-comp and missing-mode
reasons. Component amendments use `accepts: {component: <id>, score: <value>}`
without accepting unrelated screen/component drift. Provider references reuse
the shared design-source and provenance seams from the Figma/Penpot epics.

## Addon data boundary

The initial addon lives in Gantry's web workspace. A static build copies committed
Airframe contract/inventory, Gantry ruling/defect index and Starboard registry
JSON through `staticDirs`. Each absent input has its own missing-data state.
Match through explicit component metadata and preserve framework/export/tag
identity; do not assume display names or sanitized story IDs are globally unique.
All data requests stay within the configured static Storybook origin. Render
untrusted descriptions/URLs through the existing safe UI boundaries.

Publishing an npm package is separate from implementing/testing the workspace
addon and requires Don's explicit sign-off per #115. No package is published by
this specification work.

## Remaining validation

The [recorded fixtures](fixtures/storybook-10.6.10/README.md) include real
indexes, React and standard custom-element manifests, browser results and locked
source projects. Static addon wiring and unsupported selector/media/source cases
are implementation acceptance work, not claims made by this spec. Run the full
local gate before publishing. Keep #111 open until this contract and the required
real fixtures are reviewed and merged. Browser proof here does not
substitute for future generator/consumer regression tests or CI fixture builds.

## Primary references

- [Storybook 10 manifests](https://storybook.js.org/docs/10/ai/manifests)
- [Storybook 10 CSF](https://storybook.js.org/docs/10/api/csf)
- [Storybook 10 toolbar globals](https://storybook.js.org/docs/10/essentials/toolbars-and-globals)
