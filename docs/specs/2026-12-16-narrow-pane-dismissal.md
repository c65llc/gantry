# Shared narrow-pane dismissal

Part of c65llc/airframe#319. Preserve the shared AppShell byte contract across
Starboard, Gantry and Airframe. The actual Airframe component-authoring flow
reproduced the unreachable inspector close action before implementation.

Add an overlay-local labeled Close panel button, return focus to main content,
and use native horizontal toolbar overflow so controls do not overlap at narrow
widths. Wide pane header layout remains unchanged. No dependencies or new jobs.

Verify the local web build/unit gate, generic pane dismissal, existing shell
regressions and Axe in all three existing browsers. Packaged desktop/native
window QA remains explicitly unverified.
