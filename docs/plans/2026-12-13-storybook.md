# Storybook contract verification plan

Part of #111. Complete the specification before any consumer implementation.

1. Build real pinned React/native web-component projects with CSF 3 and factories.
2. Inspect actual static indexes, prop manifests and framework capability gaps.
3. Probe export/display names, explicit IDs and source discovery with real builds.
4. Verify story states and computed mode token values in headless Chromium.
5. Preserve credential-free source/captures, document unsupported capabilities,
   verify fixtures and run `make ci build` before a focused reviewable PR.
6. Link later tickets to the merged contract, then implement each with TDD.

No network in lint, production capture, or npm publication is authorized by this
plan. Existing queued integration branches remain independent.
