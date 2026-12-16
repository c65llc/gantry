# Narrow pane verification

Part of c65llc/airframe#319. Shared AppShell and its corresponding manifest entry updated identically
in all three isolated sibling checkouts. Gantry has pre-existing newer studio
and suite-catalog entries; those unrelated manifest entries are preserved. Airframe's original authoring regression
failed before the shared fix. No dependencies, policy exceptions or jobs added.

Local full web build/lint/unit gate passed. Focused shared-pane dismissal and
existing shell checks: 32 passed, zero skipped/flaky/unexpected, in the
repository's Chromium and WebKit projects, including Axe and focus assertions.
The existing Firefox project does not select these specs; no Firefox acceptance
is claimed for this sibling. Airframe independently exercises all three browsers.

Gantry full web-test also ran its existing complete E2E lane: 257 passed, 12
existing capability skips. No skip or timeout was added by this change.

Evidence: /private/tmp/corten-buildout.8CY781/native-contract-validation/
gantry-narrow-full-web-test.log and gantry-narrow-e2e-results.json.
Browser plugin not available; used the existing production-build Playwright lane.

Not verified: packaged native windows/file pickers or every sibling editing flow.

## Review correction: project-menu clipping

Automated review identified the whole-toolbar scrollport clipping its absolutely
positioned project dropdown. The new regression failed with Close Project at
viewport intersection ratio zero. Scrolling now belongs to a controls-only
wrapper beside ProjectMenu; wide layout uses display: contents. The shared
AppShell implementation and matching manifest entry remain identical. The added
regression opens and pointer-activates Close Project at 900px and 390px.

After the correction, the full web gate and 34 focused Chromium/WebKit checks
passed, including project-menu viewport and real pointer activation at both widths.
No skipped/flaky/unexpected focused cases. Evidence: gantry-menu-fixed-gates.log
and gantry-narrow-e2e-results.json.

The updated full web gate also passed its complete E2E lane: 259 passed, with
12 pre-existing capability skips.

## Review correction: pending download panel

The controls scrollport also clipped the read-only host's pending-changes panel.
A real folder-input/edit/queue regression first failed with the download button
outside the viewport. At narrow widths only, the panel now uses a fixed position
below the toolbar (including the existing studio inset). Wide layout and existing
Escape/outside-click behavior remain unchanged.

The full web gate and 37 focused checks passed with zero skipped, flaky or
unexpected cases. Pending tests use the actual read-only file host, assert the
download button is fully inside both 900px and 390px viewports, dismiss with Escape
and download with a real pointer. All three browser engines additionally passed
the rendered-evidence run; inspected screenshots show the panel and download
control clear of the toolbar clip. Screenshots are evidence, not baselines.

Evidence: gantry-pending-rendered.json and pending-rendered-evidence/ under
/private/tmp/corten-buildout.8CY781/native-contract-validation.
Not verified: packaged native desktop or native filesystem pickers.

The complete web browser suite also passed: 262 passed, with its 12 existing
capability skips unchanged. The first focused attempt used the wrong download
button label; correcting it to the actual “Download 1 changed file” preserved the
original viewport and pointer assertions.
