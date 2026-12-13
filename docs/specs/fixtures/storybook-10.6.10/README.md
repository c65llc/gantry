# Real Storybook 10.6.10 captures

Actual static build outputs from a synthetic temporary project on 2026-12-13.
Indexes and manifests are full recorded JSON, with the build's temporary source
path preserved. They contain no personal data or credentials. The source and
locked dependency graph are supplied for reproduction; no app dependency changed.

From `source/`, with Node 24.18.0:

```sh
npm ci --ignore-scripts --no-audit --no-fund
node node_modules/@custom-elements-manifest/analyzer/cem.js analyze --globs 'web-components/fixture-button.ts' --outdir web-components-manifest
node node_modules/storybook/dist/bin/dispatcher.js build --config-dir react --output-dir react-static --disable-telemetry
node node_modules/storybook/dist/bin/dispatcher.js build --config-dir web-components --output-dir web-components-static --disable-telemetry
```

The two index fixtures include real CSF 3/factory IDs and display names. React
emits component props; web components produce **no Storybook component manifest**
in this version/configuration. `custom-elements.json` is the separately generated
standard CEM, not a fabricated Storybook response. Its source preview calls
`setCustomElementsManifest`. Missing defaults/types remain unknown.

`browser-report.json` verifies ten rendered stories, disabled states, play
completion, URL globals and computed light/dark colors, with zero page errors.
The probe used the suite's existing Playwright Chromium installation against a
loopback-only static server. It did not click the manager toolbar UI or compare
pixel baselines. Full generated static bundles are deliberately omitted.
