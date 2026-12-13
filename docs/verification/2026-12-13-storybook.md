# Storybook contract verification

Part of #111. Real pinned Storybook 10.6.10 React and native-web-component static
builds pass for CSF 3 and factories. The captures preserve actual index version 5,
React component-manifest version 0, standard CEM schema 1.0.0, and the observed
absence of a Storybook web-component manifest. Exact dependency graph and source
hashes are included with the fixtures. All direct dependencies predate 72 hours;
installation used an earlier-than-cutoff transitive selection and disabled install
scripts. These are isolated fixture dependencies, not application dependencies.

Actual Chromium checks pass for ten stories, disabled states, completed play,
explicit/automatic IDs, display names, includeStories filtering, URL globals and
computed light/dark token colors. No page errors were observed. Full static builds
ran again after each fixture change. The native custom element was rendered, not
substituted with a plain button-only renderer. No manager toolbar click or pixel
baseline comparison is claimed.

Initial probes used a nonexistent Storybook CLI entry and an unsupported CEM help
flag; corrected invocations used installed package metadata and source. These
invocation errors are not passing builds.

Not verified: generated Airframe story/mode modules, installed addon UI, consumer
lint/assertion/drift/evidence integration, CI fixture lane, Vue/Svelte, production
URLs, remote hosts, media-query selector emulation, arbitrary dynamic CSF, or npm
publication. Future implementation tickets need failing-first regression tests.
Full local `make ci build` and fixture consistency will be recorded when run;
neither is claimed yet.


The isolated SPDX check initially failed for the twelve new TypeScript fixture
sources. Required C65/AGPL headers were added to the owned temporary source, both
static builds and CEM generation were repeated successfully, and all ten browser
states plus computed colors passed again. Captures and source hashes were then
refreshed from that exact corrected fixture. The waiting full-gate process was
stopped before changing its expected commit; no running test was interrupted.


## Completed local gate

Exact source `8226bd5bb9e1d28420ea523c15164e90f5084094` passed complete
`make ci build`: browser/merge-queue checks, formatting, SPDX, lint, WASM vet,
full Go race/coverage suite with all enforced package floors, module tidiness,
example validation and CLI build. Final fixture hashes, ten-story browser result,
real indexes and React/CEM metadata consistency also pass. This follow-up records
evidence only. The fixture dependency audit reports zero high/critical and two
moderate dependencies (glob/minimatch); it is not claimed advisory-free. No
production application dependency changed. Current-head remote CI and completed
clean automated review remain required before protected queue admission.
