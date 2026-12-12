# Home page redesign verification

Related: https://github.com/c65llc/gantry/issues/123

The approved design leads with the real app, layers its icon and supporting
preview, makes the app the primary action, and links all three tools below the
fold. CLI/CI stay visible as supporting checks. Existing docs, downloads and
workflow sections remain available.

Validation includes the existing site gate, new motion unit tests and browser
checks for one-pass/replay behavior, reduced motion, toolkit keyboard links,
local asset loading, responsive overflow, accessibility and CSP. Test evidence
and exact commands/results are recorded in the PR at its tested commit.

Browser plugin not available; regular Playwright validates local production
builds. No dependencies or lockfiles were added. See `website/README.md` for
refreshing screenshot and icon assets.

Not verified: physical devices, assistive technology, live remote tool-page
navigation or production deployment. No marketing screenshot is a test baseline.
